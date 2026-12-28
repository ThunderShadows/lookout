-- One row per handled request. Delivery is at-least-once, so the same event can
-- arrive twice. Copies have the same sorting key and are removed when parts
-- merge; use SELECT ... FROM events FINAL for exact numbers before that.
CREATE TABLE IF NOT EXISTS events
(
    event_id    UUID,
    ts          DateTime64(3, 'UTC'),
    service     LowCardinality(String),
    level       LowCardinality(String),
    route       LowCardinality(String),
    status      UInt16,
    duration_ms Float32,
    trace_id    String,
    message     String
)
ENGINE = ReplacingMergeTree
PARTITION BY toDate(ts)
ORDER BY (service, ts, event_id)
TTL toDateTime(ts) + INTERVAL 7 DAY
-- Delete whole files only. That is cheap, but a row can live up to a day longer.
SETTINGS ttl_only_drop_parts = 1;
