package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ThunderShadows/lookout/internal/demo"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/stretchr/testify/assert"
)

func TestCreateOrder(t *testing.T) {
	tests := []struct {
		name     string
		upstream demo.Faults
		own      demo.Faults
		want     int
	}{
		{name: "success", want: http.StatusCreated},
		{name: "orders fails", upstream: demo.Faults{ErrorRate: 1}, want: http.StatusBadGateway},
		{name: "orders is too slow", upstream: demo.Faults{Slow: time.Minute}, want: http.StatusGatewayTimeout},
		{name: "own fault", own: demo.Faults{ErrorRate: 1}, want: http.StatusInternalServerError},
		{name: "own delay uses up the budget", own: demo.Faults{Slow: time.Minute}, want: http.StatusGatewayTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/orders", r.URL.Path)
			})
			upstream := httptest.NewServer(tt.upstream.Middleware(ok))
			defer upstream.Close()

			rec := httptest.NewRecorder()
			newRouter(tt.own, metricsmw.New("gateway"), upstream.URL, 400*time.Millisecond, 200*time.Millisecond).
				ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/orders", nil))
			assert.Equal(t, tt.want, rec.Code)
		})
	}
}

func TestCreateOrderUpstreamDown(t *testing.T) {
	upstream := httptest.NewServer(nil)
	upstream.Close() // nothing listens on this address any more

	rec := httptest.NewRecorder()
	newRouter(demo.Faults{}, metricsmw.New("gateway"), upstream.URL, 400*time.Millisecond, 200*time.Millisecond).
		ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/orders", nil))
	assert.Equal(t, http.StatusBadGateway, rec.Code)
}
