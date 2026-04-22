package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helper: write a file inside a temp directory.
func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

// helper: returns a minimal base.html template.
func minimalBase() string {
	return `<!DOCTYPE html>
<html>
<head><title>{{block "title" .}}{{.Site.Title}}{{end}}</title></head>
<body>{{block "content" .}}default{{end}}</body>
</html>`
}

// helper: returns a SiteData fixture.
func testSiteData() SiteData {
	return SiteData{
		Title:       "Test Site",
		Domain:      "example.com",
		Description: "A test site",
	}
}

func TestNew_LoadsTemplates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "content"}}<p>single</p>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)
	assert.NotNil(t, th)
	assert.Contains(t, th.templates, "single")
}

func TestNew_MissingBaseTemplate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "single.html", `{{define "content"}}<p>single</p>{{end}}`)

	_, err := New(dir, testSiteData())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "base.html")
}

func TestNew_MissingThemeDir(t *testing.T) {
	_, err := New("/nonexistent/theme/dir", testSiteData())
	require.Error(t, err)
}

func TestRender_SinglePage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "title"}}{{.Page.Title}} — {{.Site.Title}}{{end}}
{{define "content"}}<article><h1>{{.Page.Title}}</h1><div>{{.Content}}</div></article>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	page := &content.Page{
		Title: "Hello World",
		Date:  time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
	}
	data := PageData{
		Site:    testSiteData(),
		Page:    page,
		Content: "<p>Body content</p>",
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "single", data)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Hello World")
	assert.Contains(t, output, "<p>Body content</p>")
	assert.Contains(t, output, "Hello World — Test Site")
}

func TestRender_ListPage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "list.html", `{{define "title"}}{{.Section.Name}} — {{.Site.Title}}{{end}}
{{define "content"}}<h1>{{.Section.Name}}</h1><ul>{{range .Section.Pages}}<li><a href="{{.Permalink}}">{{.Title}}</a></li>{{end}}</ul>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	section := &content.Section{
		Name: "Posts",
		Pages: []*content.Page{
			{Title: "First Post", Permalink: "/posts/first"},
			{Title: "Second Post", Permalink: "/posts/second"},
		},
	}
	data := PageData{
		Site:    testSiteData(),
		Section: section,
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "list", data)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Posts")
	assert.Contains(t, output, "/posts/first")
	assert.Contains(t, output, "First Post")
	assert.Contains(t, output, "Second Post")
}

func TestRender_IndexPage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "index.html", `{{define "content"}}<h1>{{.Site.Title}}</h1><p>{{.Site.Description}}</p>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	data := PageData{
		Site: testSiteData(),
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "index", data)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Test Site")
	assert.Contains(t, output, "A test site")
}

func TestRender_UnknownTemplate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	var buf bytes.Buffer
	err = th.Render(&buf, "nonexistent", PageData{Site: testSiteData()})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonexistent")
}

func TestRender_TemplateInheritance(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "content"}}<p>child-override</p>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	var buf bytes.Buffer
	err = th.Render(&buf, "single", PageData{Site: testSiteData()})
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "child-override")
	assert.NotContains(t, output, "default")
}

func TestRender_SafeHTML(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "content"}}{{.Content}}{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	data := PageData{
		Site:    testSiteData(),
		Content: "<h1>Bold Title</h1>",
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "single", data)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "<h1>Bold Title</h1>")
	assert.NotContains(t, output, "&lt;h1&gt;")
}

func TestRender_FuncMap(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", `{{block "content" .}}{{end}}`)
	writeFile(t, dir, "funcs.html", `{{define "content"}}date:{{formatDate .Page.Date}} upper:{{upper "hello"}} lower:{{lower "WORLD"}}{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	page := &content.Page{
		Date: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
	}
	data := PageData{
		Site: testSiteData(),
		Page: page,
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "funcs", data)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "date:Mar 15, 2024")
	assert.Contains(t, output, "upper:HELLO")
	assert.Contains(t, output, "lower:world")
}

func TestReload_UpdatedTemplate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "content"}}<p>version-one</p>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	// Render version one.
	var buf bytes.Buffer
	err = th.Render(&buf, "single", PageData{Site: testSiteData()})
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "version-one")

	// Update the template file.
	writeFile(t, dir, "single.html", `{{define "content"}}<p>version-two</p>{{end}}`)

	// Reload.
	err = th.Reload()
	require.NoError(t, err)

	// Render version two.
	buf.Reset()
	err = th.Render(&buf, "single", PageData{Site: testSiteData()})
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "version-two")
	assert.NotContains(t, output, "version-one")
}

func TestNew_LoadsMultipleTemplates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "single.html", `{{define "content"}}<p>single</p>{{end}}`)
	writeFile(t, dir, "list.html", `{{define "content"}}<p>list</p>{{end}}`)
	writeFile(t, dir, "index.html", `{{define "content"}}<p>index</p>{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	assert.Contains(t, th.templates, "single")
	assert.Contains(t, th.templates, "list")
	assert.Contains(t, th.templates, "index")
	// base.html should NOT be registered as a standalone template.
	assert.NotContains(t, th.templates, "base")
}

func TestRender_JoinFunc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", `{{block "content" .}}{{end}}`)
	writeFile(t, dir, "tags.html", `{{define "content"}}{{join .Page.Tags ", "}}{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	page := &content.Page{
		Tags: []string{"go", "web", "tdd"},
	}
	data := PageData{
		Site: testSiteData(),
		Page: page,
	}

	var buf bytes.Buffer
	err = th.Render(&buf, "tags", data)
	require.NoError(t, err)

	assert.Contains(t, buf.String(), "go, web, tdd")
}

func TestRender_SafeHTMLFunc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", `{{block "content" .}}{{end}}`)
	writeFile(t, dir, "safe.html", `{{define "content"}}{{safeHTML "<strong>bold</strong>"}}{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	var buf bytes.Buffer
	err = th.Render(&buf, "safe", PageData{Site: testSiteData()})
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "<strong>bold</strong>")
	assert.NotContains(t, output, "&lt;strong&gt;")
}

func TestNew_IgnoresNonHTMLFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", minimalBase())
	writeFile(t, dir, "readme.txt", "not a template")
	writeFile(t, dir, "static/style.css", "body{}")

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	// No templates besides base should exist (no .html files other than base).
	assert.Empty(t, th.templates)
}

func TestRender_NowFunc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "base.html", `{{block "content" .}}{{end}}`)
	writeFile(t, dir, "now.html", `{{define "content"}}year:{{(now).Year}}{{end}}`)

	th, err := New(dir, testSiteData())
	require.NoError(t, err)

	var buf bytes.Buffer
	err = th.Render(&buf, "now", PageData{Site: testSiteData()})
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "year:")
	// The year should be current (at least 2024+).
	assert.True(t, strings.Contains(output, "2026") || strings.Contains(output, "2025") || strings.Contains(output, "2024"),
		"expected current year in output: %s", output)
}
