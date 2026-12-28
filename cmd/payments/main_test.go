package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ThunderShadows/lookout/internal/demo"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/stretchr/testify/assert"
)

func TestRouter(t *testing.T) {
	tests := []struct {
		name, method, path string
		faults             demo.Faults
		want               int
	}{
		{"charge works", http.MethodPost, "/charge", demo.Faults{}, http.StatusOK},
		{"charge fails on purpose", http.MethodPost, "/charge", demo.Faults{ErrorRate: 1}, http.StatusInternalServerError},
		{"healthz ignores faults", http.MethodGet, "/healthz", demo.Faults{ErrorRate: 1}, http.StatusOK},
		{"metrics ignores faults", http.MethodGet, "/metrics", demo.Faults{ErrorRate: 1}, http.StatusOK},
		{"charge needs POST", http.MethodGet, "/charge", demo.Faults{}, http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newRouter(tt.faults, metricsmw.New("payments")).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			assert.Equal(t, tt.want, rec.Code)
		})
	}
}
