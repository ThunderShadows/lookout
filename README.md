# Lookout

A small observability platform in Go: Prometheus metrics and alerts, a Kafka event pipeline into ClickHouse, and Grafana dashboards. **Work in progress:** the local infrastructure stack and three demo services exist so far.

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

Each service shows its request count and latency histogram at `/metrics`, for example `curl localhost:8081/metrics`.

While they run, Prometheus reads them every 15 seconds (see http://localhost:9090/targets), and Grafana already has Prometheus as a data source.

## Layout

- `cmd/`: one folder per program
- `internal/`: Go code shared by the programs
- `deploy/`: configuration; pinned images are in `deploy/images.env`
