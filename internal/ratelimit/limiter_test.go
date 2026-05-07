package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestLimiter_Allow(t *testing.T) {
	// Allow 1 request per second with burst of 2.
	l := New(rate.Every(time.Second), 2)
	defer l.Stop()

	// First two should be allowed (burst).
	if !l.Allow("192.168.1.1") {
		t.Error("first request should be allowed")
	}
	if !l.Allow("192.168.1.1") {
		t.Error("second request (burst) should be allowed")
	}

	// Third should be rejected (burst exhausted, no time passed).
	if l.Allow("192.168.1.1") {
		t.Error("third request should be rate limited")
	}
}

func TestLimiter_DifferentIPs(t *testing.T) {
	l := New(rate.Every(time.Second), 1)
	defer l.Stop()

	// Each IP gets its own bucket.
	if !l.Allow("10.0.0.1") {
		t.Error("first IP first request should be allowed")
	}
	if !l.Allow("10.0.0.2") {
		t.Error("second IP first request should be allowed")
	}

	// First IP is exhausted.
	if l.Allow("10.0.0.1") {
		t.Error("first IP second request should be rate limited")
	}
	// Second IP is also exhausted.
	if l.Allow("10.0.0.2") {
		t.Error("second IP second request should be rate limited")
	}
}

func TestLimiter_Middleware_ReturnsHandler(t *testing.T) {
	l := New(rate.Every(time.Second), 1)
	defer l.Stop()

	var called bool
	handler := l.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	// First request should pass.
	req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if !called {
		t.Error("expected handler to be called")
	}

	// Second request should be rate limited.
	called = false
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", rec.Code)
	}
	if called {
		t.Error("handler should not be called when rate limited")
	}
}

func TestLimiter_Middleware_XForwardedFor(t *testing.T) {
	l := New(rate.Every(time.Second), 1)
	defer l.Stop()

	handler := l.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Two requests from the same X-Forwarded-For should share a bucket.
	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.Header.Set("X-Forwarded-For", "203.0.113.50, 10.0.0.1")
	req1.RemoteAddr = "10.0.0.1:1234"

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req1)
	if rec.Code != http.StatusOK {
		t.Errorf("first request: expected 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req1)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("second request same XFF: expected 429, got %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		xff        string
		xri        string
		want       string
	}{
		{"remote addr with port", "192.168.1.1:12345", "", "", "192.168.1.1"},
		{"remote addr without port", "192.168.1.1", "", "", "192.168.1.1"},
		{"x-forwarded-for single", "10.0.0.1:1234", "203.0.113.50", "", "203.0.113.50"},
		{"x-forwarded-for chain", "10.0.0.1:1234", "203.0.113.50, 10.0.0.1", "", "203.0.113.50"},
		{"x-real-ip", "10.0.0.1:1234", "", "203.0.113.50", "203.0.113.50"},
		{"xff takes precedence over xri", "10.0.0.1:1234", "1.2.3.4", "5.6.7.8", "1.2.3.4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.xff != "" {
				req.Header.Set("X-Forwarded-For", tt.xff)
			}
			if tt.xri != "" {
				req.Header.Set("X-Real-IP", tt.xri)
			}

			got := clientIP(req)
			if got != tt.want {
				t.Errorf("clientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}
