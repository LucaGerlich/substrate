package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// StoreFactory creates a fresh Store for each test. The returned Store
// should use a temporary/unique database so tests don't interfere.
type StoreFactory func(t *testing.T) Store

// RunStoreTests is the shared compliance suite that every Store driver
// must pass. Call it from the driver-specific test file.
func RunStoreTests(t *testing.T, factory StoreFactory) {
	t.Helper()

	t.Run("Migrate_Idempotent", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()

		err := s.Migrate(ctx)
		require.NoError(t, err)

		// Second call must not fail.
		err = s.Migrate(ctx)
		require.NoError(t, err)
	})

	t.Run("Ping", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		err := s.Ping(ctx)
		require.NoError(t, err)
	})

	t.Run("SetSetting_And_GetSetting", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		err := s.SetSetting(ctx, "site_title", "My Site")
		require.NoError(t, err)

		val, err := s.GetSetting(ctx, "site_title")
		require.NoError(t, err)
		assert.Equal(t, "My Site", val)
	})

	t.Run("GetSetting_NotFound", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		_, err := s.GetSetting(ctx, "nonexistent")
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("SetSetting_Upsert", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		err := s.SetSetting(ctx, "key", "value1")
		require.NoError(t, err)

		err = s.SetSetting(ctx, "key", "value2")
		require.NoError(t, err)

		val, err := s.GetSetting(ctx, "key")
		require.NoError(t, err)
		assert.Equal(t, "value2", val)
	})

	t.Run("ListSettings", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		require.NoError(t, s.SetSetting(ctx, "a", "1"))
		require.NoError(t, s.SetSetting(ctx, "b", "2"))

		settings, err := s.ListSettings(ctx)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, settings)
	})

	t.Run("ListSettings_Empty", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		settings, err := s.ListSettings(ctx)
		require.NoError(t, err)
		assert.Empty(t, settings)
	})

	t.Run("DB_ReturnsValidConnection", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		db := s.DB()
		require.NotNil(t, db)

		err := db.PingContext(ctx)
		require.NoError(t, err)
	})

	t.Run("Close_ThenOperationsFail", func(t *testing.T) {
		s := factory(t)
		ctx := context.Background()
		require.NoError(t, s.Migrate(ctx))

		err := s.Close()
		require.NoError(t, err)

		// After close, operations should fail.
		err = s.Ping(ctx)
		assert.Error(t, err)
	})
}
