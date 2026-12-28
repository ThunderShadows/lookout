// Command collector receives batches of events over HTTP and writes them to
// Kafka.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/ThunderShadows/lookout/internal/server"
	"github.com/go-chi/chi/v5"
)

const (
	topic = "events"

	// produceTimeout must stay below shipper.SendTimeout. Otherwise the
	// shipper gives up before it can hear that Kafka is down.
	produceTimeout = 1500 * time.Millisecond

	// startTimeout is how long Kafka may take to come up when both start
	// together.
	startTimeout = 30 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("collector stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	partitions, err := positiveInt(os.Getenv, "KAFKA_PARTITIONS", 3)
	if err != nil {
		return err
	}
	replication, err := positiveInt(os.Getenv, "KAFKA_REPLICATION_FACTOR", 1)
	if err != nil {
		return err
	}
	brokers := strings.Split(server.EnvOr(os.Getenv, "KAFKA_BROKERS", "localhost:29092"), ",")

	kafka, err := newKafka(brokers, topic)
	if err != nil {
		return err
	}
	defer kafka.Close()

	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	if err := kafka.EnsureTopic(ctx, partitions, replication); err != nil {
		return err
	}
	return server.Run("collector", server.EnvOr(os.Getenv, "LISTEN_ADDR", ":8084"),
		newRouter(metricsmw.New("collector"), kafka, produceTimeout))
}

// positiveInt reads a whole number of at least 1. The limit of 15 bits is the
// smaller one of the two Kafka settings.
func positiveInt(getenv func(string) string, key string, fallback int) (int, error) {
	v := getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if n < 1 {
		return 0, fmt.Errorf("%s must be at least 1, got %d", key, n)
	}
	return int(n), nil
}

func newRouter(metrics *metricsmw.Metrics, p producer, timeout time.Duration) http.Handler {
	h := &handler{producer: p, timeout: timeout}
	metrics.AddCounter("collector_events_accepted_total", "Events confirmed by Kafka.", h.accepted.Load)
	h.rejected = metrics.AddCounterVec("collector_events_rejected_total", "Events dropped because they were invalid, by reason.", "reason")
	metrics.AddCounter("collector_events_produce_failed_total",
		"Events in batches that Kafka did not confirm. The sender retries these, so one event can count more than once.", h.failed.Load)

	r := chi.NewRouter()
	r.Get("/healthz", server.Healthz)
	r.Method(http.MethodGet, "/metrics", metrics.Handler())
	r.With(metrics.Middleware).Post("/v1/events", h.postEvents)
	return r
}
