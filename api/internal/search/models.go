package search

import "errors"

// MinQueryLength is the shortest accepted query, measured in runes so a single
// multi-byte character counts as one.
const MinQueryLength = 2

var ErrQueryTooShort = errors.New("search query must be at least 2 characters")

// SearchResult is one ranked hit from either table. Type is "issue" or "doc";
// Snippet is a ts_headline fragment with matched terms wrapped in <b>.
type SearchResult struct {
	Type      string  `json:"type"`
	ID        int     `json:"id"`
	DisplayID string  `json:"displayId"`
	Title     string  `json:"title"`
	Status    string  `json:"status"`
	ProjectID int     `json:"projectId"`
	Rank      float32 `json:"rank"`
	Snippet   string  `json:"snippet"`
}
