package docs

import (
	"errors"
	"time"
)

var ErrDocNotFound = errors.New("doc not found")
var ErrProjectIDMismatch = errors.New("doc project_id does not match auth context")

type ParentDoc struct {
	ID        int    `json:"id"`
	DisplayID string `json:"displayId"`
	Title     string `json:"title"`
}

type Doc struct {
	ID              int        `json:"id"`
	DisplayID       string     `json:"displayId"`
	DocType         string     `json:"type"`
	Title           string     `json:"title"`
	Body            *string    `json:"body"`
	Status          string     `json:"status"`
	ProjectID       int        `json:"projectId"`
	WorkspaceID     int        `json:"workspaceId"`
	ParentID        *int       `json:"parentId,omitempty"`
	ParentDisplayID *string    `json:"parentDisplayId,omitempty"`
	Parent          *ParentDoc `json:"parent,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// DocSummary is the list projection for GET /api/v1/docs. CreatedAt is only
// populated by the list and JSON detail queries; the markdown path leaves it
// zero and never serialises it.
type DocSummary struct {
	ID              int       `json:"id"`
	DisplayID       string    `json:"displayId"`
	DocType         string    `json:"type"`
	Title           string    `json:"title"`
	Status          string    `json:"status"`
	ParentDisplayID *string   `json:"parentDisplayId,omitempty"`
	ProjectID       int       `json:"projectId"`
	CreatedAt       time.Time `json:"createdAt"`
}

type UpdateDocRequest struct {
	Title  *string `json:"title,omitempty"`
	Body   *string `json:"body,omitempty"`
	Status *string `json:"status,omitempty"`
}
