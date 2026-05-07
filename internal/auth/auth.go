package auth

import (
	"context"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// BcryptCost is the cost factor used for bcrypt password hashing.
const BcryptCost = 12

// HashPassword hashes a plaintext password using bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	return string(hash), nil
}

// CheckPassword compares a bcrypt hash with a plaintext password.
// Returns nil on match, error on mismatch.
func CheckPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// SetupInitialUser creates the first user if no users exist.
// Returns nil, nil if users already exist (no-op).
func (s *AuthStore) SetupInitialUser(ctx context.Context, username, password string) (*User, error) {
	count, err := s.UserCount(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth: setup initial user: %w", err)
	}

	if count > 0 {
		return nil, nil
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("auth: setup initial user: %w", err)
	}

	user, err := s.CreateUser(ctx, username, hash, "admin")
	if err != nil {
		return nil, fmt.Errorf("auth: setup initial user: %w", err)
	}

	return user, nil
}
