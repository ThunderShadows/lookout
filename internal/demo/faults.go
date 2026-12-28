// Package demo holds what the three demo services share: faults that can be
// switched on, calls to the next service, and event shipping.
package demo

import (
	"context"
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

	FromHeader bool // also accept faults asked for with FaultHeader
}

// FaultsFromEnv reads ERROR_RATE, SLOW_MS and ALLOW_FAULTS. Unset variables mean no fault.
// It takes getenv as a parameter so tests do not need real variables.
func FaultsFromEnv(getenv func(string) string) (Faults, error) {
	f := Faults{FromHeader: getenv("ALLOW_FAULTS") == "1"}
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

// Middleware applies the faults from the environment before calling next: first
// the delay, then possibly a 500.
func (f Faults) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.Slow > 0 && !pause(w, r, f.Slow) {
			return
		}
		// Float64 returns a value in [0, 1), so 0 never fails and 1 always does.
		if rand.Float64() < f.ErrorRate {
			injectError(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// FaultHeader asks for one request to fail or to be slow. It is ignored unless
// ALLOW_FAULTS=1, because anyone could send it.
const FaultHeader = "X-Fault"

// Values of FaultHeader.
const (
	FaultError = "error"
	FaultSlow  = "slow"
)

// A slow request takes a random time between these two. The longest is well
// below the 1s that orders waits for payments, so that a slow request does not
// become a 504 and count as an error.
const (
	MinHeaderDelay = 300 * time.Millisecond
	MaxHeaderDelay = 600 * time.Millisecond
)

type faultKey struct{}

// PassHeader makes Post send the caller's FaultHeader on to the next service.
func (f Faults) PassHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault := r.Header.Get(FaultHeader)
		if f.FromHeader && (fault == FaultError || fault == FaultSlow) {
			r = r.WithContext(context.WithValue(r.Context(), faultKey{}, fault))
		}
		next.ServeHTTP(w, r)
	})
}

// ObeyHeader does what FaultHeader asks for. Only the last service in the chain
// uses it, so that an error travels up through all the others, as a real one
// would.
func (f Faults) ObeyHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.FromHeader {
			switch r.Header.Get(FaultHeader) {
			case FaultError:
				injectError(w)
				return
			case FaultSlow:
				if !pause(w, r, MinHeaderDelay+rand.N(MaxHeaderDelay-MinHeaderDelay)) {
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func injectError(w http.ResponseWriter) {
	http.Error(w, "injected error", http.StatusInternalServerError)
}

// pause waits for d. If the caller leaves or time runs out first, it answers
// the request and returns false.
func pause(w http.ResponseWriter, r *http.Request, d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-r.Context().Done():
		WriteError(w, r.Context().Err())
		return false
	}
}
