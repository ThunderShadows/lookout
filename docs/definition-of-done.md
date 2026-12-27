# Lookout · Observability Platform - definition of done

The project is **Shipped** only when every box is ticked with evidence. Numbers in [brackets] must be replaced with values I measured, or stay bracketed.

## 1. MVP features (working on the live site)
- [ ] gateway, orders, payments with /metrics and JSON events
- [ ] Load generator (rate, error, latency flags)
- [ ] Collector (HTTP -> Kafka) and batched ingester (Kafka -> ClickHouse, commit after insert)
- [ ] ClickHouse events table + per-minute materialized view
- [ ] Prometheus rules HighErrorRate, HighLatencyP95, ServiceDown (promtool-tested)
- [ ] Alertmanager -> detector webhook -> alerts table
- [ ] Z-score anomaly detector (5 min vs 24 h, cool-down)
- [ ] Grafana dashboards as code
- [ ] Kubernetes manifests with probes and limits; survives killed pods
- [ ] Measured: events/s, event-to-dashboard delay, storage per million events

## 2. Screens match the wireframes
Layout and content as drawn (grayscale wireframes; styling is mine). Dashed boxes in a wireframe are optional extras: build them or skip with an ADR.
- [ ] `docs/wireframes/lookout-01-services-overview.png`
- [ ] `docs/wireframes/lookout-02-metrics-dashboard.png`
- [ ] `docs/wireframes/lookout-03-logs-explorer.png`
- [ ] `docs/wireframes/lookout-04-alert-rules.png`
- [ ] `docs/wireframes/lookout-05-alert-editor.png`
- [ ] `docs/wireframes/lookout-06-incident-detail.png`

## 3. Tests and CI
- [ ] ZScore, validation, shipper unit tests; testcontainers ingester test; promtool tests; smoke script; CI (vet, lint, test, promtool, multi-arch images) green.

## 4. Live deploy (free tiers)
- [ ] k3s on Oracle Always Free Arm VM, anonymous read-only Grafana with HTTPS at https://lookout.sumanthsg.dev; or a 60-second recording if the VM is unavailable.
- [ ] No paid service was added without my explicit approval (only paid item: the sumanthsg.dev domain).

## 5. README
- [ ] Architecture, measured numbers (docs/measurements.md), chaos notes, GIF of a load test with an alert firing, live link or recording, free-tier note.

## 6. Write-up
- [ ] "What happens to your logs when the database stops: backpressure with Kafka", published and linked.

## 7. Resume bullets (measured numbers only)
- Built an observability platform in Go: Kafka-backed event pipeline into ClickHouse, Prometheus alerting and Grafana dashboards-as-code, deployed on Kubernetes.
- Sustained [X] events per second with [Y] s median delay to dashboard; stored [Z] MB per million events using ClickHouse compression.
- Implemented rule-based and z-score anomaly alerts (rules tested with promtool, detector with unit tests); verified recovery after pod and database failures.

## 8. Notion
- [ ] All M1-M7 tasks Done (or skipped with an ADR), milestones M1-M7 Done. M8 is post-MVP and does not block shipping.
- [ ] Project page: status `Shipped (<date>)`, live URL, repo URL, write-up URL, final bullets.
