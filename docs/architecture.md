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
    ├── internal/server
    │     ├── internal/auth
    │     ├── internal/admin
    │     ├── internal/api
    │     ├── internal/forms
    │     └── internal/editorfs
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
│   └── 002_auth_and_submissions.sql    ← users, sessions, submissions
└── postgres/
    ├── 001_init.sql
    └── 002_auth_and_submissions.sql

Applied migrations tracked in _migrations table.
Runner: read files from embed.FS, sort by name, skip applied, execute in transaction.
```

New migrations: add `003_*.sql` to both `sqlite/` and `postgres/`. The runner picks them up automatically.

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

Session storage:
    sessions table in SQLite/Postgres
    SessionStore implements scs.Store interface
    Cookie: HttpOnly, Secure (prod only), SameSite=Lax
    Lifetime: 24 hours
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
14. server.New(allDeps)          ← register all routes
15. ListenAndServe(ctx)          ← start HTTP server
16. ← blocks until SIGINT/SIGTERM →
17. Shutdown: drain HTTP → stop watcher → close DB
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

Binary size: ~36MB (includes embedded SQLite via modernc.org/sqlite + editor assets).

## Security

- **Passwords:** bcrypt with cost factor 12 (~250ms per hash)
- **Sessions:** HttpOnly + Secure (prod) + SameSite=Lax cookies, stored in DB
- **Session fixation:** Token regenerated on login
- **Headers:** X-Content-Type-Options: nosniff, X-Frame-Options: DENY, Referrer-Policy: strict-origin-when-cross-origin
- **Media uploads:** 10MB limit via MaxBytesReader, path traversal protection on delete
- **SQL injection:** All queries use parameterized placeholders (? for SQLite, $1 for Postgres)
- **XSS:** html/template auto-escapes output; only `template.HTML` type bypasses escaping (used for pre-rendered Markdown)
- **Panic recovery:** Middleware catches panics, logs stack trace, returns 500
