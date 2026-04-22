package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func sqliteFactory(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	s, err := newSQLite(dbPath)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = s.Close()
		_ = os.Remove(dbPath)
	})

	return s
}

func TestSQLiteStore(t *testing.T) {
	RunStoreTests(t, sqliteFactory)
}
