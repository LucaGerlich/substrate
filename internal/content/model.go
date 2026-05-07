package content

import "time"

// Page represents a single content page parsed from a Markdown file.
type Page struct {
	Title       string
	Slug        string
	Description string
	Layout      string
	Section     string
	FilePath    string
	Permalink   string
	Content     string
	HTML        string
	Date        time.Time
	PublishAt   time.Time
	Draft       bool
	Tags        []string
	Extra       map[string]any
}

// Section groups pages that share the same parent directory.
type Section struct {
	Name  string
	Pages []*Page
}

// Site holds the fully resolved content tree after loading.
type Site struct {
	Pages    []*Page
	Sections map[string]*Section
	Index    *Page
}
