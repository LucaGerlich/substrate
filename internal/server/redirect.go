package server

import "net/http"

// registerRedirects registers route handlers for configured redirects.
func (s *Server) registerRedirects() {
	for _, r := range s.cfg.Redirects {
		status := r.Status
		if status == 0 {
			status = http.StatusMovedPermanently
		}
		target := r.To
		code := status
		s.mux.HandleFunc("GET "+r.From, func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, target, code)
		})
	}
}
