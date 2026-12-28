# Lookout plan (extract)

Extracted from my `practice-projects-plan.md` (7 Dec 2026). Shared notes first, then the Lookout section. Domain decision since then: one domain `sumanthsg.dev`, subdomain for this project: https://lookout.sumanthsg.dev (read-only Grafana), or a recording if the free VM is unavailable.

## Free-tier swaps I made (plainly)

Some stack items on your cards have no free option. This is what replaces them:

| Card item | Free replacement | Why |
| --- | --- | --- |
| OpenAI API (RAG) | **Gemini API free tier** for answers and embeddings. Backups: **Groq free tier**, or **Ollama** running on your laptop | OpenAI's API is paid. Your code talks to LangChain's chat-model interface, so you change one setting to switch. |
| Kafka in the cloud (Observability, Banking) | **Run Kafka in Docker locally.** For a hosted demo use **Aiven's free Kafka** (small limits) | Upstash shut down its Kafka service on 11 March 2025. Redpanda's cloud has a 30-day trial, not a free plan. |
| ClickHouse Cloud (Observability) | **Run ClickHouse in Docker** (free, open source). ClickHouse Cloud only as a 30-day trial | Cloud is a $300-credit, 30-day trial, then pay-as-you-go. |
| HashiCorp Vault (Banking) | **OpenBao** in dev mode (an open-source Vault-compatible server), used locally | Free, same HTTP API. Dev mode keeps data only in memory, so it is for learning, not hosting. |
| AWS (SaaS) | **AWS Free Plan for one small optional piece** (file storage). The core app runs on Vercel, Neon and Upstash | The AWS free plan ends after six months or when its credits run out, then the account is closed unless you upgrade. Do not build the core on it. |
| Kubernetes (Observability) | **k3d** (Kubernetes in Docker) on your laptop. Optional: **k3s** on an Oracle Cloud free VM | No free managed Kubernetes. |

## Free hosts and their limits (checked 7 December 2026)

| Service | Used for | Free limits that matter | Source |
| --- | --- | --- | --- |
| **Neon** Postgres | RAG, SaaS, Banking | Free plan, no card. 100 compute-hours per project each month, 1 GB storage per project (20 GB per account), scales to zero after 5 minutes idle, pgvector available | [neon.com/pricing](https://neon.com/pricing) |
| **Render** web service | RAG API, Banking API | Free instance: 512 MB RAM; sleeps after 15 minutes without traffic and takes about a minute to wake; 750 free hours a month; files are lost on restart. Render's free Postgres **expires after 30 days**, so use Neon instead | [render.com/docs/free](https://render.com/docs/free) and [render.com/pricing](https://render.com/pricing) |
| **Cloudflare Pages** | RAG frontend | Free plan: 500 builds a month, 20,000 files, 25 MiB per file | [developers.cloudflare.com/pages/platform/limits](https://developers.cloudflare.com/pages/platform/limits/) |
| **Vercel** Hobby | SaaS app | 100 GB fast data transfer, 1 million function calls, 100 deployments a day. Hobby is for **personal, non-commercial use** (fine for a portfolio demo in Stripe test mode) | [vercel.com/docs/plans/hobby](https://vercel.com/docs/plans/hobby) and [vercel.com/legal/terms](https://vercel.com/legal/terms) |
| **Upstash** Redis | SaaS rate limiting | Free: 1 database, 250 MB, 500,000 commands a month, 10 GB bandwidth | [upstash.com/pricing](https://upstash.com/pricing) |
| **Aiven** Kafka | Optional hosted Kafka | Free: 250 KiB/s in and out, 3-day retention, 5 topics with 2 partitions each, one service per organisation, auto power-off after 24 hours idle | [aiven.io/pricing/kafka](https://aiven.io/pricing/kafka) and [aiven.io/free-kafka](https://aiven.io/free-kafka) |
| **Grafana Cloud** | Optional hosted dashboards | Free forever: 10,000 metric series, 50 GB logs a month, 14-day retention, 3 users | [grafana.com/pricing](https://grafana.com/pricing/) |
| **Oracle Cloud** Always Free | Observability demo VM | Arm VM: **2 OCPUs and 12 GB RAM** (Oracle halved it from 4 and 24 GB in June 2026), 200 GB storage, 10 TB outbound a month. Idle instances can be reclaimed. "Out of capacity" errors are common | [docs.oracle.com Always Free Resources](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm); [infoq.com news of 3 July 2026](https://www.infoq.com/news/2026/07/oracle-cloud-free-tier-limits/) |
| **Gemini API** free tier | RAG answers and embeddings | Google no longer publishes the numbers; see AI Studio for your own. A third-party test on 2 September 2026 measured about 15 requests a minute and 500 a day on a Flash-Lite model, and 100 a minute and 1,000 a day for embeddings. Quota is per project | [aistudio.google.com/docs/rate-limits](https://aistudio.google.com/docs/rate-limits); [aiplug.work (third party)](https://aiplug.work/en/blog/gemini-free-tier-limits) |
| **Groq** free tier | RAG backup | Limits shown in your console. A third-party summary lists 30 requests a minute and 1,000 a day for the gpt-oss models. Older Llama model IDs were shut down in August 2026 | [console.groq.com/docs/rate-limits](https://console.groq.com/docs/rate-limits); [blog.laozhang.ai (third party)](https://blog.laozhang.ai/en/posts/groq-api-free-tier) |
| **Stripe** test mode | SaaS billing | Free. No real money moves | [docs.stripe.com/test-mode](https://docs.stripe.com/test-mode) |
| **GitHub Actions** | CI for all four | Free for public repositories | [docs.github.com billing for GitHub Actions](https://docs.github.com/en/billing/managing-billing-for-your-products/about-billing-for-github-actions) |
| **AWS** Free Plan | Optional S3 piece | $100 in credits on sign-up plus up to $100 more; ends after six months or when credits run out | [aws.amazon.com/free/free-tier-faqs](https://aws.amazon.com/free/free-tier-faqs/) |

Free limits change without notice. Open each page before you rely on it, and keep your demo small enough that a limit cannot hurt you.

## Set up your Ubuntu laptop once

Run these in a terminal. Skip any tool you already have.

```bash
sudo apt update && sudo apt install -y git curl wget unzip build-essential jq

# Docker (runs databases and Kafka locally)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER      # log out and back in afterwards
docker run --rm hello-world         # should print "Hello from Docker!"

# Python tools (project 1)
curl -LsSf https://astral.sh/uv/install.sh | sh
uv python install 3.13

# Node (projects 1 and 2)
curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/master/install.sh | bash
source ~/.bashrc && nvm install --lts      # Node 26 LTS at the time of writing

# Java (project 3): SDKMAN, then pick Temurin 25 (the current LTS) from the list
curl -s "https://get.sdkman.io" | bash && source ~/.sdkman/bin/sdkman-init.sh
sdk list java        # find the Temurin 25 identifier, then: sdk install java <identifier>

# Go (project 4)
wget https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin' >> ~/.bashrc && source ~/.bashrc

# Kubernetes tools (project 4)
sudo snap install kubectl --classic
curl -s https://raw.githubusercontent.com/k3d-io/k3d/main/install.sh | bash

# GitHub command line (to create repos and push)
sudo apt install -y gh && gh auth login
```

Check: `docker --version`, `uv --version`, `node --version`, `java --version`, `go version`, `kubectl version --client`, `k3d version`. If `go1.27.4` is no longer the latest when you read this, use the newest version on go.dev/dl.

**Habits for all four projects.** One public GitHub repository per project, named clearly. Commit after every step. Put every secret in a `.env` file that is listed in `.gitignore`, and commit only `.env.example`. Never paste a real key into code or a screenshot.

## What every project's shipping checklist includes

- A README with: one-sentence description, a screenshot or a 15-second GIF, the live link, "how to run locally" in 5 commands, the architecture diagram, and a "limits" section.
- A short write-up (500 to 800 words) on one thing you learned. Post it on your portfolio site.
- Resume bullets with brackets for **measured** numbers. Never publish a number you did not measure yourself.
- A free-tier note in the README ("the demo sleeps when idle; the first load can take about a minute").


---

# Project 4. Observability Platform ("Lookout")

## 4.1 What you are building

A small monitoring system for a handful of demo services, built from the same parts real teams use. Three tiny Go services produce traffic, errors and slow requests. **Metrics** are scraped by Prometheus, which evaluates **alert rules** and sends alerts through Alertmanager. **Logs and request events** flow through your own Go collector into **Kafka**, then an ingester writes them in big batches to **ClickHouse**, which stores millions of rows cheaply. A detector job watches ClickHouse for **unusual behaviour** (an error rate far above the normal). **Grafana** shows dashboards for all of it. Everything runs on **Kubernetes** (k3d on your laptop).

**MVP feature list (stop here):**

1. Three demo services (gateway, orders, payments) with `/metrics` and JSON request events.
2. A load generator that can raise traffic, errors and latency on demand.
3. Collector (HTTP in, Kafka out) and ingester (Kafka in, ClickHouse out, batched).
4. ClickHouse tables for events plus a per-minute summary built automatically.
5. Prometheus alert rules: high error rate, high latency, service down.
6. Alertmanager sending alerts to a webhook in your detector service, stored in an `alerts` table.
7. Anomaly detector: compares the last 5 minutes against the last 24 hours (z-score) and raises an alert.
8. Two Grafana dashboards (service health from Prometheus; events and alerts from ClickHouse), saved as code.
9. Kubernetes manifests with health probes and resource limits; you survive a killed pod.
10. Measured numbers: events per second ingested, delay from event to dashboard, storage per million events.

**Not in the MVP:** tracing, authentication, multi-node Kafka or ClickHouse, a custom UI, Helm charts.

## 4.2 Simple architecture

```
  loadgen --> gateway --> orders --> payments          (3 small Go services, 3 pods)
                 |           |           |
                 | /metrics  | /metrics  | /metrics
                 v           v           v
              Prometheus  (scrapes every 15 s) ---> alert rules ---> Alertmanager
                 |                                                        |
                 |                                          webhook       v
   Grafana <-----+                                     +----------->  detector  <---- reads ClickHouse every 30 s
   (dashboards)  |                                     |               |  z-score on error rate / p95 latency
                 |                                     |               v
   services also POST JSON events in batches --> collector --> Kafka topic "events" --> ingester
                                                                                         |
                                                              batch insert (1 s or 10,000 rows)
                                                                                         v
                                                       ClickHouse: events, events_per_min (auto), alerts
                                                                                         |
   Grafana (ClickHouse data source) <----------------------------------------------------+
```

Why two paths? Prometheus is the standard tool for **metrics and alert rules**. ClickHouse is built for **very high-volume rows** such as logs and events, which Prometheus is not meant to store. Kafka sits between them and the services so a slow database never slows the services.

## 4.3 Learn this first (about 12 hours)

- A Tour of Go: https://go.dev/tour/ (do all of it), then "Writing Web Applications": https://go.dev/doc/articles/wiki/.
- Prometheus overview and PromQL basics: https://prometheus.io/docs/introduction/overview/ and https://prometheus.io/docs/prometheus/latest/querying/basics/; alerting rules: https://prometheus.io/docs/prometheus/latest/configuration/alerting_rules/.
- Kafka quickstart: https://kafka.apache.org/quickstart (topics, producers, consumers, consumer groups).
- ClickHouse docs, "Getting started": https://clickhouse.com/docs (MergeTree tables, materialized views).
- Kubernetes basics: https://kubernetes.io/docs/tutorials/kubernetes-basics/ and k3d: https://k3d.io. Grafana docs: https://grafana.com/docs/grafana/latest/.

## 4.4 Local setup

Versions at the time of writing: Go 1.27.4; Prometheus 3.16.0; Alertmanager 0.35.1; Grafana 13.2.7; Apache Kafka 4.4.0; ClickHouse (use the current stable image tag from Docker Hub and pin it); k3d 5.9.0. Go libraries: `franz-go` v1.22.4 (Kafka client), `clickhouse-go/v2` v2.52.0, `prometheus/client_golang` v1.25.0, `chi` v5.5.0 (HTTP router), `testify` v1.12.1. Your laptop needs about 8 GB of free memory to run everything in Kubernetes; use docker-compose first (smaller), and Kubernetes in week 5.

```bash
mkdir lookout && cd lookout && git init
go mod init github.com/<your-github-name>/lookout
go get github.com/twmb/franz-go@v1.22.4 github.com/ClickHouse/clickhouse-go/v2@v2.52.0 \
       github.com/prometheus/client_golang@v1.25.0 github.com/go-chi/chi/v5@v5.5.0
mkdir -p deploy/prometheus deploy/alertmanager deploy/grafana/provisioning deploy/grafana/dashboards deploy/clickhouse deploy/k8s

cat > deploy/docker-compose.yml <<'YAML'    # create the deploy/ folder first
services:
  kafka:
    image: apache/kafka:4.4.0
    ports: ["29092:29092"]
    environment:
      KAFKA_NODE_ID: 1
      KAFKA_PROCESS_ROLES: broker,controller
      KAFKA_LISTENERS: PLAINTEXT://:9092,CONTROLLER://:9093,HOST://:29092
      KAFKA_ADVERTISED_LISTENERS: PLAINTEXT://kafka:9092,HOST://localhost:29092
      KAFKA_CONTROLLER_LISTENER_NAMES: CONTROLLER
      KAFKA_LISTENER_SECURITY_PROTOCOL_MAP: CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,HOST:PLAINTEXT
      KAFKA_CONTROLLER_QUORUM_VOTERS: 1@kafka:9093
      KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR: 1
      KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR: 1
      KAFKA_TRANSACTION_STATE_LOG_MIN_ISR: 1
  clickhouse:
    image: clickhouse/clickhouse-server:latest      # pin to a version tag once it works
    ports: ["8123:8123", "9000:9000"]
    ulimits: { nofile: { soft: 262144, hard: 262144 } }
    volumes: ["chdata:/var/lib/clickhouse"]
  prometheus:
    image: prom/prometheus:v3.16.0
    ports: ["9090:9090"]
    volumes: ["./prometheus:/etc/prometheus"]
  alertmanager:
    image: prom/alertmanager:v0.35.1
    ports: ["9093:9093"]
    volumes: ["./alertmanager:/etc/alertmanager"]
  grafana:
    image: grafana/grafana:13.2.7
    ports: ["3000:3000"]
    environment: { GF_INSTALL_PLUGINS: grafana-clickhouse-datasource }
    volumes: ["./grafana/provisioning:/etc/grafana/provisioning", "./grafana/dashboards:/var/lib/grafana/dashboards"]
volumes: { chdata: {} }
YAML
```

**Folder layout**

```
lookout/
  go.mod  Makefile  README.md
  cmd/{gateway,orders,payments,collector,ingester,detector,loadgen}/main.go
  internal/
    event/         # Event struct, JSON, validation
    demo/          # shared by the three demo services: faults, upstream calls, event shipping
    server/        # start, clean stop, health check; used by every program
    shipper/       # batches events and POSTs to collector
    metricsmw/     # HTTP middleware: Prometheus counters/histograms
    kafkaio/       # producer and consumer helpers (franz-go)
    chstore/       # ClickHouse batch insert and queries
    anomaly/       # z-score function (pure, unit tested)
  deploy/
    docker-compose.yml
    prometheus/{prometheus.yml, rules.yml, rules_test.yml}
    alertmanager/alertmanager.yml
    grafana/{provisioning/{datasources,dashboards}/*.yml, dashboards/*.json}
    clickhouse/init.sql
    k8s/{namespace.yaml, kafka.yaml, clickhouse.yaml, prometheus.yaml, alertmanager.yaml,
         grafana.yaml, apps.yaml, kustomization.yaml}
  Dockerfile              # one multi-stage file, build arg picks the cmd
  .github/workflows/ci.yml
```

## 4.5 Build it, step by step

### Week 1. Demo services, Prometheus, Grafana (about 11 hours)

**Step 1: three services (4 hours).** Each service is a Go HTTP server with `chi`. `gateway` calls `orders`, which calls `payments`. Add controls through environment variables: `ERROR_RATE` (0 to 1) and `SLOW_MS`, so you can make a service misbehave on purpose.

**Step 2: metrics middleware (3 hours).** In `internal/metricsmw`, wrap handlers to record `http_requests_total{service,route,status}` (counter) and `http_request_duration_seconds{service,route}` (histogram) with `client_golang`; expose `/metrics`.
*Done when:* `curl localhost:8081/metrics` shows both metrics changing as you call the service.

**Step 3: Prometheus and Grafana (4 hours).** Write `prometheus.yml` scraping the three services every 15 seconds. Start compose. In Grafana add the Prometheus data source and build a panel for request rate (`sum by (service) (rate(http_requests_total[1m]))`), error ratio, and p95 latency (`histogram_quantile(0.95, sum by (le, service) (rate(http_request_duration_seconds_bucket[5m])))`).
*Done when:* a Grafana panel shows live traffic from a simple `while true; do curl ...; done` loop.

### Week 2. Collector, Kafka, ingester, ClickHouse (about 11 hours)

**Step 4: event format and shipper (3 hours).** `Event{ts, service, level, route, status, duration_ms, trace_id, message}`. `shipper` collects events from the middleware into a buffer and every 500 ms (or 500 events) POSTs a JSON array to the collector. If the collector is down, drop the oldest events and count the drops (never block a request).

**Step 5: collector (3 hours).** `POST /v1/events` validates the array and produces each event to Kafka topic `events` (key = service name) with `franz-go`. Return 202. Create the topic with 3 partitions: `docker compose exec kafka /opt/kafka/bin/kafka-topics.sh --create --topic events --partitions 3 --bootstrap-server kafka:9092`.
*Done when:* the console consumer shows your events arriving.

**Step 6: ClickHouse table and ingester (5 hours).** `clickhouse/init.sql`:

```sql
CREATE TABLE IF NOT EXISTS events (
  ts DateTime64(3), service LowCardinality(String), level LowCardinality(String),
  route LowCardinality(String), status UInt16, duration_ms Float32,
  trace_id String, message String
) ENGINE = MergeTree PARTITION BY toDate(ts) ORDER BY (service, ts)
TTL toDateTime(ts) + INTERVAL 7 DAY;
```

The ingester is a Kafka consumer group member. It collects rows and writes one **batch insert** (clickhouse-go's native batch API) every second or every 10,000 rows, then commits the Kafka offsets **after** the insert succeeds (so a crash repeats a batch instead of losing it; note that duplicates are possible and acceptable here).
*Done when:* `SELECT count() FROM events` grows while the load loop runs.

### Week 3. Load, summaries, dashboards, measuring (about 11 hours)

**Step 7: load generator (3 hours).** `cmd/loadgen` with flags `-rps`, `-error-rate`, `-slow-rate`, `-duration`. Use goroutines and a ticker; print the achieved rate.

**Step 8: automatic per-minute summary (3 hours).** Add a materialized view that keeps minute-level counts, errors and p95 as rows arrive:

```sql
CREATE TABLE events_per_min (minute DateTime, service LowCardinality(String),
  requests AggregateFunction(count), errors AggregateFunction(countIf, UInt8),
  p95 AggregateFunction(quantile(0.95), Float32))
ENGINE = AggregatingMergeTree ORDER BY (service, minute);
CREATE MATERIALIZED VIEW events_per_min_mv TO events_per_min AS
SELECT toStartOfMinute(ts) AS minute, service, countState() AS requests,
       countIfState(status >= 500) AS errors, quantileState(0.95)(duration_ms) AS p95
FROM events GROUP BY minute, service;
```

Read it with `countMerge(requests)`, `countIfMerge(errors)`, `quantileMerge(0.95)(p95)` grouped by minute and service.
*Done when:* the summary query returns sensible per-minute error rates that match what loadgen sent.

**Step 9: ClickHouse dashboard (3 hours).** Provision the ClickHouse data source in Grafana (host `clickhouse`, port 9000, user `default`). Build a dashboard: events per minute by service, error rate by service, slowest routes, and a log table filtered by service and level. Export it as JSON into `deploy/grafana/dashboards/` and load it by provisioning, so a fresh start has your dashboards.

**Step 10: measure (2 hours).** Write the numbers down: events per second the ingester sustains (raise `-rps` until lag grows), time from event creation to being visible in ClickHouse (compare `ts` with `now()` in a query), bytes per million events (`SELECT sum(bytes_on_disk) FROM system.parts WHERE table='events' AND active`), and the dashboard query time over a few million rows (`SELECT ... FORMAT Null` with `clickhouse-client --time`). These are your resume numbers.

### Week 4. Alerting and anomaly detection (about 11 hours)

**Step 11: alert rules (4 hours).** `rules.yml`:

```yaml
groups:
- name: lookout
  rules:
  - alert: HighErrorRate
    expr: sum by (service) (rate(http_requests_total{status=~"5.."}[2m])) / sum by (service) (rate(http_requests_total[2m])) > 0.05
    for: 2m
    labels: { severity: page }
    annotations: { summary: "{{ $labels.service }} error rate above 5%" }
  - alert: HighLatencyP95
    expr: histogram_quantile(0.95, sum by (le, service) (rate(http_request_duration_seconds_bucket[5m]))) > 0.5
    for: 5m
    labels: { severity: warn }
  - alert: ServiceDown
    expr: up == 0
    for: 1m
    labels: { severity: page }
```

Test them like code: `rules_test.yml` with fake input series. Run it with Docker, no install needed: `docker run --rm -v $PWD/deploy/prometheus:/w --entrypoint promtool prom/prometheus:v3.16.0 test rules /w/rules_test.yml`.
*Done when:* promtool passes, and starting loadgen with `-error-rate 0.3` makes `HighErrorRate` go firing in the Prometheus UI within a few minutes.

**Step 12: Alertmanager webhook (3 hours).** `alertmanager.yml` routes all alerts to `http://detector:8085/webhook`. In `cmd/detector` add the `POST /webhook` handler that stores each alert in a ClickHouse `alerts` table (`ts, source, name, service, severity, status, summary`). Optionally also post to a Discord or Slack webhook URL taken from an environment variable.

**Step 13: anomaly detector (4 hours).** In `internal/anomaly` write a pure function `ZScore(history []float64, current float64) float64` (mean and standard deviation of history). In `cmd/detector` every 30 seconds, for each service: read the per-minute error rate for the last 24 hours (baseline) and the last 5 minutes (current average); if the z-score is above 3 **and** there were at least 100 requests in the window, insert an alert named `ErrorRateAnomaly`. Add a cool-down so the same alert is not repeated every 30 seconds.
*Done when:* unit tests cover ZScore (flat history, spike, zero variance), and running loadgen with a sudden error spike produces an `ErrorRateAnomaly` row and a visible marker on the dashboard.

### Week 5. Kubernetes (about 12 hours)

**Step 14: images (3 hours).** One multi-stage `Dockerfile`: build stage `golang:1.27`, final stage `gcr.io/distroless/static`, build argument `CMD` picks which `cmd/*` to compile. Build all with a Makefile loop and tag `lookout-<name>:dev`.

**Step 15: cluster and manifests (6 hours).**

```bash
k3d cluster create lookout -p "3000:30000@loadbalancer" --agents 1
k3d image import lookout-gateway:dev lookout-orders:dev ...   # load local images into the cluster
kubectl apply -k deploy/k8s
kubectl -n lookout get pods -w
```

Write plain YAML: a namespace; Kafka as a one-replica StatefulSet with a small volume; ClickHouse as a StatefulSet; Prometheus (config from a ConfigMap, discovery of pods with the `prometheus.io/scrape` annotation or fixed service names), Alertmanager, Grafana (NodePort 30000) with the provisioning and dashboard files in ConfigMaps; your Go apps as Deployments with `readinessProbe` and `livenessProbe` on `/healthz`, and `resources.requests` and `limits` set.
*Done when:* Grafana opens at http://localhost:3000 and shows live data from services running in Kubernetes.

**Step 16: break it on purpose (3 hours).** Delete a pod (`kubectl delete pod -l app=ingester`), watch it come back and catch up on Kafka. Scale the ingester to 3 replicas and see the consumer group share the partitions. Stop ClickHouse for a minute and see the ingester's lag grow and then recover. Write each result in the README as a short "chaos notes" section.

### Week 6. Tests, CI, deploy, polish (about 10 hours)

**Step 17: tests and CI (4 hours).** See 4.6. **Step 18: deploy (4 hours).** See 4.7. **Step 19: README, GIF and write-up (2 hours).**

## 4.6 Testing (minimal but real)

| Test | What it proves |
| --- | --- |
| `anomaly.ZScore` table test | Maths is right at the edges |
| Event validation test | Bad events are rejected; good ones pass |
| Shipper test | Batches by size and time; drops (and counts) when the collector is down |
| `promtool test rules` | Alert rules fire and stay quiet when they should |
| One integration test with testcontainers-go (v0.45.0) | Ingester writes N events and `count()` equals N |
| Smoke script in CI | `docker compose up`, run loadgen 20 seconds, assert rows exist and the dashboards load |

**CI** (`.github/workflows/ci.yml`): `go vet ./...`, `golangci-lint run`, `go test ./...`, `promtool test rules`, then build the images. GitHub Actions is free for public repositories.

## 4.7 Deploy and ship on free tiers

**The honest truth:** there is no free managed Kubernetes, Kafka or ClickHouse that fits this project for long. The plan is local first, then one free VM.

**Primary: Oracle Cloud Always Free Arm VM.** Sign up at https://www.oracle.com/cloud/free/ (the form may ask for a card for identity checks; read what it says before you continue). Free limits (source: Oracle's "Always Free Resources" page): Arm VM `VM.Standard.A1.Flex` with **2 OCPUs and 12 GB RAM** in total (Oracle reduced this from 4 OCPUs and 24 GB on 15 June 2026, per InfoQ, 3 July 2026), 200 GB block storage, 10 TB outbound a month. Two warnings from Oracle's docs: free instances that stay idle (low CPU, network and memory use for 7 days) can be reclaimed, and "out of host capacity" errors are common when creating the VM; retry later or in another availability domain. Steps:

1. Create the VM: Ubuntu 24.04 (Arm), 2 OCPUs, 12 GB, 50 GB boot volume. Add your SSH key. In the network security list allow inbound TCP 22 and 3000.
2. SSH in and install k3s (a small Kubernetes): `curl -sfL https://get.k3s.io | sh -`, then `sudo k3s kubectl get nodes`.
3. Build images for **Arm**. In CI use `docker/build-push-action` with `platforms: linux/amd64,linux/arm64` and push to GitHub Container Registry (free for public images). Change image names in `apps.yaml` to `ghcr.io/<you>/lookout-<name>:<tag>`.
4. Copy `deploy/k8s` to the VM and run `sudo k3s kubectl apply -k deploy/k8s`.
5. Make Grafana read-only for visitors: enable anonymous access with the Viewer role through environment variables in the Grafana manifest, keep an admin password in a Kubernetes secret, and expose it on port 3000. Your live link is `http://<vm-public-ip>:3000`.

ClickHouse's Arm image needs an Armv8.2-A CPU with the RCpc feature; Oracle's Ampere A1 should meet that, but if the ClickHouse pod crashes with "illegal instruction", use the ClickHouse Cloud 30-day trial (`$300` credits, no card needed; stopped and later deleted if you do not add billing; source [clickhouse.com/pricing](https://clickhouse.com/pricing) and the billing-compliance page) for the demo period. Twelve GB is enough for this small demo; set ClickHouse and Kafka memory limits.

**Backup plan if Oracle has no capacity or reclaims the VM.** Everything is in git (manifests, dashboards as JSON), so you can recreate the demo in about an hour. Keep a 60-second screen recording of the dashboards during a load test in the README; recruiters may care more about the recording than a live server.

**Optional hosted pieces on free tiers:** Aiven free Kafka (250 KiB/s each way, 3-day retention, 5 topics with 2 partitions, one service per organisation, powers off after 24 hours idle) can replace in-cluster Kafka for a low-volume demo; Grafana Cloud free (10,000 metric series, 50 GB logs a month, 14-day retention, 3 users) can host dashboards for Prometheus data you send. Sources: [aiven.io/pricing/kafka](https://aiven.io/pricing/kafka), [grafana.com/pricing](https://grafana.com/pricing/). Use them only if you want to learn them; they add setup and limits.

## 4.8 Shipping checklist

- [ ] README: architecture diagram, the numbers you measured (events per second, delay, bytes per million events), "chaos notes", a GIF of a dashboard during a load test and an alert firing, the live link or recording, the free-tier note.
- [ ] Write-up: "What happens to your logs when the database stops: backpressure with Kafka" using your chaos notes.
- [ ] Resume bullets:
  - Built an observability platform in Go: Kafka-backed event pipeline into ClickHouse, Prometheus alerting, Grafana dashboards-as-code, deployed on Kubernetes.
  - Sustained **[X]** events per second with **[Y]** s median delay to dashboard; stored **[Z]** MB per million events using ClickHouse compression.
  - Implemented rule-based and z-score anomaly alerts (rules tested with promtool, detector with unit tests); verified recovery after pod and database failures.

## 4.9 Cost table

| Item | Free path | Optional paid (USD / INR) | Source |
| --- | --- | --- | --- |
| Compute for Kubernetes demo | Your laptop (k3d); Oracle Always Free Arm VM (2 OCPU, 12 GB) for the live copy | Oracle pay-as-you-go prices not checked | [docs.oracle.com Always Free Resources](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm) |
| Kafka | Docker or in-cluster; Aiven free (optional) | Aiven Developer plan $35 a month (about ₹3,257) | [aiven.io/pricing/kafka](https://aiven.io/pricing/kafka) |
| ClickHouse | Open source in Docker; Cloud 30-day trial ($300 credits) | after the trial, pay as you go; not priced here | [clickhouse.com/pricing](https://clickhouse.com/pricing) |
| Prometheus, Alertmanager, Grafana | Open source, self-hosted | Grafana Cloud Pro from $19 a month plus usage (about ₹1,768) | [grafana.com/pricing](https://grafana.com/pricing/) |
| Container images | GitHub Container Registry, public images | none | GitHub docs |
| CI | GitHub Actions free (public repo) | none | GitHub docs |
| Domain | Use the VM's IP address | `.com` about $11.17 a year (about ₹1,040) | secondary price trackers |

| Path | Total |
| --- | --- |
| **Free path** | **$0 (₹0)** |
