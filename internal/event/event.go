// Package event defines the event that travels from the services through Kafka
// into ClickHouse.
package event

import "time"

// Event describes one handled request. The JSON names are the contract
// between the services, the collector and the ingester.
type Event struct {
	Time       time.Time `json:"ts"`
	Service    string    `json:"service"`
	Level      string    `json:"level"` // info, warn or error
	Route      string    `json:"route"` // method and route pattern, such as "POST /orders"
	Status     int       `json:"status"`
	DurationMS float64   `json:"duration_ms"`
	TraceID    string    `json:"trace_id"`
	Message    string    `json:"message"`
}
