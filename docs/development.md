# Development Guide

## Prerequisites

- **Go 1.26+** — `brew install go` or https://go.dev/dl/
- **Node.js 18+** — for building the TipTap editor (not needed at runtime)
- **Git** — for version control

## Getting Started

```bash
git clone https://github.com/lucagerlich/substrate.git
cd substrate
make build
./bin/substrate version

# Import from WordPress
./bin/substrate import wordpress export.xml mysite/

# Backup a site
./bin/substrate backup mysite/

# Restore from backup
./bin/substrate backup restore substrate-backup-20260507.tar.gz mysite/
```

## Build Targets

| Target | Command | Description |
|--------|---------|-------------|
| Full build | `make build` | Builds editor + Go binary |
| Editor only | `make editor-build` | npm ci + npm run build |
| Go only | `go build ./cmd/substrate` | Skips editor (uses cached dist/) |
| Tests | `make test` | All tests with race detector |
| Coverage | `make test-cover` | Tests + coverage.out |
| Integration | `make test-integration` | E2E tests (build tag) |
| Lint | `make lint` | go vet |
| Format | `make fmt` | gofmt |
| Clean | `make clean` | Remove artifacts |

## Testing

### Unit Tests

```bash
# All tests
make test

# Single package
go test ./internal/content/ -v -race -count=1

# Single test
go test ./internal/content/ -v -run TestParse_FullFrontmatter
```

### Integration Tests

```bash
# SQLite only (always runs)
make test-integration

# With PostgreSQL
SUBSTRATE_TEST_POSTGRES_DSN="postgres://localhost/substrate_test?sslmode=disable" make test-integration
```

### Test Patterns Used

- **Real SQLite, no mocks** — tests use in-memory SQLite (`:memory:`) with migrations applied
- **`t.TempDir()`** — every test gets an isolated temporary directory
- **Shared compliance suite** — `store_test.go` defines `RunStoreTests()` called by both SQLite and Postgres test files
- **httptest** — server tests use `httptest.NewRecorder` + `httptest.NewRequest`

## Adding a New Feature

### 1. New Database Table

Add a migration file to both dialect directories:

```
migrations/sqlite/005_new_feature.sql
migrations/postgres/005_new_feature.sql
```

The migration runner picks up new files automatically (sorted by filename).

Create a store package that uses `store.DB()`:

```go
// internal/newfeature/store.go
type FeatureStore struct {
    db *sql.DB
}

func NewFeatureStore(db *sql.DB) *FeatureStore {
    return &FeatureStore{db: db}
}
```

### 2. New API Endpoint

Add to `internal/api/`:
1. Create `newfeature.go` with handler functions
2. Register routes in `api.go` RegisterRoutes method
3. Write tests in `newfeature_test.go`

### 3. New Admin Page

1. Add template in `internal/admin/templates/`
2. Add handler in `internal/admin/handlers.go`
3. Register route in `internal/admin/admin.go`
4. Add nav link in `internal/admin/templates/layout.html`

### 4. New Content Feature

If adding frontmatter fields:
- Add to `content.Page` struct in `model.go`
- Update `parser.go` to extract the field
- Add test cases in `parser_test.go`

If adding template functions:
- Add to `funcMap` in `theme.go`

## Project Structure Conventions

- **One file per concern** — each file has a single responsibility
- **Tests alongside code** — `foo.go` → `foo_test.go` in the same package
- **No `internal/` nesting** — all packages are flat under `internal/`
- **Embed files per package** — each package with embedded assets has its own `embed.go`
- **SQL per dialect** — separate SQLite and Postgres SQL in `migrations/`

## Editor Development

The editor is a standalone React app in `editor/`:

```bash
cd editor
npm install
npm run dev     # Vite dev server on :5173 (proxy API calls to Go backend)
npm run build   # Production build → editor/dist/
```

For local development, run both the Go server and the Vite dev server. The editor calls `/api/*` endpoints — configure Vite's proxy if needed.

After making editor changes:
```bash
make editor-build   # Rebuilds and copies to internal/editorfs/dist/
make build          # Rebuilds Go binary with new editor assets
```

## Cross-Compilation

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 make build
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 make build
```

All targets must succeed — no CGO is used anywhere.

## Debugging

### Structured Logs

Dev mode logs are human-readable text. Prod mode logs are JSON.

```bash
# Run with debug logging
./bin/substrate up --dev mysite

# Example output:
# time=2024-01-15T10:30:00Z level=DEBUG msg=request method=GET path=/static/style.css status=200 duration=2ms
# time=2024-01-15T10:30:01Z level=INFO msg=request method=GET path=/ status=200 duration=500µs
```

Static file and favicon requests log at DEBUG level to reduce noise.

## Environment Variables

Substrate reads `SUBSTRATE_*` environment variables to override site.toml values:

| Variable | Overrides |
|----------|-----------|
| `SUBSTRATE_SITE_TITLE` | `site.title` |
| `SUBSTRATE_SITE_DOMAIN` | `site.domain` |
| `SUBSTRATE_SITE_DESCRIPTION` | `site.description` |
| `SUBSTRATE_SERVER_PORT` | `server.port` |
| `SUBSTRATE_SERVER_HOST` | `server.host` |
| `SUBSTRATE_DATABASE_DRIVER` | `database.driver` |
| `SUBSTRATE_DATABASE_DSN` | `database.dsn` |
| `SUBSTRATE_TLS_MODE` | `tls.mode` |
| `SUBSTRATE_TLS_EMAIL` | `tls.email` |
| `SUBSTRATE_EMAIL_PASSWORD` | `email.password` |

Precedence: File → Defaults → Env Vars → CLI Flags.

### Database Inspection

```bash
sqlite3 mysite/site.db
.tables           # settings, users, sessions, submissions, password_resets, search_index, _migrations
.schema settings  # show table schema
SELECT * FROM _migrations;  # show applied migrations
SELECT * FROM users;        # show admin users
```

### Git History

Every content/media/settings change is a git commit:

```bash
cd mysite
git log --oneline           # all changes
git diff HEAD~1             # last change
git checkout HEAD~1 -- content/posts/hello.md  # revert a page
```
