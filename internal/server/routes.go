package server

import (
	"net/http"
	"path/filepath"

	"github.com/lucagerlich/substrate/internal/auth"
	"github.com/lucagerlich/substrate/internal/editorfs"
)

// registerRoutes sets up all HTTP routes on the server's mux.
func (s *Server) registerRoutes() {
	staticDir := filepath.Join(s.siteDir, "theme", "static")
	mediaDir := filepath.Join(s.siteDir, "media")

	// Static files — GET method prefix to avoid conflict with catch-all.
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))
	s.mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServer(http.Dir(mediaDir))))

	// Favicon — explicit route prevents 404 spam in logs.
	s.mux.HandleFunc("GET /favicon.ico", s.handleFavicon)

	// Health check — public, unauthenticated, no CSRF.
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)

	// RSS feed and sitemap — public.
	s.mux.HandleFunc("GET /feed.xml", s.handleFeed)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)

	// Search — public, only registered if a Searcher is configured.
	if s.searcher != nil {
		s.mux.HandleFunc("GET /search", s.handleSearch)
	}

	// Phase 2: Admin, API, editor, and form routes.
	s.registerPhase2Routes()

	// Robots.txt — public.
	s.mux.HandleFunc("GET /robots.txt", s.handleRobotsTxt)

	// URL redirects from config.
	s.registerRedirects()

	// Index — exact match on /.
	s.mux.HandleFunc("GET /{$}", s.handleIndex)

	// Content pages — catch-all that dispatches based on path segments.
	// This avoids conflicts with /static/ and /media/ subtree patterns.
	s.mux.HandleFunc("GET /{path...}", s.handleContent)
}

// registerPhase2Routes registers admin panel, JSON API, editor SPA, and form
// submission routes. These are no-ops when the Phase 2 dependencies have not
// been provided (e.g. in tests that only exercise the public site).
func (s *Server) registerPhase2Routes() {
	// Admin HTMX routes (login, setup, dashboard, content, media, etc.).
	if s.admin != nil {
		s.admin.RegisterRoutes(s.mux, s.loginLimiter)
	}

	// JSON API routes protected by auth middleware + optional rate limiter.
	if s.api != nil && s.sessionManager != nil {
		s.api.RegisterRoutes(s.mux, auth.RequireAuth(s.sessionManager), s.apiLimiter)
	}

	// TipTap editor SPA served from embedded assets, protected by auth.
	if s.sessionManager != nil {
		editorAssets, err := editorfs.Assets()
		if err == nil {
			requireAuth := auth.RequireAuth(s.sessionManager)
			s.mux.Handle("GET /admin/editor/", requireAuth(
				http.StripPrefix("/admin/editor/", spaHandler(http.FS(editorAssets))),
			))
		}
	}

	// Form submission POST route — public, no auth required, rate limited.
	if s.formHandler != nil {
		var handler http.Handler = http.HandlerFunc(s.formHandler)
		if s.formLimiter != nil {
			handler = s.formLimiter.Middleware()(handler)
		}
		s.mux.Handle("POST /forms/{formID}", handler)
	}
}

// spaHandler serves static files from fsys, falling back to index.html for
// paths that don't match a file. This enables client-side routing in the
// TipTap editor single-page application.
func spaHandler(fsys http.FileSystem) http.Handler {
	fileServer := http.FileServer(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// Try to open the requested file.
		f, err := fsys.Open(path)
		if err != nil {
			// File not found — serve index.html for client-side routing.
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		f.Close()
		fileServer.ServeHTTP(w, r)
	})
}
