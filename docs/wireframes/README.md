# Lookout wireframes

Grayscale wireframes (1440x900) the finished app must match. Numbered dots match the notes. Solid boxes are MVP; dashed boxes are optional extras.

## Lookout

### Lookout 1. Services overview

![Services overview](lookout-01-services-overview.png)

1. **Service tiles.** One stat panel per service from Prometheus: up, request rate, error ratio, p95. The tile for a service with a firing alert gets a thick border (use a threshold colour in Grafana).
2. **Alerts table.** Table panel on the ClickHouse alerts table (ts, source, name, service, severity, status, summary). Alertmanager writes to it through your detector webhook.
3. **Pipeline numbers.** The three numbers the plan asks you to measure: events per minute, delay from event to dashboard (now() minus max(ts)), and storage. Read from events_per_min and system.parts.

### Lookout 2. Metrics dashboard with charts

![Metrics dashboard with charts](lookout-02-metrics-dashboard.png)

1. **Request rate.** sum by (service) (rate(http_requests_total[1m])), one line per service.
2. **Error ratio with threshold.** Error requests divided by all requests. Draw the 5% alert threshold as a dashed line (Grafana threshold, "show as line").
3. **p95 latency.** histogram_quantile(0.95, sum by (le, service) (rate(http_request_duration_seconds_bucket[1m]))). Threshold line at 500 ms.
4. **Service up.** State timeline on the up metric. Kill a pod in the demo and a gap appears.

### Lookout 3. Logs explorer with search

![Logs explorer with search](lookout-03-logs-explorer.png)

1. **Log table and filters.** Table panel on the ClickHouse events table. Dashboard variables service, level and a text box for search turn into WHERE clauses (message ILIKE …). Click a row to see the whole JSON event.
2. **Error rate by service.** From the per-minute summary table events_per_min, so it stays fast with millions of rows.
3. **Slowest routes.** Query on events grouped by route with quantile(0.95)(latency_ms).
4. **Expanded row (optional).** Grafana table cell inspect or a "details" link shows the raw JSON. No custom code.

### Lookout 4. Alert rules list

![Alert rules list](lookout-04-alert-rules.png)

1. **Prometheus rules.** Grafana lists rules defined in Prometheus (HighErrorRate, HighLatency, ServiceDown) with state and last evaluation when Prometheus is added as a data source.
2. **Anomaly alerts.** The z-score detector (last 5 minutes vs last 24 hours) writes ErrorRateAnomaly rows to ClickHouse. Show them in a dashboard table, they are not Prometheus rules.
3. **Notification path.** Alertmanager routes all alerts to the detector webhook; it can also post to Discord or Slack.

### Lookout 5. Alert rule editor (YAML in git)

![Alert rule editor (YAML in git)](lookout-05-alert-editor.png)

1. **Rule file.** The plan keeps alert rules as code. Editing means changing alerts.yml, not clicking in a web form. Simple and easy to review in a PR.
2. **promtool test.** Plan step: unit-test the rules with promtool before you deploy them.
3. **Reload.** After updating the ConfigMap, restart or reload Prometheus, then check the rule list screen.

### Lookout 6. Incident / alert detail

![Incident / alert detail](lookout-06-incident-detail.png)

1. **Header.** Name, service, severity, start time and duration from the alerts table row. Link here from the alerts table on the overview.
2. **Chart with alert marker.** Error ratio for the chosen service, with a vertical marker at fire time (Grafana annotation from the alerts table, which the plan calls a "visible marker") and a gray band of the normal range.
3. **Failing routes.** Bar gauge: count of error events per route inside the incident window (ClickHouse).
4. **Error events and related alerts.** Same events table query as the logs explorer, filtered to the service, level error and the alert time window. This is an optional third dashboard (about two hours).
