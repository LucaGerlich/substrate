package search

import (
	"context"
	"database/sql"
	"testing"

	"github.com/lucagerlich/substrate/internal/content"
	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	// Create the FTS5 table.
	_, err = db.Exec(`CREATE VIRTUAL TABLE search_index USING fts5(slug, title, content, section, tags)`)
	if err != nil {
		t.Fatalf("create fts5 table: %v", err)
	}
	return db
}

func TestSQLiteSearcher_IndexAndSearch(t *testing.T) {
	db := setupTestDB(t)
	searcher := NewSQLite(db)
	ctx := context.Background()

	pages := []*content.Page{
		{
			Title:     "Getting Started with Go",
			Permalink: "/posts/getting-started",
			Section:   "posts",
			Content:   "---\ntitle: Getting Started\n---\nGo is a statically typed language designed at Google.",
			Tags:      []string{"go", "tutorial"},
		},
		{
			Title:     "Advanced Concurrency",
			Permalink: "/posts/concurrency",
			Section:   "posts",
			Content:   "---\ntitle: Concurrency\n---\nGoroutines and channels are the building blocks of Go concurrency.",
			Tags:      []string{"go", "concurrency"},
		},
		{
			Title:     "Python for Data Science",
			Permalink: "/posts/python-data",
			Section:   "posts",
			Content:   "---\ntitle: Python\n---\nPython is great for data science and machine learning.",
			Tags:      []string{"python", "data"},
		},
	}

	if err := searcher.Index(ctx, pages); err != nil {
		t.Fatalf("Index() error: %v", err)
	}

	// Search for "Go".
	results, err := searcher.Search(ctx, "Go", 10)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("expected 2 results for 'Go', got %d", len(results))
	}

	// Search for "Python".
	results, err = searcher.Search(ctx, "Python", 10)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for 'Python', got %d", len(results))
	}
	if len(results) > 0 && results[0].Permalink != "/posts/python-data" {
		t.Errorf("expected permalink /posts/python-data, got %s", results[0].Permalink)
	}

	// Empty query.
	results, err = searcher.Search(ctx, "", 10)
	if err != nil {
		t.Fatalf("Search('') error: %v", err)
	}
	if results != nil {
		t.Errorf("expected nil results for empty query, got %d", len(results))
	}
}

func TestSQLiteSearcher_ReindexClears(t *testing.T) {
	db := setupTestDB(t)
	searcher := NewSQLite(db)
	ctx := context.Background()

	pages := []*content.Page{
		{Title: "First Post", Permalink: "/first", Content: "Hello world"},
	}
	if err := searcher.Index(ctx, pages); err != nil {
		t.Fatalf("first Index() error: %v", err)
	}

	// Re-index with different pages.
	pages = []*content.Page{
		{Title: "Second Post", Permalink: "/second", Content: "Goodbye world"},
	}
	if err := searcher.Index(ctx, pages); err != nil {
		t.Fatalf("second Index() error: %v", err)
	}

	// "First" should no longer match.
	results, err := searcher.Search(ctx, "Hello", 10)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results after re-index, got %d", len(results))
	}

	// "Second" should match.
	results, err = searcher.Search(ctx, "Goodbye", 10)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for 'Goodbye', got %d", len(results))
	}
}

func TestSanitizeQuery(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"hello world", `"hello" "world"`},
		{"Go*", `"Go"`},
		{`"injection"`, `"injection"`},
		{"", ""},
		{"  ", ""},
		{"a-b", `"a" "b"`},
	}

	for _, tt := range tests {
		got := sanitizeQuery(tt.input)
		if got != tt.want {
			t.Errorf("sanitizeQuery(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
