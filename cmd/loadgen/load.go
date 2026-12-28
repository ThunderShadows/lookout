package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThunderShadows/lookout/internal/demo"
)

// noAnswer stands in for a status when no response came: refused, reset or
// timed out.
const noAnswer = 0

// summary is the result of a run.
type summary struct {
	target, achieved float64 // requests per second
	sent             int
	notSent          int         // skipped because maxOpen requests were open
	statuses         map[int]int // answers by status code, or noAnswer
	errorFaults      int         // requests sent with FaultError
	slowFaults       int         // requests sent with FaultSlow
	p50, p95, p99    time.Duration
	maxLate          time.Duration // the furthest a request started behind its schedule
	maxOpen          int
}

// recorder collects results from many goroutines.
type recorder struct {
	mu        sync.Mutex
	statuses  map[int]int
	latencies []time.Duration
}

func (r *recorder) add(status int, latency time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses[status]++
	r.latencies = append(r.latencies, latency)
}

// run sends requests on a fixed schedule until the duration is over or ctx
// ends, then waits for the open ones. It does not slow down when the services
// do: real users do not wait for each other either.
func run(ctx context.Context, cfg config, client *http.Client) summary {
	s := summary{target: cfg.rps, maxOpen: cfg.maxOpen}
	rec := &recorder{statuses: map[int]int{}}
	open := make(chan struct{}, cfg.maxOpen)
	var wg sync.WaitGroup

	interval := float64(time.Second) / cfg.rps
	total := int(math.Round(cfg.rps * cfg.duration.Seconds()))
	start := time.Now()
	for i := range total {
		// Every send time is worked out from the start. A time.Ticker would drop
		// ticks when we are late, and the lost requests would go unnoticed.
		due := start.Add(time.Duration(float64(i) * interval))
		if !sleepUntil(ctx, due) {
			break
		}
		select {
		case open <- struct{}{}:
		default:
			s.notSent++
			continue
		}
		fault := pickFault(cfg, rand.Float64())
		switch fault {
		case demo.FaultError:
			s.errorFaults++
		case demo.FaultSlow:
			s.slowFaults++
		}
		s.sent++
		s.maxLate = max(s.maxLate, time.Since(due))
		wg.Go(func() {
			defer func() { <-open }()
			status := send(client, cfg.url, fault)
			// Measured from due, not from the real start: if we are late, a user
			// would have waited for that time as well.
			rec.add(status, time.Since(due))
		})
	}
	sending := time.Since(start)
	if ctx.Err() == nil {
		sending = max(sending, cfg.duration) // the last request still fills its interval
	}
	wg.Wait()

	if s.sent > 0 {
		s.achieved = float64(s.sent) / sending.Seconds()
	}
	s.statuses = rec.statuses
	slices.Sort(rec.latencies)
	s.p50, s.p95, s.p99 = percentile(rec.latencies, 50), percentile(rec.latencies, 95), percentile(rec.latencies, 99)
	return s
}

// sleepUntil returns false if ctx ends first. It returns at once when t has
// passed, which is how a late run catches up.
func sleepUntil(ctx context.Context, t time.Time) bool {
	if ctx.Err() != nil {
		return false
	}
	wait := time.Until(t)
	if wait <= 0 {
		return true
	}
	select {
	case <-time.After(wait):
		return true
	case <-ctx.Done():
		return false
	}
}

// pickFault turns a random number from [0, 1) into a fault, or "" for none.
func pickFault(cfg config, random float64) string {
	switch {
	case random < cfg.errorRate:
		return demo.FaultError
	case random < cfg.errorRate+cfg.slowRate:
		return demo.FaultSlow
	}
	return ""
}

// send returns the status code, or noAnswer.
func send(client *http.Client, url, fault string) int {
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return noAnswer
	}
	if fault != "" {
		req.Header.Set(demo.FaultHeader, fault)
	}
	resp, err := client.Do(req)
	if err != nil {
		return noAnswer
	}
	defer func() { _ = resp.Body.Close() }()
	// Reading the body to the end lets the client reuse the connection.
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return noAnswer
	}
	return resp.StatusCode
}

// percentile returns the smallest value that at least p percent of the sorted
// values do not exceed.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(math.Ceil(p/100*float64(len(sorted))))-1]
}

func (s summary) ok() (n int) {
	for status, count := range s.statuses {
		if status >= 200 && status < 300 {
			n += count
		}
	}
	return n
}

func (s summary) String() string {
	var b strings.Builder
	line := func(name, format string, args ...any) {
		fmt.Fprintf(&b, "%-15s "+format+"\n", append([]any{name}, args...)...)
	}
	share := func(n int) float64 { return 100 * float64(n) / float64(max(s.sent, 1)) }
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

	ok := s.ok()
	line("target rate", "%.1f/s", s.target)
	line("achieved rate", "%.1f/s", s.achieved)
	line("sent", "%d", s.sent)
	line("ok", "%d (%.2f%%)", ok, share(ok))
	line("errors", "%d (%.2f%%)", s.sent-ok, share(s.sent-ok))
	for _, status := range slices.Sorted(maps.Keys(s.statuses)) {
		switch {
		case status == noAnswer:
			line("  no answer", "%d", s.statuses[status])
		case status < 200 || status > 299:
			line(fmt.Sprintf("  %d", status), "%d", s.statuses[status])
		}
	}
	line("not sent", "%d (limit of %d open requests)", s.notSent, s.maxOpen)
	line("faults sent", "error %d, slow %d", s.errorFaults, s.slowFaults)
	line("latency", "p50 %.1f ms, p95 %.1f ms, p99 %.1f ms", ms(s.p50), ms(s.p95), ms(s.p99))
	line("latest start", "%.1f ms behind schedule", ms(s.maxLate))
	if s.errorFaults > 0 && ok == s.sent {
		b.WriteString("\nNo errors came back. Were the services started with ALLOW_FAULTS=1?\n")
	}
	return b.String()
}
