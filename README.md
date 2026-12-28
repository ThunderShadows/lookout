# Lookout

A small observability platform in Go: Prometheus metrics and alerts, a Kafka event pipeline into ClickHouse, and Grafana dashboards. **Work in progress:** the local infrastructure stack, three demo services and the event pipeline (collector, Kafka, ingester, ClickHouse) exist so far.

## Run locally

Needs Docker with Compose. From the repo root:

```bash
cp .env.example .env    # then set your own passwords
docker compose up -d
```

| Service | Address |
| --- | --- |
| Grafana (user `admin`, password from `.env`) | http://localhost:3000 |
| Prometheus | http://localhost:9090 |
| Alertmanager | http://localhost:9093 |
| ClickHouse (user `lookout`, password from `.env`) | http://localhost:8123/play |
| Kafka | `localhost:29092` |

`docker compose down` stops everything and keeps ClickHouse data. Adding `-v` deletes that data too.

## Demo services

A request goes gateway -> orders -> payments. Start each one in its own terminal:

```bash
go run ./cmd/payments   # :8083
go run ./cmd/orders     # :8082
go run ./cmd/gateway    # :8081
curl -i -X POST localhost:8081/orders
```

Make a service misbehave with `ERROR_RATE` (0 to 1) or `SLOW_MS`, for example `ERROR_RATE=0.3 go run ./cmd/payments`. A failed upstream call returns 502, a timeout 504.

Each service also sends one event per request to a collector, in batches (`COLLECTOR_URL`, default `http://localhost:8084`). Without a collector, requests are not affected; lost events are counted in `shipper_events_dropped_total` and failed sends in `shipper_sends_failed_total`.

Each service shows its request count and latency histogram at `/metrics`, for example `curl localhost:8081/metrics`.

While they run, Prometheus reads them every 15 seconds (see http://localhost:9090/targets), and Grafana already has Prometheus as a data source.

## Load generator

Start the three services with `ALLOW_FAULTS=1`, then:

```bash
go run ./cmd/loadgen -rps 200 -duration 60s -error-rate 0.05 -slow-rate 0.1
```

It sends on a fixed schedule, even when the services get slow, and prints the rate it achieved, errors by status and response times. Requests over the limit of open requests (`-max-open`, default 1000) are counted as "not sent".

`-error-rate` and `-slow-rate` ask for faults with an `X-Fault` header. Services ignore it unless `ALLOW_FAULTS=1` is set; do not set that on a public server.

## Collector

`go run ./cmd/collector` listens on port 8084. `POST /v1/events` takes a JSON array of events and writes the valid ones to the Kafka topic `events`, which it creates if needed.

| Answer | Meaning |
| --- | --- |
| 202 `{"accepted": 2, "rejected": 1}` | Kafka has the accepted events; invalid ones were dropped and counted |
| 400 | The body is not a JSON array, or is larger than 2 MiB |
| 503 | Kafka did not confirm in time; send the batch again |

An event's time must be from the last 7 days and at most 1 hour ahead. Rejected events are counted by reason in `collector_events_rejected_total`.

Settings: `KAFKA_BROKERS` (default `localhost:29092`), `KAFKA_PARTITIONS` (3) and `KAFKA_REPLICATION_FACTOR` (1).

## Ingester

Copies events from Kafka into ClickHouse, in one insert per second or per 10,000 events. It needs the ClickHouse password:

```bash
set -a; . ./.env; set +a
go run ./cmd/ingester   # :8085
```

It tells Kafka that events are done only after ClickHouse has stored them. If ClickHouse is down, it stops reading and tries again; the events wait in Kafka. Messages that are not valid events are skipped and counted in `invalid_events_total`.

Settings: `KAFKA_BROKERS`, `CLICKHOUSE_ADDR` (default `localhost:19000`), `CLICKHOUSE_USER` (`lookout`) and `CLICKHOUSE_PASSWORD`.

The test against a real ClickHouse runs only when asked for:

```bash
CLICKHOUSE_TEST_ADDR=localhost:19000 go test ./cmd/ingester
```

## Events table

`docker compose up -d` also applies the numbered files in `deploy/clickhouse/` in order, on new and existing data. They run on every start, so each must be safe to repeat; change an existing table with a new file that uses `ALTER`.

An event can arrive twice after a failure. ClickHouse removes the copies in the background; use `FROM events FINAL` for exact numbers before that.

Events are kept for 7 days. Whole files are deleted at once, so a row can stay up to a day longer.

Storage: about 39.5 MB per million events. This was measured with 5.1 million **synthetic** events and will be measured again on real traffic.

## Layout

- `cmd/`: one folder per program
- `internal/`: Go code shared by the programs
- `deploy/`: configuration; pinned images are in `deploy/images.env`
