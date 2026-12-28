package event

import (
	"fmt"

	"github.com/google/uuid"
)

// Longest texts we accept. Real events are far below these.
const (
	maxName    = 200
	maxMessage = 2000
)

// InvalidError says which field of an event is wrong. Field is a JSON name from
// the Event struct, so it is safe to use as a metric label.
type InvalidError struct {
	Field  string
	Reason string
}

func (e *InvalidError) Error() string { return e.Field + " " + e.Reason }

// Validate returns an *InvalidError for the first thing that is wrong with e,
// or nil. It guards the pipeline: bad data is hard to remove once it is in
// Kafka.
func (e Event) Validate() error {
	invalid := func(field, reason string) error { return &InvalidError{Field: field, Reason: reason} }
	name := fmt.Sprintf("must have 1 to %d characters", maxName)
	switch {
	case len(e.ID) != 36 || uuid.Validate(e.ID) != nil:
		return invalid("event_id", "must be a UUID")
	// ClickHouse cannot store every year, and one such event would make the
	// insert of its whole batch fail again and again.
	case e.Time.Year() < 2000 || e.Time.Year() > 2099:
		return invalid("ts", "must be between the years 2000 and 2099")
	case e.Service == "" || len(e.Service) > maxName:
		return invalid("service", name)
	case e.Level != "info" && e.Level != "warn" && e.Level != "error":
		return invalid("level", "must be info, warn or error")
	case e.Route == "" || len(e.Route) > maxName:
		return invalid("route", name)
	case e.Status < 100 || e.Status > 599:
		return invalid("status", "must be between 100 and 599")
	case e.DurationMS < 0:
		return invalid("duration_ms", "must not be negative")
	case !ValidTraceID(e.TraceID):
		return invalid("trace_id", "must be 32 hex digits")
	case len(e.Message) > maxMessage:
		return invalid("message", fmt.Sprintf("must have at most %d characters", maxMessage))
	}
	return nil
}
