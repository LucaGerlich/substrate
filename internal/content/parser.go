package content

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	meta "github.com/yuin/goldmark-meta"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// knownFrontmatterKeys lists all frontmatter keys that map directly to Page fields.
var knownFrontmatterKeys = map[string]bool{
	"title":       true,
	"slug":        true,
	"description": true,
	"layout":      true,
	"date":        true,
	"draft":       true,
	"tags":        true,
	"publish_at":  true,
}

// newMarkdown builds the shared goldmark instance with all required extensions.
func newMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			meta.Meta,
			highlighting.NewHighlighting(),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
}

// Parse converts raw Markdown bytes (with optional YAML frontmatter) into a Page.
// filePath is the relative path from the content root (e.g. "blog/my-post.md").
func Parse(source []byte, filePath string) (*Page, error) {
	md := newMarkdown()

	var htmlBuf bytes.Buffer
	ctx := parser.NewContext()

	if err := md.Convert(source, &htmlBuf, parser.WithContext(ctx)); err != nil {
		return nil, fmt.Errorf("content: parse markdown %s: %w", filePath, err)
	}

	rawMeta := meta.Get(ctx)
	fm := normalizeFrontmatter(rawMeta)

	page := &Page{
		FilePath: filePath,
		HTML:     htmlBuf.String(),
		Content:  string(source),
		Extra:    make(map[string]any),
	}

	page.Title = stringFromMeta(fm, "title")
	page.Description = stringFromMeta(fm, "description")
	page.Layout = stringFromMeta(fm, "layout")
	if page.Layout == "" {
		page.Layout = "single"
	}

	page.Slug = stringFromMeta(fm, "slug")
	if page.Slug == "" {
		page.Slug = slugFromFilename(filePath)
	}

	page.Section = sectionFromPath(filePath)
	page.Permalink = derivePermalink(page.Section, page.Slug, filePath)

	page.Draft = boolFromMeta(fm, "draft")
	page.Date = dateFromMeta(fm, "date")
	page.PublishAt = dateFromMeta(fm, "publish_at")
	page.Tags = stringsFromMeta(fm, "tags")

	for k, v := range fm {
		if !knownFrontmatterKeys[k] {
			page.Extra[k] = v
		}
	}

	return page, nil
}

// normalizeFrontmatter lowercases all keys in the raw metadata map.
func normalizeFrontmatter(raw map[string]interface{}) map[string]interface{} {
	if raw == nil {
		return make(map[string]interface{})
	}
	out := make(map[string]interface{}, len(raw))
	for k, v := range raw {
		out[strings.ToLower(k)] = v
	}
	return out
}

// stringFromMeta safely extracts a string value from the metadata map.
func stringFromMeta(fm map[string]interface{}, key string) string {
	v, ok := fm[key]
	if !ok {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// boolFromMeta safely extracts a bool value from the metadata map.
func boolFromMeta(fm map[string]interface{}, key string) bool {
	v, ok := fm[key]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	if !ok {
		return false
	}
	return b
}

// dateFromMeta parses a date string from metadata, trying "2006-01-02" then RFC3339.
func dateFromMeta(fm map[string]interface{}, key string) time.Time {
	v, ok := fm[key]
	if !ok {
		return time.Time{}
	}
	s, ok := v.(string)
	if !ok {
		return time.Time{}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}

// stringsFromMeta safely extracts a string slice from the metadata map.
func stringsFromMeta(fm map[string]interface{}, key string) []string {
	v, ok := fm[key]
	if !ok {
		return nil
	}
	slice, ok := v.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(slice))
	for _, item := range slice {
		if s, ok := item.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

// slugFromFilename derives a slug from the filename by stripping the extension.
func slugFromFilename(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// sectionFromPath derives the section from the parent directory of the file path.
func sectionFromPath(filePath string) string {
	dir := filepath.Dir(filePath)
	if dir == "." || dir == "" {
		return ""
	}
	return filepath.ToSlash(dir)
}

// derivePermalink builds the URL path from section and slug.
// index.md at the root maps to "/".
func derivePermalink(section, slug, filePath string) string {
	base := filepath.Base(filePath)
	if base == "index.md" && section == "" {
		return "/"
	}
	if section == "" {
		return "/" + slug
	}
	return "/" + section + "/" + slug
}
