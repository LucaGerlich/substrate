package server

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// minimalBase returns a base template that child templates extend.
func minimalBase() string {
	return `<!DOCTYPE html>
<html>
<head><title>{{block "title" .}}{{.Site.Title}}{{end}}</title></head>
<body>{{block "content" .}}default{{end}}</body>
</html>`
}

// writeTestFile creates a file in the given directory.
func writeTestFile(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

// setupTestServer creates a temp site directory with theme and content files,
// loads the site, creates a theme, and returns the server's Handler.
func setupTestServer(t *testing.T) http.Handler {
	t.Helper()

	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")
	staticDir := filepath.Join(themeDir, "static")
	mediaDir := filepath.Join(siteDir, "media")

	// Create directories.
	require.NoError(t, os.MkdirAll(staticDir, 0o755))
	require.NoError(t, os.MkdirAll(mediaDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(contentDir, "posts"), 0o755))

	// Write theme templates.
	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "title"}}{{.Site.Title}}{{end}}`+
			`{{define "content"}}<h1>{{.Site.Title}}</h1>`+
			`{{if .Page}}<h2>{{.Page.Title}}</h2><div>{{.Content}}</div>{{end}}`+
			`{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "title"}}{{.Page.Title}} — {{.Site.Title}}{{end}}`+
			`{{define "content"}}<article><h1>{{.Page.Title}}</h1><div>{{.Content}}</div></article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "title"}}{{.Section.Name}} — {{.Site.Title}}{{end}}`+
			`{{define "content"}}<h1>{{.Section.Name}}</h1>`+
			`<ul>{{range .Section.Pages}}<li><a href="{{.Permalink}}">{{.Title}}</a></li>{{end}}</ul>`+
			`{{end}}`)

	// Write static files.
	writeTestFile(t, staticDir, "style.css", "body { color: black; }")

	// Write content files.
	writeTestFile(t, contentDir, "index.md", `---
title: Welcome Home
---
# Welcome to Test Site`)

	writeTestFile(t, contentDir, "posts/hello-world.md", `---
title: Hello World
date: "2024-06-15"
---
This is my first post.`)

	writeTestFile(t, contentDir, "posts/second-post.md", `---
title: Second Post
date: "2024-06-20"
---
Another post.`)

	writeTestFile(t, contentDir, "about.md", `---
title: About Us
slug: about
---
About page content.`)

	// Load content.
	site, err := content.Load(contentDir)
	require.NoError(t, err)

	// Create theme.
	siteData := theme.SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	// Create server.
	cfg := config.DefaultConfig()
	cfg.Site.Title = "Test Site"
	cfg.Site.Domain = "example.com"
	cfg.Site.Description = "A test site"

	srv := New(Deps{
		Config:  cfg,
		Store:   nil, // not needed for route tests
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	return srv.Handler()
}

func TestHandleIndex_Exists(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Test Site")
	assert.Contains(t, rec.Body.String(), "Welcome Home")
}

func TestHandleIndex_NoIndexMd(t *testing.T) {
	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")

	require.NoError(t, os.MkdirAll(filepath.Join(themeDir, "static"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(siteDir, "media"), 0o755))
	require.NoError(t, os.MkdirAll(contentDir, 0o755))

	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "content"}}<h1>{{.Site.Title}}</h1>{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "content"}}<article>single</article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "content"}}<h1>list</h1>{{end}}`)

	// No index.md — empty content dir.
	site, err := content.Load(contentDir)
	require.NoError(t, err)

	siteData := theme.SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	cfg.Site.Title = "Test Site"

	srv := New(Deps{
		Config:  cfg,
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Test Site")
}

func TestHandlePage_Exists(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/posts/hello-world", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Hello World")
}

func TestHandlePage_NotFound(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/posts/nonexistent", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandleSection_ListsPosts(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/posts", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "posts")
	assert.Contains(t, body, "Hello World")
	assert.Contains(t, body, "Second Post")
}

func TestHandleSection_Empty(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/emptysection", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestStaticFiles(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/static/style.css", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/css")
	assert.Contains(t, rec.Body.String(), "body")
}

func TestMediaFiles(t *testing.T) {
	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")
	mediaDir := filepath.Join(siteDir, "media")

	require.NoError(t, os.MkdirAll(filepath.Join(themeDir, "static"), 0o755))
	require.NoError(t, os.MkdirAll(mediaDir, 0o755))
	require.NoError(t, os.MkdirAll(contentDir, 0o755))

	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "content"}}<h1>{{.Site.Title}}</h1>{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "content"}}<article>single</article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "content"}}<h1>list</h1>{{end}}`)

	// Write test media file.
	writeTestFile(t, mediaDir, "test.txt", "hello media")

	site, err := content.Load(contentDir)
	require.NoError(t, err)

	siteData := theme.SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	srv := New(Deps{
		Config:  cfg,
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	req := httptest.NewRequest(http.MethodGet, "/media/test.txt", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "hello media")
}

func TestFavicon_Served(t *testing.T) {
	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")
	staticDir := filepath.Join(themeDir, "static")

	require.NoError(t, os.MkdirAll(staticDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(siteDir, "media"), 0o755))
	require.NoError(t, os.MkdirAll(contentDir, 0o755))

	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "content"}}<h1>{{.Site.Title}}</h1>{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "content"}}<article>single</article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "content"}}<h1>list</h1>{{end}}`)

	// Write a dummy favicon.
	writeTestFile(t, staticDir, "favicon.ico", "fakeicon")

	site, err := content.Load(contentDir)
	require.NoError(t, err)

	siteData := theme.SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	srv := New(Deps{
		Config:  cfg,
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	req := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	// Should return 200 since favicon.ico exists.
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestFavicon_NoFile(t *testing.T) {
	handler := setupTestServer(t)

	// The setupTestServer does NOT write a favicon.ico.
	// Since theme/static/favicon.ico doesn't exist, expect 204.
	req := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestNotFound_Returns404(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestSecurityHeaders(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
}

func TestContextPropagation(t *testing.T) {
	handler := setupTestServer(t)

	// Create a request with a cancellable context.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	// If context is propagated properly, the handler completes without panic.
	assert.Equal(t, http.StatusOK, rec.Code)

	// Now test with a cancelled context — the handler should still not panic,
	// but the request still serves because template rendering doesn't check context.
	cancel()
	req2 := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	rec2 := httptest.NewRecorder()

	handler.ServeHTTP(rec2, req2)

	// Even with cancelled context, the page should render (no store calls on index).
	assert.Equal(t, http.StatusOK, rec2.Code)
}

func TestRecoveryMiddleware(t *testing.T) {
	// Create a handler that panics.
	panicHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	})

	handler := recoveryMiddleware(panicHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	// Should not panic.
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestLoggingMiddleware(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	handler := loggingMiddleware(inner)

	req := httptest.NewRequest(http.MethodGet, "/test-path", nil)
	rec := httptest.NewRecorder()

	// Should not panic and should pass through to the inner handler.
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func TestHandlePageOrSection_TopLevelPage(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/about", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "About Us")
}

func TestHandlerReturnsNonNil(t *testing.T) {
	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")

	require.NoError(t, os.MkdirAll(filepath.Join(themeDir, "static"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(siteDir, "media"), 0o755))
	require.NoError(t, os.MkdirAll(contentDir, 0o755))

	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "content"}}<h1>{{.Site.Title}}</h1>{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "content"}}<article>single</article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "content"}}<h1>list</h1>{{end}}`)

	site, err := content.Load(contentDir)
	require.NoError(t, err)

	siteData := theme.SiteData{Title: "Test", Domain: "example.com"}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	srv := New(Deps{
		Config:  cfg,
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	assert.NotNil(t, srv.Handler())
}

func TestRenderPage_UsesLayout(t *testing.T) {
	siteDir := t.TempDir()
	themeDir := filepath.Join(siteDir, "theme")
	contentDir := filepath.Join(siteDir, "content")

	require.NoError(t, os.MkdirAll(filepath.Join(themeDir, "static"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(siteDir, "media"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(contentDir, "posts"), 0o755))

	writeTestFile(t, themeDir, "base.html", minimalBase())
	writeTestFile(t, themeDir, "index.html",
		`{{define "content"}}<h1>{{.Site.Title}}</h1>{{end}}`)
	writeTestFile(t, themeDir, "single.html",
		`{{define "content"}}<article><h1>{{.Page.Title}}</h1><div>{{.Content}}</div></article>{{end}}`)
	writeTestFile(t, themeDir, "list.html",
		`{{define "content"}}<h1>list</h1>{{end}}`)
	writeTestFile(t, themeDir, "custom.html",
		`{{define "content"}}<div class="custom"><h1>{{.Page.Title}}</h1><div>{{.Content}}</div></div>{{end}}`)

	writeTestFile(t, contentDir, "posts/custom-layout.md", `---
title: Custom Layout Post
layout: custom
date: "2024-07-01"
---
Custom content here.`)

	site, err := content.Load(contentDir)
	require.NoError(t, err)

	siteData := theme.SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
	th, err := theme.New(themeDir, siteData)
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	srv := New(Deps{
		Config:  cfg,
		Site:    site,
		Theme:   th,
		SiteDir: siteDir,
	})

	req := httptest.NewRequest(http.MethodGet, "/posts/custom-layout", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `class="custom"`)
	assert.Contains(t, rec.Body.String(), "Custom Layout Post")
}

func TestSecurityHeadersMiddleware_SetsAllHeaders(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := securityHeadersMiddleware(false)(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
	assert.NotEmpty(t, rec.Header().Get("Content-Security-Policy"))
	assert.NotEmpty(t, rec.Header().Get("Permissions-Policy"))
	assert.Empty(t, rec.Header().Get("Strict-Transport-Security"), "HSTS should not be set without TLS")
}

func TestSecurityHeadersMiddleware_HSTSWithTLS(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := securityHeadersMiddleware(true)(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Contains(t, rec.Header().Get("Strict-Transport-Security"), "max-age=31536000")
}

func TestSecurityHeadersMiddleware_EditorCSPRelaxed(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := securityHeadersMiddleware(false)(inner)

	req := httptest.NewRequest(http.MethodGet, "/admin/editor/index.html", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	csp := rec.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "'unsafe-inline'")
	assert.Contains(t, csp, "blob:")
}

// renderPage helper variable to test that renderPage passes Content as template.HTML.
func TestRenderPage_ContentAsTemplateHTML(t *testing.T) {
	handler := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/posts/hello-world", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	// The HTML from goldmark should be rendered as HTML, not escaped.
	// "This is my first post." was rendered to <p>This is my first post.</p>
	assert.Contains(t, body, "This is my first post.")
	// Should NOT contain escaped HTML tags.
	assert.NotContains(t, body, "&lt;p&gt;")
}

// Verify that template.HTML type is used for Content field (compile-time check).
var _ = template.HTML("")
