package csrf

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
)

const (
	// CookieName is the name of the CSRF cookie.
	CookieName = "_csrf"
	// HeaderName is the HTTP header checked for API requests.
	HeaderName = "X-CSRF-Token"
	// FormField is the form field name for HTML form submissions.
	FormField = "csrf_token"
	// tokenLength is the number of random bytes in the token (32 bytes = 64 hex chars).
	tokenLength = 32
)

type contextKey struct{}

// GenerateToken creates a cryptographically random CSRF token.
func GenerateToken() (string, error) {
	b := make([]byte, tokenLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("csrf: generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// TokenFromContext retrieves the CSRF token stored in the request context.
// Returns an empty string if no token is present.
func TokenFromContext(ctx context.Context) string {
	if tok, ok := ctx.Value(contextKey{}).(string); ok {
		return tok
	}
	return ""
}

// contextWithToken stores the CSRF token in the context.
func contextWithToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, contextKey{}, token)
}

// tokenFromRequest extracts the CSRF token from the request.
// It checks the header first (for API/XHR requests), then the form field.
func tokenFromRequest(r *http.Request) string {
	if tok := r.Header.Get(HeaderName); tok != "" {
		return tok
	}
	return r.FormValue(FormField)
}

// tokenFromCookie reads the CSRF token from the cookie.
func tokenFromCookie(r *http.Request) string {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
