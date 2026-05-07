package auth

import (
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"
)

const (
	// RoleAdmin has full access to all features.
	RoleAdmin = "admin"
	// RoleEditor can manage content and media but not settings or users.
	RoleEditor = "editor"
)

// RequireRole returns middleware that checks the authenticated user has the
// required role. It wraps RequireAuth — the user must be logged in first.
// If the user's role doesn't match, it returns 403 Forbidden.
func RequireRole(sm *scs.SessionManager, authStore *AuthStore, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return RequireAuth(sm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			username := sm.GetString(r.Context(), "user_id")
			if username == "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			user, err := authStore.GetUserByUsername(r.Context(), username)
			if err != nil || user.Role != role {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					w.Header().Set("Content-Type", "application/json")
					http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
				} else {
					http.Error(w, "forbidden", http.StatusForbidden)
				}
				return
			}

			next.ServeHTTP(w, r)
		}))
	}
}
