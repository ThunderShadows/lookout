package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ThunderShadows/lookout/internal/demo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeGateway answers without a network, so that tests can use a fake clock.
type fakeGateway struct {
	takes time.Duration
	down  bool

	mu     sync.Mutex
	starts []time.Time
}

func (g *fakeGateway) RoundTrip(r *http.Request) (*http.Response, error) {
	g.mu.Lock()
	g.starts = append(g.starts, time.Now())
	g.mu.Unlock()
	time.Sleep(g.takes)
	if g.down {
		return nil, errors.New("connection refused")
	}
	status := http.StatusCreated
	if r.Header.Get(demo.FaultHeader) == demo.FaultError {
		status = http.StatusBadGateway
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

func TestRunKeepsScheduleWhenAnswersAreSlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &fakeGateway{takes: 3 * time.Second}
		start := time.Now()
		s := run(t.Context(), config{rps: 10, duration: 2 * time.Second, maxOpen: 100}, &http.Client{Transport: g})

		require.Len(t, g.starts, 20)
		for i, at := range g.starts {
			assert.Equal(t, time.Duration(i)*100*time.Millisecond, at.Sub(start))
		}
		assert.Equal(t, 20, s.ok())
		assert.InDelta(t, 10, s.achieved, 0.001)
		assert.Equal(t, 3*time.Second, s.p50)
		assert.Zero(t, s.notSent)
	})
}

func TestRunCountsRequestsOverTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &fakeGateway{takes: time.Minute}
		s := run(t.Context(), config{rps: 10, duration: 2 * time.Second, maxOpen: 5}, &http.Client{Transport: g})
		assert.Equal(t, 5, s.sent)
		assert.Equal(t, 15, s.notSent)
		assert.Equal(t, map[int]int{201: 5}, s.statuses, "not sent is not an error")
		assert.InDelta(t, 2.5, s.achieved, 0.001)
	})
}

func TestRunCountsFaultsAndErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t.Context(), config{rps: 1000, duration: 10 * time.Second, errorRate: 0.05, slowRate: 0.1, maxOpen: 10}, &http.Client{Transport: &fakeGateway{}})
		assert.InDelta(t, 500, s.errorFaults, 150)
		assert.InDelta(t, 1000, s.slowFaults, 200)
		assert.Equal(t, s.errorFaults, s.statuses[502])
		assert.Equal(t, 10_000-s.errorFaults, s.ok())
	})
}

func TestRunWithoutAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t.Context(), config{rps: 10, duration: time.Second, maxOpen: 10}, &http.Client{Transport: &fakeGateway{down: true}})
		assert.Equal(t, map[int]int{noAnswer: 10}, s.statuses)
		assert.Contains(t, s.String(), "no answer     10")
	})
}

func TestRunStopsEarly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 1050*time.Millisecond)
		defer cancel()
		s := run(ctx, config{rps: 10, duration: time.Hour, maxOpen: 100}, &http.Client{Transport: &fakeGateway{takes: time.Second}})
		assert.Equal(t, 11, s.sent)
		assert.Equal(t, 11, s.ok(), "open requests are still waited for")
		assert.InDelta(t, 10.5, s.achieved, 0.1)
	})
}

func TestPercentile(t *testing.T) {
	var hundred []time.Duration
	for i := range 100 {
		hundred = append(hundred, time.Duration(i+1))
	}
	assert.EqualValues(t, 50, percentile(hundred, 50))
	assert.EqualValues(t, 95, percentile(hundred, 95))
	assert.EqualValues(t, 99, percentile(hundred, 99))
	assert.EqualValues(t, 7, percentile([]time.Duration{7}, 50))
	assert.Zero(t, percentile(nil, 50))
}

func TestParseFlags(t *testing.T) {
	tests := []struct {
		args string
		ok   bool
	}{
		{"", true},
		{"-rps 200 -duration 60s -error-rate 0.05 -slow-rate 0.1", true},
		{"-error-rate 0.5 -slow-rate 0.5", true},
		{"-rps 0", false},
		{"-rps NaN", false},
		{"-duration 0s", false},
		{"-duration 60", false},
		{"-error-rate -0.1", false},
		{"-error-rate NaN", false},
		{"-error-rate 0.6 -slow-rate 0.5", false},
		{"-max-open 0", false},
	}
	for _, tt := range tests {
		_, err := parseFlags(strings.Fields(tt.args), io.Discard)
		assert.Equal(t, tt.ok, err == nil, "%q: %v", tt.args, err)
	}
}

func TestClientKeepsEnoughConnections(t *testing.T) {
	transport := newClient(300).Transport.(*http.Transport)
	assert.Equal(t, 300, transport.MaxIdleConnsPerHost)
	assert.Equal(t, 300, transport.MaxIdleConns)
}
