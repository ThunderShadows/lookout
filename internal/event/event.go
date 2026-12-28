// Package event defines the event that travels from the services through Kafka
// into ClickHouse.
package event

import (
	"time"

	"github.com/google/uuid"
)

// Event describes one handled request. The JSON names are the contract
// between the services, the collector and the ingester.
type Event struct {
	ID         string    `json:"event_id"` // the same on every retry, so copies can be found
	Time       time.Time `json:"ts"`
	Service    string    `json:"service"`
	Level      string    `json:"level"` // info, warn or error
	Route      string    `json:"route"` // method and route pattern, such as "POST /orders"
	Status     int       `json:"status"`
	DurationMS float64   `json:"duration_ms"`
	TraceID    string    `json:"trace_id"`
	Message    string    `json:"message"`
}

// NewID returns a new event id. It is a version 7 UUID: it starts with the
// time, so ids made close together compress better in ClickHouse.
func NewID() string { return uuid.Must(uuid.NewV7()).String() }
