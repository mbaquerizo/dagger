package issues

import "time"

type Issue struct {
	ID          int       `json:"id"`
	DisplayID   string    `json:"displayId"`
	TypeName    string    `json:"type"`
	Title       string    `json:"title"`
	Body        *string   `json:"body"`
	Status      string    `json:"status"`
	ParentID    *int      `json:"parentId,omitempty"`
	ProjectID   int       `json:"projectId"`
	WorkspaceID int       `json:"workspaceId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type LinkedDoc struct {
	ID        int
	DisplayID string
	DocType   string
	Title     string
	Body      *string
	Status    string
}

type RelatedIssue struct {
	DisplayID    string
	Title        string
	RelationType string
}

type IssueContext struct {
	Issue         Issue
	LinkedDocs    []LinkedDoc
	Parent        *Issue
	Children      []Issue
	RelatedIssues []RelatedIssue
}

type IssueSummary struct {
	ID              int     `json:"id"`
	DisplayID       string  `json:"displayId"`
	Title           string  `json:"title"`
	Status          string  `json:"status"`
	TypeName        string  `json:"type"`
	ParentDisplayID *string `json:"parentDisplayId,omitempty"`
}

type UpdateStatusRequest struct {
	// Valid values: "open", "in-progress", "in-review", "done", "closed"
	Status string `json:"status"`
}

type AddIssueRelationRequest struct {
	SourceID     int    `json:"sourceId"`
	TargetID     int    `json:"targetId"`
	RelationType string `json:"relationType"`
}

type UpdateIssueRequest struct {
	Title  *string `json:"title,omitempty"`
	Body   *string `json:"body,omitempty"`
	Status *string `json:"status,omitempty"`
}
