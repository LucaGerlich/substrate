# Architecture

## System Overview

Substrate is a single Go binary that serves a website from a directory of Markdown files. The binary contains everything: an HTTP server, a SQLite database, a Markdown renderer, an HTML template engine, a block editor, and an admin panel.

```
                            ┌─────────────────────────────────────────┐
                            │           substrate binary              │
                            │                                         │
     Browser ───────────────┤  ┌─────────┐  ┌──────────┐  ┌───────┐  │
     (public site)          │  │ Server  │──│ Content  │──│ Theme │  │
                            │  │ (mux)   │  │ (goldmark│  │(html/ │  │
     Browser ───────────────┤  │         │  │  parser) │  │template│  │
     (admin panel)          │  │         │  └──────────┘  └───────┘  │
                            │  │         │                           │
     Browser ───────────────┤  │         │──┌──────────┐  ┌───────┐  │
     (TipTap editor)        │  │         │  │   API    │──│ Store │  │
                            │  │         │  │  (JSON)  │  │(SQLite│  │
     curl / MCP client ─────┤  │         │  └──────────┘  │  or   │  │
     (JSON API)             │  │         │                │Postgres│ │
                            │  │         │──┌──────────┐  └───────┘  │
                            │  │         │  │  Admin   │             │
                            │  │         │  │ (HTMX)   │  ┌───────┐  │
                            │  │         │  └──────────┘  │ GitOps│  │
                            │  │         │                │(go-git│  │
                            │  │         │──┌──────────┐  └───────┘  │
                            │  │         │  │  Forms   │             │
                            │  └─────────┘  └──────────┘             │
                            └─────────────────────────────────────────┘
                                        │
                          ┌─────────────┼──────────────┐
                          ▼             ▼              ▼
                     site.toml      content/        site.db
                                    theme/
                                    media/
                                    .git/
```

## Package Dependency Graph

```
cmd/substrate (CLI)
    ├── internal/config
    ├── internal/logging
    ├── internal/store
    ├── internal/content
    ├── internal/gitops
    ├── internal/theme
    ├── internal/devwatch
    ├── internal/importer
    ├── internal/backup
    ├── internal/server
    │     ├── internal/auth
    │     ├── internal/admin
    │     │     └── internal/email
    │     ├── internal/api
    │     ├── internal/forms
    │     ├── internal/editorfs
    │     ├── internal/csrf
    │     ├── internal/ratelimit
    │     └── internal/search
    ├── internal/webhook
    ├── defaults
    └── migrations
```

No circular dependencies. Every package depends only on packages above it in the tree, plus stdlib and external dependencies.

## Data Flow

### Public Page Request

```
GET /posts/hello-world
    │
    ▼
Server.handleContent()
    │
    ├── Parse path → section="posts", slug="hello-world"
    │
    ├── Look up in Site.Sections["posts"] → find Page with Slug="hello-world"
    │
    ├── Create PageData{Site, Page, Content: template.HTML(page.HTML)}
    │
    ├── Theme.Render(w, page.Layout, pageData)
    │     │
    │     ├── Look up template "single" in templates map
    │     ├── Execute template with PageData
    │     └── Write HTML to ResponseWriter
    │
    └── Response: 200 OK + rendered HTML
```

### Content Edit via API

```
PUT /api/content/posts/hello-world
    {"frontmatter": {"title": "Updated"}, "content": "New body"}
    │
    ▼
Auth middleware: check session cookie → user authenticated
    │
    ▼
API.updateContent()
    │
    ├── Serialize frontmatter to YAML + body to Markdown
    ├── Write to content/posts/hello-world.md
    ├── GitRepo.CommitAll("edit: Updated")
    ├── content.Load(contentDir) → new *Site
    ├── Swap Site pointer (under write lock)
    └── Response: 200 OK + page metadata JSON
```

### Form Submission

```
POST /forms/contact
    name=John&email=john@example.com&message=Hello
    │
    ▼
forms.Handler()
    │
    ├── Find page with Extra["form"]["id"] == "contact"
    ├── ParseSchema → FormSchema with fields
    ├── Validate: required fields present, email format valid
    ├── FormStore.SaveSubmission() → INSERT into submissions table
    └── Response: 200 OK + thank-you HTML
```

## Database Layer

```
┌────────────────────────────────────────────────┐
│                Store Interface                  │
│  Migrate() Close() Ping()                      │
│  GetSetting() SetSetting() ListSettings()      │
│  DB() *sql.DB  ← escape hatch                 │
└──────────┬───────────────────┬─────────────────┘
           │                   │
    ┌──────▼──────┐    ┌──────▼──────┐
    │   SQLite    │    │  Postgres   │
    │  (default)  │    │  (opt-in)   │
    │  WAL mode   │    │  pgx/stdlib │
    │  no CGO     │    │             │
    └─────────────┘    └─────────────┘

Packages that need custom tables:
    auth/store.go      → users, sessions tables (via DB())
    forms/store.go     → submissions table (via DB())
    api/submissions.go → reads submissions table (via DB())
```

The Store interface is deliberately thin. It handles settings (key-value) and lifecycle (migrate, close, ping). Everything else goes through `DB() *sql.DB` — each package owns its own SQL.

## Migration System

```
migrations/
├── sqlite/
│   ├── 001_init.sql                    ← settings table
│   ├── 002_auth_and_submissions.sql    ← users, sessions, submissions
│   ├── 003_search.sql                  ← FTS5 search_index
│   └── 004_roles_and_resets.sql        ← user role column, password_resets table
└── postgres/
    ├── 001_init.sql
    ├── 002_auth_and_submissions.sql
    ├── 003_search.sql
    └── 004_roles_and_resets.sql

Applied migrations tracked in _migrations table.
Runner: read files from embed.FS, sort by name, skip applied, execute in transaction.
```

New migrations: add `005_*.sql` to both `sqlite/` and `postgres/`. The runner picks them up automatically.

## Authentication

```
Login flow:
    POST /admin/login (username + password)
        │
        ├── AuthStore.GetUserByUsername()
        ├── auth.CheckPassword(hash, input)  ← bcrypt cost 12
        ├── session.Put(ctx, "user_id", username)
        ├── session.RenewToken(ctx)  ← prevents session fixation
        └── Redirect to /admin/

Protected route:
    GET /admin/content
        │
        ├── RequireAuth middleware
        │     ├── session.GetString(ctx, "user_id")
        │     ├── If empty: redirect to /admin/login (or 401 for /api/*)
        │     └── If present: call next handler
        │
        └── Handler serves content

Role-based access:
    GET /admin/users
        │
        ├── RequireAuth middleware (checks session)
        ├── RequireRole("admin") middleware
        │     ├── AuthStore.GetUserByUsername(sessionUser)
        │     ├── If user.Role != "admin": 403 Forbidden
        │     └── If authorized: call next handler
        │
        └── Handler serves user management page

    Roles:
        "admin"  → full access (settings, users, all content)
        "editor" → content and media only

Password reset flow:
    GET /admin/forgot-password → form with email field
        │
        POST /admin/forgot-password (email)
        │
        ├── AuthStore.GetUserByEmail()
        ├── AuthStore.CreatePasswordReset() → generates token
        ├── Email.Send(token link) → SMTP or Noop sender
        └── Response: "Check your email"
        │
        GET /admin/reset-password?token=abc123
        │
        ├── AuthStore.ValidateResetToken(token)
        ├── If valid: show new password form
        ├── POST /admin/reset-password (token + new password)
        │     ├── AuthStore.ValidateResetToken(token)
        │     ├── AuthStore.UpdatePassword(userID, newHash)
        │     ├── AuthStore.MarkResetUsed(token)
        │     └── Redirect to /admin/login
        └── If invalid/expired: error page

Session storage:
    sessions table in SQLite/Postgres
    SessionStore implements scs.Store interface
    Cookie: HttpOnly, Secure (prod only), SameSite=Lax
    Lifetime: 24 hours

Session cleanup:
    auth.StartSessionCleanup(ctx, store, interval)
    Background goroutine purges expired sessions every 15 minutes
    Stops when context is cancelled (graceful shutdown)
```

## Admin UI Architecture

The admin is split into two rendering approaches:

```
HTMX (server-rendered):          TipTap (client-rendered SPA):
┌─────────────────────┐          ┌─────────────────────┐
│ Login               │          │ /admin/editor/*      │
│ Setup               │          │                     │
│ Dashboard           │          │ React + TipTap      │
│ Content list        │   ────►  │ Markdown ↔ blocks   │
│ Media list          │  "Edit"  │ Image upload        │
│ Submissions         │          │ Save → PUT /api/... │
│ Settings            │          │                     │
│                     │          │ Embedded via         │
│ Go templates        │          │ //go:embed           │
│ + HTMX 2.0          │          │                     │
└─────────────────────┘          └─────────────────────┘
```

List views, forms, and navigation use HTMX (server-rendered HTML, minimal JS). The content editor uses a React SPA with TipTap for block editing with Markdown serialization. The SPA is pre-built and embedded in the Go binary — no Node.js at runtime.

## Content Pipeline

```
                    ┌──────────┐
                    │ .md file │
                    │ on disk  │
                    └────┬─────┘
                         │
                    Parse (goldmark)
                         │
              ┌──────────┼──────────┐
              │          │          │
         Frontmatter   Body     Rendered
         (YAML→map)   (raw MD)   (HTML)
              │          │          │
              └──────────┼──────────┘
                         │
                    ┌────▼─────┐
                    │  *Page   │
                    │ Title    │
                    │ Slug     │
                    │ Date     │
                    │ Content  │ ← raw Markdown
                    │ HTML     │ ← rendered HTML
                    │ Extra    │ ← unknown frontmatter keys
                    └────┬─────┘
                         │
                  Load(contentDir)
                         │
                    ┌────▼─────┐
                    │  *Site   │
                    │ Pages    │
                    │ Sections │
                    │ Index    │
                    └──────────┘
```

Goldmark extensions: GFM (tables, strikethrough, task lists), YAML frontmatter, syntax highlighting (chroma), auto heading IDs.

## Content Features

- **Scheduled publishing:** Pages with `publish_at: 2025-06-01` in frontmatter are filtered from `content.Load()` until that date passes. No cron jobs needed — content appears on the next request after the publish date.
- **Pagination:** Section list pages are paginated with `?page=` query parameter. Per-page count configured via `_section.yaml` in content directories. Prev/next navigation links provided in template data.
- **Full-text search:** SQLite FTS5 index (or Postgres tsvector) rebuilt on every content load. Public endpoint at `GET /search?q=` renders results through the theme's search template.
- **RSS feed:** `GET /feed.xml` serves an RSS 2.0 feed with the latest 20 published pages, auto-generated from site content.
- **XML sitemap:** `GET /sitemap.xml` lists all published page URLs with last-modified dates for search engine crawlers.
- **SEO meta tags:** Default theme includes `og:title`, `og:description`, `og:image`, and `canonical` URL in `<head>`. Driven by page frontmatter (title, description, image).
- **Image thumbnails:** On upload, 300px and 600px width variants are generated alongside the original. Stored in the media directory.
- **Nav menus:** Configured via `[[menu]]` entries in `site.toml` (label, url, weight). Passed to all templates as `SiteData.Menus`.
- **Redirects:** Configured via `[[redirect]]` entries in `site.toml` (from, to, status). Server registers redirect handlers at startup.

## Startup Sequence

```
substrate up --dev mysite

 1. Load site.toml → Config
 2. ApplyDefaults, Validate
 3. logging.Setup(dev)           ← FIRST, before any output
 4. store.New(driver, dsn)       ← opens SQLite/Postgres
 5. store.Migrate(ctx)           ← runs pending SQL migrations
 6. gitops.InitOrOpen(dir)       ← opens/creates .git
 7. content.Load(contentDir)     ← parse all .md files → *Site
 8. theme.New(themeDir, siteData)← parse all templates
 9. devwatch.New(...)            ← watches theme/ + content/ (dev only)
10. auth setup                   ← AuthStore, SessionStore, SessionManager
11. admin.New(deps)              ← parse admin templates
12. api.New(deps)                ← create API handler
13. forms setup                  ← FormStore, form handler
14. email.New(config)            ← SMTP sender or Noop sender based on config
15. webhook.New(endpoints)       ← event dispatcher for configured webhook URLs
16. ratelimit.New(...)           ← 3 instances: login, API, forms
17. search.New(store, site)      ← build FTS5 search index from loaded content
18. auth.StartSessionCleanup()   ← background goroutine, purge expired every 15m
19. server.New(allDeps)          ← register all routes
20. ListenAndServe(ctx)          ← start HTTP server
21. ← blocks until SIGINT/SIGTERM →
22. Shutdown: drain HTTP → stop watcher → close DB
```

## Graceful Shutdown

```
SIGINT/SIGTERM received
    │
    ├── 1. httpServer.Shutdown(10s timeout)
    │      └── Drains in-flight requests
    │
    ├── 2. devwatch.Stop()
    │      └── Closes fsnotify watcher
    │
    └── 3. store.Close()
           └── Closes DB connection

Order matters: DB closed LAST so in-flight requests don't get "database is closed" errors.
```

## Cross-Compilation

The binary cross-compiles to any platform without CGO:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o substrate-linux-amd64 ./cmd/substrate
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o substrate-linux-arm64 ./cmd/substrate
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o substrate-darwin-arm64 ./cmd/substrate
```

Binary size: ~39MB (includes embedded SQLite via modernc.org/sqlite + editor assets + certmagic).

## Security

- **CSRF:** Double-submit cookie on all /admin/* and /api/* state-changing requests. Templates use `{{.CSRFToken}}` in hidden fields. HTMX reads `_csrf` cookie for `X-CSRF-Token` header.
- **Rate limiting:** Per-IP token buckets (`golang.org/x/time/rate`). Three instances: login (1/s burst 5), API (10/s burst 20), forms (1/s burst 3). Background cleanup of stale entries.
- **CSP:** Content-Security-Policy header on all responses (relaxed for editor SPA to allow inline scripts)
- **HSTS:** Strict-Transport-Security header when TLS is enabled
- **Permissions-Policy:** camera=(), microphone=(), geolocation=() on all responses
- **Spam protection:** Honeypot field on public forms — hidden input that bots fill, humans don't
- **Passwords:** bcrypt with cost factor 12 (~250ms per hash)
- **Sessions:** HttpOnly + Secure (prod) + SameSite=Lax cookies, stored in DB, background cleanup every 15 minutes
- **Session fixation:** Token regenerated on login
- **Roles:** "admin" (full access) and "editor" (content/media only), enforced by RequireRole middleware
- **Headers:** X-Content-Type-Options: nosniff, X-Frame-Options: DENY, Referrer-Policy: strict-origin-when-cross-origin
- **Media uploads:** 10MB limit via MaxBytesReader, path traversal protection on delete
- **SQL injection:** All queries use parameterized placeholders (? for SQLite, $1 for Postgres)
- **XSS:** html/template auto-escapes output; only `template.HTML` type bypasses escaping (used for pre-rendered Markdown)
- **Panic recovery:** Middleware catches panics, logs stack trace, returns 500
