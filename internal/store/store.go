package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("store: not found")

// Store defines the pluggable persistence interface for Substrate.
type Store interface {
	Migrate(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
	ListSettings(ctx context.Context) (map[string]string, error)
	DB() *sql.DB
}

// New creates a Store for the given driver ("sqlite" or "postgres").
func New(driver, dsn string) (Store, error) {
	switch driver {
	case "sqlite":
		return newSQLite(dsn)
	case "postgres":
		return newPostgres(dsn)
	default:
		return nil, fmt.Errorf("store: unknown driver %q", driver)
	}
}
