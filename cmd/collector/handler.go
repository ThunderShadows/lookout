package main

import (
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

// maxBody leaves plenty of room: 500 normal events are about 120 kB.
const maxBody = 2 << 20

// producer writes events to Kafka. It returns nil only when Kafka has
// confirmed all of them, and it must return soon after ctx ends.
type producer interface {
	Produce(ctx context.Context, events []event.Event) error
}

type handler struct {
	producer producer
	timeout  time.Duration

	accepted, rejected, failed atomic.Uint64
}

// postEvents answers 202 when Kafka has the valid events, 400 when the body
// cannot be read, and 503 when Kafka did not confirm, so that the sender tries
// again.
func (h *handler) postEvents(w http.ResponseWriter, r *http.Request) {
	events, rejected, err := decode(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if len(events) > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		if err := h.producer.Produce(ctx, events); err != nil {
			h.failed.Add(uint64(len(events)))
			slog.Warn("kafka did not confirm a batch", "events", len(events), "err", err)
			http.Error(w, "kafka unavailable", http.StatusServiceUnavailable)
			return
		}
	}

	// Counted only now: after a 503 the same batch comes again, and its invalid
	// events would be counted twice.
	h.accepted.Add(uint64(len(events)))
	h.rejected.Add(uint64(rejected))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, "{\"accepted\": %d, \"rejected\": %d}\n", len(events), rejected)
}

// decode reads a JSON array of events. Entries that are not valid events are
// left out and counted. An error means that the body as a whole is unusable.
func decode(body io.Reader) (events []event.Event, rejected int, err error) {
	// Splitting the array first keeps one wrong entry from spoiling the rest.
	var entries []json.RawMessage
	dec := json.NewDecoder(body)
	if err := dec.Decode(&entries); err != nil {
		return nil, 0, bodyError(err)
	}
	if entries == nil { // the body was "null"
		return nil, 0, errors.New("body must be a JSON array of events")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, 0, errors.New("unexpected data after the JSON array")
	}

	events = make([]event.Event, 0, len(entries))
	var first error
	for _, entry := range entries {
		var e event.Event
		err := json.Unmarshal(entry, &e)
		if err == nil {
			err = e.Validate()
		}
		if err != nil {
			rejected++
			if first == nil {
				first = err
			}
			continue
		}
		events = append(events, e)
	}
	if rejected > 0 {
		slog.Warn("invalid events dropped", "count", rejected, "first_reason", first)
	}
	return events, rejected, nil
}

func bodyError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fmt.Errorf("body is larger than %d bytes", tooLarge.Limit)
	}
	return errors.New("body must be a JSON array of events")
}
