package demo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFaultsFromEnv(t *testing.T) {
	tests := []struct {
		name, rate, slow string
		want             Faults
		wantErr          bool
	}{
		{name: "unset"},
		{name: "both set", rate: "0.3", slow: "250", want: Faults{ErrorRate: 0.3, Slow: 250 * time.Millisecond}},
		{name: "rate limits are allowed", rate: "1", slow: "0", want: Faults{ErrorRate: 1}},
		{name: "rate above 1", rate: "1.1", wantErr: true},
		{name: "negative rate", rate: "-0.1", wantErr: true},
		{name: "rate NaN", rate: "NaN", wantErr: true},
		{name: "rate not a number", rate: "high", wantErr: true},
		{name: "negative delay", slow: "-1", wantErr: true},
		{name: "delay with a unit", slow: "250ms", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{"ERROR_RATE": tt.rate, "SLOW_MS": tt.slow}
			got, err := FaultsFromEnv(func(k string) string { return env[k] })
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFaultsMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	serve := func(ctx context.Context, f Faults) (int, time.Duration) {
		rec := httptest.NewRecorder()
		start := time.Now()
		f.Middleware(ok).ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/", nil))
		return rec.Code, time.Since(start)
	}

	t.Run("no faults", func(t *testing.T) {
		code, _ := serve(t.Context(), Faults{})
		assert.Equal(t, http.StatusOK, code)
	})
	t.Run("always fails", func(t *testing.T) {
		code, _ := serve(t.Context(), Faults{ErrorRate: 1})
		assert.Equal(t, http.StatusInternalServerError, code)
	})
	t.Run("delay is applied", func(t *testing.T) {
		code, took := serve(t.Context(), Faults{Slow: 30 * time.Millisecond})
		assert.Equal(t, http.StatusOK, code)
		assert.GreaterOrEqual(t, took, 30*time.Millisecond)
	})
	t.Run("stops waiting when the caller leaves", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		code, took := serve(ctx, Faults{Slow: time.Minute})
		assert.Equal(t, StatusClientClosedRequest, code)
		assert.Less(t, took, 5*time.Second)
	})
}
