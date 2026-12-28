package event

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

// TraceHeader carries the trace id from one service to the next, so that all
// events of one request can be found together.
const TraceHeader = "X-Trace-Id"

type traceKey struct{}

// NewTraceID returns a random id of 32 hex digits.
func NewTraceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never returns an error, see crypto/rand
	return hex.EncodeToString(b[:])
}

// ValidTraceID reports whether id looks like one of ours. The header comes
// from outside, so anything else must not reach the events.
func ValidTraceID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil
}

// WithTraceID stores id in the context.
func WithTraceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceKey{}, id)
}

// TraceID returns the id stored in the context, or "" if there is none.
func TraceID(ctx context.Context) string {
	id, _ := ctx.Value(traceKey{}).(string)
	return id
}
