package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSameEventTwiceCountsOnce needs a real ClickHouse, so it runs only when
// CLICKHOUSE_TEST_ADDR is set. It works in a database of its own.
func TestSameEventTwiceCountsOnce(t *testing.T) {
	addr := os.Getenv("CLICKHOUSE_TEST_ADDR")
	if addr == "" {
		t.Skip("CLICKHOUSE_TEST_ADDR is not set")
	}
	ctx, password := t.Context(), os.Getenv("CLICKHOUSE_PASSWORD")

	admin, err := openClickHouse(addr, "default", "lookout", password)
	require.NoError(t, err)
	database := fmt.Sprintf("ingester_test_%d", time.Now().UnixNano())
	require.NoError(t, admin.Exec(ctx, "CREATE DATABASE "+database))
	defer func() {
		assert.NoError(t, admin.Exec(ctx, "DROP DATABASE "+database))
		_ = admin.Close()
	}()

	db, err := openClickHouse(addr, database, "lookout", password)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	files, err := filepath.Glob("../../deploy/clickhouse/[0-9]*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		sql, err := os.ReadFile(file)
		require.NoError(t, err)
		require.NoError(t, db.Exec(ctx, string(sql)), file)
	}
	// Without this, a merge could remove the copy before we have seen it.
	require.NoError(t, db.Exec(ctx, "SYSTEM STOP MERGES events"))

	e := testEvent()
	other := e // the same moment and service, but another request
	other.ID = event.NewID()
	require.NoError(t, db.Insert(ctx, []event.Event{e, other}))
	require.NoError(t, db.Insert(ctx, []event.Event{e}))

	count := func(from string) (n uint64) {
		require.NoError(t, db.QueryRow(ctx, "SELECT count() FROM "+from+" WHERE event_id = ?", e.ID).Scan(&n))
		return n
	}
	assert.EqualValues(t, 2, count("events"), "both copies are stored")
	assert.EqualValues(t, 1, count("events FINAL"), "FINAL counts the event once")

	var all uint64
	require.NoError(t, db.QueryRow(ctx, "SELECT count() FROM events FINAL").Scan(&all))
	assert.EqualValues(t, 2, all, "a different event is kept")
	var ts time.Time
	require.NoError(t, db.QueryRow(ctx, "SELECT ts FROM events FINAL WHERE event_id = ?", e.ID).Scan(&ts))
	assert.True(t, e.Time.Truncate(time.Millisecond).Equal(ts), "ts is stored unchanged, in milliseconds")
}
