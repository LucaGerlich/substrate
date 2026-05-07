package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/lucagerlich/substrate/internal/admin"
	"github.com/lucagerlich/substrate/internal/api"
	"github.com/lucagerlich/substrate/internal/auth"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/devwatch"
	"github.com/lucagerlich/substrate/internal/email"
	"github.com/lucagerlich/substrate/internal/forms"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/logging"
	"github.com/lucagerlich/substrate/internal/ratelimit"
	"github.com/lucagerlich/substrate/internal/search"
	"github.com/lucagerlich/substrate/internal/server"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/internal/theme"
	"github.com/lucagerlich/substrate/internal/webhook"
	"github.com/spf13/cobra"
	"golang.org/x/time/rate"
)

func upCmd() *cobra.Command {
	var dev bool
	var port int

	cmd := &cobra.Command{
		Use:   "up [dir]",
		Short: "Start the site server",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}

			// Make dir absolute.
			dir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("resolve path: %w", err)
			}

			// 1. Load config.
			cfg, err := config.Load(filepath.Join(dir, "site.toml"))
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			cfg.ApplyDefaults()

			// Override from flags.
			if cmd.Flags().Changed("dev") {
				cfg.Server.Dev = dev
			}
			if cmd.Flags().Changed("port") {
				cfg.Server.Port = port
			}

			// 2. Setup logging (FIRST, before any other output).
			logging.Setup(cfg.Server.Dev)

			// 3. Validate config.
			if err := cfg.Validate(); err != nil {
				return fmt.Errorf("invalid config: %w", err)
			}
			for _, w := range cfg.Warnings() {
				slog.Warn(w)
			}

			// 4. Open store.
			dsn := cfg.ResolveDSN(dir)
			st, err := store.New(cfg.Database.Driver, dsn)
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			defer st.Close()

			// 5. Migrate.
			ctx := context.Background()
			if err := st.Migrate(ctx); err != nil {
				return fmt.Errorf("migrate: %w", err)
			}

			// 6. Open git.
			gitRepo, err := gitops.InitOrOpen(dir)
			if err != nil {
				return fmt.Errorf("git: %w", err)
			}

			// 7. Load content.
			contentDir := filepath.Join(dir, "content")
			site, err := content.Load(contentDir)
			if err != nil {
				return fmt.Errorf("load content: %w", err)
			}

			// 8. Load theme.
			themeDir := filepath.Join(dir, "theme")
			siteData := theme.SiteData{
				Title:       cfg.Site.Title,
				Domain:      cfg.Site.Domain,
				Description: cfg.Site.Description,
			}
			th, err := theme.New(themeDir, siteData)
			if err != nil {
				return fmt.Errorf("load theme: %w", err)
			}

			// 9. Start devwatch (dev mode only).
			var watcher *devwatch.Watcher
			if cfg.Server.Dev {
				watcher, err = devwatch.New(themeDir, contentDir, devwatch.Callbacks{
					OnThemeChange: func() error {
						slog.Debug("theme changed, reloading templates")
						return th.Reload()
					},
					OnContentChange: func(path string) error {
						slog.Debug("content changed, reloading", "path", path)
						newSite, loadErr := content.Load(contentDir)
						if loadErr != nil {
							slog.Error("reload content failed", "err", loadErr)
							return loadErr
						}
						// Update the site pointer used by the server.
						// This is safe because Load() returns a new *Site.
						*site = *newSite
						return nil
					},
				})
				if err != nil {
					return fmt.Errorf("start watcher: %w", err)
				}
				if err := watcher.Start(); err != nil {
					return fmt.Errorf("start watcher: %w", err)
				}
			}

			// 10. Phase 2: Auth.
			authStore := auth.NewAuthStore(st.DB())
			sessionStore := auth.NewSessionStore(st.DB())
			sessionManager := scs.New()
			sessionManager.Store = sessionStore
			sessionManager.Lifetime = 24 * time.Hour
			sessionManager.Cookie.HttpOnly = true
			sessionManager.Cookie.Secure = !cfg.Server.Dev
			sessionManager.Cookie.SameSite = http.SameSiteLaxMode

			// Check for first-run (no admin users yet).
			userCount, err := authStore.UserCount(ctx)
			if err != nil {
				return fmt.Errorf("auth: check user count: %w", err)
			}
			if userCount == 0 {
				slog.Info("no admin user found — visit /admin/setup to create one")
			}

			// 11. Phase 2.7: Email sender.
			var emailSender email.Sender
			if cfg.Email.Host != "" {
				emailSender = email.NewSMTPSender(cfg.Email)
				slog.Info("email configured", "host", cfg.Email.Host)
			} else {
				emailSender = &email.NoopSender{}
			}

			// 12. Phase 2.7: Webhook dispatcher.
			var webhookDispatcher *webhook.Dispatcher
			if len(cfg.Webhooks) > 0 {
				webhookDispatcher = webhook.New(cfg.Webhooks)
				slog.Info("webhooks configured", "count", len(cfg.Webhooks))
			}
			_ = webhookDispatcher // TODO: wire into form/comment handlers

			// 13. Phase 2: Admin panel.
			adm, err := admin.New(admin.Deps{
				AuthStore:   authStore,
				Sessions:    sessionManager,
				Site:        site,
				SiteDir:     dir,
				Config:      cfg,
				EmailSender: emailSender,
			})
			if err != nil {
				return fmt.Errorf("admin: %w", err)
			}

			// 14. Phase 2: JSON API.
			apiHandler := api.New(api.Deps{
				Site:    site,
				SiteDir: dir,
				GitRepo: gitRepo,
				Store:   st,
			})

			// 15. Phase 2: Form submissions.
			formStore := forms.NewFormStore(st.DB())
			formHandler := forms.Handler(site, formStore)

			// 16. Phase 2.5: Rate limiters.
			loginLimiter := ratelimit.New(rate.Every(time.Second), 5)
			apiLimiter := ratelimit.New(rate.Every(100*time.Millisecond), 20)
			formLimiter := ratelimit.New(rate.Every(time.Second), 3)
			defer loginLimiter.Stop()
			defer apiLimiter.Stop()
			defer formLimiter.Stop()

			// 17. Phase 2.5: Full-text search.
			var searcher search.Searcher
			sqliteSearcher := search.NewSQLite(st.DB())
			if err := sqliteSearcher.Index(ctx, site.Pages); err != nil {
				slog.Warn("search index failed", "err", err)
			} else {
				searcher = sqliteSearcher
				slog.Info("search index built", "pages", len(site.Pages))
			}

			// 18. Phase 2.5: Session cleanup.
			auth.StartSessionCleanup(ctx, sessionStore, 15*time.Minute)

			// 19. Create and start server.
			srv := server.New(server.Deps{
				Config:         cfg,
				Store:          st,
				Site:           site,
				Theme:          th,
				SiteDir:        dir,
				Version:        version,
				SessionManager: sessionManager,
				Admin:          adm,
				API:            apiHandler,
				FormHandler:    formHandler,
				GitRepo:        gitRepo,
				LoginLimiter:   loginLimiter,
				APILimiter:     apiLimiter,
				FormLimiter:    formLimiter,
				Searcher:       searcher,
			})

			// Signal handling for graceful shutdown.
			sctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer cancel()

			addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
			slog.Info("substrate is running", "addr", addr, "dev", cfg.Server.Dev)

			// Start server (blocks until context cancelled or error).
			errCh := make(chan error, 1)
			go func() {
				errCh <- srv.ListenAndServe(sctx)
			}()

			// Wait for signal or server error.
			select {
			case <-sctx.Done():
				slog.Info("shutting down...")
			case err := <-errCh:
				if err != nil {
					return fmt.Errorf("server: %w", err)
				}
			}

			// Graceful shutdown order: watcher first, then store (via defer).
			if watcher != nil {
				_ = watcher.Stop()
			}

			slog.Info("shutdown complete")
			return nil
		},
	}

	cmd.Flags().BoolVar(&dev, "dev", false, "enable development mode")
	cmd.Flags().IntVar(&port, "port", 0, "override server port")
	return cmd
}
