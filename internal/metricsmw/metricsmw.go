// Package metricsmw records Prometheus metrics for HTTP requests.
package metricsmw

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// buckets are the histogram edges in seconds. They are closest together
// around the 0.5s latency alert and the 1s, 2s and 3s timeouts.
var buckets = []float64{.005, .01, .025, .05, .1, .25, .5, .75, 1, 1.5, 2, 3, 5}

// Metrics holds one service's request metrics in a registry of its own, so
// tests can create as many as they need.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// New creates the metrics for service, plus the standard Go and process ones.
func New(service string) *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	factory := promauto.With(reg)
	labels := prometheus.Labels{"service": service}
	return &Metrics{
		registry: reg,
		requests: factory.NewCounterVec(prometheus.CounterOpts{
			Name:        "http_requests_total",
			Help:        "HTTP requests handled, by route and status code.",
			ConstLabels: labels,
		}, []string{"route", "status"}),
		// No status label here: it would multiply every bucket by every status.
		duration: factory.NewHistogramVec(prometheus.HistogramOpts{
			Name:        "http_request_duration_seconds",
			Help:        "Time taken to handle HTTP requests, by route.",
			ConstLabels: labels,
			Buckets:     buckets,
		}, []string{"route"}),
	}
}

// Handler serves the metrics page that Prometheus reads.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Middleware counts and times each request. Use it only on the routes that
// should be counted, and before any middleware whose effect should be seen.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		finished := false

		// Deferred so that a handler that panics is still counted, as a 500.
		defer func() {
			status := rec.status
			if !finished {
				status = http.StatusInternalServerError
			}
			route := routePattern(r)
			m.requests.WithLabelValues(route, strconv.Itoa(status)).Inc()
			m.duration.WithLabelValues(route).Observe(time.Since(start).Seconds())
		}()

		next.ServeHTTP(rec, r)
		finished = true
	})
}

// routePattern returns the route as it was registered, such as /orders/{id}.
// The real path would create a new time series for every id.
func routePattern(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		if p := rctx.RoutePattern(); p != "" {
			return p
		}
	}
	return "unmatched"
}

// statusRecorder remembers the status code, which http.ResponseWriter does not
// let us read back. It starts at 200 because that is what net/http sends when
// a handler never calls WriteHeader.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	// Only the first final status is sent; 1xx codes may come before it.
	if !s.wroteHeader && code >= 200 {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true // the first Write sends a 200 if no status was set
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the original writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
