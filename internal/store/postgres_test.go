package store

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func postgresFactory(t *testing.T) Store {
	t.Helper()

	dsn := os.Getenv("SUBSTRATE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("SUBSTRATE_TEST_POSTGRES_DSN not set; skipping Postgres tests")
	}

	s, err := newPostgres(dsn)
	require.NoError(t, err)

	// Clean up between tests: drop and recreate tables.
	ctx := testContext(t)
	db := s.DB()
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS settings")
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS _migrations")

	t.Cleanup(func() {
		ctx := testContext(t)
		db := s.DB()
		_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS settings")
		_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS _migrations")
		_ = s.Close()
	})

	return s
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	return context.Background()
}

func TestPostgresStore(t *testing.T) {
	RunStoreTests(t, postgresFactory)
}
