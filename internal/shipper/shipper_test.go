package shipper

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/stretchr/testify/assert"
)

const never = time.Hour // an interval that does not pass during a test

// collector is a fake that records what it receives and answers with status.
type collector struct {
	*httptest.Server
	mu       sync.Mutex
	status   int
	attempts int
	batches  [][]int
}

func newCollector(t *testing.T, status int) *collector {
	c := &collector{status: status}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.attempts++
		var events []event.Event
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&events))
		assert.Equal(t, "/v1/events", r.URL.Path)
		if c.status == http.StatusAccepted {
			c.batches = append(c.batches, numbers(events))
		}
		w.WriteHeader(c.status)
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *collector) setStatus(s int) { c.mu.Lock(); defer c.mu.Unlock(); c.status = s }

func (c *collector) tries() int { c.mu.Lock(); defer c.mu.Unlock(); return c.attempts }

func (c *collector) received() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	var all []int
	for _, b := range c.batches {
		all = append(all, b...)
	}
	return all
}

func newShipper(url string, capacity, batch int, interval time.Duration) *Shipper {
	s := New(url, NewRing(capacity))
	s.batchSize, s.interval = batch, interval
	return s
}

func eventually(t *testing.T, check func() bool, msg string) {
	t.Helper()
	assert.Eventually(t, check, 5*time.Second, 5*time.Millisecond, msg)
}

func TestShipperSendsWhenBatchIsFull(t *testing.T) {
	c := newCollector(t, http.StatusAccepted)
	s := newShipper(c.URL, 100, 3, never)
	defer s.Start()()

	s.Ship(ev(1))
	s.Ship(ev(2))
	time.Sleep(50 * time.Millisecond)
	assert.Zero(t, c.tries(), "must wait for a full batch")
	s.Ship(ev(3))
	eventually(t, func() bool { return len(c.received()) == 3 }, "a full batch must go out without the ticker")
}

func TestShipperLeavesPartialBatch(t *testing.T) {
	c := newCollector(t, http.StatusAccepted)
	s := newShipper(c.URL, 100, 4, never)
	for n := 1; n <= 9; n++ {
		s.buf.Push(ev(n))
	}
	stop := s.Start()
	s.Ship(ev(10)) // wakes the sender with 10 waiting: 4, 4 and 2
	eventually(t, func() bool { return c.tries() == 3 }, "two full batches and the rest")
	s.Ship(ev(11))
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 3, c.tries(), "a few new events must wait for the ticker")
	stop()
	assert.Len(t, c.received(), 11)
}

func TestShipperSendsOnInterval(t *testing.T) {
	c := newCollector(t, http.StatusAccepted)
	s := newShipper(c.URL, 100, 50, 20*time.Millisecond)
	defer s.Start()()

	s.Ship(ev(1))
	eventually(t, func() bool { return len(c.received()) == 1 }, "a small batch must go out on the ticker")
}

func TestShipperOutageDropsOldestAndRecovers(t *testing.T) {
	c := newCollector(t, http.StatusServiceUnavailable)
	s := newShipper(c.URL, 4, 2, 20*time.Millisecond)
	defer s.Start()()

	s.Ship(ev(1))
	s.Ship(ev(2))
	eventually(t, func() bool { return c.tries() >= 2 }, "must retry") // 1 and 2 are held for the retry
	for n := 3; n <= 9; n++ {
		s.Ship(ev(n)) // room for four, so 3, 4 and 5 are dropped
	}
	assert.EqualValues(t, 3, s.Dropped())

	c.setStatus(http.StatusAccepted)
	eventually(t, func() bool { return len(c.received()) == 6 }, "must recover")
	assert.Equal(t, []int{1, 2, 6, 7, 8, 9}, c.received())
}

func TestShipperDoesNotRetryOnEveryEvent(t *testing.T) {
	c := newCollector(t, http.StatusServiceUnavailable)
	s := newShipper(c.URL, 100, 1, never)
	stop := s.Start()

	s.Ship(ev(1))
	eventually(t, func() bool { return c.tries() == 1 }, "first try")
	for n := range 50 {
		s.Ship(ev(n))
		time.Sleep(time.Millisecond)
	}
	assert.Equal(t, 1, c.tries(), "new events must not cause retries during an outage")
	stop()
	assert.EqualValues(t, 51, s.Dropped(), "unsent events must be counted on stop")
}

func TestShipperNeverBlocks(t *testing.T) {
	release := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer hung.Close()
	s := newShipper(hung.URL, 100, 10, time.Millisecond)
	stop := s.Start()

	start := time.Now()
	for n := range 100_000 {
		s.Ship(ev(n))
	}
	assert.Less(t, time.Since(start), time.Second, "a send takes up to 2s here, so blocking would show")
	assert.NotZero(t, s.Dropped())
	close(release)
	stop()
}

func TestShipperDropsRejectedBatch(t *testing.T) {
	c := newCollector(t, http.StatusBadRequest)
	s := newShipper(c.URL, 100, 2, never)
	defer s.Start()()

	s.Ship(ev(1))
	s.Ship(ev(2))
	eventually(t, func() bool { return s.Dropped() == 2 }, "a rejected batch must be counted")
	c.setStatus(http.StatusAccepted)
	s.Ship(ev(3))
	s.Ship(ev(4))
	eventually(t, func() bool { return len(c.received()) == 2 }, "a rejected batch must not block the next one")
	assert.Equal(t, []int{3, 4}, c.received())
}

func TestShipperSendsTheRestOnStop(t *testing.T) {
	c := newCollector(t, http.StatusAccepted)
	s := newShipper(c.URL, 100, 2, never)
	s.buf.Push(ev(1)) // pushed directly, so nothing wakes the sender
	s.buf.Push(ev(2))
	s.buf.Push(ev(3))
	s.Start()()
	assert.Equal(t, []int{1, 2, 3}, c.received())
	assert.Zero(t, s.Dropped())
}
