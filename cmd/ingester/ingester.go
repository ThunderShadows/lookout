package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	maxRows       = 10_000
	batchInterval = time.Second

	insertTimeout = 10 * time.Second
	firstRetry    = 500 * time.Millisecond
	maxRetry      = 5 * time.Second
)

// message is one Kafka message and where it was found.
type message struct {
	Value     []byte
	Partition int32
	Offset    int64
}

// source delivers messages.
type source interface {
	// Poll waits for messages until ctx ends and returns at most limit.
	Poll(ctx context.Context, limit int) ([]message, error)
	// Commit marks everything returned by Poll so far as done.
	Commit(ctx context.Context) error
}

// store keeps events. Insert returns nil only when all of them are stored.
type store interface {
	Insert(ctx context.Context, events []event.Event) error
}

type ingester struct {
	source source
	store  store

	inserted, retried atomic.Uint64
	invalid           *prometheus.CounterVec
	logged            map[string]bool // reasons that have been logged; used only by run
}

func newIngester(src source, st store, metrics *metricsmw.Metrics) *ingester {
	in := &ingester{source: src, store: st, logged: map[string]bool{}}
	metrics.AddCounter("ingester_rows_inserted_total", "Rows that ClickHouse confirmed. Copies of an event count too.", in.inserted.Load)
	metrics.AddCounter("ingester_batches_retried_total", "Inserts tried again after a failure.", in.retried.Load)
	in.invalid = metrics.AddCounterVec("invalid_events_total", "Kafka messages skipped because they are not valid events, by the field that is wrong.", "reason")
	return in
}

// run copies events until ctx ends. The order is what makes it safe: insert,
// check, and only then commit. A crash in between repeats a batch, and
// ClickHouse removes the copies; the other order would lose it.
func (in *ingester) run(ctx context.Context) {
	for ctx.Err() == nil {
		events := in.collect(ctx)
		if len(events) > 0 {
			// Nothing is polled while this waits for ClickHouse. The events
			// stay in Kafka.
			if err := in.insert(ctx, events); err != nil {
				return // only when ctx has ended
			}
		}
		if ctx.Err() != nil {
			return
		}
		if err := in.source.Commit(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("offsets not committed; the batch may be read again", "err", err)
		}
	}
}

// collect reads for batchInterval or until maxRows messages are there, and
// returns the valid events.
func (in *ingester) collect(ctx context.Context) []event.Event {
	window, cancel := context.WithTimeout(ctx, batchInterval)
	defer cancel()

	var events []event.Event
	for read := 0; read < maxRows && window.Err() == nil; {
		messages, err := in.source.Poll(window, maxRows-read)
		read += len(messages)
		for _, m := range messages {
			e, err := decode(m.Value)
			if err != nil {
				in.skip(m, err)
				continue
			}
			events = append(events, e)
		}
		if err != nil && window.Err() == nil {
			slog.Warn("reading from kafka failed", "err", err)
			<-window.Done() // do not try again at full speed
		}
	}
	return events
}

func decode(value []byte) (event.Event, error) {
	var e event.Event
	if err := json.Unmarshal(value, &e); err != nil {
		return e, err
	}
	return e, e.Validate()
}

// skip counts an invalid message and logs the first one of each reason.
func (in *ingester) skip(m message, err error) {
	reason := "json"
	var invalid *event.InvalidError
	if errors.As(err, &invalid) {
		reason = invalid.Field
	}
	in.invalid.WithLabelValues(reason).Inc()
	if !in.logged[reason] {
		in.logged[reason] = true
		slog.Warn("invalid event skipped; more with this reason are only counted", "reason", reason, "err", err,
			"partition", m.Partition, "offset", m.Offset, "value", string(m.Value[:min(len(m.Value), 500)]))
	}
}

// insert tries until the events are stored. It returns an error only when ctx
// ends first.
func (in *ingester) insert(ctx context.Context, events []event.Event) error {
	for wait := firstRetry; ; wait = min(wait*2, maxRetry) {
		try, cancel := context.WithTimeout(ctx, insertTimeout)
		err := in.store.Insert(try, events)
		cancel()
		if err == nil {
			in.inserted.Add(uint64(len(events)))
			if wait > firstRetry {
				slog.Info("clickhouse is back", "events", len(events))
			}
			return nil
		}
		if wait == firstRetry && ctx.Err() == nil {
			slog.Warn("insert failed; trying again until it works", "events", len(events), "err", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
			in.retried.Add(1)
		}
	}
}
