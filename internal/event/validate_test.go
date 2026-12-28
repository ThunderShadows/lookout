package event

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Event)
		wantErr string // "" means valid
	}{
		{"valid", func(*Event) {}, ""},
		{"empty message is fine", func(e *Event) { e.Message = "" }, ""},
		{"499 is fine", func(e *Event) { e.Status = 499 }, ""},
		{"no id", func(e *Event) { e.ID = "" }, "event_id"},
		{"id is not a UUID", func(e *Event) { e.ID = strings.Repeat("x", 36) }, "event_id"},
		{"no time", func(e *Event) { e.Time = time.Time{} }, "ts_out_of_range"},
		{"almost 7 days old", func(e *Event) { e.Time = time.Now().Add(-7*24*time.Hour + time.Minute) }, ""},
		{"over 7 days old", func(e *Event) { e.Time = time.Now().Add(-7*24*time.Hour - time.Minute) }, "ts_out_of_range"},
		{"almost 1 hour ahead", func(e *Event) { e.Time = time.Now().Add(59 * time.Minute) }, ""},
		{"over 1 hour ahead", func(e *Event) { e.Time = time.Now().Add(61 * time.Minute) }, "ts_out_of_range"},
		{"year 9999", func(e *Event) { e.Time = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC) }, "ts_out_of_range"},
		{"no service", func(e *Event) { e.Service = "" }, "service"},
		{"unknown level", func(e *Event) { e.Level = "fatal" }, "level"},
		{"no route", func(e *Event) { e.Route = "" }, "route"},
		{"long route", func(e *Event) { e.Route = strings.Repeat("x", 201) }, "route"},
		{"status 0", func(e *Event) { e.Status = 0 }, "status"},
		{"status 600", func(e *Event) { e.Status = 600 }, "status"},
		{"negative duration", func(e *Event) { e.DurationMS = -1 }, "duration_ms"},
		{"bad trace id", func(e *Event) { e.TraceID = "abc" }, "trace_id"},
		{"long message", func(e *Event) { e.Message = strings.Repeat("x", 2001) }, "message"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Event{ID: NewID(), Time: time.Now(), Service: "payments", Level: "info", Route: "POST /charge", Status: 200, TraceID: NewTraceID()}
			tt.change(&e)
			if err := e.Validate(); tt.wantErr == "" {
				assert.NoError(t, err)
			} else {
				var invalid *InvalidError
				require.ErrorAs(t, err, &invalid)
				assert.Equal(t, tt.wantErr, invalid.Code)
			}
		})
	}
}
