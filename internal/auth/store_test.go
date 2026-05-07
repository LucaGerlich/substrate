package auth

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)

	ctx := context.Background()
	err = store.RunMigrations(ctx, db, migrations.SQLiteFS, "sqlite", "?")
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func TestCreateUser_Success(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	user, err := as.CreateUser(ctx, "admin", "$2a$12$hashedpassword", "admin")
	require.NoError(t, err)
	require.NotNil(t, user)

	assert.Equal(t, "admin", user.Username)
	assert.Equal(t, "$2a$12$hashedpassword", user.Password)
	assert.NotZero(t, user.ID)
	assert.False(t, user.CreatedAt.IsZero())
}

func TestCreateUser_DuplicateUsername(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	_, err := as.CreateUser(ctx, "admin", "$2a$12$hash1", "admin")
	require.NoError(t, err)

	_, err = as.CreateUser(ctx, "admin", "$2a$12$hash2", "admin")
	assert.Error(t, err)
}

func TestGetUserByUsername_Found(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	created, err := as.CreateUser(ctx, "testuser", "$2a$12$somehash", "admin")
	require.NoError(t, err)

	found, err := as.GetUserByUsername(ctx, "testuser")
	require.NoError(t, err)
	require.NotNil(t, found)

	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, "testuser", found.Username)
	assert.Equal(t, "$2a$12$somehash", found.Password)
}

func TestGetUserByUsername_NotFound(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	user, err := as.GetUserByUsername(ctx, "nonexistent")
	assert.Nil(t, user)
	assert.ErrorIs(t, err, store.ErrNotFound)
}

func TestUserCount_Empty(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	count, err := as.UserCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestUserCount_WithUsers(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	_, err := as.CreateUser(ctx, "user1", "$2a$12$hash1", "admin")
	require.NoError(t, err)
	_, err = as.CreateUser(ctx, "user2", "$2a$12$hash2", "editor")
	require.NoError(t, err)

	count, err := as.UserCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestSessionStore_CommitAndFind(t *testing.T) {
	db := setupTestDB(t)
	ss := NewSessionStore(db)

	token := "test-session-token"
	data := []byte("session-data-payload")
	expiry := time.Now().Add(1 * time.Hour)

	err := ss.Commit(token, data, expiry)
	require.NoError(t, err)

	found, ok, err := ss.Find(token)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, data, found)
}

func TestSessionStore_Delete(t *testing.T) {
	db := setupTestDB(t)
	ss := NewSessionStore(db)

	token := "delete-me-token"
	data := []byte("data-to-delete")
	expiry := time.Now().Add(1 * time.Hour)

	err := ss.Commit(token, data, expiry)
	require.NoError(t, err)

	err = ss.Delete(token)
	require.NoError(t, err)

	_, ok, err := ss.Find(token)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestSessionStore_CommitUpsert(t *testing.T) {
	db := setupTestDB(t)
	ss := NewSessionStore(db)

	token := "upsert-token"
	data1 := []byte("original-data")
	data2 := []byte("updated-data")
	expiry := time.Now().Add(1 * time.Hour)

	err := ss.Commit(token, data1, expiry)
	require.NoError(t, err)

	err = ss.Commit(token, data2, expiry)
	require.NoError(t, err)

	found, ok, err := ss.Find(token)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, data2, found)
}

func TestSessionStore_All(t *testing.T) {
	db := setupTestDB(t)
	ss := NewSessionStore(db)

	expiry := time.Now().Add(1 * time.Hour)

	err := ss.Commit("token-a", []byte("data-a"), expiry)
	require.NoError(t, err)
	err = ss.Commit("token-b", []byte("data-b"), expiry)
	require.NoError(t, err)

	all, err := ss.All()
	require.NoError(t, err)

	assert.Len(t, all, 2)
	assert.Equal(t, []byte("data-a"), all["token-a"])
	assert.Equal(t, []byte("data-b"), all["token-b"])
}
