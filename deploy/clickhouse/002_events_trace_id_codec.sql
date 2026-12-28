-- Trace ids are random text, the largest column by far. ZSTD about halves it.
ALTER TABLE events MODIFY COLUMN trace_id String CODEC(ZSTD(1));
