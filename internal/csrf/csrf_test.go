package csrf

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGenerateToken(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken() error: %v", err)
	}
	if len(token) != tokenLength*2 {
		t.Errorf("expected token length %d, got %d", tokenLength*2, len(token))
	}

	// Tokens should be unique.
	token2, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken() second call error: %v", err)
	}
	if token == token2 {
		t.Error("two generated tokens should be different")
	}
}

func TestTokenFromContext(t *testing.T) {
	ctx := context.Background()
	if got := TokenFromContext(ctx); got != "" {
		t.Errorf("expected empty token from empty context, got %q", got)
	}

	ctx = contextWithToken(ctx, "test-token")
	if got := TokenFromContext(ctx); got != "test-token" {
		t.Errorf("expected %q, got %q", "test-token", got)
	}
}

func TestProtect_SafeMethodSetsToken(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	var capturedToken string
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedToken = TokenFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	if capturedToken == "" {
		t.Error("expected CSRF token in context after GET")
	}

	// Should set the CSRF cookie.
	cookies := rec.Result().Cookies()
	var found bool
	for _, c := range cookies {
		if c.Name == CookieName {
			found = true
			if c.Value != capturedToken {
				t.Errorf("cookie value %q != context token %q", c.Value, capturedToken)
			}
			if c.HttpOnly {
				t.Error("CSRF cookie should not be HttpOnly")
			}
			if c.SameSite != http.SameSiteStrictMode {
				t.Error("CSRF cookie should have SameSite=Strict")
			}
		}
	}
	if !found {
		t.Error("expected CSRF cookie to be set")
	}
}

func TestProtect_UnsafeMethodWithoutToken(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/admin/settings", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "valid-token"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for POST without CSRF token, got %d", rec.Code)
	}
}

func TestProtect_UnsafeMethodWithValidFormToken(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	var called bool
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	token := "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"
	form := url.Values{}
	form.Set(FormField, token)

	req := httptest.NewRequest(http.MethodPost, "/admin/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for POST with valid CSRF token, got %d", rec.Code)
	}
	if !called {
		t.Error("expected handler to be called with valid token")
	}
}

func TestProtect_UnsafeMethodWithValidHeaderToken(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	var called bool
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	token := "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"

	req := httptest.NewRequest(http.MethodPost, "/api/content", nil)
	req.Header.Set(HeaderName, token)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for POST with valid header token, got %d", rec.Code)
	}
	if !called {
		t.Error("expected handler to be called with valid header token")
	}
}

func TestProtect_UnsafeMethodWithMismatchedToken(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	form := url.Values{}
	form.Set(FormField, "wrong-token")

	req := httptest.NewRequest(http.MethodPost, "/admin/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "correct-token"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for mismatched token, got %d", rec.Code)
	}
}

func TestProtect_SkipsNonAdminPaths(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	var called bool
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	// POST to a public path (forms) — should pass through without CSRF.
	req := httptest.NewRequest(http.MethodPost, "/forms/contact", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for public path POST, got %d", rec.Code)
	}
	if !called {
		t.Error("expected handler to be called for public path")
	}
}

func TestProtect_DeleteMethod(t *testing.T) {
	cfg := Config{Secure: false}
	middleware := Protect(cfg)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// DELETE without token should be rejected.
	req := httptest.NewRequest(http.MethodDelete, "/api/content/posts/hello", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "valid-token"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for DELETE without token, got %d", rec.Code)
	}
}

func TestNeedsCSRF(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/admin/login", true},
		{"/admin/settings", true},
		{"/api/content", true},
		{"/api/media", true},
		{"/", false},
		{"/forms/contact", false},
		{"/static/style.css", false},
		{"/media/image.jpg", false},
		{"/posts/hello", false},
	}

	for _, tt := range tests {
		if got := needsCSRF(tt.path); got != tt.want {
			t.Errorf("needsCSRF(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
