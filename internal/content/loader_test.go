package content

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeFile is a test helper that creates a file with the given content under dir.
func writeFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(dir, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}

func TestLoad_EmptyDir(t *testing.T) {
	dir := t.TempDir()

	site, err := Load(dir)
	require.NoError(t, err)

	assert.Empty(t, site.Pages)
	assert.Empty(t, site.Sections)
	assert.Nil(t, site.Index)
}

func TestLoad_SingleFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog/hello.md", `---
title: "Hello World"
date: "2024-06-15"
---
Hello content.
`)

	site, err := Load(dir)
	require.NoError(t, err)

	assert.Len(t, site.Pages, 1)
	assert.Equal(t, "Hello World", site.Pages[0].Title)
	assert.Equal(t, "hello", site.Pages[0].Slug)
	assert.Equal(t, "blog", site.Pages[0].Section)
	assert.Equal(t, "/blog/hello", site.Pages[0].Permalink)

	require.Contains(t, site.Sections, "blog")
	assert.Len(t, site.Sections["blog"].Pages, 1)
}

func TestLoad_NestedSections(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "docs/api/auth.md", `---
title: "Auth API"
date: "2024-01-01"
---
Auth docs.
`)
	writeFile(t, dir, "docs/api/users.md", `---
title: "Users API"
date: "2024-02-01"
---
Users docs.
`)
	writeFile(t, dir, "blog/post.md", `---
title: "Blog Post"
date: "2024-03-01"
---
Blog content.
`)

	site, err := Load(dir)
	require.NoError(t, err)

	assert.Len(t, site.Pages, 3)
	require.Contains(t, site.Sections, "docs/api")
	require.Contains(t, site.Sections, "blog")
	assert.Len(t, site.Sections["docs/api"].Pages, 2)
	assert.Len(t, site.Sections["blog"].Pages, 1)
}

func TestLoad_SkipsDrafts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog/published.md", `---
title: "Published"
date: "2024-06-15"
draft: false
---
Published content.
`)
	writeFile(t, dir, "blog/draft.md", `---
title: "Draft"
date: "2024-06-14"
draft: true
---
Draft content.
`)

	site, err := Load(dir)
	require.NoError(t, err)

	assert.Len(t, site.Pages, 1)
	assert.Equal(t, "Published", site.Pages[0].Title)
}

func TestLoad_SortsByDate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog/old.md", `---
title: "Old Post"
date: "2024-01-01"
---
Old.
`)
	writeFile(t, dir, "blog/new.md", `---
title: "New Post"
date: "2024-06-15"
---
New.
`)
	writeFile(t, dir, "blog/mid.md", `---
title: "Mid Post"
date: "2024-03-10"
---
Mid.
`)

	site, err := Load(dir)
	require.NoError(t, err)

	require.Contains(t, site.Sections, "blog")
	pages := site.Sections["blog"].Pages
	require.Len(t, pages, 3)

	// Newest first (descending date order)
	assert.Equal(t, "New Post", pages[0].Title)
	assert.Equal(t, "Mid Post", pages[1].Title)
	assert.Equal(t, "Old Post", pages[2].Title)
}

func TestLoad_NonMarkdownIgnored(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog/post.md", `---
title: "Real Post"
---
Content.
`)
	writeFile(t, dir, "blog/image.png", "not a real png")
	writeFile(t, dir, "blog/notes.txt", "just notes")
	writeFile(t, dir, "blog/data.json", `{"key":"value"}`)

	site, err := Load(dir)
	require.NoError(t, err)

	assert.Len(t, site.Pages, 1)
	assert.Equal(t, "Real Post", site.Pages[0].Title)
}

func TestLoad_FileReload(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog/post.md", `---
title: "Version 1"
---
First version.
`)

	site1, err := Load(dir)
	require.NoError(t, err)
	require.Len(t, site1.Pages, 1)
	assert.Equal(t, "Version 1", site1.Pages[0].Title)

	// Overwrite the file with updated content
	writeFile(t, dir, "blog/post.md", `---
title: "Version 2"
---
Second version.
`)

	site2, err := Load(dir)
	require.NoError(t, err)
	require.Len(t, site2.Pages, 1)
	assert.Equal(t, "Version 2", site2.Pages[0].Title)

	// Original site should be unaffected (immutability)
	assert.Equal(t, "Version 1", site1.Pages[0].Title)
}

func TestLoad_IndexPage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.md", `---
title: "Home"
---
Welcome home.
`)
	writeFile(t, dir, "blog/post.md", `---
title: "A Post"
---
Post content.
`)

	site, err := Load(dir)
	require.NoError(t, err)

	require.NotNil(t, site.Index)
	assert.Equal(t, "Home", site.Index.Title)
	assert.Equal(t, "/", site.Index.Permalink)

	// Index page should still be in the pages list
	assert.Len(t, site.Pages, 2)
}
