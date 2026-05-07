package admin

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/lucagerlich/substrate/internal/auth"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/email"
	"github.com/lucagerlich/substrate/internal/ratelimit"
)

// Admin holds all dependencies needed by the admin panel handlers.
type Admin struct {
	templates   map[string]*template.Template
	authStore   *auth.AuthStore
	sessions    *scs.SessionManager
	site        *content.Site
	siteDir     string
	cfg         *config.Config
	emailSender email.Sender
}

// Deps bundles the dependencies required to create an Admin instance.
type Deps struct {
	AuthStore   *auth.AuthStore
	Sessions    *scs.SessionManager
	Site        *content.Site
	SiteDir     string
	Config      *config.Config
	EmailSender email.Sender
}

// New creates a new Admin by parsing the embedded templates.
func New(deps Deps) (*Admin, error) {
	funcMap := template.FuncMap{
		"formatDate": func(t time.Time) string {
			return t.Format("Jan 2, 2006")
		},
	}

	tmplFS, err := fs.Sub(templateFS, "templates")
	if err != nil {
		return nil, fmt.Errorf("admin: sub fs: %w", err)
	}

	templates := make(map[string]*template.Template)

	// Parse the layout template as the base for page templates.
	layoutContent, err := fs.ReadFile(tmplFS, "layout.html")
	if err != nil {
		return nil, fmt.Errorf("admin: read layout.html: %w", err)
	}

	layout, err := template.New("layout.html").Funcs(funcMap).Parse(string(layoutContent))
	if err != nil {
		return nil, fmt.Errorf("admin: parse layout: %w", err)
	}

	// Parse standalone templates (login, setup) that don't use the layout.
	for _, name := range []string{"login.html", "setup.html", "forgot_password.html", "reset_password.html"} {
		content, readErr := fs.ReadFile(tmplFS, name)
		if readErr != nil {
			return nil, fmt.Errorf("admin: read %s: %w", name, readErr)
		}
		t, parseErr := template.New(name).Funcs(funcMap).Parse(string(content))
		if parseErr != nil {
			return nil, fmt.Errorf("admin: parse %s: %w", name, parseErr)
		}
		key := strings.TrimSuffix(name, ".html")
		templates[key] = t
	}

	// Parse layout-based templates by cloning the layout for each.
	pageTemplates := []string{
		"dashboard.html",
		"content_list.html",
		"media_list.html",
		"submissions.html",
		"settings.html",
		"users.html",
	}

	for _, name := range pageTemplates {
		clone, cloneErr := layout.Clone()
		if cloneErr != nil {
			return nil, fmt.Errorf("admin: clone layout for %s: %w", name, cloneErr)
		}

		pageContent, readErr := fs.ReadFile(tmplFS, name)
		if readErr != nil {
			return nil, fmt.Errorf("admin: read %s: %w", name, readErr)
		}

		if _, parseErr := clone.Parse(string(pageContent)); parseErr != nil {
			return nil, fmt.Errorf("admin: parse %s: %w", name, parseErr)
		}

		key := strings.TrimSuffix(name, ".html")
		templates[key] = clone
	}

	emailSender := deps.EmailSender
	if emailSender == nil {
		emailSender = &email.NoopSender{}
	}

	return &Admin{
		templates:   templates,
		authStore:   deps.AuthStore,
		sessions:    deps.Sessions,
		site:        deps.Site,
		siteDir:     deps.SiteDir,
		cfg:         deps.Config,
		emailSender: emailSender,
	}, nil
}

// RegisterRoutes registers all /admin/* routes on the given mux.
// Public routes (login, setup) are registered without auth middleware.
// Protected routes are wrapped with RequireAuth.
// The loginLimiter is applied to POST /admin/login to prevent brute force (nil-safe).
func (a *Admin) RegisterRoutes(mux *http.ServeMux, loginLimiter *ratelimit.Limiter) {
	requireAuth := auth.RequireAuth(a.sessions)

	// Public routes (no auth required).
	mux.Handle("GET /admin/login", a.sessions.LoadAndSave(http.HandlerFunc(a.showLogin)))

	// Login POST with optional rate limiting.
	var loginHandler http.Handler = http.HandlerFunc(a.handleLogin)
	if loginLimiter != nil {
		loginHandler = loginLimiter.Middleware()(loginHandler)
	}
	mux.Handle("POST /admin/login", a.sessions.LoadAndSave(loginHandler))

	mux.Handle("GET /admin/setup", a.sessions.LoadAndSave(http.HandlerFunc(a.showSetup)))
	mux.Handle("POST /admin/setup", a.sessions.LoadAndSave(http.HandlerFunc(a.handleSetup)))
	mux.Handle("GET /admin/forgot-password", a.sessions.LoadAndSave(http.HandlerFunc(a.showForgotPassword)))
	mux.Handle("POST /admin/forgot-password", a.sessions.LoadAndSave(http.HandlerFunc(a.handleForgotPassword)))
	mux.Handle("GET /admin/reset-password", a.sessions.LoadAndSave(http.HandlerFunc(a.showResetPassword)))
	mux.Handle("POST /admin/reset-password", a.sessions.LoadAndSave(http.HandlerFunc(a.handleResetPassword)))

	// Protected routes (auth required — any role).
	mux.Handle("POST /admin/logout", a.sessions.LoadAndSave(requireAuth(http.HandlerFunc(a.handleLogout))))
	mux.Handle("GET /admin/{$}", a.sessions.LoadAndSave(requireAuth(http.HandlerFunc(a.showDashboard))))
	mux.Handle("GET /admin/content", a.sessions.LoadAndSave(requireAuth(http.HandlerFunc(a.showContentList))))
	mux.Handle("GET /admin/media", a.sessions.LoadAndSave(requireAuth(http.HandlerFunc(a.showMediaList))))
	mux.Handle("GET /admin/submissions", a.sessions.LoadAndSave(requireAuth(http.HandlerFunc(a.showSubmissions))))

	// Admin-only routes (settings, user management).
	requireAdmin := auth.RequireRole(a.sessions, a.authStore, auth.RoleAdmin)
	mux.Handle("GET /admin/settings", a.sessions.LoadAndSave(requireAdmin(http.HandlerFunc(a.showSettings))))
	mux.Handle("POST /admin/settings", a.sessions.LoadAndSave(requireAdmin(http.HandlerFunc(a.handleSettings))))
	mux.Handle("GET /admin/users", a.sessions.LoadAndSave(requireAdmin(http.HandlerFunc(a.showUsers))))
	mux.Handle("POST /admin/users", a.sessions.LoadAndSave(requireAdmin(http.HandlerFunc(a.handleCreateUser))))
	mux.Handle("DELETE /admin/users/{id}", a.sessions.LoadAndSave(requireAdmin(http.HandlerFunc(a.handleDeleteUser))))
}
