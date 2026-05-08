# Substrate

Single Go binary CMS. Markdown content in git, pluggable DB (SQLite default, Postgres opt-in), embedded admin UI with TipTap editor. Agent-native architecture planned for Phase 3.

## Build & Test

```bash
make build              # builds editor + Go binary → bin/substrate
make test               # go test ./... -v -race -count=1
make test-integration   # runs integration tests (build tag: integration)
make editor-build       # npm ci && npm run build in editor/
make lint               # go vet ./...
make fmt                # gofmt -w -s .
```

Binary output: `bin/substrate` (~39MB, includes embedded SQLite + editor assets + certmagic).

## CLI Commands

```bash
substrate init [dir]                    # scaffold site: dirs, site.toml, defaults, git init
substrate up [dir]                      # start HTTP server with all features
substrate version                       # print version info
substrate import wordpress <file> [dir] # import from WordPress WXR export
substrate backup [dir]                  # create tar.gz backup
substrate backup restore <file> [dir]   # restore from backup
```

## Architecture

```
cmd/substrate/        CLI (cobra): init, up, version, import, backup
internal/
  config/             TOML config → Config struct. Load(), Validate(), ApplyDefaults(), ApplyEnvOverrides()
                      Supports: SiteConfig, ServerConfig, DatabaseConfig, TLSConfig, BackupConfig,
                      EmailConfig, WebhookEndpoint, MenuItem, Redirect
  logging/            slog setup. Setup(dev bool) — call FIRST in startup
  store/              Store interface: Migrate, Ping, Close, GetSetting, SetSetting, ListSettings, DB()
                      Implementations: sqlite.go (WAL mode), postgres.go (pgx/stdlib)
                      Migration runner: RunMigrations(ctx, db, fs, subdir, placeholder)
  content/            Parse(source, filePath) → *Page. Load(contentDir) → *Site
                      Page: Title, Slug, Section, Permalink, Content, HTML, Date, PublishAt, Draft, Tags, Extra
                      Section: Name, Pages, Config (from _section.yaml)
                      Paginate(pages, pageNum, perPage, baseURL) → Pagination
  gitops/             Init, Open, InitOrOpen → *Repo. CommitAll(msg), IsClean()
  theme/              New(themeDir, SiteData) → *Theme. Render(w, name, PageData). Reload()
                      Template inheritance: base.html cloned per child template
                      SiteData includes Menus (from config), passed to all templates
                      Template funcs: safeHTML, formatDate, formatDateISO, now, upper, lower, join, hasExtra, getExtra
  devwatch/           New(themeDir, contentDir, Callbacks). Watches .html/.css/.md with 100ms debounce
  server/             New(Deps) → *Server. Handler() wraps mux in middleware. ListenAndServe(ctx)
                      All deps are nil-guarded (backward-compatible with tests)
                      Middleware chain: securityHeaders → logging → recovery → sessionLoadAndSave → csrf → mux
  csrf/               Double-submit cookie CSRF protection. Protect(Config) middleware.
                      Scoped to /admin/* and /api/* paths. TokenFromContext(ctx) for templates.
  ratelimit/          Per-IP token bucket rate limiter. New(rate, burst) → *Limiter.
                      Middleware() wraps handlers. Background cleanup of stale entries.
  auth/               AuthStore (users with roles), SessionStore (scs.Store impl)
                      RequireAuth middleware, RequireRole(role) middleware
                      User roles: "admin" (full access), "editor" (content only)
                      HashPassword/CheckPassword (bcrypt cost 12). SetupInitialUser for first-run
                      Password reset: CreatePasswordReset, ValidateResetToken, MarkResetUsed, UpdatePassword
                      StartSessionCleanup(ctx, store, interval) background goroutine
  admin/              HTMX admin panel. Login, setup, forgot/reset password, dashboard, content list,
                      media, submissions, users (admin-only), settings (admin-only)
                      Templates embedded via //go:embed all:templates
  api/                JSON REST API. Content CRUD, media upload (with thumbnails), settings, submissions
                      All routes require auth + optional rate limiting. sync.RWMutex for thread-safe reload
  forms/              ParseSchema(page) from Extra["form"]. FormStore for submissions DB
                      Handler with honeypot spam protection. Rate limited via server routing.
  email/              Sender interface. SMTPSender (TLS + STARTTLS), NoopSender.
                      Configured via [email] in site.toml. SUBSTRATE_EMAIL_PASSWORD env override.
  webhook/            Event dispatcher. Fires POST JSON to configured endpoints.
                      Fire-and-forget with per-event-type filtering.
  search/             Searcher interface. SQLiteSearcher (FTS5), PostgresSearcher (tsvector).
                      Index rebuilt on content load. GET /search?q= with results template.
  importer/           WordPress WXR parser. ParseWXR(reader) → []*WXRItem.
                      HTML-to-Markdown converter. ItemToMarkdown(item) → (path, content).
  backup/             Create(siteDir, output) → tar.gz. Restore(backup, target).
                      Includes: site.toml, site.db, content/, media/, theme/. Excludes: .git/, .certs/
  editorfs/           Assets() → fs.FS. Embedded TipTap React editor build
editor/               Vite + React + TypeScript. TipTap with Markdown serialization
migrations/           Embedded SQL per dialect: sqlite/*.sql, postgres/*.sql
defaults/             Embedded starter theme + content
```

## Key Patterns

- **Store.DB() escape hatch**: New tables (users, sessions, submissions, password_resets, search_index) use `store.DB()` for direct SQL. The Store interface stays thin.
- **Migration sequence**: One linear sequence per dialect. Currently: 001_init, 002_auth_and_submissions, 003_search, 004_roles_and_resets.
- **Content loading**: `content.Load(dir)` returns `*Site` with globally date-sorted Pages. API uses `sync.RWMutex` to reload safely. Devwatch triggers reload on .md changes.
- **Template inheritance**: `base.html` is cloned per child template. `{{block "name" .}}` (dot required!). Template names = filename without .html.
- **Auth flow**: Session stores username via `sm.Put(ctx, "user_id", username)`. `RequireAuth` checks this. `RequireRole` additionally verifies user.Role. Redirects for admin, 401/403 JSON for API.
- **Nil-guard pattern**: Server accepts all deps as nil — routes simply don't register. Existing tests continue working when new features are added.
- **CSRF protection**: Double-submit cookie on /admin/* and /api/*. Templates use `{{.CSRFToken}}` in hidden fields. HTMX reads `_csrf` cookie for `X-CSRF-Token` header.
- **Rate limiting**: Per-IP token buckets with `golang.org/x/time/rate`. Three instances: login (1/s burst 5), API (10/s burst 20), forms (1/s burst 3).
- **Scheduled publishing**: Pages with `publish_at: 2025-06-01` in frontmatter are filtered from Load() until that date passes.

## Configuration (site.toml)

```toml
format_version = 1

[site]
title = "My Site"
domain = "example.com"
description = "A Substrate site"

[server]
port = 8080
host = "0.0.0.0"
dev = true

[database]
driver = "sqlite"   # "sqlite" or "postgres"
# dsn = "postgres://user:pass@host/db"

[tls]
mode = "off"         # "off", "manual", or "auto"
# email = "admin@example.com"   # required for auto
# staging = false               # use Let's Encrypt staging
# cert_file = "/path/to/cert"   # required for manual
# key_file = "/path/to/key"     # required for manual

[email]
# host = "smtp.example.com"
# port = 587
# username = "user"
# password = "pass"     # prefer SUBSTRATE_EMAIL_PASSWORD env var
# from = "noreply@example.com"
# tls = false

[[menu]]
label = "Blog"
url = "/posts"
weight = 1

[[menu]]
label = "About"
url = "/about"
weight = 2

[[redirect]]
from = "/old-path"
to = "/new-path"
status = 301

# [[webhook]]
# url = "https://hooks.example.com/substrate"
# events = ["form_submission", "new_comment"]
```

### Environment Variable Overrides

```
SUBSTRATE_SITE_TITLE, SUBSTRATE_SITE_DOMAIN, SUBSTRATE_SITE_DESCRIPTION
SUBSTRATE_SERVER_PORT, SUBSTRATE_SERVER_HOST
SUBSTRATE_DATABASE_DRIVER, SUBSTRATE_DATABASE_DSN
SUBSTRATE_TLS_MODE, SUBSTRATE_TLS_EMAIL
SUBSTRATE_EMAIL_PASSWORD
```

Precedence: File → ApplyDefaults → ApplyEnvOverrides → CLI flags → Validate.

## Conventions

- Go: tabs, exported = PascalCase, unexported = camelCase
- TypeScript: 2-space indent, strict mode
- Tests: TDD (write test first), real SQLite (no mocks), `t.TempDir()` for isolation
- Commits: conventional (`feat:`, `fix:`, `test:`, `chore:`). No Co-Authored-By lines.
- Config: `format_version = 1` in site.toml. Validate on load, warn on future versions.
- Logging: `slog.Info/Error/Debug` everywhere. Never `fmt.Printf` or `log.Println` for operational output.
- Errors: wrap with context (`fmt.Errorf("failed to X: %w", err)`)

## Database

SQLite (default): WAL mode, foreign keys, 5s busy timeout, normal sync.
Postgres: pgx/v5/stdlib, `$1` placeholders instead of `?`.

Tables: `settings`, `users` (with role), `sessions`, `submissions`, `password_resets`, `search_index` (FTS5), `_migrations`.

## Routes

### Public
```
GET  /                     Homepage
GET  /{path}               Content pages and section lists (paginated)
GET  /static/*             Theme static files
GET  /media/*              Uploaded media files
GET  /favicon.ico          Favicon
GET  /feed.xml             RSS 2.0 feed (latest 20 pages)
GET  /sitemap.xml          XML sitemap (all published pages)
GET  /robots.txt           Auto-generated robots.txt with sitemap ref
GET  /search?q=            Full-text search results
GET  /healthz              Health check JSON (status, version, uptime, db)
POST /forms/{formID}       Form submission (honeypot + rate limited)
```

### Admin (auth required)
```
GET/POST  /admin/login             Login
GET/POST  /admin/setup             First-run setup
GET/POST  /admin/forgot-password   Password reset request
GET/POST  /admin/reset-password    Password reset (with token)
POST      /admin/logout            Logout
GET       /admin/                  Dashboard
GET       /admin/content           Content list
GET       /admin/media             Media gallery
GET       /admin/submissions       Form submissions
GET       /admin/users             User management (admin only)
POST      /admin/users             Create user (admin only)
DELETE    /admin/users/{id}        Delete user (admin only)
GET       /admin/settings          Site settings (admin only)
POST      /admin/settings          Update settings (admin only)
GET       /admin/editor/*          TipTap editor SPA
```

### API (auth + rate limited)
```
GET    /api/content              List all pages
POST   /api/content              Create page
GET    /api/content/{path}       Get page (frontmatter + markdown)
PUT    /api/content/{path}       Update page
DELETE /api/content/{path}       Delete page
GET    /api/media                List media files
POST   /api/media                Upload file (10MB max, thumbnails generated)
DELETE /api/media/{filename}     Delete media file
GET    /api/settings             Get all settings
PUT    /api/settings             Update settings
GET    /api/submissions          List form submissions
DELETE /api/submissions/{id}     Delete submission
```

## Security

- **CSRF**: Double-submit cookie on all /admin/ and /api/ state-changing requests
- **Rate limiting**: Per-IP token buckets on login (1/s), API (10/s), forms (1/s)
- **Passwords**: bcrypt with cost factor 12, 8-char minimum
- **Sessions**: HttpOnly + Secure (prod) + SameSite=Strict cookies, 24h lifetime, background cleanup
- **Roles**: admin (full access) and editor (content/media only)
- **Headers**: X-Content-Type-Options: nosniff, X-Frame-Options: DENY, Referrer-Policy, CSP, Permissions-Policy, HSTS (when TLS enabled)
- **Spam**: Honeypot field on public forms
- **Media**: 10MB upload limit, path traversal protection, content-hashed filenames
- **SQL injection**: All queries use parameterized placeholders
- **XSS**: html/template auto-escapes; only template.HTML bypasses escaping
- **Panic recovery**: Middleware catches panics, logs stack trace, returns 500

## Content Features

- **Frontmatter**: title, slug, description, layout, date, publish_at, draft, tags, plus arbitrary Extra fields
- **Scheduled publishing**: `publish_at: 2025-06-01` hides page until that date
- **Section config**: `_section.yaml` in content directories (layout_default, per_page, sort_by)
- **Pagination**: Section lists paginated with ?page= param, prev/next navigation
- **Full-text search**: SQLite FTS5, rebuilt on content load, GET /search?q=
- **RSS feed**: /feed.xml with latest 20 pages
- **XML sitemap**: /sitemap.xml with all published pages
- **SEO meta tags**: og:title, og:description, og:image, canonical URL in default theme
- **Image thumbnails**: 300px and 600px variants generated on upload

## What's Next

### Phase 2.8 — Blogger Tier
Built-in comments, related posts, reading time, table of contents, excerpts, responsive images, HTML sitemap, dark mode, code copy button, autosave in editor, revision history.

### Phase 2.9 — Small Business Tier
Contact form email notifications, media gallery admin, custom 404 page, default OG image, analytics integration, structured data (JSON-LD), social sharing links, print stylesheet.

### Phase 3 — Agent Layer
MCP server, skills directory, chat pane in admin, model adapters for Anthropic/OpenAI/Ollama.
