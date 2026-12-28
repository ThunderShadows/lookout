package demo

import (
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/ThunderShadows/lookout/internal/server"
	"github.com/ThunderShadows/lookout/internal/shipper"
)

// eventBuffer is how many events can wait: 50 seconds of traffic at 200
// requests per second.
const eventBuffer = 10_000

// ShipEvents sends one event per counted request to the collector and adds the
// numbers of dropped events and failed sends to the metrics. Call stop after the server has
// stopped, so that the last events are sent too.
func ShipEvents(getenv func(string) string, metrics *metricsmw.Metrics) (stop func()) {
	s := shipper.New(server.EnvOr(getenv, "COLLECTOR_URL", "http://localhost:8084"), shipper.NewRing(eventBuffer))
	metrics.AddCounter("shipper_events_dropped_total", "Events lost before they reached the collector.", s.Dropped)
	metrics.AddCounter("shipper_sends_failed_total", "Failed tries to send a batch to the collector, retries included.", s.FailedSends)
	metrics.OnRequest(s.Ship)
	return s.Start()
}
