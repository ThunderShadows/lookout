package shipper

import (
	"sync"
	"testing"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ev makes an event that can be recognised by its number.
func ev(n int) event.Event { return event.Event{Status: n} }

func numbers(events []event.Event) []int {
	var out []int
	for _, e := range events {
		out = append(out, e.Status)
	}
	return out
}

func TestRingKeepsNewest(t *testing.T) {
	tests := []struct {
		name        string
		pushed      int
		want        []int
		wantDropped uint64
	}{
		{"empty", 0, nil, 0},
		{"partly full", 3, []int{1, 2, 3}, 0},
		{"exactly full", 4, []int{1, 2, 3, 4}, 0},
		{"one too many", 5, []int{2, 3, 4, 5}, 1},
		{"around more than twice", 11, []int{8, 9, 10, 11}, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRing(4)
			for n := 1; n <= tt.pushed; n++ {
				assert.Equal(t, min(n, 4), r.Push(ev(n)))
			}
			assert.Equal(t, tt.want, numbers(r.Drain(100)))
			assert.Equal(t, tt.wantDropped, r.Dropped())
			assert.Empty(t, r.Drain(100), "nothing may be left")
		})
	}
}

func TestRingDrainInParts(t *testing.T) {
	r := NewRing(4)
	for n := 1; n <= 6; n++ { // the oldest is now in the middle of the slice
		r.Push(ev(n))
	}
	first := r.Drain(2)
	r.Push(ev(7))
	r.Push(ev(8)) // reuses the places that were just drained

	assert.Equal(t, []int{3, 4}, numbers(first), "later pushes must not change a drained batch")
	assert.Empty(t, r.Drain(0))
	assert.Empty(t, r.Drain(-1))
	assert.Equal(t, []int{5, 6, 7, 8}, numbers(r.Drain(100)))
	assert.EqualValues(t, 2, r.Dropped())
}

func TestNewRingRejectsBadCapacity(t *testing.T) {
	assert.Panics(t, func() { NewRing(0) })
}

// Run with -race. Every event must be either drained or counted as dropped,
// and each goroutine's events must stay in order.
func TestRingConcurrent(t *testing.T) {
	const pushers, each = 50, 2000
	r := NewRing(256)
	seen, last := 0, make([]int, pushers)
	check := func(batch []event.Event) {
		for _, e := range batch {
			who, n := e.Status/each, e.Status%each+1
			require.Greater(t, n, last[who], "out of order or seen twice")
			last[who] = n
			seen++
		}
	}

	var wg sync.WaitGroup
	for p := range pushers {
		wg.Go(func() {
			for n := range each {
				r.Push(ev(p*each + n))
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
			check(r.Drain(100))
		}
	}
	check(r.Drain(256))
	assert.EqualValues(t, pushers*each, uint64(seen)+r.Dropped())
}
