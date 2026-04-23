# Substrate

A single Go binary CMS powered by Markdown and Git. Your entire website is a folder you can copy, back up, and own.

## Quick Start

```bash
# Install (requires Go 1.23+)
go install github.com/lucagerlich/substrate/cmd/substrate@latest

# Or build from source
git clone https://github.com/lucagerlich/substrate.git
cd substrate
make build

# Create a site
./bin/substrate init mysite --title "My Blog"

# Start in development mode
./bin/substrate up --dev mysite
# Visit http://localhost:8080
```

On first run, visit `http://localhost:8080/admin/setup` to create your admin account.

## What You Get

- **One binary, zero dependencies.** No Docker, no Node.js, no database server. SQLite is built in.
- **Your content is Markdown files in git.** Every page is a `.md` file. Every change is a commit. `tar czf site.tgz mysite/` is your backup.
- **Visual block editor.** TipTap-based editor at `/admin/editor/` — non-technical users never see Markdown.
- **Pluggable database.** SQLite by default, PostgreSQL if you need it.
- **Automatic HTTPS.** CertMagic integration for Let's Encrypt, or run behind your own reverse proxy.
- **Forms built in.** Declare a form in your page's frontmatter, submissions land in the database.
- **Dev mode hot-reload.** Edit templates or content, see changes instantly.

## Site Directory Structure

```
mysite/
├── site.toml          # Configuration
├── site.db            # SQLite database (auto-created)
├── .gitignore         # Generated, ignores transient files
├── content/           # Markdown files with YAML frontmatter
│   ├── index.md       # Homepage
│   └── posts/
│       └── hello-world.md
├── media/             # Uploaded files (content-hashed names)
├── theme/             # HTML templates + CSS
│   ├── base.html      # Root layout
│   ├── index.html     # Homepage template
│   ├── single.html    # Page/post template
│   ├── list.html      # Section listing template
│   └── static/
│       └── style.css
├── capabilities/      # WASM plugins (Phase 4)
├── skills/            # Agent skill files (Phase 3)
└── .git/              # Every change is a commit
```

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
dev = true          # text logging, hot-reload, no HTTPS

[database]
driver = "sqlite"   # or "postgres"
dsn = ""            # auto-derived for SQLite; explicit for Postgres

[tls]
mode = "off"        # "auto" (Let's Encrypt), "off" (behind proxy), "manual" (user certs)
email = ""          # required for mode = "auto"
staging = false     # use Let's Encrypt staging CA
cert_file = ""      # for mode = "manual"
key_file = ""       # for mode = "manual"

[backup]
enabled = false
```

### TLS Modes

| Mode | Use case | Requirements |
|------|----------|-------------|
| `off` | Development, or behind nginx/Cloudflare | None |
| `auto` | Direct-to-internet deployment | Ports 80+443 open, domain set, email set |
| `manual` | Corporate CA or self-signed certs | cert_file and key_file paths |

### Database Drivers

| Driver | DSN | Notes |
|--------|-----|-------|
| `sqlite` | Auto: `<site-dir>/site.db` | Default. WAL mode, pure Go, no CGO. |
| `postgres` | `postgres://user:pass@host/db?sslmode=require` | Must be explicitly configured. |

## Content Model

### Pages

Every `.md` file in `content/` is a page. YAML frontmatter defines metadata:

```markdown
---
title: My Post
slug: my-post
date: 2024-01-15
description: A short description
tags: [go, cms]
layout: single
draft: false
---

# Content starts here

Regular Markdown with **bold**, *italic*, [links](https://example.com),
code blocks with syntax highlighting, and more.
```

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `title` | No | Derived from filename | Page title |
| `slug` | No | Filename without `.md` | URL slug |
| `date` | No | Zero time | Publish date (`2006-01-02` or RFC3339) |
| `description` | No | Empty | Meta description |
| `tags` | No | Empty | Tag list |
| `layout` | No | `single` | Template to use for rendering |
| `draft` | No | `false` | If `true`, page is hidden from public site |

### Sections

Subdirectories under `content/` become sections. `content/posts/` creates a "posts" section accessible at `/posts`.

### Permalinks

| File path | Permalink |
|-----------|-----------|
| `content/index.md` | `/` |
| `content/about.md` | `/about` |
| `content/posts/hello-world.md` | `/posts/hello-world` |

### Forms

Any page can include a form by adding a `form` key to frontmatter:

```yaml
---
title: Contact
form:
  id: contact
  submit: Send Message
  fields:
    - name: name
      type: text
      required: true
    - name: email
      type: email
      required: true
    - name: message
      type: textarea
      required: true
---
```

Form submissions are stored in the database and viewable at `/admin/submissions`.

## Theming

Templates use Go's `html/template` with inheritance via `{{block}}` directives.

### Template Hierarchy

`base.html` defines the layout with blocks that child templates override:

```html
<!-- base.html -->
<!DOCTYPE html>
<html>
<head>
    <title>{{block "title" .}}{{.Site.Title}}{{end}}</title>
</head>
<body>
    <main>{{block "content" .}}{{end}}</main>
</body>
</html>

<!-- single.html (overrides blocks from base) -->
{{define "title"}}{{.Page.Title}} — {{.Site.Title}}{{end}}
{{define "content"}}
<article>
    <h1>{{.Page.Title}}</h1>
    {{.Content}}
</article>
{{end}}
```

### Template Data

Every template receives a `PageData` struct:

| Field | Type | Description |
|-------|------|-------------|
| `.Site.Title` | string | Site title from config |
| `.Site.Domain` | string | Site domain |
| `.Site.Description` | string | Site description |
| `.Page` | *Page | Current page (nil for list views) |
| `.Section` | *Section | Current section (nil for single views) |
| `.Content` | HTML | Pre-rendered Markdown (safe, not escaped) |

### Template Functions

| Function | Usage | Description |
|----------|-------|-------------|
| `formatDate` | `{{formatDate .Page.Date}}` | Formats as "Jan 2, 2006" |
| `safeHTML` | `{{safeHTML .SomeString}}` | Marks string as trusted HTML |
| `upper` | `{{upper "hello"}}` | Uppercase |
| `lower` | `{{lower "HELLO"}}` | Lowercase |
| `join` | `{{join .Page.Tags ", "}}` | Join slice with separator |
| `now` | `{{now}}` | Current time |

## Admin Interface

### Routes

| Route | Description |
|-------|-------------|
| `/admin/setup` | First-run: create admin account (only available when no users exist) |
| `/admin/login` | Login page |
| `/admin/` | Dashboard with stats |
| `/admin/content` | List all pages with edit/delete |
| `/admin/editor/{path}` | Visual TipTap block editor |
| `/admin/media` | Media library with upload |
| `/admin/submissions` | Form submission viewer |
| `/admin/settings` | Site settings editor |

### JSON API

All API endpoints require authentication (session cookie).

#### Content

```
GET    /api/content              List all pages (metadata only)
GET    /api/content/{path}       Get page frontmatter + raw Markdown
POST   /api/content              Create new page
PUT    /api/content/{path}       Update page content
DELETE /api/content/{path}       Delete page
```

#### Media

```
POST   /api/media                Upload file (multipart, 10MB max)
GET    /api/media                List all media files
DELETE /api/media/{filename}     Delete media file
```

#### Settings & Submissions

```
GET    /api/settings             Get all settings
PUT    /api/settings             Update settings
GET    /api/submissions          List all form submissions
DELETE /api/submissions/{id}     Delete submission
```

## CLI Reference

```
substrate init [dir] [--title "Title"] [--domain "example.com"]
    Initialize a new site in the specified directory (default: current dir).

substrate up [dir] [--dev] [--port 8080]
    Start the server. --dev enables hot-reload and debug logging.

substrate version
    Print version, Go version, and platform.
```

## Development

### Prerequisites

- Go 1.23+
- Node.js 18+ (for building the editor)

### Build

```bash
make build          # builds editor + Go binary → bin/substrate
make test           # runs all tests with race detector
make test-cover     # runs tests with coverage report
make lint           # runs go vet
make fmt            # runs gofmt
make clean          # removes build artifacts
```

### Testing

```bash
# Unit tests
make test

# Integration test (full end-to-end)
make test-integration

# With PostgreSQL
SUBSTRATE_TEST_POSTGRES_DSN="postgres://localhost/substrate_test" make test
```

### Project Structure

```
cmd/substrate/       CLI entrypoint (cobra commands)
internal/
  config/            TOML config loading + validation
  logging/           slog setup (JSON prod, text dev)
  store/             Pluggable DB: Store interface + SQLite + Postgres
  content/           Markdown parser + content loader
  gitops/            Git init, commit, status via go-git
  theme/             Template engine with inheritance
  devwatch/          Dev-mode hot-reload (fsnotify)
  server/            HTTP server, routing, middleware
  auth/              Auth store, bcrypt, sessions, middleware
  admin/             HTMX admin panel
  api/               JSON REST API
  forms/             Form schema parsing + submissions
  editorfs/          Embedded editor SPA assets
migrations/          SQL migrations (SQLite + Postgres)
defaults/            Default theme + starter content (embedded)
editor/              TipTap React editor (Vite + TypeScript)
```

## Architecture Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Language | Go | Single binary, no runtime, cross-compiles to any platform |
| SQLite driver | modernc.org/sqlite | Pure Go (no CGO), WAL mode, cross-compiles cleanly |
| DB abstraction | Store interface + `DB()` escape hatch | Thin interface for common ops; packages own their SQL |
| Postgres driver | pgx/v5/stdlib | Pure Go, actively maintained, database/sql compatible |
| Content format | Markdown + YAML frontmatter | Git-diffable, AI-editable, standard format |
| Template engine | html/template (stdlib) | Secure by default, no dependency, template inheritance via Clone |
| Markdown parser | goldmark + GFM + meta + highlighting | Pure Go, extensible, syntax highlighting via chroma |
| Editor | TipTap (React) | Markdown serialization via tiptap-markdown, block editor UX |
| Admin UI | HTMX | Server-rendered, minimal JS, no SPA complexity for list views |
| Auth | bcrypt + sessions (scs) | Simple, upgradeable to passkeys later |
| Session store | SQLite/Postgres (custom scs.Store) | No Redis dependency, uses existing DB |
| Git library | go-git | Pure Go, no CGO, sufficient for linear content history |
| TLS | CertMagic (auto) + manual mode | Automatic HTTPS or run behind proxy |
| Config format | TOML | Human-readable, well-supported in Go |
| CLI | cobra | Subcommands, help generation, shell completion |
| File watching | fsnotify | Cross-platform, pure Go |
| Image resize | disintegration/imaging | Pure Go, no CGO |
| Logging | log/slog (stdlib) | Structured logging, JSON in prod, text in dev |
| WASM runtime | wazero (Phase 4) | Pure Go, no CGO, replaces wasmtime-go |
| Media naming | SHA256 content hash | Deduplication, cache-friendly immutable URLs |
| Migrations | Hand-rolled runner | Simple (read SQL files, track applied), no dependency |

## License

MIT
