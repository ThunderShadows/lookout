// Package server holds what every Lookout program needs to serve HTTP: start,
// clean stop, health check and settings from the environment.
package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

// Healthz says the process is up. It does not check other services: if it
// did, one broken service would make all its callers look broken too.
func Healthz(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "ok\n")
}

// EnvOr returns the variable's value, or fallback if it is empty.
func EnvOr(getenv func(string) string, key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return fallback
}

// Run serves h on addr until Ctrl+C or SIGTERM, then gives requests that are
// still running up to 5 seconds to finish.
func Run(name, addr string, h http.Handler) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Listening first means a busy port is reported before we log "listening".
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}

	// The buffer lets this goroutine finish even if nobody reads the error.
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	slog.Info("listening", "service", name, "addr", ln.Addr().String())

	select {
	case err := <-errc:
		return fmt.Errorf("%s: serve: %w", name, err)
	case <-ctx.Done():
	}

	slog.Info("shutting down", "service", name)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("%s: shut down: %w", name, err)
	}
	return nil
}
