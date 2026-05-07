package importer

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// WXRItem represents a single item (post or page) from a WordPress export.
type WXRItem struct {
	Title    string
	Slug     string
	Date     time.Time
	Content  string
	Type     string // "post" or "page"
	Status   string // "publish", "draft"
	Tags     []string
	Category string
}

// wxrRSS is the top-level XML structure of a WordPress WXR export.
type wxrRSS struct {
	XMLName xml.Name   `xml:"rss"`
	Channel wxrChannel `xml:"channel"`
}

type wxrChannel struct {
	Items []wxrItem `xml:"item"`
}

type wxrItem struct {
	Title      string       `xml:"title"`
	Link       string       `xml:"link"`
	PubDate    string       `xml:"pubDate"`
	Content    string       `xml:"encoded"`
	PostType   string       `xml:"post_type"`
	PostStatus string       `xml:"status"`
	PostName   string       `xml:"post_name"`
	Categories []wxrCategory `xml:"category"`
}

type wxrCategory struct {
	Domain string `xml:"domain,attr"`
	Value  string `xml:",chardata"`
}

// ParseWXR parses a WordPress WXR XML export and returns the extracted items.
func ParseWXR(r io.Reader) ([]*WXRItem, error) {
	var rss wxrRSS
	if err := xml.NewDecoder(r).Decode(&rss); err != nil {
		return nil, fmt.Errorf("importer: parse WXR: %w", err)
	}

	var items []*WXRItem
	for _, raw := range rss.Channel.Items {
		// Only import posts and pages.
		if raw.PostType != "post" && raw.PostType != "page" && raw.PostType != "" {
			continue
		}
		postType := raw.PostType
		if postType == "" {
			postType = "post"
		}

		item := &WXRItem{
			Title:  raw.Title,
			Slug:   raw.PostName,
			Type:   postType,
			Status: raw.PostStatus,
		}

		// Parse date.
		if raw.PubDate != "" {
			if t, err := time.Parse(time.RFC1123Z, raw.PubDate); err == nil {
				item.Date = t
			} else if t, err := time.Parse("Mon, 02 Jan 2006 15:04:05 -0700", raw.PubDate); err == nil {
				item.Date = t
			}
		}

		// Convert HTML content to markdown.
		item.Content = htmlToMarkdown(raw.Content)

		// Extract tags and categories.
		for _, cat := range raw.Categories {
			switch cat.Domain {
			case "post_tag":
				item.Tags = append(item.Tags, cat.Value)
			case "category":
				if item.Category == "" {
					item.Category = cat.Value
				}
			}
		}

		items = append(items, item)
	}

	return items, nil
}

// ItemToMarkdown converts a WXRItem to a markdown file with frontmatter.
// Returns the relative file path and the markdown content.
func ItemToMarkdown(item *WXRItem) (string, string) {
	var b strings.Builder

	b.WriteString("---\n")
	b.WriteString(fmt.Sprintf("title: %q\n", item.Title))
	if !item.Date.IsZero() {
		b.WriteString(fmt.Sprintf("date: %s\n", item.Date.Format("2006-01-02")))
	}
	if item.Status == "draft" {
		b.WriteString("draft: true\n")
	}
	if len(item.Tags) > 0 {
		b.WriteString("tags:\n")
		for _, tag := range item.Tags {
			b.WriteString(fmt.Sprintf("  - %q\n", tag))
		}
	}
	b.WriteString("---\n\n")
	b.WriteString(item.Content)
	b.WriteString("\n")

	// Determine file path.
	slug := item.Slug
	if slug == "" {
		slug = slugify(item.Title)
	}

	var filePath string
	if item.Type == "page" {
		filePath = slug + ".md"
	} else {
		section := "posts"
		if item.Category != "" {
			section = slugify(item.Category)
		}
		filePath = section + "/" + slug + ".md"
	}

	return filePath, b.String()
}

// htmlToMarkdown converts basic HTML to markdown.
// Handles paragraphs, headings, links, images, bold, italic, lists.
func htmlToMarkdown(html string) string {
	s := html

	// Normalize line endings.
	s = strings.ReplaceAll(s, "\r\n", "\n")

	// Headings.
	for i := 6; i >= 1; i-- {
		prefix := strings.Repeat("#", i)
		openTag := fmt.Sprintf("<h%d>", i)
		closeTag := fmt.Sprintf("</h%d>", i)
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(openTag) + `(.*?)` + regexp.QuoteMeta(closeTag))
		s = re.ReplaceAllString(s, prefix+" $1\n\n")
	}

	// Bold.
	reStrong := regexp.MustCompile(`(?i)<(?:strong|b)>(.*?)</(?:strong|b)>`)
	s = reStrong.ReplaceAllString(s, "**$1**")

	// Italic.
	reEm := regexp.MustCompile(`(?i)<(?:em|i)>(.*?)</(?:em|i)>`)
	s = reEm.ReplaceAllString(s, "*$1*")

	// Links.
	reLink := regexp.MustCompile(`(?i)<a[^>]*href="([^"]*)"[^>]*>(.*?)</a>`)
	s = reLink.ReplaceAllString(s, "[$2]($1)")

	// Images.
	reImg := regexp.MustCompile(`(?i)<img[^>]*src="([^"]*)"[^>]*(?:alt="([^"]*)")?[^>]*/?>`)
	s = reImg.ReplaceAllString(s, "![$2]($1)")

	// List items.
	reLi := regexp.MustCompile(`(?i)<li[^>]*>(.*?)</li>`)
	s = reLi.ReplaceAllString(s, "- $1")

	// Paragraphs — convert to double newlines.
	s = regexp.MustCompile(`(?i)<p[^>]*>`).ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "</p>", "\n\n")

	// Line breaks.
	s = regexp.MustCompile(`(?i)<br\s*/?\s*>`).ReplaceAllString(s, "\n")

	// Strip remaining HTML tags.
	reTag := regexp.MustCompile(`<[^>]+>`)
	s = reTag.ReplaceAllString(s, "")

	// Clean up excessive whitespace.
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)

	return s
}

// slugify converts a string to a URL-safe slug.
func slugify(s string) string {
	s = strings.ToLower(s)
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "untitled"
	}
	return s
}
