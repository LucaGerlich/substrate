package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/logging"
	"github.com/lucagerlich/substrate/internal/server"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/internal/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// initSiteInDir initialises a substrate site in dir using the init command.
func initSiteInDir(t *testing.T, dir string) {
	t.Helper()
	cmd := initCmd()
	cmd.SetArgs([]string{dir})
	require.NoError(t, cmd.Execute())
}

func TestUpCmd_InvalidConfig(t *testing.T) {
	dir := t.TempDir()
	// No site.toml exists, up should fail.
	cmd := upCmd()
	cmd.SetArgs([]string{dir})
	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

// TestUpCmd_LoadsConfig verifies the full startup sequence by running the
// same steps as upCmd but with a context that cancels after a short delay.
// This avoids goroutine leaks from spawning the real cobra command.
func TestUpCmd_LoadsConfig(t *testing.T) {
	dir := t.TempDir()
	initSiteInDir(t, dir)

	// Replicate the up command's startup sequence with a cancellable context.
	cfg, err := config.Load(filepath.Join(dir, "site.toml"))
	require.NoError(t, err)
	cfg.ApplyDefaults()

	// Use a random high port to avoid conflicts.
	cfg.Server.Port = 0

	logging.Setup(cfg.Server.Dev)

	require.NoError(t, cfg.Validate())

	dsn := cfg.ResolveDSN(dir)
	st, err := store.New(cfg.Database.Driver, dsn)
	require.NoError(t, err)
	defer st.Close()

	ctx := context.Background()
	require.NoError(t, st.Migrate(ctx))

	_, err = gitops.InitOrOpen(dir)
	require.NoError(t, err)

	contentDir := filepath.Join(dir, "content")
	site, err := content.Load(contentDir)
	require.NoError(t, err)
	assert.NotNil(t, site)

	themeDir := filepath.Join(dir, "theme")
	siteData := theme.SiteData{
		Title:       cfg.Site.Title,
		Domain:      cfg.Site.Domain,
		Description: cfg.Site.Description,
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	srv := server.New(server.Deps{
		Config:  cfg,
		Store:   st,
		Site:    site,
		Theme:   th,
		SiteDir: dir,
	})

	// Create a context that cancels almost immediately.
	sctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	// Start server and wait for graceful shutdown.
	err = srv.ListenAndServe(sctx)
	// The server should shut down cleanly when context is cancelled.
	assert.NoError(t, err)
}

func TestUpCmd_DevMode(t *testing.T) {
	dir := t.TempDir()
	initSiteInDir(t, dir)

	cmd := upCmd()
	cmd.SetArgs([]string{dir, "--dev", "--port", "0"})

	// Verify the command parses flags correctly.
	require.NoError(t, cmd.ParseFlags([]string{"--dev", "--port", "0"}))

	devFlag, err := cmd.Flags().GetBool("dev")
	require.NoError(t, err)
	assert.True(t, devFlag)

	portFlag, err := cmd.Flags().GetInt("port")
	require.NoError(t, err)
	assert.Equal(t, 0, portFlag)
}

func TestUpCmd_DevModeStartup(t *testing.T) {
	dir := t.TempDir()
	initSiteInDir(t, dir)

	cfg, err := config.Load(filepath.Join(dir, "site.toml"))
	require.NoError(t, err)
	cfg.ApplyDefaults()
	cfg.Server.Dev = true
	cfg.Server.Port = 0

	logging.Setup(cfg.Server.Dev)
	require.NoError(t, cfg.Validate())

	dsn := cfg.ResolveDSN(dir)
	st, err := store.New(cfg.Database.Driver, dsn)
	require.NoError(t, err)
	defer st.Close()

	ctx := context.Background()
	require.NoError(t, st.Migrate(ctx))

	_, err = gitops.InitOrOpen(dir)
	require.NoError(t, err)

	contentDir := filepath.Join(dir, "content")
	site, err := content.Load(contentDir)
	require.NoError(t, err)

	themeDir := filepath.Join(dir, "theme")
	th, err := theme.New(themeDir, theme.SiteData{
		Title: cfg.Site.Title,
	})
	require.NoError(t, err)

	srv := server.New(server.Deps{
		Config:  cfg,
		Store:   st,
		Site:    site,
		Theme:   th,
		SiteDir: dir,
	})

	sctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err = srv.ListenAndServe(sctx)
	assert.NoError(t, err)

	slog.Info(fmt.Sprintf("dev mode startup test passed for dir: %s", dir))
}

func TestUpCmd_AbsolutePathResolution(t *testing.T) {
	dir := t.TempDir()
	initSiteInDir(t, dir)

	absDir, err := filepath.Abs(dir)
	require.NoError(t, err)

	_, statErr := filepath.Abs(filepath.Join(absDir, "site.toml"))
	require.NoError(t, statErr)
}
