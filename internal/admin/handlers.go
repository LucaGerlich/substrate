package admin

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lucagerlich/substrate/internal/auth"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/csrf"
	"github.com/lucagerlich/substrate/internal/store"
)

// loginData is the template data for login.html.
type loginData struct {
	Error     string
	CSRFToken string
}

// setupData is the template data for setup.html.
type setupData struct {
	Error     string
	CSRFToken string
}

// dashboardData is the template data for dashboard.html.
type dashboardData struct {
	ActiveNav    string
	PageCount    int
	SectionCount int
	RecentPages  []*content.Page
	CSRFToken    string
}

// contentListData is the template data for content_list.html.
type contentListData struct {
	ActiveNav string
	Pages     []*content.Page
	CSRFToken string
}

// mediaFile represents a media file for the template.
type mediaFile struct {
	Name string
}

// mediaListData is the template data for media_list.html.
type mediaListData struct {
	ActiveNav string
	Files     []mediaFile
	CSRFToken string
}

// submission represents a form submission for the template.
type submission struct {
	ID        int64
	FormID    string
	PagePath  string
	CreatedAt string
}

// submissionsData is the template data for submissions.html.
type submissionsData struct {
	ActiveNav   string
	Submissions []submission
	CSRFToken   string
}

// settingsData is the template data for settings.html.
type settingsData struct {
	ActiveNav       string
	SiteTitle       string
	SiteDescription string
	SiteDomain      string
	Success         bool
	Error           string
	CSRFToken       string
}

func (a *Admin) showLogin(w http.ResponseWriter, r *http.Request) {
	a.renderTemplate(w, "login", loginData{
		CSRFToken: csrf.TokenFromContext(r.Context()),
	})
}

func (a *Admin) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderTemplate(w, "login", loginData{Error: "Invalid form data", CSRFToken: csrf.TokenFromContext(r.Context())})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	user, err := a.authStore.GetUserByUsername(r.Context(), username)
	if err != nil {
		if err == store.ErrNotFound {
			a.renderTemplate(w, "login", loginData{Error: "Invalid username or password", CSRFToken: csrf.TokenFromContext(r.Context())})
			return
		}
		log.Printf("admin: login lookup error: %v", err)
		a.renderTemplate(w, "login", loginData{Error: "Invalid username or password", CSRFToken: csrf.TokenFromContext(r.Context())})
		return
	}

	if err := auth.CheckPassword(user.Password, password); err != nil {
		a.renderTemplate(w, "login", loginData{Error: "Invalid username or password", CSRFToken: csrf.TokenFromContext(r.Context())})
		return
	}

	a.sessions.Put(r.Context(), "user_id", user.Username)
	if err := a.sessions.RenewToken(r.Context()); err != nil {
		log.Printf("admin: session renew error: %v", err)
	}

	http.Redirect(w, r, "/admin/", http.StatusFound)
}

func (a *Admin) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := a.sessions.Destroy(r.Context()); err != nil {
		log.Printf("admin: session destroy error: %v", err)
	}
	http.Redirect(w, r, "/admin/login", http.StatusFound)
}

func (a *Admin) showSetup(w http.ResponseWriter, r *http.Request) {
	count, err := a.authStore.UserCount(r.Context())
	if err != nil {
		log.Printf("admin: setup user count error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if count > 0 {
		http.NotFound(w, r)
		return
	}

	a.renderTemplate(w, "setup", setupData{CSRFToken: csrf.TokenFromContext(r.Context())})
}

func (a *Admin) handleSetup(w http.ResponseWriter, r *http.Request) {
	count, err := a.authStore.UserCount(r.Context())
	if err != nil {
		log.Printf("admin: setup user count error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if count > 0 {
		http.NotFound(w, r)
		return
	}

	tok := csrf.TokenFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		a.renderTemplate(w, "setup", setupData{Error: "Invalid form data", CSRFToken: tok})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirmPassword := r.FormValue("confirm_password")

	if username == "" {
		a.renderTemplate(w, "setup", setupData{Error: "Username is required", CSRFToken: tok})
		return
	}

	if len(password) < 8 {
		a.renderTemplate(w, "setup", setupData{Error: "Password must be at least 8 characters", CSRFToken: tok})
		return
	}

	if password != confirmPassword {
		a.renderTemplate(w, "setup", setupData{Error: "Passwords do not match", CSRFToken: tok})
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Printf("admin: setup hash password error: %v", err)
		a.renderTemplate(w, "setup", setupData{Error: "Failed to create account", CSRFToken: tok})
		return
	}

	_, err = a.authStore.CreateUser(r.Context(), username, hash, "admin")
	if err != nil {
		log.Printf("admin: setup create user error: %v", err)
		a.renderTemplate(w, "setup", setupData{Error: "Failed to create account", CSRFToken: tok})
		return
	}

	http.Redirect(w, r, "/admin/login", http.StatusFound)
}

func (a *Admin) showDashboard(w http.ResponseWriter, r *http.Request) {
	pageCount := len(a.site.Pages)
	sectionCount := len(a.site.Sections)

	var recentPages []*content.Page
	maxRecent := 10
	if pageCount < maxRecent {
		maxRecent = pageCount
	}
	if maxRecent > 0 {
		recentPages = a.site.Pages[:maxRecent]
	}

	data := dashboardData{
		ActiveNav:    "dashboard",
		PageCount:    pageCount,
		SectionCount: sectionCount,
		RecentPages:  recentPages,
		CSRFToken:    csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "dashboard", data)
}

func (a *Admin) showContentList(w http.ResponseWriter, r *http.Request) {
	data := contentListData{
		ActiveNav: "content",
		Pages:     a.site.Pages,
		CSRFToken: csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "content_list", data)
}

func (a *Admin) showMediaList(w http.ResponseWriter, r *http.Request) {
	data := mediaListData{
		ActiveNav: "media",
		Files:     []mediaFile{},
		CSRFToken: csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "media_list", data)
}

func (a *Admin) showSubmissions(w http.ResponseWriter, r *http.Request) {
	data := submissionsData{
		ActiveNav:   "submissions",
		Submissions: []submission{},
		CSRFToken:   csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "submissions", data)
}

func (a *Admin) showSettings(w http.ResponseWriter, r *http.Request) {
	data := settingsData{
		ActiveNav:       "settings",
		SiteTitle:       a.cfg.Site.Title,
		SiteDescription: a.cfg.Site.Description,
		SiteDomain:      a.cfg.Site.Domain,
		CSRFToken:       csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "settings", data)
}

func (a *Admin) handleSettings(w http.ResponseWriter, r *http.Request) {
	tok := csrf.TokenFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		data := settingsData{
			ActiveNav: "settings",
			Error:     "Invalid form data",
			CSRFToken: tok,
		}
		a.renderLayoutTemplate(w, "settings", data)
		return
	}

	a.cfg.Site.Title = strings.TrimSpace(r.FormValue("site_title"))
	a.cfg.Site.Description = strings.TrimSpace(r.FormValue("site_description"))
	a.cfg.Site.Domain = strings.TrimSpace(r.FormValue("site_domain"))

	data := settingsData{
		ActiveNav:       "settings",
		SiteTitle:       a.cfg.Site.Title,
		SiteDescription: a.cfg.Site.Description,
		SiteDomain:      a.cfg.Site.Domain,
		Success:         true,
		CSRFToken:       tok,
	}
	a.renderLayoutTemplate(w, "settings", data)
}

// forgotPasswordData is the template data for forgot_password.html.
type forgotPasswordData struct {
	Error     string
	Success   string
	CSRFToken string
}

// resetPasswordData is the template data for reset_password.html.
type resetPasswordData struct {
	Token     string
	Error     string
	CSRFToken string
}

func (a *Admin) showForgotPassword(w http.ResponseWriter, r *http.Request) {
	a.renderTemplate(w, "forgot_password", forgotPasswordData{
		CSRFToken: csrf.TokenFromContext(r.Context()),
	})
}

func (a *Admin) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	tok := csrf.TokenFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		a.renderTemplate(w, "forgot_password", forgotPasswordData{Error: "Invalid form data", CSRFToken: tok})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))

	// Always show success to prevent user enumeration.
	successMsg := "If an account with that username exists, a password reset link has been sent."

	if username == "" {
		a.renderTemplate(w, "forgot_password", forgotPasswordData{Error: "Username is required", CSRFToken: tok})
		return
	}

	user, err := a.authStore.GetUserByUsername(r.Context(), username)
	if err != nil {
		// Don't reveal whether user exists.
		a.renderTemplate(w, "forgot_password", forgotPasswordData{Success: successMsg, CSRFToken: tok})
		return
	}

	// Generate reset token.
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		log.Printf("admin: generate reset token error: %v", err)
		a.renderTemplate(w, "forgot_password", forgotPasswordData{Error: "Failed to process request", CSRFToken: tok})
		return
	}
	resetToken := hex.EncodeToString(tokenBytes)
	expiry := time.Now().Add(1 * time.Hour)

	if err := a.authStore.CreatePasswordReset(r.Context(), user.ID, resetToken, expiry); err != nil {
		log.Printf("admin: create password reset error: %v", err)
		a.renderTemplate(w, "forgot_password", forgotPasswordData{Error: "Failed to process request", CSRFToken: tok})
		return
	}

	// Send reset email.
	domain := a.cfg.Site.Domain
	if domain == "" {
		domain = r.Host
	}
	resetURL := fmt.Sprintf("https://%s/admin/reset-password?token=%s", domain, resetToken)
	body := fmt.Sprintf("You requested a password reset for your Substrate account.\n\nClick the link below to reset your password:\n%s\n\nThis link expires in 1 hour.\n\nIf you did not request this, ignore this email.", resetURL)

	if err := a.emailSender.Send(r.Context(), username, "Password Reset - Substrate", body); err != nil {
		log.Printf("admin: send reset email error: %v", err)
	}

	a.renderTemplate(w, "forgot_password", forgotPasswordData{Success: successMsg, CSRFToken: tok})
}

func (a *Admin) showResetPassword(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Redirect(w, r, "/admin/login", http.StatusFound)
		return
	}

	// Validate token exists and is not expired.
	if _, err := a.authStore.ValidateResetToken(r.Context(), token); err != nil {
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Error:     "Invalid or expired reset link. Please request a new one.",
			CSRFToken: csrf.TokenFromContext(r.Context()),
		})
		return
	}

	a.renderTemplate(w, "reset_password", resetPasswordData{
		Token:     token,
		CSRFToken: csrf.TokenFromContext(r.Context()),
	})
}

func (a *Admin) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	tok := csrf.TokenFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		a.renderTemplate(w, "reset_password", resetPasswordData{Error: "Invalid form data", CSRFToken: tok})
		return
	}

	resetToken := r.FormValue("token")
	password := r.FormValue("password")
	confirmPassword := r.FormValue("confirm_password")

	if len(password) < 8 {
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Token: resetToken, Error: "Password must be at least 8 characters", CSRFToken: tok,
		})
		return
	}

	if password != confirmPassword {
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Token: resetToken, Error: "Passwords do not match", CSRFToken: tok,
		})
		return
	}

	user, err := a.authStore.ValidateResetToken(r.Context(), resetToken)
	if err != nil {
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Error: "Invalid or expired reset link. Please request a new one.", CSRFToken: tok,
		})
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Printf("admin: hash password for reset error: %v", err)
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Token: resetToken, Error: "Failed to reset password", CSRFToken: tok,
		})
		return
	}

	if err := a.authStore.UpdatePassword(r.Context(), user.ID, hash); err != nil {
		log.Printf("admin: update password error: %v", err)
		a.renderTemplate(w, "reset_password", resetPasswordData{
			Token: resetToken, Error: "Failed to reset password", CSRFToken: tok,
		})
		return
	}

	if err := a.authStore.MarkResetUsed(r.Context(), resetToken); err != nil {
		log.Printf("admin: mark reset used error: %v", err)
	}

	http.Redirect(w, r, "/admin/login", http.StatusFound)
}

// usersData is the template data for users.html.
type usersData struct {
	ActiveNav string
	Users     []*auth.User
	CSRFToken string
	Error     string
	Success   string
}

func (a *Admin) showUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.authStore.ListUsers(r.Context())
	if err != nil {
		log.Printf("admin: list users error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	data := usersData{
		ActiveNav: "users",
		Users:     users,
		CSRFToken: csrf.TokenFromContext(r.Context()),
	}
	a.renderLayoutTemplate(w, "users", data)
}

func (a *Admin) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	tok := csrf.TokenFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		a.showUsersWithError(w, r, "Invalid form data", tok)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	role := r.FormValue("role")

	if username == "" {
		a.showUsersWithError(w, r, "Username is required", tok)
		return
	}

	if len(password) < 8 {
		a.showUsersWithError(w, r, "Password must be at least 8 characters", tok)
		return
	}

	if role != auth.RoleAdmin && role != auth.RoleEditor {
		role = auth.RoleEditor
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Printf("admin: hash password error: %v", err)
		a.showUsersWithError(w, r, "Failed to create user", tok)
		return
	}

	_, err = a.authStore.CreateUser(r.Context(), username, hash, role)
	if err != nil {
		log.Printf("admin: create user error: %v", err)
		a.showUsersWithError(w, r, "Failed to create user (username may already exist)", tok)
		return
	}

	users, _ := a.authStore.ListUsers(r.Context())
	data := usersData{
		ActiveNav: "users",
		Users:     users,
		CSRFToken: tok,
		Success:   fmt.Sprintf("User %q created successfully", username),
	}
	a.renderLayoutTemplate(w, "users", data)
}

func (a *Admin) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid user ID", http.StatusBadRequest)
		return
	}

	if err := a.authStore.DeleteUser(r.Context(), id); err != nil {
		log.Printf("admin: delete user error: %v", err)
		http.Error(w, "failed to delete user", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *Admin) showUsersWithError(w http.ResponseWriter, r *http.Request, errMsg, tok string) {
	users, _ := a.authStore.ListUsers(r.Context())
	data := usersData{
		ActiveNav: "users",
		Users:     users,
		CSRFToken: tok,
		Error:     errMsg,
	}
	a.renderLayoutTemplate(w, "users", data)
}

// renderTemplate renders a standalone template (login, setup) that is not wrapped in the layout.
func (a *Admin) renderTemplate(w http.ResponseWriter, name string, data any) {
	tmpl, ok := a.templates[name]
	if !ok {
		log.Printf("admin: template %q not found", name)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("admin: render template %q: %v", name, err)
	}
}

// renderLayoutTemplate renders a layout-based template by executing the "layout.html" entry point.
func (a *Admin) renderLayoutTemplate(w http.ResponseWriter, name string, data any) {
	tmpl, ok := a.templates[name]
	if !ok {
		log.Printf("admin: template %q not found", name)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		log.Printf("admin: render layout template %q: %v", name, err)
	}
}
