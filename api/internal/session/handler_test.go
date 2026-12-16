package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/pashagolub/pgxmock/v5"
)

func TestMeHandler_Provisioned(t *testing.T) {
	pool := newSessionPool(t)

	pool.ExpectQuery(`SELECT id, email, COALESCE\(name, ''\), COALESCE\(avatar_url, ''\) FROM users WHERE id = \$1`).
		WithArgs(7).
		WillReturnRows(pgxmock.NewRows([]string{"id", "email", "name", "avatar_url"}).
			AddRow(7, "alice@example.com", "Alice Example", "https://example.com/avatar.png"))
	pool.ExpectQuery(`SELECT w.id, w.slug, w.name, m.role`).
		WithArgs(21, 7).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "role"}).
			AddRow(21, "alice-abc12345", "alice", "admin"))
	pool.ExpectQuery(`SELECT id, slug, name, display_prefix FROM projects WHERE workspace_id = \$1 ORDER BY id`).
		WithArgs(21).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "display_prefix"}).
			AddRow(30, "my-first-project", "My first project", "MFP"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	ctx := auth.WithUserID(context.Background(), 7)
	ctx = auth.WithWorkspaceID(ctx, 21)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	NewMeHandler(pool)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		User      map[string]any   `json:"user"`
		Workspace map[string]any   `json:"workspace"`
		Projects  []map[string]any `json:"projects"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if body.User["email"] != "alice@example.com" || body.User["avatarUrl"] != "https://example.com/avatar.png" {
		t.Errorf("unexpected user: %v", body.User)
	}

	if body.Workspace["slug"] != "alice-abc12345" || body.Workspace["role"] != "admin" {
		t.Errorf("unexpected workspace: %v", body.Workspace)
	}

	if len(body.Projects) != 1 {
		t.Fatalf("expected projects array of length 1, got %v", body.Projects)
	}

	if body.Projects[0]["displayPrefix"] != "MFP" || body.Projects[0]["role"] != "admin" {
		t.Errorf("unexpected project: %v", body.Projects[0])
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestMeHandler_UnprovisionedReturns404(t *testing.T) {
	pool := newSessionPool(t)

	pool.ExpectQuery(`SELECT id, email, COALESCE\(name, ''\), COALESCE\(avatar_url, ''\) FROM users WHERE id = \$1`).
		WithArgs(7).
		WillReturnRows(pgxmock.NewRows([]string{"id", "email", "name", "avatar_url"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	ctx := auth.WithUserID(context.Background(), 7)
	ctx = auth.WithWorkspaceID(ctx, 21)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	NewMeHandler(pool)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if rec.Body.String() != notProvisionedBody {
		t.Errorf("body = %q, want %q", rec.Body.String(), notProvisionedBody)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestMeHandler_DoesNotWrite(t *testing.T) {
	pool := newSessionPool(t)

	// Only SELECT expectations. Any write would fail the request because no
	// ExpectExec was registered.
	pool.ExpectQuery(`SELECT id, email, COALESCE\(name, ''\), COALESCE\(avatar_url, ''\) FROM users WHERE id = \$1`).
		WithArgs(7).
		WillReturnRows(pgxmock.NewRows([]string{"id", "email", "name", "avatar_url"}).
			AddRow(7, "alice@example.com", "Alice Example", ""))
	pool.ExpectQuery(`SELECT w.id, w.slug, w.name, m.role`).
		WithArgs(21, 7).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "role"}).
			AddRow(21, "alice-abc12345", "alice", "admin"))
	pool.ExpectQuery(`SELECT id, slug, name, display_prefix FROM projects WHERE workspace_id = \$1 ORDER BY id`).
		WithArgs(21).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "display_prefix"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	ctx := auth.WithUserID(context.Background(), 7)
	ctx = auth.WithWorkspaceID(ctx, 21)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	NewMeHandler(pool)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]any

	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	projects, ok := body["projects"].([]any)

	if !ok || len(projects) != 0 {
		t.Errorf("expected empty projects array, got %v", body["projects"])
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSessionHandler_ProvisionsAndReturnsEnvelope(t *testing.T) {
	pool := newSessionPool(t)

	pool.ExpectBegin()
	pool.ExpectExec(`pg_advisory_xact_lock`).
		WithArgs(testSupabaseID).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectUserUpsert(pool, 7)
	expectMembership(pool, 7, nil)
	pool.ExpectQuery(`INSERT INTO workspaces`).
		WithArgs("alice", pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(21))
	pool.ExpectExec(`INSERT INTO workspace_members`).
		WithArgs(21, 7).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	expectProvisioning(pool, 7, 21)
	expectEnvelopeLoad(pool, 7, 21, "alice-abc12345")
	pool.ExpectCommit()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/session", nil)
	req = req.WithContext(auth.WithIdentity(context.Background(), testIdentity()))
	rec := httptest.NewRecorder()

	NewSessionHandler(pool)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var envelope Envelope

	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if envelope.Workspace.ID != 21 || len(envelope.Projects) != 1 {
		t.Errorf("unexpected envelope: %+v", envelope)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSessionHandler_MissingIdentityReturns401(t *testing.T) {
	pool := newSessionPool(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/session", nil)
	rec := httptest.NewRecorder()

	NewSessionHandler(pool)(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}
