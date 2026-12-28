package shipper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
)

const (
	defaultBatchSize = 500
	defaultInterval  = 500 * time.Millisecond
	firstRetry       = 500 * time.Millisecond // doubles after every failed try
	maxRetry         = 5 * time.Second
	stopTimeout      = 3 * time.Second // for the last flush
)

// SendTimeout is how long the shipper waits for the collector. The collector
// must give up on Kafka sooner, or its answer comes too late.
const SendTimeout = 2 * time.Second

// errRejected means the collector refused the batch, so sending the same
// events again cannot work.
var errRejected = errors.New("collector rejected the batch")

// Shipper sends events to the collector in batches from one goroutine.
type Shipper struct {
	buf       Buffer
	client    *http.Client
	url       string
	batchSize int
	interval  time.Duration
	minWait   time.Duration // wait before the first retry
	maxWait   time.Duration // longest wait between retries

	wake        chan struct{} // says that a full batch is waiting
	lost        atomic.Uint64 // events lost after they left the buffer
	failedSends atomic.Uint64

	// Only the sending goroutine uses these.
	pending []event.Event    // batch whose last send failed
	wait    time.Duration    // current wait between retries, 0 when all is well
	retry   <-chan time.Time // fires when pending should be tried again
}

// New returns a Shipper that sends events from buf to the collector.
func New(collectorURL string, buf Buffer) *Shipper {
	return &Shipper{
		buf:       buf,
		client:    &http.Client{Timeout: SendTimeout},
		url:       collectorURL + "/v1/events",
		batchSize: defaultBatchSize,
		interval:  defaultInterval,
		minWait:   firstRetry,
		maxWait:   maxRetry,
		wake:      make(chan struct{}, 1),
	}
}

// Ship queues e. It never waits for the collector, so it is safe to call
// while handling a request.
func (s *Shipper) Ship(e event.Event) {
	if s.buf.Push(e) >= s.batchSize {
		select {
		case s.wake <- struct{}{}:
		default: // a wake-up is already waiting, and one is enough
		}
	}
}

// Dropped returns how many events were lost, for any reason.
func (s *Shipper) Dropped() uint64 { return s.buf.Dropped() + s.lost.Load() }

// FailedSends returns how many times sending a batch failed. Retries of the
// same batch count each time.
func (s *Shipper) FailedSends() uint64 { return s.failedSends.Load() }

// Start begins sending in the background. Call stop once no more events are
// coming: it sends what is left, waits, and counts what could not be sent.
func (s *Shipper) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

func (s *Shipper) run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			// ctx is already over, so the last flush needs its own.
			last, cancel := context.WithTimeout(context.Background(), stopTimeout)
			defer cancel()
			s.flush(last, true)
			s.giveUp()
			return
		case <-s.retry:
			s.flush(ctx, false)
		case <-ticker.C:
			s.flushUnlessWaiting(ctx)
		case <-s.wake:
			s.flushUnlessWaiting(ctx)
		}
	}
}

// flushUnlessWaiting leaves a failed batch to the retry timer. Otherwise the
// ticker, or every new event, would cause another try during an outage.
func (s *Shipper) flushUnlessWaiting(ctx context.Context) {
	if s.pending == nil {
		s.flush(ctx, false)
	}
}

// flush sends one batch, and goes on while batches are full or, if all is set,
// until the buffer is empty. It stops when a send fails. The buffer's lock is
// never held here, so requests can keep adding events.
func (s *Shipper) flush(ctx context.Context, all bool) {
	for {
		batch := s.pending
		if batch == nil {
			batch = s.buf.Drain(s.batchSize)
		}
		if len(batch) == 0 {
			return
		}

		err := s.send(ctx, batch)
		if err != nil {
			s.failedSends.Add(1)
		}
		if err != nil && !errors.Is(err, errRejected) {
			if s.wait == 0 {
				// Logged once per outage, not on every try.
				slog.Warn("cannot reach collector, will keep trying", "err", err)
			}
			s.pending = batch
			s.wait = min(max(s.wait*2, s.minWait), s.maxWait)
			s.retry = time.After(s.wait)
			return
		}

		s.pending = nil
		if err != nil {
			s.lost.Add(uint64(len(batch)))
			slog.Error("events dropped", "count", len(batch), "err", err)
		} else if s.wait > 0 {
			slog.Info("collector is reachable again")
		}
		s.wait, s.retry = 0, nil // the collector answered, so start over
		// Events keep arriving under load. Without this, the loop would send
		// them a few at a time instead of letting a batch build up.
		if len(batch) < s.batchSize && !all {
			return
		}
	}
}

// giveUp counts everything that is still unsent as lost.
func (s *Shipper) giveUp() {
	n := len(s.pending)
	s.pending = nil
	for batch := s.buf.Drain(s.batchSize); len(batch) > 0; batch = s.buf.Drain(s.batchSize) {
		n += len(batch)
	}
	if n > 0 {
		s.lost.Add(uint64(n))
		slog.Warn("stopped with unsent events", "count", n)
	}
}

func (s *Shipper) send(ctx context.Context, batch []event.Event) error {
	body, err := json.Marshal(batch)
	if err != nil {
		// The same batch would fail every time, so do not retry it.
		return fmt.Errorf("%w: encode: %w", errRejected, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send batch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body) // lets the connection be reused

	switch code := resp.StatusCode; {
	case code >= 200 && code <= 299:
		return nil
	case code == http.StatusBadRequest, code == http.StatusRequestEntityTooLarge, code == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: status %d", errRejected, code)
	default:
		return fmt.Errorf("collector returned %d", code)
	}
}
