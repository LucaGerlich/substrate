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

	// Phase 2: Admin, API, editor, and form routes.
	s.registerPhase2Routes()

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
		s.admin.RegisterRoutes(s.mux)
	}

	// JSON API routes protected by auth middleware.
	if s.api != nil && s.sessionManager != nil {
		s.api.RegisterRoutes(s.mux, auth.RequireAuth(s.sessionManager))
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

	// Form submission POST route — public, no auth required.
	if s.formHandler != nil {
		s.mux.HandleFunc("POST /forms/{formID}", s.formHandler)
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
