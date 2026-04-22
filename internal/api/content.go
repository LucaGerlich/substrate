package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucagerlich/substrate/internal/content"
	"gopkg.in/yaml.v3"
)

// pageMetadata is the JSON shape returned by listContent (no body/HTML).
type pageMetadata struct {
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Section   string `json:"section"`
	Date      string `json:"date"`
	Permalink string `json:"permalink"`
	Draft     bool   `json:"draft"`
}

// pageDetail is the JSON shape returned by getContent.
type pageDetail struct {
	Frontmatter map[string]any `json:"frontmatter"`
	Content     string         `json:"content"`
}

// contentPayload is the JSON body accepted by createContent / updateContent.
type contentPayload struct {
	Path        string         `json:"path"`
	Frontmatter map[string]any `json:"frontmatter"`
	Content     string         `json:"content"`
}

// listContent returns metadata for every page in the site.
func (a *API) listContent(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	pages := a.site.Pages
	a.mu.RUnlock()

	items := make([]pageMetadata, 0, len(pages))
	for _, p := range pages {
		items = append(items, pageMetadata{
			Title:     p.Title,
			Slug:      p.Slug,
			Section:   p.Section,
			Date:      formatDate(p.Date),
			Permalink: p.Permalink,
			Draft:     p.Draft,
		})
	}

	jsonResponse(w, http.StatusOK, items)
}

// getContent returns frontmatter and raw markdown for a single page.
func (a *API) getContent(w http.ResponseWriter, r *http.Request) {
	pagePath := r.PathValue("path")

	a.mu.RLock()
	page := a.findPage(pagePath)
	a.mu.RUnlock()

	if page == nil {
		jsonError(w, http.StatusNotFound, "page not found")
		return
	}

	// Read raw markdown from disk.
	absPath := filepath.Join(a.contentDir, page.FilePath)
	raw, err := os.ReadFile(absPath)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to read file")
		return
	}

	fm, body := splitFrontmatterAndBody(string(raw))

	jsonResponse(w, http.StatusOK, pageDetail{
		Frontmatter: fm,
		Content:     body,
	})
}

// updateContent writes frontmatter + body to an existing page's .md file.
func (a *API) updateContent(w http.ResponseWriter, r *http.Request) {
	pagePath := r.PathValue("path")

	var payload contentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	page := a.findPage(pagePath)
	if page == nil {
		jsonError(w, http.StatusNotFound, "page not found")
		return
	}

	absPath := filepath.Join(a.contentDir, page.FilePath)
	fileContent := serializePage(payload.Frontmatter, payload.Content)

	if err := os.WriteFile(absPath, []byte(fileContent), 0o644); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to write file")
		return
	}

	title, _ := payload.Frontmatter["title"].(string)
	if err := a.gitRepo.CommitAll("edit: " + title); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit changes")
		return
	}

	if err := a.reloadSite(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to reload site")
		return
	}

	updatedPage := a.findPage(pagePath)
	if updatedPage == nil {
		jsonError(w, http.StatusInternalServerError, "page not found after reload")
		return
	}

	jsonResponse(w, http.StatusOK, pageMetadata{
		Title:     updatedPage.Title,
		Slug:      updatedPage.Slug,
		Section:   updatedPage.Section,
		Date:      formatDate(updatedPage.Date),
		Permalink: updatedPage.Permalink,
		Draft:     updatedPage.Draft,
	})
}

// createContent creates a new .md file and commits it.
func (a *API) createContent(w http.ResponseWriter, r *http.Request) {
	var payload contentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if payload.Path == "" {
		jsonError(w, http.StatusBadRequest, "path is required")
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	filePath := payload.Path + ".md"
	absPath := filepath.Join(a.contentDir, filePath)

	// Create parent directories if needed.
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to create directories")
		return
	}

	fileContent := serializePage(payload.Frontmatter, payload.Content)

	if err := os.WriteFile(absPath, []byte(fileContent), 0o644); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to write file")
		return
	}

	title, _ := payload.Frontmatter["title"].(string)
	if err := a.gitRepo.CommitAll("create: " + title); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit changes")
		return
	}

	if err := a.reloadSite(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to reload site")
		return
	}

	// Find the newly created page by its file path.
	pagePath := strings.TrimSuffix(filePath, ".md")
	newPage := a.findPage(pagePath)
	if newPage == nil {
		jsonError(w, http.StatusInternalServerError, "page not found after creation")
		return
	}

	jsonResponse(w, http.StatusCreated, pageMetadata{
		Title:     newPage.Title,
		Slug:      newPage.Slug,
		Section:   newPage.Section,
		Date:      formatDate(newPage.Date),
		Permalink: newPage.Permalink,
		Draft:     newPage.Draft,
	})
}

// deleteContent removes a page's .md file and commits the deletion.
func (a *API) deleteContent(w http.ResponseWriter, r *http.Request) {
	pagePath := r.PathValue("path")

	a.mu.Lock()
	defer a.mu.Unlock()

	page := a.findPage(pagePath)
	if page == nil {
		jsonError(w, http.StatusNotFound, "page not found")
		return
	}

	absPath := filepath.Join(a.contentDir, page.FilePath)
	if err := os.Remove(absPath); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete file")
		return
	}

	if err := a.gitRepo.CommitAll("delete: " + page.Title); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit changes")
		return
	}

	if err := a.reloadSite(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to reload site")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// findPage looks up a page by path (e.g. "posts/hello-world" matches FilePath "posts/hello-world.md").
// Caller must hold at least a read lock on a.mu.
func (a *API) findPage(pagePath string) *content.Page {
	target := pagePath + ".md"
	for _, p := range a.site.Pages {
		if p.FilePath == target {
			return p
		}
	}
	return nil
}

// reloadSite re-parses the content directory and updates a.site.
// Caller must hold the write lock on a.mu.
func (a *API) reloadSite() error {
	site, err := content.Load(a.contentDir)
	if err != nil {
		return fmt.Errorf("api: reload site: %w", err)
	}
	a.site = site
	return nil
}

// serializePage builds a frontmatter + body string for writing to a .md file.
func serializePage(frontmatter map[string]any, body string) string {
	yamlBytes, err := yaml.Marshal(frontmatter)
	if err != nil {
		// Fallback: write body only if frontmatter can't be serialized.
		return body
	}

	var b strings.Builder
	b.WriteString("---\n")
	b.Write(yamlBytes)
	b.WriteString("---\n\n")
	b.WriteString(body)
	b.WriteString("\n")
	return b.String()
}

// splitFrontmatterAndBody extracts frontmatter (as a map) and the markdown body
// from a raw .md file string that uses "---" delimiters.
func splitFrontmatterAndBody(raw string) (map[string]any, string) {
	fm := make(map[string]any)

	if !strings.HasPrefix(raw, "---\n") {
		return fm, raw
	}

	// Find the closing "---".
	rest := raw[4:] // skip opening "---\n"
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return fm, raw
	}

	yamlStr := rest[:idx]
	body := strings.TrimPrefix(rest[idx+4:], "\n")

	if err := yaml.Unmarshal([]byte(yamlStr), &fm); err != nil {
		return make(map[string]any), raw
	}

	return fm, body
}

// formatDate returns a "2006-01-02" string, or empty string for zero time.
func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}
