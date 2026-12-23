package docs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v5"
)

func TestGetDoc_ByDisplayID_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	body := "ADR body content"

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}).
			AddRow(5, "DGR-3", "adr", "Test ADR", &body, "approved", 1, 1, nil, nil, nil, nil))

	doc, err := GetDoc(context.Background(), mockPool, "DGR-3", 1, nil)
	if err != nil {
		t.Fatalf("GetDoc returned error: %v", err)
	}
	if doc == nil {
		t.Fatal("expected non-nil Doc")
	}

	if doc.ID != 5 {
		t.Errorf("expected ID 5, got %d", doc.ID)
	}
	if doc.DisplayID != "DGR-3" {
		t.Errorf("expected DisplayID DGR-3, got %s", doc.DisplayID)
	}
	if doc.DocType != "adr" {
		t.Errorf("expected DocType adr, got %s", doc.DocType)
	}
	if doc.Title != "Test ADR" {
		t.Errorf("expected Title 'Test ADR', got %s", doc.Title)
	}
	if doc.Body == nil || *doc.Body != "ADR body content" {
		t.Errorf("expected Body 'ADR body content', got %v", doc.Body)
	}
	if doc.Status != "approved" {
		t.Errorf("expected Status approved, got %s", doc.Status)
	}
	if doc.Parent != nil {
		t.Errorf("expected nil parent, got %v", doc.Parent)
	}
}

func TestGetDoc_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("DGR-999", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_project_id", "p_display_id", "p_title"}))

	doc, err := GetDoc(context.Background(), mockPool, "DGR-999", 1, nil)
	if err == nil {
		t.Fatal("expected ErrDocNotFound, got nil")
	}
	if !errors.Is(err, ErrDocNotFound) {
		t.Errorf("expected ErrDocNotFound, got %v", err)
	}
	if doc != nil {
		t.Errorf("expected nil doc, got %v", doc)
	}
}

func TestGetDoc_WithNilBody(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("CE-1", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}).
			AddRow(10, "CE-1", "adr", "Code Exploration", nil, "proposed", 1, 1, nil, nil, nil, nil))

	doc, err := GetDoc(context.Background(), mockPool, "CE-1", 1, nil)
	if err != nil {
		t.Fatalf("GetDoc returned error: %v", err)
	}
	if doc == nil {
		t.Fatal("expected non-nil Doc")
	}
	if doc.Body != nil {
		t.Errorf("expected nil body, got %v", doc.Body)
	}
	if doc.Status != "proposed" {
		t.Errorf("expected Status proposed, got %s", doc.Status)
	}
	if doc.Parent != nil {
		t.Errorf("expected nil parent, got %v", doc.Parent)
	}
}

func TestGetDoc_WithProjectIDMismatch(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	projectID := 2

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("CE-1", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}).
			AddRow(10, "CE-1", "adr", "Code Exploration", nil, "proposed", 1, 1, nil, nil, nil, nil))

	doc, err := GetDoc(context.Background(), mockPool, "CE-1", 1, &projectID)
	if err == nil {
		t.Fatal("expected ErrProjectIDMismatch, but got nil")
	}
	if !errors.Is(err, ErrProjectIDMismatch) {
		t.Errorf("expected ErrProjectIDMismatch, buy got %v", err)
	}
	if doc != nil {
		t.Errorf("expected nil doc, but got %v", doc)
	}
}

func TestGetDoc_WithParentProjectIDMismatch(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	projectID := 2

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("CE-1", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}).
			AddRow(10, "CE-1", "adr", "Code Exploration", nil, "proposed", 1, 2, nil, nil, nil, nil))

	doc, err := GetDoc(context.Background(), mockPool, "CE-1", 1, &projectID)

	if err != nil {
		t.Fatalf("GetDoc returned error: %v", err)
	}

	if doc == nil {
		t.Fatal("expected non-nil Doc")
	}

	if doc.ProjectID != 2 {
		t.Errorf("expected project id 2, but got %d", doc.ProjectID)
	}

	if doc.Parent != nil {
		t.Errorf("expected nil parent, but got %v", doc.Parent)
	}
}

var testDocListColumns = []string{"id", "display_id", "type", "title", "status", "parent_display_id", "project_id", "created_at"}

var testDocDetailColumns = []string{
	"id", "display_id", "type", "title", "body", "status",
	"project_id", "workspace_id", "parent_id", "created_at",
	"parent_display_id", "parent_project_id",
}

func newDocsPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	return mockPool
}

func TestListDocs_EmptyReturnsNonNilSlice(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`).
		WithArgs(1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(testDocListColumns))

	docs, err := ListDocs(context.Background(), pool, 1, nil, 50, 0)

	if err != nil {
		t.Fatalf("ListDocs returned error: %v", err)
	}

	if docs == nil {
		t.Fatal("expected non-nil empty slice")
	}

	if len(docs) != 0 {
		t.Fatalf("expected empty slice, got %d docs", len(docs))
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListDocs_ScanError(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`).
		WithArgs(1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(testDocListColumns).
			AddRow("not-an-int", "DGR-1", "adr", "Title", "proposed", nil, 1, time.Now()))

	docs, err := ListDocs(context.Background(), pool, 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected scan error, got nil")
	}

	if docs != nil {
		t.Errorf("expected nil docs on error, got %v", docs)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListDocs_QueryError(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`).
		WithArgs(1, nil, 50, 0).
		WillReturnError(errors.New("connection lost"))

	docs, err := ListDocs(context.Background(), pool, 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected query error, got nil")
	}

	if docs != nil {
		t.Errorf("expected nil docs on error, got %v", docs)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListDocs_RowsError(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`).
		WithArgs(1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(testDocListColumns).
			AddRow(1, "DGR-1", "adr", "Title", "proposed", nil, 1, time.Now()).
			CloseError(errors.New("stream broken")))

	docs, err := ListDocs(context.Background(), pool, 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected rows error, got nil")
	}

	if docs != nil {
		t.Errorf("expected nil docs on error, got %v", docs)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListDocs_ProjectScopedArgs(t *testing.T) {
	pool := newDocsPool(t)

	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`).
		WithArgs(7, 5, 25, 10).
		WillReturnRows(pgxmock.NewRows(testDocListColumns).
			AddRow(2, "MFP-2", "adr", "Scoped", "approved", nil, 5, created))

	projectID := 5

	docs, err := ListDocs(context.Background(), pool, 7, &projectID, 25, 10)

	if err != nil {
		t.Fatalf("ListDocs returned error: %v", err)
	}

	if len(docs) != 1 || docs[0].ProjectID != 5 || docs[0].DisplayID != "MFP-2" {
		t.Fatalf("unexpected docs: %+v", docs)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestGetDocJSON_CrossWorkspaceDisplayIDNotFound(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status, d\.project_id, d\.workspace_id, d\.parent_id, d\.created_at, p\.display_id, p\.project_id FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id WHERE d\.display_id = \$1 AND d\.workspace_id = \$2`).
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows(testDocDetailColumns))

	doc, err := GetDocJSON(context.Background(), pool, "DGR-3", 1, nil)

	if !errors.Is(err, ErrDocNotFound) {
		t.Fatalf("expected ErrDocNotFound, got %v", err)
	}

	if doc != nil {
		t.Errorf("expected nil doc, got %v", doc)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestGetDocJSON_ParentDisplayIDSameProjectScope(t *testing.T) {
	pool := newDocsPool(t)

	body := "child body"
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	parentID := 4
	parentDisplayID := "DGR-4"
	parentProjectID := 5

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status, d\.project_id, d\.workspace_id, d\.parent_id, d\.created_at, p\.display_id, p\.project_id FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id WHERE d\.display_id = \$1 AND d\.workspace_id = \$2`).
		WithArgs("DGR-5", 1).
		WillReturnRows(pgxmock.NewRows(testDocDetailColumns).
			AddRow(5, "DGR-5", "adr", "Child", &body, "proposed", 5, 1, &parentID, created, &parentDisplayID, &parentProjectID))

	projectID := 5

	doc, err := GetDocJSON(context.Background(), pool, "DGR-5", 1, &projectID)

	if err != nil {
		t.Fatalf("GetDocJSON returned error: %v", err)
	}

	if doc.ParentID == nil || *doc.ParentID != 4 {
		t.Errorf("expected parentId 4, got %v", doc.ParentID)
	}

	if doc.ParentDisplayID == nil || *doc.ParentDisplayID != "DGR-4" {
		t.Errorf("expected parentDisplayId DGR-4, got %v", doc.ParentDisplayID)
	}

	if doc.Parent != nil {
		t.Errorf("expected nil Parent, got %v", doc.Parent)
	}

	if !doc.CreatedAt.Equal(created) {
		t.Errorf("expected createdAt %v, got %v", created, doc.CreatedAt)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestGetDocJSON_ParentDisplayIDOtherProjectOmitted(t *testing.T) {
	pool := newDocsPool(t)

	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	parentID := 4
	parentDisplayID := "OTHER-4"
	parentProjectID := 9

	pool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status, d\.project_id, d\.workspace_id, d\.parent_id, d\.created_at, p\.display_id, p\.project_id FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id WHERE d\.display_id = \$1 AND d\.workspace_id = \$2`).
		WithArgs("DGR-5", 1).
		WillReturnRows(pgxmock.NewRows(testDocDetailColumns).
			AddRow(5, "DGR-5", "adr", "Child", nil, "proposed", 5, 1, &parentID, created, &parentDisplayID, &parentProjectID))

	projectID := 5

	doc, err := GetDocJSON(context.Background(), pool, "DGR-5", 1, &projectID)

	if err != nil {
		t.Fatalf("GetDocJSON returned error: %v", err)
	}

	if doc.ParentID == nil || *doc.ParentID != 4 {
		t.Errorf("expected parentId 4, got %v", doc.ParentID)
	}

	if doc.ParentDisplayID != nil {
		t.Errorf("expected parentDisplayId omitted outside project scope, got %s", *doc.ParentDisplayID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListDocs_NegativeLimitReturnsNoRows(t *testing.T) {
	pool := newDocsPool(t)

	pool.ExpectQuery(docListQueryPattern).
		WithArgs(1, nil, 0, 0).
		WillReturnRows(pgxmock.NewRows(testDocListColumns))

	docs, err := ListDocs(context.Background(), pool, 1, nil, -10, 0)

	if err != nil {
		t.Fatalf("ListDocs returned error: %v", err)
	}

	if docs == nil {
		t.Fatal("expected non-nil empty slice")
	}

	if len(docs) != 0 {
		t.Fatalf("expected no docs, got %d", len(docs))
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
