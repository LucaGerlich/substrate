# WordPress Parity Roadmap

## Context

Substrate has completed Phase 2 (admin UI, auth, API, forms, editor) and Phase 2.5 (security hardening, RSS, sitemap, SEO, pagination, search, scheduled publishing, thumbnails). Before Phase 3 (agent layer), we need WordPress feature parity so people can actually use Substrate for real sites.

**Target users (phased):** Developers first, then bloggers, then small businesses.
**Architecture constraint:** Single binary, no external services, SQLite-first.

## Phase 2.7 — Developer Tier ("I can build a real site")

### 1. Navigation Menus
- Menu definitions in `site.toml` under `[[menu]]` array
- Each item: label, url, weight (sort order)
- Template function: `{{range .Site.Menus}}` iterates menu items
- Default theme updated with configurable nav
- **Package:** extend `internal/config/` (menu struct), `internal/theme/` (SiteData.Menus)

### 2. Email (SMTP + Webhooks)
- New package: `internal/email/`
- SMTP config in site.toml: `[email] host, port, username, password, from, tls`
- `Sender` interface: `Send(ctx, to, subject, body) error`
- SMTP implementation using `net/smtp`
- Webhook dispatcher: `internal/webhook/` — POST JSON to configured URLs on events
- Events: `form_submission`, `new_comment`, `password_reset`
- Webhook config in site.toml: `[[webhook]] url, events[]`
- **Integration:** forms handler, comment handler, auth password reset

### 3. Password Reset
- New endpoint: `GET /admin/forgot-password`, `POST /admin/forgot-password`
- Generate time-limited token (crypto/rand, 1 hour expiry), store in `password_resets` table
- Send reset link via email package
- `GET /admin/reset-password?token=...` shows new password form
- `POST /admin/reset-password` validates token, updates password hash
- **Migration:** 004_password_resets.sql (token, user_id, expiry, used)

### 4. Section Configuration (Custom Post Types equivalent)
- Per-section config via `_section.yaml` in content directories
- Fields: layout_default, listing_style (grid/list), per_page, sort_by
- Parsed during `content.Load()`, stored in `Section` struct
- Allows `posts/` to behave differently from `docs/` or `projects/`
- **Package:** extend `internal/content/` (Section.Config)

### 5. Auto TLS (certmagic)
- Wire `github.com/caddyserver/certmagic` into `listenTLSAuto()`
- Config uses existing `tls.email` and `site.domain`
- Staging mode via `tls.staging = true`
- Storage: certmagic file-based storage in site directory
- **Package:** modify `internal/server/server.go`

### 6. WordPress Import
- New CLI command: `substrate import wordpress <export.xml>`
- Parse WordPress WXR (XML export) format
- Generate: markdown files with frontmatter, download media to media/
- Map WordPress categories to sections, tags to tags
- Handle post types: post → posts/{slug}.md, page → {slug}.md
- **Package:** new `internal/importer/wordpress.go`

### 7. Redirects
- `[[redirects]]` in site.toml: from, to, status (301/302)
- Redirect middleware registered before content routes
- Also supports `_redirects` file (Netlify-compatible format)
- **Package:** extend `internal/server/` (redirect middleware)

### 8. robots.txt
- Auto-generated `GET /robots.txt` handler
- References sitemap: `Sitemap: https://{domain}/sitemap.xml`
- Configurable user-agent rules in site.toml
- **Package:** extend `internal/server/` (new handler)

### 9. Multiple User Roles + User Management UI
- Role field on users table: "admin" or "editor"
- Admin: full access (settings, users, all content)
- Editor: content + media + submissions only (no settings, no user management)
- `RequireRole(role)` middleware extending existing `RequireAuth`
- Admin panel shows/hides nav items based on role
- Admin user management page: list users, create user, change role, reset password
- **Migration:** 004 adds `role` column to users (default "admin")
- **Package:** extend `internal/auth/`, extend `internal/admin/`

### 10. Backup/Restore
- `substrate backup [dir]` CLI command
- For SQLite: copy site.db + content/ + media/ + theme/ + site.toml into timestamped tar.gz
- `substrate restore <backup.tar.gz> [dir]` to restore
- Optional: `backup.schedule` in site.toml for automatic backups
- **Package:** new `internal/backup/`

## Phase 2.8 — Blogger Tier ("Nicer than WordPress for writing")

### 11. Built-in Comments
- New package: `internal/comments/`
- Comments table: id, page_path, author_name, author_email, content, status (pending/approved/spam), ip_address, created_at
- Public endpoint: `POST /comments/{pagePath}` (rate limited)
- Admin endpoints: list, approve, spam, delete
- Theme template block: `{{template "comments" .}}` renders comment list + form
- Moderation setting: auto-approve or require approval (site.toml)
- Email notification to admin on new comment
- Migration: 005_comments.sql

### 12. Related Posts
- Template function: `relatedPosts(page, limit)` returns pages with matching tags/section
- Scoring: +2 per shared tag, +1 same section, sorted by score desc then date desc
- No DB — computed from in-memory site.Pages

### 13. Reading Time
- Template function: `readingTime(page)` returns "X min read"
- 200 words per minute average
- Counts words in raw markdown (stripped of frontmatter)

### 14. Table of Contents
- Template function: `tableOfContents(page)` returns HTML `<nav>` with heading links
- Parses H2/H3 headings from rendered HTML
- Auto-generates IDs matching goldmark's `WithAutoHeadingID()`

### 15. Excerpts
- New `Page.Excerpt` field
- If `excerpt:` in frontmatter, use that
- Otherwise, auto-extract first paragraph from content (strip markdown)
- Used in: list templates, RSS description, og:description fallback

### 16. Responsive Images
- Template function: `responsiveImg(url, alt)` returns `<img>` with srcset
- Uses thumbnails generated in Phase 2.5 (300px, 600px, original)
- Output: `<img src="url" srcset="url_300 300w, url_600 600w, url 1200w" alt="...">`

### 17. HTML Sitemap Page
- `GET /sitemap` returns themed page listing all content by section
- Uses "sitemap" template (new defaults/theme/sitemap.html)

### 18. Dark Mode
- `prefers-color-scheme: dark` media query in default theme CSS
- Dark palette for CSS variables already defined in layout.html (:root vars)
- No JS toggle — follows system preference

### 19. Code Copy Button
- Small inline `<script>` added to theme base.html
- Adds "Copy" button to all `<pre><code>` blocks
- Uses `navigator.clipboard.writeText()`

### 20. Autosave in Editor
- TipTap editor saves to localStorage every 30 seconds
- On load: check for unsaved draft, prompt to restore
- Clear draft on successful save to API

### 21. Revision History
- Admin endpoint: `GET /admin/content/{path}/history`
- New methods on `internal/gitops.Repo`: `FileLog(path, limit)` and `FileAtCommit(hash, path)`
- Admin shows list of commits with date, message
- View specific revision: show raw markdown at that commit
- No rollback UI in v1 — just viewing
- **Package:** extend `internal/gitops/` (single go-git access point), extend `internal/admin/`

## Phase 2.9 — Small Business Tier ("Agencies can use this")

### 22. Contact Form Email
- Wire email.Send() into form submission handler
- Configurable recipients per form (frontmatter: `form.notify: ["admin@example.com"]`)
- HTML email template with submission data

### 23. Media Gallery Admin
- Working upload UI in `/admin/media` with drag-drop
- Grid view with thumbnail previews
- Click-to-copy URL button
- Delete with confirmation

### 24. Custom 404 Page
- Check for `404.html` in theme directory
- If exists, render with PageData (Site metadata available)
- Fallback to current hardcoded HTML

### 25. Default OG Image
- `site.og_image` in site.toml
- Used when page has no `image:` in frontmatter
- Falls through: page Extra["image"] → site.og_image → nothing

### 26. Analytics Integration
- `site.analytics_snippet` in site.toml (raw HTML/JS)
- Injected before `</head>` via template block
- Supports any provider (GA, Plausible, Fathom, Umami)

### 27. Structured Data (JSON-LD)
- Auto-generated `<script type="application/ld+json">` in base.html
- Schema.org Article type with: headline, datePublished, author, description, image
- Uses existing page metadata

### 28. Social Sharing Links
- Template function: `shareLinks(page)` returns Twitter, LinkedIn, Email share URLs
- Pure URL construction, no JS, no tracking

### 29. Print Stylesheet
- `@media print` rules in default theme CSS
- Hide nav, footer, sidebar. Maximize content area.

## Build Order

```
Phase 2.7: 9→1→2→3→4→5→7→8→6→10
  - Roles first (touches admin nav, prerequisite for everything)
  - Menus + email early (email needed before password reset)
  - WordPress import near end (needs stable content model)
  - Backup last (standalone)

Phase 2.8: 15→11→12→13→14→16→17→18→19→20→21
  - Excerpts first (used by comments, related posts, templates)
  - Comments next (needs email from 2.7)
  - Template functions in batch (related, reading time, TOC, responsive img)
  - Editor features last (autosave, revision history)

Phase 2.9: 22→23→24→25→26→27→28→29  (mostly independent)
```

## Migration Plan

```
004_roles_and_password_resets.sql  — role column on users + password_resets table
  (both sqlite/ and postgres/ directories)
005_comments.sql                  — comments table with moderation status
  (both sqlite/ and postgres/ directories)
```

## New Packages

```
internal/email/       — SMTP sender + interface
internal/webhook/     — Event dispatcher
internal/comments/    — Comment store + handler
internal/importer/    — WordPress WXR import
internal/backup/      — Backup/restore logic
```

## Verification

After each phase:
1. `make test` — all tests pass
2. `make build` — binary compiles
3. Manual test: init new site, create content, verify feature works in browser
4. WordPress import: export a real WordPress blog, import, verify content renders

After Phase 2.9:
- Deploy a real site on a Hetzner VPS
- Migrate a WordPress blog to Substrate
- Verify: all pages render, forms work with email, comments work, SEO tools report green
