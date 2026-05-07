package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lucagerlich/substrate/internal/store"
)

// User represents an authenticated user in the system.
type User struct {
	ID        int64
	Username  string
	Password  string // bcrypt hash, not plaintext
	Role      string // "admin" or "editor"
	CreatedAt time.Time
}

// AuthStore provides user CRUD operations backed by *sql.DB.
type AuthStore struct {
	db *sql.DB
}

// NewAuthStore creates a new AuthStore with the given database connection.
func NewAuthStore(db *sql.DB) *AuthStore {
	return &AuthStore{db: db}
}

// CreateUser inserts a new user and returns the created user.
// Role should be "admin" or "editor"; defaults to "admin" if empty.
func (s *AuthStore) CreateUser(ctx context.Context, username, passwordHash, role string) (*User, error) {
	if role == "" {
		role = "admin"
	}
	result, err := s.db.ExecContext(ctx,
		"INSERT INTO users (username, password, role) VALUES (?, ?, ?)",
		username, passwordHash, role,
	)
	if err != nil {
		return nil, fmt.Errorf("auth: create user: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("auth: last insert id: %w", err)
	}

	user := &User{
		ID:       id,
		Username: username,
		Password: passwordHash,
		Role:     role,
	}

	err = s.db.QueryRowContext(ctx,
		"SELECT created_at FROM users WHERE id = ?", id,
	).Scan(&user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("auth: read created_at: %w", err)
	}

	return user, nil
}

// GetUserByUsername retrieves a user by username.
// Returns store.ErrNotFound if the user does not exist.
func (s *AuthStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	user := &User{}
	err := s.db.QueryRowContext(ctx,
		"SELECT id, username, password, role, created_at FROM users WHERE username = ?",
		username,
	).Scan(&user.ID, &user.Username, &user.Password, &user.Role, &user.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("auth: get user by username: %w", err)
	}
	return user, nil
}

// ListUsers returns all users ordered by creation date.
// Password hashes are omitted from the result.
func (s *AuthStore) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, username, role, created_at FROM users ORDER BY created_at")
	if err != nil {
		return nil, fmt.Errorf("auth: list users: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u := &User{}
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("auth: list users scan: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// UpdateUserRole changes the role of a user.
func (s *AuthStore) UpdateUserRole(ctx context.Context, userID int64, role string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", role, userID)
	if err != nil {
		return fmt.Errorf("auth: update user role: %w", err)
	}
	return nil
}

// DeleteUser removes a user by ID.
func (s *AuthStore) DeleteUser(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID)
	if err != nil {
		return fmt.Errorf("auth: delete user: %w", err)
	}
	return nil
}

// CreatePasswordReset stores a password reset token for a user.
func (s *AuthStore) CreatePasswordReset(ctx context.Context, userID int64, token string, expiry time.Time) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO password_resets (user_id, token, expiry) VALUES (?, ?, ?)",
		userID, token, expiry.UTC())
	if err != nil {
		return fmt.Errorf("auth: create password reset: %w", err)
	}
	return nil
}

// ValidateResetToken checks if a reset token is valid (exists, not expired, not used).
// Returns the associated user if valid.
func (s *AuthStore) ValidateResetToken(ctx context.Context, token string) (*User, error) {
	var userID int64
	err := s.db.QueryRowContext(ctx,
		"SELECT user_id FROM password_resets WHERE token = ? AND expiry > CURRENT_TIMESTAMP AND used = 0",
		token).Scan(&userID)
	if err == sql.ErrNoRows {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("auth: validate reset token: %w", err)
	}

	user := &User{}
	err = s.db.QueryRowContext(ctx,
		"SELECT id, username, password, role, created_at FROM users WHERE id = ?",
		userID).Scan(&user.ID, &user.Username, &user.Password, &user.Role, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("auth: get user for reset: %w", err)
	}
	return user, nil
}

// MarkResetUsed marks a password reset token as used.
func (s *AuthStore) MarkResetUsed(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE password_resets SET used = 1 WHERE token = ?", token)
	if err != nil {
		return fmt.Errorf("auth: mark reset used: %w", err)
	}
	return nil
}

// UpdatePassword changes a user's password hash.
func (s *AuthStore) UpdatePassword(ctx context.Context, userID int64, passwordHash string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET password = ? WHERE id = ?", passwordHash, userID)
	if err != nil {
		return fmt.Errorf("auth: update password: %w", err)
	}
	return nil
}

// UserCount returns the total number of users in the database.
func (s *AuthStore) UserCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("auth: user count: %w", err)
	}
	return count, nil
}

// SessionStore implements the scs.Store interface using *sql.DB.
type SessionStore struct {
	db *sql.DB
}

// NewSessionStore creates a new SessionStore with the given database connection.
func NewSessionStore(db *sql.DB) *SessionStore {
	return &SessionStore{db: db}
}

// Find returns the session data for the given token.
// If the token does not exist, found is false.
func (s *SessionStore) Find(token string) ([]byte, bool, error) {
	var data []byte
	err := s.db.QueryRow(
		"SELECT data FROM sessions WHERE token = ? AND expiry > CURRENT_TIMESTAMP",
		token,
	).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("auth: session find: %w", err)
	}
	return data, true, nil
}

// Commit inserts or updates a session with the given token, data, and expiry.
func (s *SessionStore) Commit(token string, b []byte, expiry time.Time) error {
	_, err := s.db.Exec(
		"INSERT INTO sessions (token, data, expiry) VALUES (?, ?, ?) ON CONFLICT(token) DO UPDATE SET data = excluded.data, expiry = excluded.expiry",
		token, b, expiry.UTC(),
	)
	if err != nil {
		return fmt.Errorf("auth: session commit: %w", err)
	}
	return nil
}

// Delete removes the session with the given token.
func (s *SessionStore) Delete(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token = ?", token)
	if err != nil {
		return fmt.Errorf("auth: session delete: %w", err)
	}
	return nil
}

// All returns all sessions as a map of token to data.
func (s *SessionStore) All() (map[string][]byte, error) {
	rows, err := s.db.Query("SELECT token, data FROM sessions WHERE expiry > CURRENT_TIMESTAMP")
	if err != nil {
		return nil, fmt.Errorf("auth: session all: %w", err)
	}
	defer rows.Close()

	sessions := make(map[string][]byte)
	for rows.Next() {
		var token string
		var data []byte
		if err := rows.Scan(&token, &data); err != nil {
			return nil, fmt.Errorf("auth: session all scan: %w", err)
		}
		sessions[token] = data
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: session all rows: %w", err)
	}
	return sessions, nil
}
