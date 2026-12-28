package shipper

import (
	"sync"

	"github.com/ThunderShadows/lookout/internal/event"
)

var _ Buffer = (*Ring)(nil) // fails to compile if Ring stops matching Buffer

// Ring is a Buffer built on a fixed slice that is used as a circle. The
// stored events never move; only head and count change.
type Ring struct {
	mu      sync.Mutex
	items   []event.Event
	head    int // position of the oldest event
	count   int // how many events are stored
	dropped uint64
}

// NewRing returns an empty Ring that holds up to capacity events. It panics if
// capacity is below 1, because that is a mistake in the program.
func NewRing(capacity int) *Ring {
	if capacity < 1 {
		panic("shipper: ring capacity must be at least 1")
	}
	return &Ring{items: make([]event.Event, capacity)}
}

// Push implements Buffer.
func (r *Ring) Push(e event.Event) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.count == len(r.items) {
		// Full: the new event takes the oldest one's place, and the next
		// oldest becomes the head.
		r.items[r.head] = e
		r.head = (r.head + 1) % len(r.items)
		r.dropped++
		return r.count
	}
	r.items[(r.head+r.count)%len(r.items)] = e
	r.count++
	return r.count
}

// Drain implements Buffer.
func (r *Ring) Drain(limit int) []event.Event {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := min(limit, r.count)
	if n <= 0 {
		return nil
	}
	out := make([]event.Event, n)
	for i := range out {
		out[i] = r.items[r.head]
		r.items[r.head] = event.Event{} // let go of the strings
		r.head = (r.head + 1) % len(r.items)
	}
	r.count -= n
	return out
}

// Dropped implements Buffer.
func (r *Ring) Dropped() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dropped
}
