package theme

import (
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/content"
)

// PageData holds all data passed to a template during rendering.
type PageData struct {
	Site       SiteData
	Page       *content.Page
	Section    *content.Section
	Content    template.HTML
	Pagination *content.Pagination
}

// SiteData holds site-wide metadata used across all templates.
type SiteData struct {
	Title       string
	Domain      string
	Description string
	Menus       []config.MenuItem
}

// Theme manages template loading, inheritance, and rendering.
type Theme struct {
	dir       string
	siteData  SiteData
	templates map[string]*template.Template
	funcMap   template.FuncMap
}

// New creates a Theme by loading all templates from themeDir.
// It expects a base.html file that serves as the layout root.
// All other .html files are parsed as child templates that override
// blocks defined in base.html.
func New(themeDir string, siteData SiteData) (*Theme, error) {
	info, err := os.Stat(themeDir)
	if err != nil {
		return nil, fmt.Errorf("theme directory not found: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("theme path is not a directory: %s", themeDir)
	}

	t := &Theme{
		dir:       themeDir,
		siteData:  siteData,
		templates: make(map[string]*template.Template),
		funcMap:   defaultFuncMap(),
	}

	if err := t.loadTemplates(); err != nil {
		return nil, err
	}

	return t, nil
}

// Render executes the named template with the given data and writes
// the result to w. The templateName should be the filename without
// extension (e.g., "single", "list", "index").
func (t *Theme) Render(w io.Writer, templateName string, data PageData) error {
	tmpl, ok := t.templates[templateName]
	if !ok {
		return fmt.Errorf("template not found: %q", templateName)
	}

	return tmpl.Execute(w, data)
}

// Reload re-reads all template files from disk and rebuilds the
// template map. Used for dev-mode hot-reload.
func (t *Theme) Reload() error {
	t.templates = make(map[string]*template.Template)
	return t.loadTemplates()
}

// loadTemplates reads base.html, then clones it for each child
// template to implement template inheritance.
func (t *Theme) loadTemplates() error {
	basePath := filepath.Join(t.dir, "base.html")
	baseContent, err := os.ReadFile(basePath)
	if err != nil {
		return fmt.Errorf("failed to read base.html: %w", err)
	}

	base, err := template.New("base").Funcs(t.funcMap).Parse(string(baseContent))
	if err != nil {
		return fmt.Errorf("failed to parse base.html: %w", err)
	}

	// Find all .html files in the theme directory (top level only).
	entries, err := os.ReadDir(t.dir)
	if err != nil {
		return fmt.Errorf("failed to read theme directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".html") || name == "base.html" {
			continue
		}

		childPath := filepath.Join(t.dir, name)
		childContent, readErr := os.ReadFile(childPath)
		if readErr != nil {
			return fmt.Errorf("failed to read template %s: %w", name, readErr)
		}

		// Clone the base template so each child gets its own copy.
		clone, cloneErr := base.Clone()
		if cloneErr != nil {
			return fmt.Errorf("failed to clone base for %s: %w", name, cloneErr)
		}

		_, parseErr := clone.Parse(string(childContent))
		if parseErr != nil {
			return fmt.Errorf("failed to parse template %s: %w", name, parseErr)
		}

		key := strings.TrimSuffix(name, ".html")
		t.templates[key] = clone
	}

	return nil
}

// defaultFuncMap returns the template functions available in all templates.
func defaultFuncMap() template.FuncMap {
	return template.FuncMap{
		"safeHTML": func(s string) template.HTML {
			return template.HTML(s)
		},
		"formatDate": func(t time.Time) string {
			return t.Format("Jan 2, 2006")
		},
		"formatDateISO": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("2006-01-02")
		},
		"now": func() time.Time {
			return time.Now()
		},
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"join":  strings.Join,
		"hasExtra": func(page *content.Page, key string) bool {
			if page == nil {
				return false
			}
			_, ok := page.Extra[key]
			return ok
		},
		"getExtra": func(page *content.Page, key string) any {
			if page == nil {
				return nil
			}
			return page.Extra[key]
		},
	}
}
