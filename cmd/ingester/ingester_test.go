package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakes stands in for Kafka and ClickHouse and records what was called.
type fakes struct {
	messages []message
	failures int // this many inserts fail first
	calls    []string
	stored   []event.Event
}

func (f *fakes) Poll(ctx context.Context, limit int) ([]message, error) {
	if len(f.messages) == 0 {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	f.calls = append(f.calls, "poll")
	n := min(limit, len(f.messages))
	out := f.messages[:n]
	f.messages = f.messages[n:]
	return out, nil
}

func (f *fakes) Commit(context.Context) error {
	f.calls = append(f.calls, "commit")
	return nil
}

func (f *fakes) Insert(_ context.Context, events []event.Event) error {
	if f.failures > 0 {
		f.failures--
		f.calls = append(f.calls, "failed insert")
		return errors.New("clickhouse is down")
	}
	f.calls = append(f.calls, "insert")
	f.stored = append(f.stored, events...)
	return nil
}

func testEvent() event.Event {
	return event.Event{ID: event.NewID(), Time: time.Now().UTC(), Service: "payments", Level: "info",
		Route: "POST /charge", Status: 200, DurationMS: 1.5, TraceID: event.NewTraceID(), Message: "OK"}
}

func encode(t *testing.T, e event.Event) message {
	b, err := json.Marshal(e)
	require.NoError(t, err)
	return message{Value: b}
}

// runFor runs an ingester on a fake clock and returns its metrics page.
func runFor(t *testing.T, f *fakes, d time.Duration) string {
	metrics := metricsmw.New("ingester")
	in := newIngester(f, f, metrics)
	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	in.run(ctx)

	page := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(page, httptest.NewRequest("GET", "/metrics", nil))
	return page.Body.String()
}

func TestInsertsBeforeCommitting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakes{messages: []message{encode(t, testEvent()), encode(t, testEvent())}}
		page := runFor(t, f, 1500*time.Millisecond)
		assert.Equal(t, []string{"poll", "insert", "commit"}, f.calls)
		assert.Contains(t, page, `ingester_rows_inserted_total{service="ingester"} 2`)
	})
}

func TestStopsPollingWhileClickHouseIsDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakes{failures: 3}
		for range maxRows + 1 { // one more than fits in a batch
			f.messages = append(f.messages, encode(t, testEvent()))
		}
		// The first batch is full at once. Its retries come after 0.5, 1 and 2 s.
		page := runFor(t, f, 5*time.Second)
		assert.Equal(t, []string{"poll", "failed insert", "failed insert", "failed insert", "insert", "commit", "poll", "insert", "commit"}, f.calls)
		assert.Len(t, f.stored, maxRows+1)
		assert.Contains(t, page, `ingester_batches_retried_total{service="ingester"} 3`)
	})
}

func TestNoCommitWhenStoppedBeforeInsert(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakes{messages: []message{encode(t, testEvent())}, failures: 1000}
		runFor(t, f, time.Minute)
		assert.NotContains(t, f.calls, "commit")
	})
}

func TestSkipsInvalidEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		noID, badStatus, old := testEvent(), testEvent(), testEvent()
		noID.ID, badStatus.Status, old.Time = "", 0, old.Time.AddDate(0, 0, -8)
		good := testEvent()
		f := &fakes{messages: []message{encode(t, noID), {Value: []byte("hello")}, encode(t, good), encode(t, badStatus), encode(t, old), encode(t, noID)}}
		page := runFor(t, f, 1500*time.Millisecond)
		assert.Equal(t, []event.Event{good}, f.stored, "a stored event must be unchanged")
		for _, want := range []string{`reason="event_id",service="ingester"} 2`, `reason="json",service="ingester"} 1`, `reason="status",service="ingester"} 1`, `reason="ts_out_of_range",service="ingester"} 1`} {
			assert.Contains(t, page, "invalid_events_total{"+want)
		}
		assert.Equal(t, 4, strings.Count(page, "\ninvalid_events_total{"))
	})
}

func TestRepeatsBatchAfterCrashBeforeCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := encode(t, testEvent())
		f := &fakes{messages: []message{m}}
		in := newIngester(f, f, metricsmw.New("ingester"))
		ctx, crash := context.WithCancel(t.Context())
		in.afterInsert = crash
		in.run(ctx)
		assert.Equal(t, []string{"poll", "insert"}, f.calls, "must not commit")

		f.messages = []message{m} // not committed, so Kafka delivers it again
		runFor(t, f, 1500*time.Millisecond)
		require.Len(t, f.stored, 2)
		assert.Equal(t, f.stored[0], f.stored[1], "the copy must have the same sorting key")
	})
}

// Otherwise the ingester would read the same invalid events after each start.
func TestCommitsWhenAllEventsAreInvalid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakes{messages: []message{{Value: []byte("hello")}}}
		runFor(t, f, 1500*time.Millisecond)
		assert.Equal(t, []string{"poll", "commit"}, f.calls)
	})
}
