package api

import (
	"net/http"
	"path/filepath"
	"sync"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/store"
)

// API holds dependencies and state for the JSON API handlers.
type API struct {
	mu         sync.RWMutex
	site       *content.Site
	siteDir    string
	gitRepo    *gitops.Repo
	store      store.Store
	contentDir string
}

// Deps bundles the dependencies required to construct an API instance.
type Deps struct {
	Site    *content.Site
	SiteDir string
	GitRepo *gitops.Repo
	Store   store.Store
}

// New creates a new API from the given dependencies.
// The content directory is derived as siteDir/content.
func New(deps Deps) *API {
	return &API{
		site:       deps.Site,
		siteDir:    deps.SiteDir,
		gitRepo:    deps.GitRepo,
		store:      deps.Store,
		contentDir: filepath.Join(deps.SiteDir, "content"),
	}
}

// RegisterRoutes mounts all API endpoints on the given mux.
// The requireAuth function wraps handlers that need authentication.
func (a *API) RegisterRoutes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler) {
	// Content endpoints.
	mux.Handle("GET /api/content", requireAuth(http.HandlerFunc(a.listContent)))
	mux.Handle("POST /api/content", requireAuth(http.HandlerFunc(a.createContent)))
	mux.Handle("GET /api/content/{path...}", requireAuth(http.HandlerFunc(a.getContent)))
	mux.Handle("PUT /api/content/{path...}", requireAuth(http.HandlerFunc(a.updateContent)))
	mux.Handle("DELETE /api/content/{path...}", requireAuth(http.HandlerFunc(a.deleteContent)))

	// Media endpoints.
	mux.Handle("GET /api/media", requireAuth(http.HandlerFunc(a.listMedia)))
	mux.Handle("POST /api/media", requireAuth(http.HandlerFunc(a.uploadMedia)))
	mux.Handle("DELETE /api/media/{filename}", requireAuth(http.HandlerFunc(a.deleteMedia)))

	// Settings endpoints.
	mux.Handle("GET /api/settings", requireAuth(http.HandlerFunc(a.getSettings)))
	mux.Handle("PUT /api/settings", requireAuth(http.HandlerFunc(a.updateSettings)))

	// Submissions endpoints.
	mux.Handle("GET /api/submissions", requireAuth(http.HandlerFunc(a.listSubmissions)))
	mux.Handle("DELETE /api/submissions/{id}", requireAuth(http.HandlerFunc(a.deleteSubmission)))
}
