package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword_ProducesValidHash(t *testing.T) {
	password := "my-secret-password"

	hash, err := HashPassword(password)
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.NotEqual(t, password, hash)

	err = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	assert.NoError(t, err)
}

func TestCheckPassword_Correct(t *testing.T) {
	password := "correct-password"

	hash, err := HashPassword(password)
	require.NoError(t, err)

	err = CheckPassword(hash, password)
	assert.NoError(t, err)
}

func TestCheckPassword_Wrong(t *testing.T) {
	password := "correct-password"
	wrong := "wrong-password"

	hash, err := HashPassword(password)
	require.NoError(t, err)

	err = CheckPassword(hash, wrong)
	assert.Error(t, err)
}

func TestSetupInitialUser_CreatesOnEmpty(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	user, err := as.SetupInitialUser(ctx, "admin", "initial-password")
	require.NoError(t, err)
	require.NotNil(t, user)

	assert.Equal(t, "admin", user.Username)
	assert.NotEmpty(t, user.Password)
	assert.NotEqual(t, "initial-password", user.Password)

	// Verify the stored hash is valid bcrypt
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("initial-password"))
	assert.NoError(t, err)

	// Verify user count is now 1
	count, err := as.UserCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestSetupInitialUser_NoopWhenUsersExist(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	ctx := context.Background()

	// Create an existing user first
	hash, err := HashPassword("existing-password")
	require.NoError(t, err)
	_, err = as.CreateUser(ctx, "existing", hash, "admin")
	require.NoError(t, err)

	// SetupInitialUser should be a no-op
	user, err := as.SetupInitialUser(ctx, "admin", "new-password")
	assert.NoError(t, err)
	assert.Nil(t, user)

	// Verify user count is still 1
	count, err := as.UserCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}
