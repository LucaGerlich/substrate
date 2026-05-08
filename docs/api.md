# JSON API Reference

All API endpoints are under `/api/` and require authentication via session cookie. Unauthenticated requests receive `401 {"error": "unauthorized"}`.

**CSRF Protection:** All POST/PUT/DELETE requests require a CSRF token. For form submissions, include a `csrf_token` hidden field. For API requests, include an `X-CSRF-Token` header with the value from the `_csrf` cookie.

**Rate Limiting:** API endpoints are rate limited to 10 requests/second per IP with burst capacity of 20. Exceeding the limit returns `429 Too Many Requests`.

## Content

### List Pages

```
GET /api/content
```

Returns metadata for all pages (no body or HTML).

**Response:**
```json
[
  {
    "title": "Hello World",
    "slug": "hello-world",
    "section": "posts",
    "date": "2024-01-01",
    "permalink": "/posts/hello-world",
    "draft": false
  }
]
```

### Get Page

```
GET /api/content/{path}
```

Returns frontmatter and raw Markdown body for a single page.

**Example:** `GET /api/content/posts/hello-world`

**Response:**
```json
{
  "frontmatter": {
    "title": "Hello World",
    "slug": "hello-world",
    "date": "2024-01-01",
    "tags": ["substrate", "hello"],
    "description": "Your first post"
  },
  "content": "This is your first post. Edit it or delete it and start writing."
}
```

**Errors:**
- `404` — Page not found

### Create Page

```
POST /api/content
Content-Type: application/json
```

**Request:**
```json
{
  "path": "posts/new-post",
  "frontmatter": {
    "title": "New Post",
    "date": "2024-06-15",
    "tags": ["new"]
  },
  "content": "This is a new post."
}
```

Creates `content/posts/new-post.md` with YAML frontmatter + body. Parent directories are created if needed. Automatically commits to git.

**Response:** `201 Created` with page metadata.

### Update Page

```
PUT /api/content/{path}
Content-Type: application/json
```

**Example:** `PUT /api/content/posts/hello-world`

**Request:**
```json
{
  "frontmatter": {
    "title": "Updated Title",
    "date": "2024-01-01"
  },
  "content": "Updated content body."
}
```

Overwrites the `.md` file, commits to git, reloads content.

**Response:** `200 OK` with updated page metadata.

### Delete Page

```
DELETE /api/content/{path}
```

Removes the `.md` file, commits to git, reloads content.

**Response:** `204 No Content`

---

## Media

### Upload

```
POST /api/media
Content-Type: multipart/form-data
```

Upload a file via multipart form. Field name: `file`. Maximum size: 10MB.

Files are stored with content-hashed names: `sha256(content)[:16].ext`. Uploading the same file twice returns the same filename (deduplication).

Images wider than 2000px are automatically resized.

**Response:**
```json
{
  "filename": "a1b2c3d4e5f6g7h8.jpg",
  "url": "/media/a1b2c3d4e5f6g7h8.jpg",
  "thumbnails": {
    "300": "/media/a1b2c3d4e5f6g7h8_300.jpg",
    "600": "/media/a1b2c3d4e5f6g7h8_600.jpg"
  }
}
```

**Errors:**
- `413` — File exceeds 10MB limit

### List Media

```
GET /api/media
```

**Response:**
```json
[
  {
    "filename": "a1b2c3d4e5f6g7h8.jpg",
    "url": "/media/a1b2c3d4e5f6g7h8.jpg",
    "size": 245678
  }
]
```

### Delete Media

```
DELETE /api/media/{filename}
```

**Response:** `204 No Content`

---

## Settings

### Get Settings

```
GET /api/settings
```

Returns all key-value settings from the database.

**Response:**
```json
{
  "site.title": "My Blog",
  "site.description": "A blog about things"
}
```

### Update Settings

```
PUT /api/settings
Content-Type: application/json
```

**Request:**
```json
{
  "site.title": "Updated Title",
  "site.description": "New description"
}
```

Saves to database, updates `site.toml`, commits to git.

**Response:** `200 OK` with updated settings map.

---

## Submissions

### List Submissions

```
GET /api/submissions
```

**Response:**
```json
[
  {
    "id": 1,
    "form_id": "contact",
    "page_path": "contact.md",
    "data": "{\"name\":\"John\",\"email\":\"john@example.com\",\"message\":\"Hello\"}",
    "ip_address": "127.0.0.1",
    "created_at": "2024-01-15T10:30:00Z"
  }
]
```

### Delete Submission

```
DELETE /api/submissions/{id}
```

**Response:** `204 No Content`

**Errors:**
- `404` — Submission not found

---

## Health

### Health Check

```
GET /healthz
```

No authentication required.

**Response:**
```json
{
  "status": "ok",
  "version": "dev",
  "uptime": "2h30m15s",
  "db": "ok"
}
```

Status is "ok" when healthy, "degraded" when DB ping fails (returns 503).

---

## Error Format

All errors return JSON:

```json
{
  "error": "descriptive error message"
}
```

Common status codes:
- `400` — Bad request (invalid JSON, missing fields)
- `401` — Unauthorized (no valid session)
- `404` — Not found
- `413` — Request entity too large (media upload)
- `429` — Too many requests (rate limit exceeded)
- `500` — Internal server error
