package content

import (
	"fmt"
	"math"
)

// DefaultPerPage is the number of items per page when not specified.
const DefaultPerPage = 10

// Pagination holds the result of paginating a slice of pages.
type Pagination struct {
	Pages       []*Page
	CurrentPage int
	TotalPages  int
	TotalItems  int
	PerPage     int
	HasPrev     bool
	HasNext     bool
	PrevURL     string
	NextURL     string
}

// Paginate slices a list of pages into a single page of results.
// pageNum is 1-based. baseURL is used to construct prev/next links
// (e.g., "/posts" becomes "/posts?page=2").
func Paginate(pages []*Page, pageNum, perPage int, baseURL string) Pagination {
	if perPage <= 0 {
		perPage = DefaultPerPage
	}
	if pageNum <= 0 {
		pageNum = 1
	}

	totalItems := len(pages)
	totalPages := int(math.Ceil(float64(totalItems) / float64(perPage)))
	if totalPages == 0 {
		totalPages = 1
	}

	if pageNum > totalPages {
		pageNum = totalPages
	}

	start := (pageNum - 1) * perPage
	end := start + perPage
	if end > totalItems {
		end = totalItems
	}

	var subset []*Page
	if start < totalItems {
		subset = pages[start:end]
	}

	p := Pagination{
		Pages:       subset,
		CurrentPage: pageNum,
		TotalPages:  totalPages,
		TotalItems:  totalItems,
		PerPage:     perPage,
		HasPrev:     pageNum > 1,
		HasNext:     pageNum < totalPages,
	}

	if p.HasPrev {
		if pageNum-1 == 1 {
			p.PrevURL = baseURL
		} else {
			p.PrevURL = fmt.Sprintf("%s?page=%d", baseURL, pageNum-1)
		}
	}
	if p.HasNext {
		p.NextURL = fmt.Sprintf("%s?page=%d", baseURL, pageNum+1)
	}

	return p
}
