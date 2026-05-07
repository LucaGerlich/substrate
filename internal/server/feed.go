package server

import (
	"encoding/xml"
	"net/http"
	"time"
)

const maxFeedItems = 20

// rssChannel is the RSS 2.0 channel element.
type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language,omitempty"`
	LastBuild   string    `xml:"lastBuildDate,omitempty"`
	Items       []rssItem `xml:"item"`
}

// rssItem is a single item in the RSS feed.
type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description,omitempty"`
	PubDate     string `xml:"pubDate,omitempty"`
	GUID        string `xml:"guid"`
}

// rssFeed wraps the channel in an <rss> root element.
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

// handleFeed renders an RSS 2.0 feed of the most recent pages.
func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	domain := s.cfg.Site.Domain
	if domain == "" {
		domain = r.Host
	}
	baseURL := "https://" + domain

	pages := s.site.Pages
	if len(pages) > maxFeedItems {
		pages = pages[:maxFeedItems]
	}

	items := make([]rssItem, 0, len(pages))
	for _, page := range pages {
		if page.Permalink == "/" {
			continue // Skip index page from feed.
		}
		item := rssItem{
			Title:       page.Title,
			Link:        baseURL + page.Permalink,
			Description: page.Description,
			GUID:        baseURL + page.Permalink,
		}
		if !page.Date.IsZero() {
			item.PubDate = page.Date.Format(time.RFC1123Z)
		}
		items = append(items, item)
	}

	var lastBuild string
	if len(pages) > 0 && !pages[0].Date.IsZero() {
		lastBuild = pages[0].Date.Format(time.RFC1123Z)
	}

	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:       s.cfg.Site.Title,
			Link:        baseURL,
			Description: s.cfg.Site.Description,
			Language:    "en",
			LastBuild:   lastBuild,
			Items:       items,
		},
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(xml.Header))
	xml.NewEncoder(w).Encode(feed)
}
