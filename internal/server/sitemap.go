package server

import (
	"encoding/xml"
	"net/http"
)

const sitemapXMLNS = "http://www.sitemaps.org/schemas/sitemap/0.9"

// sitemapURLSet is the root element of a sitemap.xml.
type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

// sitemapURL is a single <url> entry in the sitemap.
type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// handleSitemap generates an XML sitemap of all published pages.
func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	domain := s.cfg.Site.Domain
	if domain == "" {
		domain = r.Host
	}
	baseURL := "https://" + domain

	urls := make([]sitemapURL, 0, len(s.site.Pages)+1)

	// Add the homepage.
	urls = append(urls, sitemapURL{Loc: baseURL + "/"})

	for _, page := range s.site.Pages {
		if page.Permalink == "/" {
			continue // Already added as homepage.
		}
		entry := sitemapURL{
			Loc: baseURL + page.Permalink,
		}
		if !page.Date.IsZero() {
			entry.LastMod = page.Date.Format("2006-01-02")
		}
		urls = append(urls, entry)
	}

	sitemap := sitemapURLSet{
		XMLNS: sitemapXMLNS,
		URLs:  urls,
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(xml.Header))
	xml.NewEncoder(w).Encode(sitemap)
}
