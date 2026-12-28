package metricsmw

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiddlewareRecordsStatus(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"nothing written means 200", func(http.ResponseWriter, *http.Request) {}, "200"},
		{"body only means 200", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }, "200"},
		{"explicit status", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }, "201"},
		{"error status", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusBadGateway) }, "502"},
		{"1xx is not the final status", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusNotFound)
		}, "404"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New("test")
			r := chi.NewRouter()
			r.With(m.Middleware).Get("/x", tt.handler)
			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

			assert.Equal(t, 1, testutil.CollectAndCount(m.requests), "one series expected")
			assert.InDelta(t, 1, testutil.ToFloat64(m.requests.WithLabelValues("/x", tt.want)), 0)
			assert.Equal(t, 1, testutil.CollectAndCount(m.duration))
		})
	}
}

func TestMiddlewareUsesRoutePattern(t *testing.T) {
	m := New("test")
	r := chi.NewRouter()
	r.With(m.Middleware).Get("/orders/{id}", func(http.ResponseWriter, *http.Request) {})
	for _, path := range []string{"/orders/1", "/orders/2", "/orders/3"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	assert.Equal(t, 1, testutil.CollectAndCount(m.requests), "different ids must share one series")
	assert.InDelta(t, 3, testutil.ToFloat64(m.requests.WithLabelValues("/orders/{id}", "200")), 0)
}

func TestMiddlewareCountsPanicAs500(t *testing.T) {
	m := New("test")
	r := chi.NewRouter()
	r.With(m.Middleware).Get("/x", func(http.ResponseWriter, *http.Request) { panic("boom") })

	assert.Panics(t, func() {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	}, "the panic must not be hidden")
	assert.InDelta(t, 1, testutil.ToFloat64(m.requests.WithLabelValues("/x", "500")), 0)
}

func TestHandlerShowsOnlyCountedRoutes(t *testing.T) {
	m := New("test")
	r := chi.NewRouter()
	r.Get("/healthz", func(http.ResponseWriter, *http.Request) {})
	r.Method(http.MethodGet, "/metrics", m.Handler())
	r.With(m.Middleware).Post("/orders", func(http.ResponseWriter, *http.Request) {})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/metrics", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/orders", nil))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	page := rec.Body.String()
	assert.Contains(t, page, `http_requests_total{route="/orders",service="test",status="200"} 1`)
	assert.Contains(t, page, `http_request_duration_seconds_bucket{route="/orders",service="test",le="0.75"} 1`)
	assert.NotContains(t, page, `route="/healthz"`)
	assert.NotContains(t, page, `route="/metrics"`)
}

func TestMiddlewareReportsEvent(t *testing.T) {
	const sent = "0123456789abcdef0123456789abcdef"
	tests := []struct {
		name, header string
		status       int
		wantLevel    string
	}{
		{"keeps the caller's trace id", sent, http.StatusOK, "info"},
		{"replaces a bad trace id", "<script>", http.StatusInternalServerError, "error"},
		{"creates a missing trace id", "", 499, "warn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New("test")
			var got []event.Event
			m.OnRequest(func(e event.Event) { got = append(got, e) })
			var inHandler string
			r := chi.NewRouter()
			r.With(m.Middleware).Post("/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
				inHandler = event.TraceID(r.Context())
				w.WriteHeader(tt.status)
			})
			req := httptest.NewRequest(http.MethodPost, "/orders/7", nil)
			req.Header.Set(event.TraceHeader, tt.header)
			r.ServeHTTP(httptest.NewRecorder(), req)

			require.Len(t, got, 1)
			assert.Equal(t, "POST /orders/{id}", got[0].Route)
			assert.Equal(t, "test", got[0].Service)
			assert.NoError(t, got[0].Validate(), "the collector must accept our own events")
			assert.Equal(t, tt.status, got[0].Status)
			assert.Equal(t, tt.wantLevel, got[0].Level)
			assert.NotEmpty(t, got[0].Message)
			assert.True(t, event.ValidTraceID(got[0].TraceID))
			assert.Equal(t, got[0].TraceID, inHandler, "handlers must see the same id")
			if tt.header == sent {
				assert.Equal(t, sent, got[0].TraceID)
			}
		})
	}
}

func TestDescribeSlowRequest(t *testing.T) {
	level, message := describe(http.StatusOK, 780*time.Millisecond)
	assert.Equal(t, "warn", level)
	assert.Equal(t, "slow response", message)
}
