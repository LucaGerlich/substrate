# Substrate

Single Go binary CMS. Markdown content in git, pluggable DB (SQLite default, Postgres opt-in), embedded admin UI with TipTap editor.

## Build & Test

```bash
make build              # builds editor + Go binary → bin/substrate
make test               # go test ./... -v -race -count=1
make test-integration   # runs integration tests (build tag: integration)
make editor-build       # npm ci && npm run build in editor/
make lint               # go vet ./...
make fmt                # gofmt -w -s .
```

Binary output: `bin/substrate` (~36MB, includes embedded SQLite + editor assets).

## Architecture

```
cmd/substrate/        CLI (cobra): init, up, version
internal/
  config/             TOML config → Config struct. Load(), Validate(), ApplyDefaults()
  logging/            slog setup. Setup(dev bool) — call FIRST in startup
  store/              Store interface: Migrate, Ping, Close, GetSetting, SetSetting, ListSettings, DB()
                      Implementations: sqlite.go (WAL mode), postgres.go (pgx/stdlib)
                      Migration runner: RunMigrations(ctx, db, fs, subdir, placeholder)
  content/            Parse(source, filePath) → *Page. Load(contentDir) → *Site
                      Page has: Title, Slug, Section, Permalink, Content (raw MD), HTML, Date, Tags, Extra
  gitops/             Init, Open, InitOrOpen → *Repo. CommitAll(msg), IsClean()
  theme/              New(themeDir, SiteData) → *Theme. Render(w, name, PageData). Reload()
                      Template inheritance: base.html cloned per child template
  devwatch/           New(themeDir, contentDir, Callbacks). Watches .html/.css/.md with 100ms debounce
  server/             New(Deps) → *Server. Handler() wraps mux in middleware. ListenAndServe(ctx)
                      Phase 2 deps are nil-guarded (backward-compatible with Phase 1 tests)
  auth/               AuthStore (users), SessionStore (scs.Store impl), RequireAuth middleware
                      HashPassword/CheckPassword (bcrypt cost 12). SetupInitialUser for first-run
  admin/              HTMX admin panel. Login, setup, dashboard, content list, media, submissions, settings
                      Templates embedded via //go:embed all:templates
  api/                JSON REST API. Content CRUD, media upload, settings, submissions
                      All routes require auth. Uses sync.RWMutex for thread-safe site reload
  forms/              ParseSchema(page) from Extra["form"]. FormStore for submissions DB
                      Handler(site, formStore) → http.HandlerFunc for POST /forms/{formID}
  editorfs/           Assets() → fs.FS. Embedded TipTap React editor build
editor/               Vite + React + TypeScript. TipTap with Markdown serialization
migrations/           Embedded SQL per dialect: sqlite/*.sql, postgres/*.sql
defaults/             Embedded starter theme + content
```

## Key Patterns

- **Store.DB() escape hatch**: New tables (users, sessions, submissions) use `store.DB()` for direct SQL. The Store interface stays thin.
- **Migration sequence**: One linear sequence per dialect (001_init.sql, 002_auth_and_submissions.sql). Add 003_*.sql for new tables.
- **Content loading**: `content.Load(dir)` returns `*Site`. API uses `sync.RWMutex` to reload safely. Devwatch triggers reload on .md changes.
- **Template inheritance**: `base.html` is cloned per child template. `{{block "name" .}}` (dot required!). Template names = filename without .html.
- **Auth flow**: Session stores username via `sm.Put(ctx, "user_id", username)`. `RequireAuth` checks this. Redirects for admin, 401 JSON for API.
- **Phase 2 nil-guard**: Server accepts Phase 2 deps as nil — routes simply don't register. Existing tests continue working.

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

Tables: `settings`, `users`, `sessions`, `submissions`, `_migrations`.

## Routes

Public: `/ /{path} /static/* /media/* /favicon.ico POST /forms/{formID}`
Admin (auth): `/admin/login /admin/setup /admin/ /admin/content /admin/media /admin/submissions /admin/settings /admin/editor/*`
API (auth): `/api/content /api/media /api/settings /api/submissions`

## What's Next (Phase 3)

Agent + MCP server. The binary becomes an MCP server. Skills directory teaches the agent. Chat pane in admin. Model adapters for Anthropic/OpenAI/Ollama.
