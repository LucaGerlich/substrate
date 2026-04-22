package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"
)

type contextKey string

const userContextKey contextKey = "user"

// RequireAuth returns middleware that checks for an authenticated session.
// For paths starting with /api/, returns 401 JSON on failure.
// For all other paths, redirects to /admin/login.
func RequireAuth(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := sm.GetString(r.Context(), "user_id")
			if userID == "" {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusUnauthorized)
					json.NewEncoder(w).Encode(map[string]string{
						"error": "unauthorized",
					})
					return
				}
				http.Redirect(w, r, "/admin/login", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LoadUser is middleware that loads the User from the session into the request context.
// If no session exists, the request proceeds with no user in context (not blocked).
func LoadUser(sm *scs.SessionManager, as *AuthStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := sm.GetString(r.Context(), "user_id")
			if userID == "" {
				next.ServeHTTP(w, r)
				return
			}

			user, err := as.GetUserByUsername(r.Context(), userID)
			if err != nil {
				// User not found or DB error; proceed without user in context
				next.ServeHTTP(w, r)
				return
			}

			ctx := context.WithValue(r.Context(), userContextKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserFromContext retrieves the authenticated user from request context.
// Returns nil if no user is authenticated.
func UserFromContext(ctx context.Context) *User {
	user, ok := ctx.Value(userContextKey).(*User)
	if !ok {
		return nil
	}
	return user
}
