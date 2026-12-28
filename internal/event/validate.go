package event

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// Longest texts we accept. Real events are far below these.
const (
	maxName    = 200
	maxMessage = 2000
)

// Validate reports the first thing that is wrong with e, or nil. It guards the
// pipeline: bad data is hard to remove once it is in Kafka.
func (e Event) Validate() error {
	switch {
	case len(e.ID) != 36 || uuid.Validate(e.ID) != nil:
		return errors.New("event_id must be a UUID")
	case e.Time.IsZero():
		return errors.New("ts is missing")
	case e.Service == "" || len(e.Service) > maxName:
		return fmt.Errorf("service must have 1 to %d characters", maxName)
	case e.Level != "info" && e.Level != "warn" && e.Level != "error":
		return errors.New("level must be info, warn or error")
	case e.Route == "" || len(e.Route) > maxName:
		return fmt.Errorf("route must have 1 to %d characters", maxName)
	case e.Status < 100 || e.Status > 599:
		return errors.New("status must be between 100 and 599")
	case e.DurationMS < 0:
		return errors.New("duration_ms must not be negative")
	case !ValidTraceID(e.TraceID):
		return errors.New("trace_id must be 32 hex digits")
	case len(e.Message) > maxMessage:
		return fmt.Errorf("message must have at most %d characters", maxMessage)
	}
	return nil
}
