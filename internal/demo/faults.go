// Package demo holds what the three demo services share: faults that can be
// switched on, calls to the next service, event shipping, and server start and
// stop.
package demo

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// Faults makes a service misbehave on purpose. The zero value does nothing.
type Faults struct {
	ErrorRate float64       // share of requests that fail, from 0 to 1
	Slow      time.Duration // delay added to every request
}

// FaultsFromEnv reads ERROR_RATE and SLOW_MS. Unset variables mean no fault.
// It takes getenv as a parameter so tests do not need real variables.
func FaultsFromEnv(getenv func(string) string) (Faults, error) {
	var f Faults
	if v := getenv("ERROR_RATE"); v != "" {
		rate, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return Faults{}, fmt.Errorf("parse ERROR_RATE: %w", err)
		}
		// Written this way round so that NaN is rejected too.
		if !(rate >= 0 && rate <= 1) {
			return Faults{}, fmt.Errorf("ERROR_RATE must be between 0 and 1, got %q", v)
		}
		f.ErrorRate = rate
	}
	if v := getenv("SLOW_MS"); v != "" {
		ms, err := strconv.ParseUint(v, 10, 31)
		if err != nil {
			return Faults{}, fmt.Errorf("parse SLOW_MS: %w", err)
		}
		f.Slow = time.Duration(ms) * time.Millisecond
	}
	return f, nil
}

// Middleware applies the faults before calling next: first the delay, then
// possibly a 500.
func (f Faults) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.Slow > 0 {
			select {
			case <-time.After(f.Slow):
			case <-r.Context().Done():
				// The caller left or time ran out, so stop waiting.
				WriteError(w, r.Context().Err())
				return
			}
		}
		// Float64 returns a value in [0, 1), so 0 never fails and 1 always does.
		if rand.Float64() < f.ErrorRate {
			http.Error(w, "injected error", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}
