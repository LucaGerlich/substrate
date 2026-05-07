package server

import (
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/theme"
)

// siteData returns the site-wide metadata from the config.
func (s *Server) siteData() theme.SiteData {
	return theme.SiteData{
		Title:       s.cfg.Site.Title,
		Domain:      s.cfg.Site.Domain,
		Description: s.cfg.Site.Description,
		Menus:       s.cfg.SortedMenu(),
	}
}

// handleIndex renders the site index page.
// If an index.md exists (site.Index), it is rendered with the "index" template.
// Otherwise the "index" template is rendered with nil Page.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data := theme.PageData{
		Site: s.siteData(),
	}

	if s.site.Index != nil {
		data.Page = s.site.Index
		data.Content = template.HTML(s.site.Index.HTML)
	}

	if err := s.theme.Render(w, "index", data); err != nil {
		slog.ErrorContext(r.Context(), "failed to render index", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

// handleContent is the catch-all handler for content pages.
// It parses the path to determine whether the request is for:
//   - a two-segment path (/{section}/{slug}) -> section page
//   - a single-segment path (/{slug}) -> section list or top-level page
//
// Anything else returns 404.
func (s *Server) handleContent(w http.ResponseWriter, r *http.Request) {
	rawPath := r.PathValue("path")
	// Trim trailing slash for clean matching.
	rawPath = strings.TrimSuffix(rawPath, "/")

	parts := strings.Split(rawPath, "/")

	switch len(parts) {
	case 1:
		s.handlePageOrSection(w, r, parts[0])
	case 2:
		s.handlePage(w, r, parts[0], parts[1])
	default:
		s.handleNotFound(w, r)
	}
}

// handlePage serves a page addressed by /{section}/{slug}.
// It looks up the section and then finds the page by slug within it.
func (s *Server) handlePage(w http.ResponseWriter, r *http.Request, sectionName, slug string) {
	section, ok := s.site.Sections[sectionName]
	if !ok {
		s.handleNotFound(w, r)
		return
	}

	for _, page := range section.Pages {
		if page.Slug == slug {
			layout := page.Layout
			if layout == "" {
				layout = "single"
			}

			data := theme.PageData{
				Site:    s.siteData(),
				Page:    page,
				Section: section,
				Content: template.HTML(page.HTML),
			}

			if err := s.theme.Render(w, layout, data); err != nil {
				slog.ErrorContext(r.Context(), "failed to render page",
					"section", sectionName, "slug", slug, "err", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
			return
		}
	}

	s.handleNotFound(w, r)
}

// handlePageOrSection serves a single-segment URL: /{slug}.
// It first checks whether the slug matches a section name.
// If so, it renders the "list" template for that section.
// Otherwise, it looks for a top-level page (section == "") with that slug.
func (s *Server) handlePageOrSection(w http.ResponseWriter, r *http.Request, slug string) {
	// Check if slug is a section.
	if section, ok := s.site.Sections[slug]; ok {
		pageNum := 1
		if p := r.URL.Query().Get("page"); p != "" {
			if n, err := strconv.Atoi(p); err == nil && n > 0 {
				pageNum = n
			}
		}

		perPage := content.DefaultPerPage
		if section.Config.PerPage > 0 {
			perPage = section.Config.PerPage
		}
		pag := content.Paginate(section.Pages, pageNum, perPage, "/"+slug)

		data := theme.PageData{
			Site:       s.siteData(),
			Section:    &content.Section{Name: section.Name, Pages: pag.Pages},
			Pagination: &pag,
		}

		if err := s.theme.Render(w, "list", data); err != nil {
			slog.ErrorContext(r.Context(), "failed to render section list",
				"section", slug, "err", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}

	// Check for a top-level page (no section) with matching slug.
	for _, page := range s.site.Pages {
		if page.Section == "" && page.Slug == slug {
			layout := page.Layout
			if layout == "" {
				layout = "single"
			}

			data := theme.PageData{
				Site:    s.siteData(),
				Page:    page,
				Content: template.HTML(page.HTML),
			}

			if err := s.theme.Render(w, layout, data); err != nil {
				slog.ErrorContext(r.Context(), "failed to render top-level page",
					"slug", slug, "err", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
			return
		}
	}

	s.handleNotFound(w, r)
}

// handleFavicon serves the favicon from theme/static/favicon.ico.
// If the file does not exist, it returns 204 No Content to prevent 404 spam.
func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	faviconPath := filepath.Join(s.siteDir, "theme", "static", "favicon.ico")
	if _, err := os.Stat(faviconPath); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.ServeFile(w, r, faviconPath)
}

// handleNotFound writes a 404 response with a simple HTML page.
func (s *Server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>404 Not Found</title></head>
<body><h1>404 Not Found</h1><p>The requested page could not be found.</p></body>
</html>`))
}
