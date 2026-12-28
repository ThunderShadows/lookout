// Command gateway is the entry point of the demo chain. It calls orders.
package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ThunderShadows/lookout/internal/demo"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/ThunderShadows/lookout/internal/server"
	"github.com/go-chi/chi/v5"
)

// Each limit is shorter than the one outside it, so an inner call gives up
// first and the outer service still has time to answer (ADR 0004).
const (
	requestBudget = 3 * time.Second
	ordersTimeout = 2 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	faults, err := demo.FaultsFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	metrics := metricsmw.New("gateway")
	defer demo.ShipEvents(os.Getenv, metrics)() // the last () runs after the server stops

	ordersURL := server.EnvOr(os.Getenv, "ORDERS_URL", "http://localhost:8082")
	return server.Run("gateway", server.EnvOr(os.Getenv, "LISTEN_ADDR", ":8081"),
		newRouter(faults, metrics, ordersURL, requestBudget, ordersTimeout))
}

func newRouter(faults demo.Faults, metrics *metricsmw.Metrics, ordersURL string, budget, timeout time.Duration) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", server.Healthz)
	r.Method(http.MethodGet, "/metrics", metrics.Handler())
	r.Group(func(r chi.Router) {
		// Metrics see everything. Budget comes before faults so that it also
		// covers time added by SLOW_MS.
		r.Use(metrics.Middleware, demo.Budget(budget), faults.Middleware, faults.PassHeader)
		r.Post("/orders", createOrder(&http.Client{}, ordersURL, timeout))
	})
	return r
}

func createOrder(client *http.Client, ordersURL string, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := demo.Post(r.Context(), client, ordersURL+"/orders", timeout); err != nil {
			slog.Warn("orders call failed", "service", "gateway", "err", err)
			demo.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "order created\n")
	}
}
