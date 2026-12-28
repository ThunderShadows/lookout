package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/ThunderShadows/lookout/internal/shipper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeProducer stands in for Kafka.
type fakeProducer struct {
	err  error
	hang bool
	got  []event.Event
}

func (f *fakeProducer) Produce(ctx context.Context, events []event.Event) error {
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.err == nil {
		f.got = append(f.got, events...)
	}
	return f.err
}

func validJSON(t *testing.T) string {
	b, err := json.Marshal(event.Event{ID: event.NewID(), Time: time.Now(), Service: "payments", Level: "info",
		Route: "POST /charge", Status: 200, TraceID: event.NewTraceID()})
	require.NoError(t, err)
	return string(b)
}

func TestPostEvents(t *testing.T) {
	ok := validJSON(t)
	badStatus := strings.Replace(ok, `"status":200`, `"status":0`, 1)
	wrongType := strings.Replace(ok, `"status":200`, `"status":"200"`, 1)
	tests := []struct {
		name, body          string
		producer            fakeProducer
		want                int
		wantBody            string
		wantProduced        int
		wantA, wantR, wantF string
	}{
		{name: "all valid", body: "[" + ok + "," + ok + "]", want: 202, wantBody: `{"accepted": 2, "rejected": 0}`, wantProduced: 2, wantA: "2", wantR: "0", wantF: "0"},
		{name: "invalid ones are left out", body: "[" + ok + "," + badStatus + "," + wrongType + `,7,` + ok + "]", want: 202, wantBody: `{"accepted": 2, "rejected": 3}`, wantProduced: 2, wantA: "2", wantR: "3", wantF: "0"},
		{name: "none valid", body: "[" + badStatus + "]", producer: fakeProducer{err: errors.New("must not be called")}, want: 202, wantBody: `{"accepted": 0, "rejected": 1}`, wantA: "0", wantR: "1", wantF: "0"},
		{name: "empty array", body: "[]", want: 202, wantBody: `{"accepted": 0, "rejected": 0}`, wantA: "0", wantR: "0", wantF: "0"},
		{name: "not JSON", body: "hello", want: 400, wantBody: "body must be a JSON array", wantA: "0", wantR: "0", wantF: "0"},
		{name: "cut off", body: "[" + ok, want: 400, wantBody: "body must be a JSON array", wantA: "0", wantR: "0", wantF: "0"},
		{name: "object instead of array", body: ok, want: 400, wantBody: "body must be a JSON array", wantA: "0", wantR: "0", wantF: "0"},
		{name: "null", body: "null", want: 400, wantBody: "body must be a JSON array", wantA: "0", wantR: "0", wantF: "0"},
		{name: "two arrays", body: "[][]", want: 400, wantBody: "unexpected data", wantA: "0", wantR: "0", wantF: "0"},
		{name: "too large", body: "[" + strings.Repeat(" ", maxBody) + "]", want: 400, wantBody: "larger than", wantA: "0", wantR: "0", wantF: "0"},
		{name: "kafka fails", body: "[" + ok + "," + badStatus + "]", producer: fakeProducer{err: errors.New("no leader")}, want: 503, wantBody: "kafka unavailable", wantA: "0", wantR: "0", wantF: "1"},
		{name: "kafka hangs", body: "[" + ok + "]", producer: fakeProducer{hang: true}, want: 503, wantBody: "kafka unavailable", wantA: "0", wantR: "0", wantF: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRouter(metricsmw.New("collector"), &tt.producer, 50*time.Millisecond)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(tt.body)))
			assert.Equal(t, tt.want, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.wantBody)
			assert.Len(t, tt.producer.got, tt.wantProduced)

			page := httptest.NewRecorder()
			r.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/metrics", nil))
			for name, want := range map[string]string{"accepted": tt.wantA, "produce_failed": tt.wantF} {
				assert.Contains(t, page.Body.String(), "collector_events_"+name+`_total{service="collector"} `+want+"\n")
			}
			assert.Equal(t, tt.wantR, strconv.Itoa(sumRejected(t, page.Body.String())))
		})
	}
}

// sumRejected adds up the rejected events of all reasons.
func sumRejected(t *testing.T, page string) (sum int) {
	for line := range strings.Lines(page) {
		if strings.HasPrefix(line, "collector_events_rejected_total{") {
			n, err := strconv.Atoi(strings.Fields(line)[1])
			require.NoError(t, err)
			sum += n
		}
	}
	return sum
}

func TestPostEventsRejectsByReason(t *testing.T) {
	old := event.Event{ID: event.NewID(), Time: time.Now().AddDate(0, 0, -8), Service: "payments", Level: "info",
		Route: "POST /charge", Status: 200, TraceID: event.NewTraceID()}
	entry, err := json.Marshal(old)
	require.NoError(t, err)

	r := newRouter(metricsmw.New("collector"), &fakeProducer{}, time.Second)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader("["+string(entry)+",7]")))
	page := httptest.NewRecorder()
	r.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	assert.Contains(t, page.Body.String(), `collector_events_rejected_total{reason="ts_out_of_range",service="collector"} 1`)
	assert.Contains(t, page.Body.String(), `collector_events_rejected_total{reason="json",service="collector"} 1`)
}

// Copies of an event are recognised by service, ts and event_id, so the
// collector must pass all of them on unchanged.
func TestPostEventsKeepsEventUnchanged(t *testing.T) {
	sent := event.Event{ID: event.NewID(), Time: time.Now().Add(-time.Hour).UTC(), Service: "payments", Level: "info",
		Route: "POST /charge", Status: 200, DurationMS: 1.5, TraceID: event.NewTraceID(), Message: "OK"}
	body, err := json.Marshal([]event.Event{sent})
	require.NoError(t, err)

	var kafka fakeProducer
	r := newRouter(metricsmw.New("collector"), &kafka, time.Second)
	for range 2 { // the second time is a retry
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(string(body))))
	}
	assert.Equal(t, []event.Event{sent, sent}, kafka.got)
}

// The shipper must get the 503 before it stops waiting.
func TestProduceTimeoutIsShorterThanShippers(t *testing.T) {
	assert.LessOrEqual(t, produceTimeout+250*time.Millisecond, shipper.SendTimeout)
}

func TestPositiveInt(t *testing.T) {
	for v, want := range map[string]int{"": 3, "1": 1, "12": 12, "0": 0, "-1": 0, "many": 0, "99999": 0} {
		got, err := positiveInt(func(string) string { return v }, "KEY", 3)
		assert.Equal(t, want, got, v)
		assert.Equal(t, want == 0, err != nil, v)
	}
}
