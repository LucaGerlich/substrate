package csrf

import (
	"log/slog"
	"net/http"
	"strings"
)

// Config controls the CSRF middleware behavior.
type Config struct {
	// Secure sets the Secure flag on the CSRF cookie (use true in production with TLS).
	Secure bool
	// Domain restricts the cookie to a specific domain (leave empty for same-origin).
	Domain string
}

// Protect returns middleware that enforces CSRF protection using the
// double-submit cookie pattern. Safe methods (GET, HEAD, OPTIONS) get a
// CSRF cookie set (if missing) and the token stored in the request context.
// Unsafe methods (POST, PUT, DELETE, PATCH) must include the token from
// the cookie in either the X-CSRF-Token header or the csrf_token form field.
func Protect(cfg Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Skip CSRF for paths that don't need it (public-facing, no auth).
			if !needsCSRF(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			// Ensure a CSRF cookie exists.
			token := tokenFromCookie(r)
			if token == "" {
				var err error
				token, err = GenerateToken()
				if err != nil {
					slog.Error("csrf: failed to generate token", "err", err)
					http.Error(w, "internal server error", http.StatusInternalServerError)
					return
				}
				setCSRFCookie(w, token, cfg)
			}

			// Store token in context for handlers/templates to access.
			ctx := contextWithToken(r.Context(), token)
			r = r.WithContext(ctx)

			// Safe methods: allow through after setting cookie/context.
			if isSafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			// Unsafe methods: validate the submitted token matches the cookie.
			submitted := tokenFromRequest(r)
			if submitted == "" || submitted != token {
				slog.Warn("csrf: token mismatch",
					"path", r.URL.Path,
					"method", r.Method,
					"has_submitted", submitted != "",
				)
				http.Error(w, "forbidden: CSRF token invalid", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// needsCSRF returns true for paths that require CSRF protection.
// Only admin and API routes need protection since they operate on
// authenticated sessions.
func needsCSRF(path string) bool {
	return strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/api")
}

// isSafeMethod returns true for HTTP methods that don't require CSRF validation.
func isSafeMethod(method string) bool {
	return method == http.MethodGet ||
		method == http.MethodHead ||
		method == http.MethodOptions
}

// setCSRFCookie writes the CSRF token cookie to the response.
// The cookie is NOT HttpOnly so that JavaScript (editor SPA) can read it
// and include it in API request headers.
func setCSRFCookie(w http.ResponseWriter, token string, cfg Config) {
	cookie := &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Domain:   cfg.Domain,
		MaxAge:   86400, // 24 hours
		HttpOnly: false, // JS needs to read this for API requests
		Secure:   cfg.Secure,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
}
