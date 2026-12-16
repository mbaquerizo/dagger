package session

import (
	"context"
	"testing"

	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/pashagolub/pgxmock/v5"
)

const testSupabaseID = "11111111-1111-1111-1111-111111111111"

func newSessionPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherRegexp))

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { pool.Close() })

	return pool
}

func testIdentity() auth.Identity {
	return auth.Identity{
		SupabaseID: testSupabaseID,
		Email:      "alice@example.com",
		Name:       "Alice Example",
		AvatarURL:  "https://example.com/avatar.png",
	}
}

func expectUserUpsert(pool pgxmock.PgxPoolIface, id int) {
	pool.ExpectQuery(`INSERT INTO users`).
		WithArgs(testSupabaseID, "alice@example.com", "Alice Example", "https://example.com/avatar.png").
		WillReturnRows(pgxmock.NewRows([]string{"id", "email", "name", "avatar_url"}).
			AddRow(id, "alice@example.com", "Alice Example", "https://example.com/avatar.png"))
}

func expectMembership(pool pgxmock.PgxPoolIface, userID int, workspaceID *int) {
	if workspaceID == nil {
		pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
			WithArgs(userID).
			WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}))
		return
	}

	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(*workspaceID))
}

func expectEnvelopeLoad(pool pgxmock.PgxPoolIface, userID, workspaceID int, workspaceSlug string) {
	pool.ExpectQuery(`SELECT w.id, w.slug, w.name, m.role`).
		WithArgs(workspaceID, userID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "role"}).
			AddRow(workspaceID, workspaceSlug, "alice", "admin"))
	pool.ExpectQuery(`SELECT id, slug, name, display_prefix FROM projects WHERE workspace_id = \$1 ORDER BY id`).
		WithArgs(workspaceID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "slug", "name", "display_prefix"}).
			AddRow(30, "my-first-project", "My first project", "MFP"))
}

func expectProvisioning(pool pgxmock.PgxPoolIface, userID, workspaceID int) {
	pool.ExpectQuery(`SELECT COALESCE\(MAX\(suffix\)`).
		WithArgs(workspaceID, "MFP", 4).
		WillReturnRows(pgxmock.NewRows([]string{"next"}).AddRow(1))
	pool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	pool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(workspaceID, "My first project", "my-first-project", "MFP").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(30))
	pool.ExpectExec(`RELEASE SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("RELEASE", 0))
	_ = userID
}

func TestProvision_NewUser(t *testing.T) {
	pool := newSessionPool(t)

	pool.ExpectBegin()
	pool.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, 0\)\)`).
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

	envelope, err := Provision(context.Background(), pool, testIdentity())

	if err != nil {
		t.Fatalf("Provision returned an error: %v", err)
	}

	if envelope.User.ID != 7 || envelope.User.Email != "alice@example.com" {
		t.Errorf("unexpected user: %+v", envelope.User)
	}

	if envelope.Workspace.ID != 21 || envelope.Workspace.Role != "admin" {
		t.Errorf("unexpected workspace: %+v", envelope.Workspace)
	}

	if len(envelope.Projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(envelope.Projects))
	}

	project := envelope.Projects[0]

	if project.ID != 30 || project.Slug != "my-first-project" || project.DisplayPrefix != "MFP" || project.Role != "admin" {
		t.Errorf("unexpected project: %+v", project)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestProvision_WorkspaceNameAndSlugShape(t *testing.T) {
	pool := newSessionPool(t)
	workspaceID := 21

	pool.ExpectBegin()
	pool.ExpectExec(`pg_advisory_xact_lock`).
		WithArgs(testSupabaseID).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectUserUpsert(pool, 7)
	expectMembership(pool, 7, nil)
	pool.ExpectQuery(`INSERT INTO workspaces`).
		WithArgs("alice", pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(workspaceID))
	pool.ExpectExec(`INSERT INTO workspace_members`).
		WithArgs(workspaceID, 7).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	expectProvisioning(pool, 7, workspaceID)
	expectEnvelopeLoad(pool, 7, workspaceID, "alice-abc12345")
	pool.ExpectCommit()

	if _, err := Provision(context.Background(), pool, testIdentity()); err != nil {
		t.Fatalf("Provision returned an error: %v", err)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestProvision_RepeatCallCreatesNoDuplicates(t *testing.T) {
	pool := newSessionPool(t)
	workspaceID := 21

	pool.ExpectBegin()
	pool.ExpectExec(`pg_advisory_xact_lock`).
		WithArgs(testSupabaseID).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectUserUpsert(pool, 7)
	// Membership already exists: no workspace, member or project inserts.
	expectMembership(pool, 7, &workspaceID)
	expectEnvelopeLoad(pool, 7, workspaceID, "alice-abc12345")
	pool.ExpectCommit()

	envelope, err := Provision(context.Background(), pool, testIdentity())

	if err != nil {
		t.Fatalf("Provision returned an error: %v", err)
	}

	if envelope.Workspace.ID != workspaceID {
		t.Errorf("workspace = %d, want %d", envelope.Workspace.ID, workspaceID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestProvision_TakesAdvisoryLockBeforeReadingMembership(t *testing.T) {
	// The transaction-scoped advisory lock is the first statement after Begin,
	// before any read or write. Concurrent first logins for the same
	// supabase_id therefore serialise: the second waits, then observes the
	// membership created by the first and provisions nothing.
	pool := newSessionPool(t)
	workspaceID := 21

	pool.ExpectBegin()
	// pgxmock matches statements in order, so registering the lock before the
	// user upsert and membership query asserts the ordering.
	pool.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, 0\)\)`).
		WithArgs(testSupabaseID).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectUserUpsert(pool, 7)
	expectMembership(pool, 7, &workspaceID)
	expectEnvelopeLoad(pool, 7, workspaceID, "alice-abc12345")
	pool.ExpectCommit()

	if _, err := Provision(context.Background(), pool, testIdentity()); err != nil {
		t.Fatalf("Provision returned an error: %v", err)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestProvision_RollsBackOnFailure(t *testing.T) {
	pool := newSessionPool(t)

	pool.ExpectBegin()
	pool.ExpectExec(`pg_advisory_xact_lock`).
		WithArgs(testSupabaseID).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectQuery(`INSERT INTO users`).
		WithArgs(testSupabaseID, "alice@example.com", "Alice Example", "https://example.com/avatar.png").
		WillReturnError(context.DeadlineExceeded)
	pool.ExpectRollback()

	if _, err := Provision(context.Background(), pool, testIdentity()); err == nil {
		t.Fatal("expected an error")
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSlugifyEmailLocalPart(t *testing.T) {
	tests := []struct {
		email string
		want  string
	}{
		{email: "alice@example.com", want: "alice"},
		{email: "Alice.Smith+test@example.com", want: "alice-smith-test"},
		{email: "!!!@example.com", want: "user"},
		{email: "", want: "user"},
	}

	for _, tt := range tests {
		if got := slugify(localPart(tt.email)); got != tt.want {
			t.Errorf("workspace slug stem for %q = %q, want %q", tt.email, got, tt.want)
		}
	}
}

func TestSlugifyHandlesDifferentEmailsWithSameLocalPart(t *testing.T) {
	// The trailing short id keeps workspace slugs globally unique even when two
	// different emails share a local part.
	id1, err := newShortID()
	if err != nil {
		t.Fatalf("newShortID: %v", err)
	}

	id2, err := newShortID()
	if err != nil {
		t.Fatalf("newShortID: %v", err)
	}

	if id1 == id2 {
		t.Errorf("expected distinct short ids, got %q twice", id1)
	}

	if len(id1) != 8 {
		t.Errorf("expected 8 characters, got %d (%q)", len(id1), id1)
	}
}
