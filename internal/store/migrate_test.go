package store

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func testFS() fs.FS {
	return fstest.MapFS{
		"migrations/001_first.sql":  {Data: []byte("CREATE TABLE test_one (id INTEGER PRIMARY KEY);")},
		"migrations/002_second.sql": {Data: []byte("CREATE TABLE test_two (id INTEGER PRIMARY KEY);")},
	}
}

func TestRunMigrations_AppliesAll(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	err := RunMigrations(ctx, db, testFS(), "migrations", "?")
	require.NoError(t, err)

	// Both tables should exist.
	var name string
	err = db.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name='test_one'").Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "test_one", name)

	err = db.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name='test_two'").Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "test_two", name)

	// Migrations table should track both.
	var count int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM _migrations").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestRunMigrations_Idempotent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	err := RunMigrations(ctx, db, testFS(), "migrations", "?")
	require.NoError(t, err)

	// Running again should not fail.
	err = RunMigrations(ctx, db, testFS(), "migrations", "?")
	require.NoError(t, err)

	// Still exactly 2 migration records.
	var count int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM _migrations").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestRunMigrations_OrderedByFilename(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	err := RunMigrations(ctx, db, testFS(), "migrations", "?")
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, "SELECT filename FROM _migrations ORDER BY applied_at, filename")
	require.NoError(t, err)
	defer rows.Close()

	var filenames []string
	for rows.Next() {
		var fn string
		require.NoError(t, rows.Scan(&fn))
		filenames = append(filenames, fn)
	}
	require.NoError(t, rows.Err())

	assert.Equal(t, []string{"001_first.sql", "002_second.sql"}, filenames)
}
