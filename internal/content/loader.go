package content

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Load walks the content directory, parses all .md files, and builds a Site.
// Draft pages are skipped. Pages within each section are sorted by date descending.
func Load(contentDir string) (*Site, error) {
	site := &Site{
		Pages:    make([]*Page, 0),
		Sections: make(map[string]*Section),
	}

	err := filepath.WalkDir(contentDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("content: walk %s: %w", path, err)
		}

		if d.IsDir() {
			return nil
		}

		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}

		relPath, err := filepath.Rel(contentDir, path)
		if err != nil {
			return fmt.Errorf("content: relative path for %s: %w", path, err)
		}
		relPath = filepath.ToSlash(relPath)

		source, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("content: read %s: %w", path, err)
		}

		page, err := Parse(source, relPath)
		if err != nil {
			return fmt.Errorf("content: parse %s: %w", relPath, err)
		}

		if page.Draft {
			return nil
		}

		// Skip pages scheduled for future publication.
		if !page.PublishAt.IsZero() && page.PublishAt.After(time.Now()) {
			return nil
		}

		site.Pages = append(site.Pages, page)

		if relPath == "index.md" {
			site.Index = page
		}

		if page.Section != "" {
			sec, ok := site.Sections[page.Section]
			if !ok {
				sec = &Section{
					Name:  page.Section,
					Pages: make([]*Page, 0),
				}
				site.Sections[page.Section] = sec
			}
			sec.Pages = append(sec.Pages, page)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	for name, sec := range site.Sections {
		sortPagesByDateDesc(sec.Pages)
		// Load _section.yaml if present.
		sectionYAML := filepath.Join(contentDir, name, "_section.yaml")
		if data, err := os.ReadFile(sectionYAML); err == nil {
			var cfg SectionConfig
			if err := yaml.Unmarshal(data, &cfg); err == nil {
				sec.Config = cfg
			}
		}
	}

	// Sort global Pages list by date descending for feeds, sitemaps, etc.
	sortPagesByDateDesc(site.Pages)

	return site, nil
}

// sortPagesByDateDesc sorts pages by date in descending order (newest first).
func sortPagesByDateDesc(pages []*Page) {
	sort.Slice(pages, func(i, j int) bool {
		return pages[i].Date.After(pages[j].Date)
	})
}
