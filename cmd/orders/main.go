// Command orders is the middle demo service. It calls payments.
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

// paymentsTimeout must stay below the 2s that gateway waits for orders.
const paymentsTimeout = 1 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("orders stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	faults, err := demo.FaultsFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	metrics := metricsmw.New("orders")
	defer demo.ShipEvents(os.Getenv, metrics)() // the last () runs after the server stops

	paymentsURL := server.EnvOr(os.Getenv, "PAYMENTS_URL", "http://localhost:8083")
	return server.Run("orders", server.EnvOr(os.Getenv, "LISTEN_ADDR", ":8082"),
		newRouter(faults, metrics, paymentsURL, paymentsTimeout))
}

func newRouter(faults demo.Faults, metrics *metricsmw.Metrics, paymentsURL string, timeout time.Duration) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", server.Healthz)
	r.Method(http.MethodGet, "/metrics", metrics.Handler())
	r.Group(func(r chi.Router) {
		r.Use(metrics.Middleware, faults.Middleware, faults.PassHeader)
		r.Post("/orders", createOrder(&http.Client{}, paymentsURL, timeout))
	})
	return r
}

func createOrder(client *http.Client, paymentsURL string, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := demo.Post(r.Context(), client, paymentsURL+"/charge", timeout); err != nil {
			slog.Warn("payments call failed", "service", "orders", "err", err)
			demo.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "order created\n")
	}
}
