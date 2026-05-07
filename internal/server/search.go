package server

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/theme"
)

// handleSearch processes GET /search?q= requests.
// It queries the Searcher and renders results using the "search" template.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	data := theme.PageData{
		Site: s.siteData(),
	}

	if query != "" {
		// Store the query in a pseudo-page so templates can display it.
		data.Page = &content.Page{Title: query}

		results, err := s.searcher.Search(r.Context(), query, 20)
		if err != nil {
			slog.Error("search query failed", "query", query, "err", err)
			// Render empty results on error rather than 500.
			results = nil
		}

		// Convert results to a Section for template rendering.
		pages := make([]*content.Page, 0, len(results))
		for _, res := range results {
			pages = append(pages, &content.Page{
				Title:       res.Title,
				Permalink:   res.Permalink,
				Section:     res.Section,
				Description: res.Snippet,
			})
		}
		data.Section = &content.Section{
			Name:  "Search Results",
			Pages: pages,
		}
	}

	if err := s.theme.Render(w, "search", data); err != nil {
		slog.Error("failed to render search", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}
