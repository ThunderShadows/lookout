package demo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
)

// StatusClientClosedRequest is nginx's non-standard code for a caller that
// left before the answer was ready. It is not a 5xx, so it is not counted as
// a failure of the service.
const StatusClientClosedRequest = 499

// Post sends an empty POST to url and waits at most timeout for the answer.
// Any status other than 2xx is returned as an error.
func Post(ctx context.Context, client *http.Client, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if id := event.TraceID(ctx); id != "" {
		req.Header.Set(event.TraceHeader, id)
	}
	if fault, ok := ctx.Value(faultKey{}).(string); ok {
		req.Header.Set(FaultHeader, fault)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call upstream: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // nothing useful to do if closing fails

	// Reading the body to the end lets the client reuse the connection.
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return fmt.Errorf("read upstream response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("upstream returned %d", resp.StatusCode)
	}
	return nil
}

// StatusFor turns an error from Post into the status to send to our caller
// (ADR 0004).
func StatusFor(err error) int {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	case errors.Is(err, context.Canceled):
		return StatusClientClosedRequest
	default:
		return http.StatusBadGateway
	}
}

// WriteError answers with the status for err. The body stays general so that
// internal addresses are not shown to callers.
func WriteError(w http.ResponseWriter, err error) {
	status := StatusFor(err)
	msg := "upstream error"
	switch status {
	case http.StatusGatewayTimeout:
		msg = "timeout"
	case StatusClientClosedRequest:
		msg = "client closed request"
	}
	http.Error(w, msg, status)
}

// Budget limits the total time a request may take, including calls to other
// services.
func Budget(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
