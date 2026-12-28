package event

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The collector and ClickHouse depend on these names, so a rename must fail here.
func TestEventJSON(t *testing.T) {
	e := Event{
		ID:   "019b6500-0000-7000-8000-000000000001",
		Time: time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), Service: "payments", Level: "error",
		Route: "POST /charge", Status: 500, DurationMS: 1.5, TraceID: "abc", Message: "injected error",
	}
	got, err := json.Marshal(e)
	require.NoError(t, err)
	assert.JSONEq(t, `{"event_id":"019b6500-0000-7000-8000-000000000001","ts":"2026-12-28T10:00:00Z","service":"payments","level":"error","route":"POST /charge",
		"status":500,"duration_ms":1.5,"trace_id":"abc","message":"injected error"}`, string(got))
}
