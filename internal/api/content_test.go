package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestAPI creates a temporary site directory with git, content files,
// a real SQLite store, and returns a fully wired API plus cleanup function.
func setupTestAPI(t *testing.T) (*API, *http.ServeMux, string) {
	t.Helper()

	tmpDir := t.TempDir()

	// Create content directory with sample files.
	contentDir := filepath.Join(tmpDir, "content")
	require.NoError(t, os.MkdirAll(filepath.Join(contentDir, "posts"), 0o755))

	hello := []byte("---\ntitle: Hello World\nslug: hello-world\ndate: 2024-01-15\ntags: [go, cms]\ndescription: A test post\n---\n\nThis is the body.\n")
	require.NoError(t, os.WriteFile(filepath.Join(contentDir, "posts", "hello-world.md"), hello, 0o644))

	about := []byte("---\ntitle: About\nslug: about\ndate: 2024-01-10\n---\n\nAbout page content.\n")
	require.NoError(t, os.WriteFile(filepath.Join(contentDir, "about.md"), about, 0o644))

	// Init git repo at tmpDir (site root).
	repo, err := gitops.Init(tmpDir)
	require.NoError(t, err)
	require.NoError(t, repo.CommitAll("init"))

	// Load content.
	site, err := content.Load(contentDir)
	require.NoError(t, err)

	// Create SQLite store.
	dbPath := filepath.Join(tmpDir, "substrate.db")
	st, err := store.New("sqlite", dbPath)
	require.NoError(t, err)
	require.NoError(t, st.Migrate(context.Background()))
	t.Cleanup(func() { st.Close() })

	api := New(Deps{
		Site:    site,
		SiteDir: tmpDir,
		GitRepo: repo,
		Store:   st,
	})

	mux := http.NewServeMux()
	// Register routes without auth middleware for testing.
	api.RegisterRoutes(mux, func(h http.Handler) http.Handler { return h }, nil)

	return api, mux, tmpDir
}

func TestListContent(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/content", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var pages []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &pages))
	assert.Len(t, pages, 2)

	// Verify metadata fields are present, content/HTML are not.
	for _, p := range pages {
		assert.Contains(t, p, "title")
		assert.Contains(t, p, "slug")
		assert.Contains(t, p, "permalink")
		assert.NotContains(t, p, "content")
		assert.NotContains(t, p, "html")
	}
}

func TestGetContent_Exists(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/content/posts/hello-world", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var result map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))

	fm, ok := result["frontmatter"].(map[string]any)
	require.True(t, ok, "expected frontmatter to be an object")
	assert.Equal(t, "Hello World", fm["title"])
	assert.Equal(t, "hello-world", fm["slug"])

	body, ok := result["content"].(string)
	require.True(t, ok)
	assert.Contains(t, body, "This is the body.")
}

func TestGetContent_NotFound(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/content/nonexistent", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)

	var result map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Contains(t, result, "error")
}

func TestUpdateContent(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	payload := map[string]any{
		"frontmatter": map[string]any{
			"title": "Hello Updated",
			"slug":  "hello-world",
			"date":  "2024-01-15",
			"tags":  []string{"go", "updated"},
		},
		"content": "Updated body content.",
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPut, "/api/content/posts/hello-world", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	// Verify file on disk was updated.
	raw, err := os.ReadFile(filepath.Join(tmpDir, "content", "posts", "hello-world.md"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "Hello Updated")
	assert.Contains(t, string(raw), "Updated body content.")

	// Verify git repo is clean (committed).
	repo, err := gitops.Open(tmpDir)
	require.NoError(t, err)
	clean, err := repo.IsClean()
	require.NoError(t, err)
	assert.True(t, clean)
}

func TestCreateContent(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	payload := map[string]any{
		"path": "posts/new-post",
		"frontmatter": map[string]any{
			"title": "New Post",
			"slug":  "new-post",
			"date":  "2024-02-01",
		},
		"content": "Brand new post body.",
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/content", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)

	// Verify file exists.
	_, err = os.Stat(filepath.Join(tmpDir, "content", "posts", "new-post.md"))
	assert.NoError(t, err)

	// Verify page appears in listing.
	listReq := httptest.NewRequest(http.MethodGet, "/api/content", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)

	var pages []map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &pages))
	assert.Len(t, pages, 3)
}

func TestCreateContent_NestedPath(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	payload := map[string]any{
		"path": "tutorials/go/getting-started",
		"frontmatter": map[string]any{
			"title": "Getting Started with Go",
			"slug":  "getting-started",
			"date":  "2024-03-01",
		},
		"content": "Nested path body.",
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/content", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)

	// Verify nested file exists.
	_, err = os.Stat(filepath.Join(tmpDir, "content", "tutorials", "go", "getting-started.md"))
	assert.NoError(t, err)
}

func TestDeleteContent(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/content/posts/hello-world", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)

	// Verify file is gone.
	_, err := os.Stat(filepath.Join(tmpDir, "content", "posts", "hello-world.md"))
	assert.True(t, os.IsNotExist(err))

	// Verify page is gone from listing.
	listReq := httptest.NewRequest(http.MethodGet, "/api/content", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)

	var pages []map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &pages))
	assert.Len(t, pages, 1)
}
