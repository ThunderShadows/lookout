#!/bin/sh
# Applies every numbered SQL file in order. It runs on every "docker compose up",
# so each file must be safe to run again: use IF NOT EXISTS.
set -eu

ch() {
    clickhouse-client --host clickhouse --user lookout --password "$CLICKHOUSE_PASSWORD" --database lookout "$@"
}

tries=0
until ch --query "SELECT 1" >/dev/null 2>&1; do
    tries=$((tries + 1))
    if [ "$tries" -ge 60 ]; then
        echo "clickhouse did not answer; the last error was:" >&2
        ch --query "SELECT 1"
        exit 1
    fi
    sleep 1
done

for file in /sql/[0-9]*.sql; do
    echo "applying $(basename "$file")"
    ch --queries-file "$file"
done
echo "done"
