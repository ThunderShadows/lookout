// Command payments is the last demo service in the chain. It calls nobody.
package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/ThunderShadows/lookout/internal/demo"
	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/go-chi/chi/v5"
)

func main() {
	if err := run(); err != nil {
		slog.Error("payments stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	faults, err := demo.FaultsFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	metrics := metricsmw.New("payments")
	defer demo.ShipEvents(os.Getenv, metrics)() // the last () runs after the server stops

	return demo.Run("payments", demo.EnvOr(os.Getenv, "LISTEN_ADDR", ":8083"),
		newRouter(faults, metrics))
}

func newRouter(faults demo.Faults, metrics *metricsmw.Metrics) http.Handler {
	r := chi.NewRouter()
	// Outside the group, so faults never affect these two and they are not counted.
	r.Get("/healthz", demo.Healthz)
	r.Method(http.MethodGet, "/metrics", metrics.Handler())
	r.Group(func(r chi.Router) {
		// Metrics come first, so they also see injected delays and errors.
		r.Use(metrics.Middleware, faults.Middleware)
		r.Post("/charge", charge)
	})
	return r
}

func charge(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "charged\n")
}
