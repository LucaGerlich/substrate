package server

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// statusRecorder wraps http.ResponseWriter to capture the response status code.
type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

// WriteHeader captures the status code before delegating to the underlying writer.
func (sr *statusRecorder) WriteHeader(code int) {
	sr.statusCode = code
	sr.ResponseWriter.WriteHeader(code)
}

// loggingMiddleware logs each request with method, path, status, and duration.
// Static file and favicon requests are logged at Debug level to reduce noise.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		rec := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(rec, r)

		duration := time.Since(start)
		path := r.URL.Path

		attrs := []any{
			"method", r.Method,
			"path", path,
			"status", rec.statusCode,
			"duration", duration,
		}

		if strings.HasPrefix(path, "/static/") || path == "/favicon.ico" {
			slog.Debug("request", attrs...)
		} else {
			slog.Info("request", attrs...)
		}
	})
}

// recoveryMiddleware recovers from panics and returns a 500 response.
func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered",
					"err", rec,
					"stack", string(debug.Stack()),
				)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// securityHeadersMiddleware sets standard security headers on every response.
// It applies a strict Content-Security-Policy for most paths, with a relaxed
// policy for the editor SPA (which needs inline scripts for React).
// HSTS is only set when TLS is enabled.
func securityHeadersMiddleware(tlsEnabled bool) func(http.Handler) http.Handler {
	// Default CSP for public site and admin.
	defaultCSP := "default-src 'self'; script-src 'self' https://unpkg.com; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; frame-ancestors 'none'"
	// Relaxed CSP for the TipTap editor SPA (React needs eval in dev, inline scripts).
	editorCSP := "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'"

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

			// Apply path-specific CSP.
			if strings.HasPrefix(r.URL.Path, "/admin/editor") {
				w.Header().Set("Content-Security-Policy", editorCSP)
			} else {
				w.Header().Set("Content-Security-Policy", defaultCSP)
			}

			// HSTS only when TLS is active.
			if tlsEnabled {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			next.ServeHTTP(w, r)
		})
	}
}
