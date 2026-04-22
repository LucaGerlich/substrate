package content

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_FullFrontmatter(t *testing.T) {
	src := []byte(`---
title: "My Post"
slug: "my-post"
description: "A description"
layout: "page"
date: "2024-06-15"
draft: false
tags:
  - go
  - web
---
Hello **world**.
`)

	page, err := Parse(src, "blog/my-post.md")
	require.NoError(t, err)

	assert.Equal(t, "My Post", page.Title)
	assert.Equal(t, "my-post", page.Slug)
	assert.Equal(t, "A description", page.Description)
	assert.Equal(t, "page", page.Layout)
	assert.Equal(t, time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), page.Date)
	assert.Equal(t, false, page.Draft)
	assert.Equal(t, []string{"go", "web"}, page.Tags)
	assert.Equal(t, "blog", page.Section)
	assert.Equal(t, "/blog/my-post", page.Permalink)
	assert.Equal(t, "blog/my-post.md", page.FilePath)
}

func TestParse_MinimalFrontmatter(t *testing.T) {
	src := []byte(`---
title: "Minimal"
---
Content here.
`)

	page, err := Parse(src, "posts/minimal.md")
	require.NoError(t, err)

	assert.Equal(t, "Minimal", page.Title)
	assert.Equal(t, "minimal", page.Slug)
	assert.Equal(t, "single", page.Layout)
	assert.Equal(t, "posts", page.Section)
	assert.Equal(t, "/posts/minimal", page.Permalink)
	assert.True(t, page.Date.IsZero())
}

func TestParse_NoFrontmatter(t *testing.T) {
	src := []byte(`Just some plain markdown content.`)

	page, err := Parse(src, "docs/readme.md")
	require.NoError(t, err)

	assert.Equal(t, "", page.Title)
	assert.Equal(t, "readme", page.Slug)
	assert.Equal(t, "single", page.Layout)
	assert.Equal(t, "docs", page.Section)
	assert.Contains(t, page.HTML, "Just some plain markdown content.")
}

func TestParse_DraftFlag(t *testing.T) {
	src := []byte(`---
title: "Draft Post"
draft: true
---
Draft content.
`)

	page, err := Parse(src, "blog/draft.md")
	require.NoError(t, err)

	assert.True(t, page.Draft)
}

func TestParse_HTMLRendering(t *testing.T) {
	src := []byte(`---
title: "HTML Test"
---
# Heading

A paragraph with **bold** and *italic*.

- item one
- item two
`)

	page, err := Parse(src, "blog/html-test.md")
	require.NoError(t, err)

	assert.Contains(t, page.HTML, "<h1")
	assert.Contains(t, page.HTML, "Heading")
	assert.Contains(t, page.HTML, "<strong>bold</strong>")
	assert.Contains(t, page.HTML, "<em>italic</em>")
	assert.Contains(t, page.HTML, "<li>item one</li>")
}

func TestParse_SlugFromFilename(t *testing.T) {
	src := []byte(`---
title: "No Slug"
---
Content.
`)

	page, err := Parse(src, "blog/my-great-post.md")
	require.NoError(t, err)

	assert.Equal(t, "my-great-post", page.Slug)
}

func TestParse_SectionFromPath(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		expected string
	}{
		{"top-level dir", "blog/post.md", "blog"},
		{"nested dir", "docs/api/reference.md", "docs/api"},
		{"root file", "about.md", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := []byte("Content.")
			page, err := Parse(src, tt.filePath)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, page.Section)
		})
	}
}

func TestParse_PermalinkDerivation(t *testing.T) {
	tests := []struct {
		name      string
		filePath  string
		permalink string
	}{
		{"section post", "blog/hello.md", "/blog/hello"},
		{"nested section", "docs/api/auth.md", "/docs/api/auth"},
		{"root page", "about.md", "/about"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := []byte("Content.")
			page, err := Parse(src, tt.filePath)
			require.NoError(t, err)
			assert.Equal(t, tt.permalink, page.Permalink)
		})
	}
}

func TestParse_IndexPage(t *testing.T) {
	src := []byte(`---
title: "Home"
---
Welcome.
`)

	page, err := Parse(src, "index.md")
	require.NoError(t, err)

	assert.Equal(t, "/", page.Permalink)
	assert.Equal(t, "index", page.Slug)
	assert.Equal(t, "", page.Section)
}

func TestParse_ExtraFields(t *testing.T) {
	src := []byte(`---
title: "Extra Test"
author: "Jane Doe"
custom_field: 42
---
Content.
`)

	page, err := Parse(src, "blog/extra.md")
	require.NoError(t, err)

	assert.Equal(t, "Extra Test", page.Title)
	require.NotNil(t, page.Extra)
	assert.Equal(t, "Jane Doe", page.Extra["author"])
	assert.Equal(t, 42, page.Extra["custom_field"])
}

func TestParse_DateFormats(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		expected time.Time
	}{
		{
			name: "YYYY-MM-DD",
			source: `---
title: "Date Test"
date: "2024-01-15"
---
Content.
`,
			expected: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "RFC3339",
			source: `---
title: "Date Test"
date: "2024-01-15T10:30:00Z"
---
Content.
`,
			expected: time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := Parse([]byte(tt.source), "blog/date.md")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, page.Date)
		})
	}
}
