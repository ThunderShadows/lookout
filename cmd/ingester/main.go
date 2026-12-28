// Command ingester copies events from Kafka into ClickHouse in large batches.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/ThunderShadows/lookout/internal/metricsmw"
	"github.com/ThunderShadows/lookout/internal/server"
	"github.com/go-chi/chi/v5"
)

func main() {
	if err := run(); err != nil {
		slog.Error("ingester stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	brokers := strings.Split(server.EnvOr(os.Getenv, "KAFKA_BROKERS", "localhost:29092"), ",")
	kafka, err := newKafka(brokers, "events", "ingester")
	if err != nil {
		return err
	}
	defer kafka.Close()

	db, err := openClickHouse(
		server.EnvOr(os.Getenv, "CLICKHOUSE_ADDR", "localhost:19000"),
		"lookout",
		server.EnvOr(os.Getenv, "CLICKHOUSE_USER", "lookout"),
		os.Getenv("CLICKHOUSE_PASSWORD"),
	)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	metrics := metricsmw.New("ingester")
	in := newIngester(kafka, db, metrics)
	if os.Getenv("INGESTER_CRASH_AFTER_INSERT") == "1" { // for tests only
		slog.Warn("INGESTER_CRASH_AFTER_INSERT is set: will crash after the first insert")
		in.afterInsert = func() {
			slog.Error("crashing on purpose: rows inserted, offsets not committed", "rows", in.inserted.Load())
			os.Exit(3) // like a crash: nothing deferred runs, and the group is not left
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		in.run(ctx)
	}()
	// Runs before the two Close calls above. A batch that is not finished is
	// not committed, so the next start reads it again.
	defer func() {
		cancel()
		<-done
	}()

	r := chi.NewRouter()
	r.Get("/healthz", server.Healthz)
	r.Method(http.MethodGet, "/metrics", metrics.Handler())
	return server.Run("ingester", server.EnvOr(os.Getenv, "LISTEN_ADDR", ":8085"), r)
}
