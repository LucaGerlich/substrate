package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupSessionManager(t *testing.T) (*scs.SessionManager, *SessionStore) {
	t.Helper()

	db := setupTestDB(t)
	ss := NewSessionStore(db)

	sm := scs.New()
	sm.Store = ss
	sm.Lifetime = 24 * time.Hour

	return sm, ss
}

func injectSessionData(t *testing.T, sm *scs.SessionManager, handler http.Handler, key, value string) string {
	t.Helper()

	// Create a request that establishes a session via the session manager
	mux := http.NewServeMux()
	mux.HandleFunc("/setup-session", func(w http.ResponseWriter, r *http.Request) {
		sm.Put(r.Context(), key, value)
		w.WriteHeader(http.StatusOK)
	})

	wrapped := sm.LoadAndSave(mux)
	req := httptest.NewRequest(http.MethodGet, "/setup-session", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	// Extract the session cookie
	cookies := rec.Result().Cookies()
	require.NotEmpty(t, cookies, "expected session cookie to be set")

	return cookies[0].Value
}

func TestRequireAuth_NoSession_RedirectsToLogin(t *testing.T) {
	sm, _ := setupSessionManager(t)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	middleware := RequireAuth(sm)
	handler := sm.LoadAndSave(middleware(inner))

	req := httptest.NewRequest(http.MethodGet, "/admin/something", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.False(t, called, "inner handler should not have been called")
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))
}

func TestRequireAuth_NoSession_API_Returns401(t *testing.T) {
	sm, _ := setupSessionManager(t)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	middleware := RequireAuth(sm)
	handler := sm.LoadAndSave(middleware(inner))

	req := httptest.NewRequest(http.MethodGet, "/api/content", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.False(t, called, "inner handler should not have been called")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	var body map[string]string
	err := json.NewDecoder(rec.Body).Decode(&body)
	require.NoError(t, err)
	assert.Equal(t, "unauthorized", body["error"])
}

func TestRequireAuth_WithSession_PassesThrough(t *testing.T) {
	sm, _ := setupSessionManager(t)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	middleware := RequireAuth(sm)
	handler := sm.LoadAndSave(middleware(inner))

	// Set up a session with user_id
	cookieValue := injectSessionData(t, sm, inner, "user_id", "admin")

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.AddCookie(&http.Cookie{
		Name:  "session",
		Value: cookieValue,
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.True(t, called, "inner handler should have been called")
}

func TestLoadUser_NoSession_NilContext(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	sm, _ := setupSessionManager(t)

	var ctxUser *User
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxUser = UserFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	middleware := LoadUser(sm, as)
	handler := sm.LoadAndSave(middleware(inner))

	req := httptest.NewRequest(http.MethodGet, "/some-path", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Nil(t, ctxUser)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestLoadUser_WithSession_LoadsUser(t *testing.T) {
	db := setupTestDB(t)
	as := NewAuthStore(db)
	sm, _ := setupSessionManager(t)
	ctx := context.Background()

	// Create a user in the database
	hash, err := HashPassword("test-password")
	require.NoError(t, err)
	_, err = as.CreateUser(ctx, "testadmin", hash, "admin")
	require.NoError(t, err)

	var ctxUser *User
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxUser = UserFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	middleware := LoadUser(sm, as)
	handler := sm.LoadAndSave(middleware(inner))

	// Set up a session with user_id = "testadmin"
	cookieValue := injectSessionData(t, sm, inner, "user_id", "testadmin")

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.AddCookie(&http.Cookie{
		Name:  "session",
		Value: cookieValue,
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.NotNil(t, ctxUser)
	assert.Equal(t, "testadmin", ctxUser.Username)
}

func TestUserFromContext_NoUser(t *testing.T) {
	ctx := context.Background()
	user := UserFromContext(ctx)
	assert.Nil(t, user)
}
