package server

import (
	"net/http"
	"path/filepath"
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

	// Index — exact match on /.
	s.mux.HandleFunc("GET /{$}", s.handleIndex)

	// Content pages — catch-all that dispatches based on path segments.
	// This avoids conflicts with /static/ and /media/ subtree patterns.
	s.mux.HandleFunc("GET /{path...}", s.handleContent)
}
