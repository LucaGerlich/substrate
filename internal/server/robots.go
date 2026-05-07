package server

import (
	"fmt"
	"net/http"
)

func (s *Server) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	domain := s.cfg.Site.Domain
	if domain == "" {
		domain = r.Host
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: https://%s/sitemap.xml\n", domain)
}
