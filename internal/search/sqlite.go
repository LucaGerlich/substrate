package search

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/lucagerlich/substrate/internal/content"
)

// SQLiteSearcher uses SQLite FTS5 for full-text search.
type SQLiteSearcher struct {
	db *sql.DB
}

// NewSQLite creates a Searcher backed by SQLite FTS5.
// The search_index virtual table must already exist (via migration 003).
func NewSQLite(db *sql.DB) *SQLiteSearcher {
	return &SQLiteSearcher{db: db}
}

// Index rebuilds the FTS5 index from all published pages.
func (s *SQLiteSearcher) Index(ctx context.Context, pages []*content.Page) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("search: begin tx: %w", err)
	}
	defer tx.Rollback()

	// Clear existing index.
	if _, err := tx.ExecContext(ctx, "DELETE FROM search_index"); err != nil {
		return fmt.Errorf("search: clear index: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx,
		"INSERT INTO search_index (slug, title, content, section, tags) VALUES (?, ?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("search: prepare insert: %w", err)
	}
	defer stmt.Close()

	for _, page := range pages {
		if page.Permalink == "/" {
			continue // Skip index page.
		}
		tags := strings.Join(page.Tags, " ")
		// Use raw markdown content (without HTML) for better search quality.
		plainContent := stripFrontmatter(page.Content)
		if _, err := stmt.ExecContext(ctx, page.Permalink, page.Title, plainContent, page.Section, tags); err != nil {
			return fmt.Errorf("search: index page %s: %w", page.Permalink, err)
		}
	}

	return tx.Commit()
}

// Search queries the FTS5 index and returns matching results.
func (s *SQLiteSearcher) Search(ctx context.Context, query string, limit int) ([]*Result, error) {
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}

	// Use FTS5 match syntax. Sanitize the query to prevent injection.
	sanitized := sanitizeQuery(query)
	if sanitized == "" {
		return nil, nil
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT slug, title, section, snippet(search_index, 2, '<mark>', '</mark>', '...', 32)
		 FROM search_index
		 WHERE search_index MATCH ?
		 ORDER BY rank
		 LIMIT ?`,
		sanitized, limit)
	if err != nil {
		return nil, fmt.Errorf("search: query: %w", err)
	}
	defer rows.Close()

	var results []*Result
	for rows.Next() {
		r := &Result{}
		if err := rows.Scan(&r.Permalink, &r.Title, &r.Section, &r.Snippet); err != nil {
			return nil, fmt.Errorf("search: scan result: %w", err)
		}
		r.Slug = r.Permalink // Use permalink as identifier.
		results = append(results, r)
	}

	return results, rows.Err()
}

// sanitizeQuery removes FTS5 special characters from user input.
func sanitizeQuery(q string) string {
	// Remove characters that have special meaning in FTS5.
	replacer := strings.NewReplacer(
		"\"", "",
		"*", "",
		"-", " ",
		"(", "",
		")", "",
		":", "",
		"^", "",
	)
	cleaned := replacer.Replace(q)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return ""
	}
	// Wrap each word in quotes for exact phrase matching per-word.
	words := strings.Fields(cleaned)
	for i, w := range words {
		words[i] = "\"" + w + "\""
	}
	return strings.Join(words, " ")
}

// stripFrontmatter removes YAML frontmatter (--- delimited) from markdown content.
func stripFrontmatter(content string) string {
	if !strings.HasPrefix(content, "---") {
		return content
	}
	end := strings.Index(content[3:], "---")
	if end == -1 {
		return content
	}
	return strings.TrimSpace(content[end+6:])
}
