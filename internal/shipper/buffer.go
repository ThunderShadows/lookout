// Package shipper sends events to the collector without slowing requests.
package shipper

import "github.com/ThunderShadows/lookout/internal/event"

// Buffer holds events until they are sent. Its size is fixed: when it is full,
// a new event replaces the oldest one. All methods may be called from many
// goroutines at once, and none of them waits for the network.
type Buffer interface {
	// Push adds e and returns how many events are now waiting. If the buffer
	// is full, the oldest event is dropped and counted.
	Push(e event.Event) (waiting int)

	// Drain removes and returns up to limit events, oldest first. The returned
	// slice belongs to the caller: later pushes must not change it.
	Drain(limit int) []event.Event

	// Dropped returns how many events have been dropped since the start.
	Dropped() uint64
}
