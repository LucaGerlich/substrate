package search

import (
	"context"

	"github.com/lucagerlich/substrate/internal/content"
)

// Result represents a single search hit.
type Result struct {
	Title     string
	Slug      string
	Section   string
	Permalink string
	Snippet   string
}

// Searcher indexes pages and queries them.
type Searcher interface {
	// Index rebuilds the search index from the given pages.
	Index(ctx context.Context, pages []*content.Page) error
	// Search returns results matching the query, up to limit.
	Search(ctx context.Context, query string, limit int) ([]*Result, error)
}
