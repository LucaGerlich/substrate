package admin

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/lucagerlich/substrate/internal/auth"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite"
)

// setupTestDB creates an in-memory SQLite database with all migrations applied.
func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)

	ctx := context.Background()
	err = store.RunMigrations(ctx, db, migrations.SQLiteFS, "sqlite", "?")
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

// setupTestAdmin creates an Admin instance with test dependencies.
func setupTestAdmin(t *testing.T) (*Admin, *sql.DB, *scs.SessionManager) {
	t.Helper()

	db := setupTestDB(t)
	authStore := auth.NewAuthStore(db)
	sessionStore := auth.NewSessionStore(db)

	sm := scs.New()
	sm.Store = sessionStore
	sm.Lifetime = 24 * time.Hour

	site := &content.Site{
		Pages:    []*content.Page{},
		Sections: map[string]*content.Section{},
	}

	cfg := config.DefaultConfig()

	a, err := New(Deps{
		AuthStore: authStore,
		Sessions:  sm,
		Site:      site,
		SiteDir:   t.TempDir(),
		Config:    cfg,
	})
	require.NoError(t, err)

	return a, db, sm
}

// setupTestAdminWithSite creates an Admin with pre-populated site data.
func setupTestAdminWithSite(t *testing.T) (*Admin, *sql.DB, *scs.SessionManager) {
	t.Helper()

	db := setupTestDB(t)
	authStore := auth.NewAuthStore(db)
	sessionStore := auth.NewSessionStore(db)

	sm := scs.New()
	sm.Store = sessionStore
	sm.Lifetime = 24 * time.Hour

	pages := []*content.Page{
		{
			Title:   "Welcome",
			Slug:    "welcome",
			Section: "blog",
			Date:    time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			Title:   "About Us",
			Slug:    "about",
			Section: "",
			Date:    time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
		},
	}

	sections := map[string]*content.Section{
		"blog": {
			Name:  "blog",
			Pages: []*content.Page{pages[0]},
		},
	}

	site := &content.Site{
		Pages:    pages,
		Sections: sections,
	}

	cfg := config.DefaultConfig()
	cfg.Site.Title = "Test Site"
	cfg.Site.Description = "A test site"
	cfg.Site.Domain = "example.com"

	a, err := New(Deps{
		AuthStore: authStore,
		Sessions:  sm,
		Site:      site,
		SiteDir:   t.TempDir(),
		Config:    cfg,
	})
	require.NoError(t, err)

	return a, db, sm
}

// injectSession sets up a session with user_id and returns the cookie value.
func injectSession(t *testing.T, sm *scs.SessionManager, key, value string) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/setup-session", func(w http.ResponseWriter, r *http.Request) {
		sm.Put(r.Context(), key, value)
		w.WriteHeader(http.StatusOK)
	})

	wrapped := sm.LoadAndSave(mux)
	req := httptest.NewRequest(http.MethodGet, "/setup-session", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	cookies := rec.Result().Cookies()
	require.NotEmpty(t, cookies, "expected session cookie to be set")

	return cookies[0].Value
}

// createTestUser creates a user with the given credentials in the database.
func createTestUser(t *testing.T, db *sql.DB, username, password string) {
	t.Helper()

	authStore := auth.NewAuthStore(db)
	hash, err := auth.HashPassword(password)
	require.NoError(t, err)

	_, err = authStore.CreateUser(context.Background(), username, hash, "admin")
	require.NoError(t, err)
}

// newFormRequest creates a POST request with form-encoded body.
func newFormRequest(path string, data url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(data.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

// --- Login Tests ---

func TestShowLogin_RendersForm(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Sign in")
	assert.Contains(t, body, "username")
	assert.Contains(t, body, "password")
}

func TestHandleLogin_ValidCredentials(t *testing.T) {
	a, db, _ := setupTestAdmin(t)
	createTestUser(t, db, "admin", "correct-password")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username": {"admin"},
		"password": {"correct-password"},
	}
	req := newFormRequest("/admin/login", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/", rec.Header().Get("Location"))
}

func TestHandleLogin_InvalidCredentials(t *testing.T) {
	a, db, _ := setupTestAdmin(t)
	createTestUser(t, db, "admin", "correct-password")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username": {"admin"},
		"password": {"wrong-password"},
	}
	req := newFormRequest("/admin/login", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Invalid username or password")
}

func TestHandleLogin_UnknownUser(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username": {"nonexistent"},
		"password": {"any-password"},
	}
	req := newFormRequest("/admin/login", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Invalid username or password")
}

// --- Logout Tests ---

func TestHandleLogout(t *testing.T) {
	a, db, sm := setupTestAdmin(t)
	createTestUser(t, db, "admin", "password123")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	cookie := injectSession(t, sm, "user_id", "admin")

	req := httptest.NewRequest(http.MethodPost, "/admin/logout", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))
}

// --- Setup Tests ---

func TestShowSetup_NoUsers(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/setup", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Welcome to Substrate")
	assert.Contains(t, body, "username")
	assert.Contains(t, body, "password")
}

func TestShowSetup_UsersExist(t *testing.T) {
	a, db, _ := setupTestAdmin(t)
	createTestUser(t, db, "admin", "password123")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/setup", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandleSetup_CreatesUser(t *testing.T) {
	a, db, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username":         {"myadmin"},
		"password":         {"securepassword"},
		"confirm_password": {"securepassword"},
	}
	req := newFormRequest("/admin/setup", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))

	// Verify user was created.
	authStore := auth.NewAuthStore(db)
	count, err := authStore.UserCount(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	// Verify user can authenticate.
	user, err := authStore.GetUserByUsername(context.Background(), "myadmin")
	require.NoError(t, err)
	assert.NoError(t, auth.CheckPassword(user.Password, "securepassword"))
}

func TestHandleSetup_PasswordMismatch(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username":         {"myadmin"},
		"password":         {"password1"},
		"confirm_password": {"password2"},
	}
	req := newFormRequest("/admin/setup", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Passwords do not match")
}

func TestHandleSetup_PasswordTooShort(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username":         {"myadmin"},
		"password":         {"short"},
		"confirm_password": {"short"},
	}
	req := newFormRequest("/admin/setup", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "at least 8 characters")
}

func TestHandleSetup_EmptyUsername(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username":         {""},
		"password":         {"securepassword"},
		"confirm_password": {"securepassword"},
	}
	req := newFormRequest("/admin/setup", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Username is required")
}

func TestHandleSetup_UsersAlreadyExist(t *testing.T) {
	a, db, _ := setupTestAdmin(t)
	createTestUser(t, db, "admin", "password123")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	form := url.Values{
		"username":         {"newadmin"},
		"password":         {"securepassword"},
		"confirm_password": {"securepassword"},
	}
	req := newFormRequest("/admin/setup", form)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

// --- Dashboard Tests ---

func TestShowDashboard_Authenticated(t *testing.T) {
	a, db, sm := setupTestAdminWithSite(t)
	createTestUser(t, db, "admin", "password123")
	cookie := injectSession(t, sm, "user_id", "admin")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Dashboard")
	assert.Contains(t, body, "2") // 2 pages
	assert.Contains(t, body, "1") // 1 section
}

func TestShowDashboard_Unauthenticated(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))
}

// --- Content List Tests ---

func TestShowContentList(t *testing.T) {
	a, db, sm := setupTestAdminWithSite(t)
	createTestUser(t, db, "admin", "password123")
	cookie := injectSession(t, sm, "user_id", "admin")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/content", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Content")
	assert.Contains(t, body, "Welcome")
	assert.Contains(t, body, "About Us")
}

func TestShowContentList_Unauthenticated(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/content", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))
}

// --- Media List Tests ---

func TestShowMediaList_Authenticated(t *testing.T) {
	a, db, sm := setupTestAdmin(t)
	createTestUser(t, db, "admin", "password123")
	cookie := injectSession(t, sm, "user_id", "admin")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/media", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Media")
}

// --- Submissions Tests ---

func TestShowSubmissions_Authenticated(t *testing.T) {
	a, db, sm := setupTestAdmin(t)
	createTestUser(t, db, "admin", "password123")
	cookie := injectSession(t, sm, "user_id", "admin")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/submissions", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Submissions")
}

// --- Settings Tests ---

func TestShowSettings_Authenticated(t *testing.T) {
	a, db, sm := setupTestAdminWithSite(t)
	createTestUser(t, db, "admin", "password123")
	cookie := injectSession(t, sm, "user_id", "admin")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Settings")
	assert.Contains(t, body, "Test Site")
	assert.Contains(t, body, "A test site")
	assert.Contains(t, body, "example.com")
}

func TestShowSettings_Unauthenticated(t *testing.T) {
	a, _, _ := setupTestAdmin(t)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux, nil)

	req := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/admin/login", rec.Header().Get("Location"))
}
