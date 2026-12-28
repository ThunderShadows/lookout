package main

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/ThunderShadows/lookout/internal/event"
)

// clickHouse writes to the events table.
type clickHouse struct{ driver.Conn }

// openClickHouse does not connect yet; the first insert does.
func openClickHouse(addr, database, user, password string) (*clickHouse, error) {
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr:        []string{addr},
		Auth:        clickhouse.Auth{Database: database, Username: user, Password: password},
		DialTimeout: 3 * time.Second,
		Compression: &clickhouse.Compression{Method: clickhouse.CompressionLZ4},
		// The default refuses a batch with events from more than 100 days.
		// Trying again would never help, so accept it: old days expire anyway.
		Settings: clickhouse.Settings{"throw_on_max_partitions_per_insert_block": 0},
	})
	if err != nil {
		return nil, fmt.Errorf("open clickhouse: %w", err)
	}
	return &clickHouse{conn}, nil
}

// Insert implements store. It sends all events as one insert.
func (c *clickHouse) Insert(ctx context.Context, events []event.Event) error {
	batch, err := c.PrepareBatch(ctx,
		"INSERT INTO events (event_id, ts, service, level, route, status, duration_ms, trace_id, message)")
	if err != nil {
		return fmt.Errorf("prepare insert: %w", err)
	}
	defer func() { _ = batch.Close() }()

	for _, e := range events {
		if err := batch.Append(e.ID, e.Time, e.Service, e.Level, e.Route, uint16(e.Status),
			float32(e.DurationMS), e.TraceID, e.Message); err != nil {
			return fmt.Errorf("add event %s: %w", e.ID, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("insert: %w", err)
	}
	return nil
}
