package api

import (
	"net/http"
	"path/filepath"
	"sync"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/lucagerlich/substrate/internal/ratelimit"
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
// The apiLimiter (if non-nil) rate limits all API requests per IP.
func (a *API) RegisterRoutes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, apiLimiter *ratelimit.Limiter) {
	// wrap applies auth and optional rate limiting.
	wrap := func(h http.HandlerFunc) http.Handler {
		var handler http.Handler = h
		handler = requireAuth(handler)
		if apiLimiter != nil {
			handler = apiLimiter.Middleware()(handler)
		}
		return handler
	}

	// Content endpoints.
	mux.Handle("GET /api/content", wrap(a.listContent))
	mux.Handle("POST /api/content", wrap(a.createContent))
	mux.Handle("GET /api/content/{path...}", wrap(a.getContent))
	mux.Handle("PUT /api/content/{path...}", wrap(a.updateContent))
	mux.Handle("DELETE /api/content/{path...}", wrap(a.deleteContent))

	// Media endpoints.
	mux.Handle("GET /api/media", wrap(a.listMedia))
	mux.Handle("POST /api/media", wrap(a.uploadMedia))
	mux.Handle("DELETE /api/media/{filename}", wrap(a.deleteMedia))

	// Settings endpoints.
	mux.Handle("GET /api/settings", wrap(a.getSettings))
	mux.Handle("PUT /api/settings", wrap(a.updateSettings))

	// Submissions endpoints.
	mux.Handle("GET /api/submissions", wrap(a.listSubmissions))
	mux.Handle("DELETE /api/submissions/{id}", wrap(a.deleteSubmission))
}
