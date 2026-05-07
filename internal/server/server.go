package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/caddyserver/certmagic"
	"github.com/lucagerlich/substrate/internal/admin"
	"github.com/lucagerlich/substrate/internal/api"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/csrf"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/ratelimit"
	"github.com/lucagerlich/substrate/internal/search"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/internal/theme"
)

const shutdownTimeout = 10 * time.Second

// Deps holds all dependencies required to create a Server.
type Deps struct {
	Config  *config.Config
	Store   store.Store
	Site    *content.Site
	Theme   *theme.Theme
	SiteDir string
	Version string

	// Phase 2: auth, admin, API, forms, git.
	SessionManager *scs.SessionManager
	Admin          *admin.Admin
	API            *api.API
	FormHandler    http.HandlerFunc
	GitRepo        *gitops.Repo

	// Phase 2.5: rate limiters (nil-safe).
	LoginLimiter *ratelimit.Limiter
	APILimiter   *ratelimit.Limiter
	FormLimiter  *ratelimit.Limiter

	// Phase 2.5: full-text search (nil-safe).
	Searcher search.Searcher
}

// Server is the HTTP server that serves the Substrate site.
type Server struct {
	cfg            *config.Config
	store          store.Store
	site           *content.Site
	theme          *theme.Theme
	mux            *http.ServeMux
	siteDir        string
	version        string
	startTime      time.Time
	sessionManager *scs.SessionManager
	admin          *admin.Admin
	api            *api.API
	formHandler    http.HandlerFunc
	loginLimiter   *ratelimit.Limiter
	apiLimiter     *ratelimit.Limiter
	formLimiter    *ratelimit.Limiter
	searcher       search.Searcher
}

// New creates a new Server and registers all routes.
func New(deps Deps) *Server {
	s := &Server{
		cfg:            deps.Config,
		store:          deps.Store,
		site:           deps.Site,
		theme:          deps.Theme,
		mux:            http.NewServeMux(),
		siteDir:        deps.SiteDir,
		version:        deps.Version,
		startTime:      time.Now(),
		sessionManager: deps.SessionManager,
		admin:          deps.Admin,
		api:            deps.API,
		formHandler:    deps.FormHandler,
		loginLimiter:   deps.LoginLimiter,
		apiLimiter:     deps.APILimiter,
		formLimiter:    deps.FormLimiter,
		searcher:       deps.Searcher,
	}
	s.registerRoutes()
	return s
}

// Handler returns the mux wrapped in the middleware chain.
// Middleware order (outermost first):
//
//	securityHeaders -> logging -> recovery -> sessionLoadAndSave -> csrf -> mux
//
// The session middleware wraps the entire mux so that both admin and API
// routes have access to session data.
func (s *Server) Handler() http.Handler {
	var handler http.Handler = s.mux

	// CSRF protection (innermost — needs session context).
	csrfCfg := csrf.Config{
		Secure: s.cfg.TLS.Mode != "off",
	}
	handler = csrf.Protect(csrfCfg)(handler)

	if s.sessionManager != nil {
		handler = s.sessionManager.LoadAndSave(handler)
	}
	handler = recoveryMiddleware(handler)
	handler = loggingMiddleware(handler)
	handler = securityHeadersMiddleware(s.cfg.TLS.Mode != "off")(handler)
	return handler
}

// ListenAndServe starts the HTTP server and blocks until ctx is cancelled.
// It supports three TLS modes: "off", "auto", and "manual".
func (s *Server) ListenAndServe(ctx context.Context) error {
	addr := net.JoinHostPort(s.cfg.Server.Host, fmt.Sprintf("%d", s.cfg.Server.Port))
	handler := s.Handler()

	switch s.cfg.TLS.Mode {
	case "auto":
		return s.listenTLSAuto(ctx, handler)
	case "manual":
		return s.listenTLSManual(ctx, addr, handler)
	default:
		return s.listenPlain(ctx, addr, handler)
	}
}

// listenPlain starts an HTTP server without TLS.
func (s *Server) listenPlain(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("starting HTTP server", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("server: listen: %w", err)
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server: shutdown: %w", err)
		}
		return nil
	}
}

// listenTLSAuto starts an HTTPS server using certmagic for automatic TLS.
func (s *Server) listenTLSAuto(ctx context.Context, handler http.Handler) error {
	domain := s.cfg.Site.Domain
	slog.Info("starting HTTPS server with auto TLS", "domain", domain)

	certmagic.DefaultACME.Email = s.cfg.TLS.Email
	certmagic.DefaultACME.Agreed = true
	if s.cfg.TLS.Staging {
		certmagic.DefaultACME.CA = certmagic.LetsEncryptStagingCA
	}

	certmagic.Default.Storage = &certmagic.FileStorage{
		Path: filepath.Join(s.siteDir, ".certs"),
	}

	return certmagic.HTTPS([]string{domain}, handler)
}

// listenTLSManual starts an HTTPS server using manually provided certificate files.
func (s *Server) listenTLSManual(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	certFile := s.cfg.TLS.CertFile
	keyFile := s.cfg.TLS.KeyFile

	errCh := make(chan error, 1)
	go func() {
		slog.Info("starting HTTPS server with manual TLS", "addr", addr, "cert", certFile, "key", keyFile)
		if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("server: listen TLS: %w", err)
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down HTTPS server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server: shutdown TLS: %w", err)
		}
		return nil
	}
}
