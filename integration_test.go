//go:build integration

package substrate_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lucagerlich/substrate/defaults"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/server"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/internal/theme"
)

// scaffoldSite creates a minimal site directory by copying the embedded
// defaults and writing a site.toml with the given overrides.
func scaffoldSite(t *testing.T, dir string, driver string, dsn string) {
	t.Helper()

	// Create required subdirectories.
	for _, sub := range []string{"content", "content/posts", "media", "theme", "theme/static", "capabilities", "skills"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, sub), 0o755))
	}

	// Copy embedded defaults (theme + content).
	require.NoError(t, fs.WalkDir(defaults.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(dir, path)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, readErr := fs.ReadFile(defaults.FS, path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(dest, data, 0o644)
	}))

	// Write site.toml.
	toml := fmt.Sprintf(`format_version = 1

[site]
title = "Integration Test Site"
domain = "test.localhost"
description = "A site for integration testing"

[server]
port = 0
host = "127.0.0.1"
dev = true

[database]
driver = %q
dsn = %q

[backup]
enabled = false

[tls]
mode = "off"
`, driver, dsn)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "site.toml"), []byte(toml), 0o644))
}

// freePort finds an available TCP port on 127.0.0.1 and returns it.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

// startServer wires up the full server stack and starts it on the given port.
// It returns a cancel function to shut down the server.
func startServer(t *testing.T, dir string, port int) context.CancelFunc {
	t.Helper()

	// 1. Load config.
	cfg, err := config.Load(filepath.Join(dir, "site.toml"))
	require.NoError(t, err)
	cfg.ApplyDefaults()

	// Override port to our free port.
	cfg.Server.Port = port
	cfg.Server.Host = "127.0.0.1"

	require.NoError(t, cfg.Validate())

	// 2. Open store.
	dsn := cfg.ResolveDSN(dir)
	st, err := store.New(cfg.Database.Driver, dsn)
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, st.Migrate(ctx))

	// 3. Load content.
	contentDir := filepath.Join(dir, "content")
	site, err := content.Load(contentDir)
	require.NoError(t, err)

	// 4. Load theme.
	themeDir := filepath.Join(dir, "theme")
	siteData := theme.SiteData{
		Title:       cfg.Site.Title,
		Domain:      cfg.Site.Domain,
		Description: cfg.Site.Description,
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	// 5. Create server.
	srv := server.New(server.Deps{
		Config:  cfg,
		Store:   st,
		Site:    site,
		Theme:   th,
		SiteDir: dir,
	})

	// 6. Start in background.
	srvCtx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(srvCtx)
	}()

	// Wait for the server to be ready by polling the port.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	t.Cleanup(func() {
		cancel()
		// Wait briefly for graceful shutdown.
		select {
		case <-errCh:
		case <-time.After(5 * time.Second):
		}
		st.Close()
	})

	return cancel
}

func TestEndToEnd_SQLite(t *testing.T) {
	dir := t.TempDir()

	// 1. Scaffold site with default content and theme.
	scaffoldSite(t, dir, "sqlite", "")

	// 2. Initialize git repo.
	repo, err := gitops.InitOrOpen(dir)
	require.NoError(t, err)
	require.NoError(t, repo.CommitAll("chore: initial commit"))

	// 3. Find a free port and start the server.
	port := freePort(t)
	startServer(t, dir, port)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	client := &http.Client{Timeout: 5 * time.Second}

	// 4. Test: GET / -> 200, body contains site title.
	t.Run("index page", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "Integration Test Site")
	})

	// 5. Test: GET /posts/hello-world -> 200, body contains "Hello World".
	t.Run("hello world post", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/posts/hello-world")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "Hello World")
	})

	// 6. Test: GET /static/style.css -> 200.
	t.Run("static CSS", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/static/style.css")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "box-sizing")
	})

	// 7. Test: GET /favicon.ico -> 200 or 204.
	t.Run("favicon", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/favicon.ico")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.True(t, resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent,
			"expected 200 or 204, got %d", resp.StatusCode)
	})

	// 8. Test: GET /nonexistent -> 404.
	t.Run("not found", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/nonexistent")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	// 9. Test: GET /posts (section list) -> 200.
	t.Run("section list", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/posts")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "posts")
	})

	// 10. Verify git repo is valid (can be opened).
	t.Run("git repo valid", func(t *testing.T) {
		openedRepo, err := gitops.Open(dir)
		require.NoError(t, err)
		assert.NotNil(t, openedRepo)
	})

	// 11. Verify SQLite DB file exists.
	t.Run("sqlite db exists", func(t *testing.T) {
		dbPath := filepath.Join(dir, "site.db")
		_, err := os.Stat(dbPath)
		assert.NoError(t, err, "site.db should exist at %s", dbPath)
	})

	// 12. Verify store operations work end-to-end.
	t.Run("store settings round-trip", func(t *testing.T) {
		cfg, err := config.Load(filepath.Join(dir, "site.toml"))
		require.NoError(t, err)
		cfg.ApplyDefaults()

		dsn := cfg.ResolveDSN(dir)
		st, err := store.New(cfg.Database.Driver, dsn)
		require.NoError(t, err)
		defer st.Close()

		ctx := context.Background()
		require.NoError(t, st.SetSetting(ctx, "test_key", "test_value"))

		val, err := st.GetSetting(ctx, "test_key")
		require.NoError(t, err)
		assert.Equal(t, "test_value", val)
	})
}

func TestEndToEnd_Postgres(t *testing.T) {
	dsn := os.Getenv("SUBSTRATE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("SUBSTRATE_TEST_POSTGRES_DSN not set")
	}

	dir := t.TempDir()

	// 1. Scaffold site with Postgres driver.
	scaffoldSite(t, dir, "postgres", dsn)

	// 2. Clean up tables from previous test runs.
	cleanupPostgres(t, dsn)

	// 3. Initialize git repo.
	repo, err := gitops.InitOrOpen(dir)
	require.NoError(t, err)
	require.NoError(t, repo.CommitAll("chore: initial commit"))

	// 4. Find a free port and start the server.
	port := freePort(t)
	startServer(t, dir, port)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	client := &http.Client{Timeout: 5 * time.Second}

	// 5. Test: GET / -> 200, body contains site title.
	t.Run("index page", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "Integration Test Site")
	})

	// 6. Test: GET /posts/hello-world -> 200.
	t.Run("hello world post", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/posts/hello-world")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "Hello World")
	})

	// 7. Test: GET /nonexistent -> 404.
	t.Run("not found", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/nonexistent")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	// 8. Verify Postgres tables exist after migration.
	t.Run("postgres tables exist", func(t *testing.T) {
		cfg, err := config.Load(filepath.Join(dir, "site.toml"))
		require.NoError(t, err)
		cfg.ApplyDefaults()

		st, err := store.New(cfg.Database.Driver, dsn)
		require.NoError(t, err)
		defer st.Close()

		db := st.DB()

		// Check that settings table exists.
		var tableName string
		err = db.QueryRow("SELECT table_name FROM information_schema.tables WHERE table_name = 'settings'").Scan(&tableName)
		require.NoError(t, err)
		assert.Equal(t, "settings", tableName)

		// Check that _migrations table exists.
		err = db.QueryRow("SELECT table_name FROM information_schema.tables WHERE table_name = '_migrations'").Scan(&tableName)
		require.NoError(t, err)
		assert.Equal(t, "_migrations", tableName)
	})

	// 9. Verify store operations work end-to-end.
	t.Run("store settings round-trip", func(t *testing.T) {
		st, err := store.New("postgres", dsn)
		require.NoError(t, err)
		defer st.Close()

		ctx := context.Background()
		require.NoError(t, st.SetSetting(ctx, "pg_test_key", "pg_test_value"))

		val, err := st.GetSetting(ctx, "pg_test_key")
		require.NoError(t, err)
		assert.Equal(t, "pg_test_value", val)
	})
}

// cleanupPostgres drops tables that might exist from a previous test run.
func cleanupPostgres(t *testing.T, dsn string) {
	t.Helper()

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer db.Close()

	// Use underscore to suppress import of pgx driver — it is already
	// imported by the store package. We only need database/sql here.
	for _, table := range []string{"settings", "_migrations"} {
		_, err := db.Exec("DROP TABLE IF EXISTS " + table)
		require.NoError(t, err)
	}
}

// httpGet is a helper that asserts a URL returns the expected status code
// and optionally checks that the body contains a substring.
func httpGet(t *testing.T, client *http.Client, url string, expectedStatus int, bodyContains string) {
	t.Helper()
	resp, err := client.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, expectedStatus, resp.StatusCode)

	if bodyContains != "" {
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.True(t, strings.Contains(string(body), bodyContains),
			"expected body to contain %q, got %q", bodyContains, string(body))
	}
}
