package event

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Longest texts we accept. Real events are far below these.
const (
	maxName    = 200
	maxMessage = 2000
)

// Accepted age of an event. The events table keeps 7 days, so anything older
// would be deleted at once. The hour allows for clocks that are ahead.
//
// The limits also protect inserts: ClickHouse refuses one that touches more
// than 100 days (max_partitions_per_insert_block), and would refuse the same
// batch again on every retry.
const (
	maxAge    = 7 * 24 * time.Hour
	maxFuture = time.Hour
)

// InvalidError says why something is not a valid event.
type InvalidError struct {
	Code    string // from a short fixed list, so it is safe as a metric label
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

// Reason returns the code of an *InvalidError, for use as a metric label.
func Reason(err error) string {
	var invalid *InvalidError
	if errors.As(err, &invalid) {
		return invalid.Code
	}
	return "unknown"
}

// Decode reads one event from JSON and validates it. Its errors are
// *InvalidError.
func Decode(value []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(value, &e); err != nil {
		return Event{}, &InvalidError{Code: "json", Message: err.Error()}
	}
	return e, e.Validate()
}

// Validate returns an *InvalidError for the first thing that is wrong with e,
// or nil. It guards the pipeline: bad data is hard to remove once it is in
// Kafka.
func (e Event) Validate() error {
	invalid := func(field, problem string) error {
		return &InvalidError{Code: field, Message: field + " " + problem}
	}
	age := time.Since(e.Time)
	name := fmt.Sprintf("must have 1 to %d characters", maxName)
	switch {
	case len(e.ID) != 36 || uuid.Validate(e.ID) != nil:
		return invalid("event_id", "must be a UUID")
	case age > maxAge || age < -maxFuture:
		return &InvalidError{Code: "ts_out_of_range", Message: "ts must be from the last 7 days and at most 1 hour ahead, got " + e.Time.Format(time.RFC3339)}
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
