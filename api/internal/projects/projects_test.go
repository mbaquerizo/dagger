package projects

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v5"
)

func TestGenerateSlug(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "default project", input: "My first project", want: "my-first-project"},
		{name: "trims punctuation", input: "  Hello, World!  ", want: "hello-world"},
		{name: "collapses separators", input: "C++ / Go", want: "c-go"},
		{name: "keeps digits", input: "Q4 2026 Plan", want: "q4-2026-plan"},
		{name: "non ascii stripped", input: "Über Café", want: "ber-caf"},
		{name: "empty falls back", input: "", want: "project"},
		{name: "no usable characters", input: "!!!", want: "project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GenerateSlug(tt.input); got != tt.want {
				t.Errorf("GenerateSlug(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGenerateDisplayPrefix(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "initials", input: "My first project", want: "MFP"},
		{name: "single word", input: "dagger", want: "D"},
		{name: "two words", input: "Road map", want: "RM"},
		{name: "more than three words", input: "one two three four", want: "OTT"},
		{name: "fallback", input: "!!!", want: "PRJ"},
		{name: "leading punctuation", input: "- alpha beta", want: "AB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GenerateDisplayPrefix(tt.input); got != tt.want {
				t.Errorf("GenerateDisplayPrefix(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestCreate_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectBegin()
	expectNextDisplayPrefix(mockPool, 1, "MFP", 1)
	mockPool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	mockPool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(1, "My first project", "my-first-project", "MFP").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	mockPool.ExpectExec(`RELEASE SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("RELEASE", 0))

	tx, err := mockPool.Begin(context.Background())

	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	project, err := Create(context.Background(), tx, 1, "My first project")

	if err != nil {
		t.Fatalf("Create returned an error: %v", err)
	}

	if project.ID != 7 {
		t.Errorf("expected project ID 7, but got %d", project.ID)
	}

	if project.Slug != "my-first-project" {
		t.Errorf("expected slug my-first-project, but got %s", project.Slug)
	}

	if project.DisplayPrefix != "MFP" {
		t.Errorf("expected prefix MFP, but got %s", project.DisplayPrefix)
	}
}

func TestCreate_NumbersTakenPrefix(t *testing.T) {
	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectBegin()
	expectNextDisplayPrefix(mockPool, 1, "MFP", 2)
	mockPool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	mockPool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(1, "My first project", "my-first-project", "MFP2").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(9))
	mockPool.ExpectExec(`RELEASE SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("RELEASE", 0))

	tx, err := mockPool.Begin(context.Background())

	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	project, err := Create(context.Background(), tx, 1, "My first project")

	if err != nil {
		t.Fatalf("Create returned an error: %v", err)
	}

	if project.DisplayPrefix != "MFP2" {
		t.Errorf("expected prefix MFP2, but got %s", project.DisplayPrefix)
	}
}

func TestCreate_RetriesOnPrefixConflict(t *testing.T) {
	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectBegin()

	expectNextDisplayPrefix(mockPool, 1, "MFP", 1)
	mockPool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	mockPool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(1, "My first project", "my-first-project", "MFP").
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "projects_workspace_display_prefix_key"})
	mockPool.ExpectExec(`ROLLBACK TO SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("ROLLBACK", 0))

	expectNextDisplayPrefix(mockPool, 1, "MFP", 2)
	mockPool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	mockPool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(1, "My first project", "my-first-project", "MFP2").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(8))
	mockPool.ExpectExec(`RELEASE SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("RELEASE", 0))

	tx, err := mockPool.Begin(context.Background())

	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	project, err := Create(context.Background(), tx, 1, "My first project")

	if err != nil {
		t.Fatalf("Create returned an error: %v", err)
	}

	if project.ID != 8 {
		t.Errorf("expected project ID 8 after retry, but got %d", project.ID)
	}

	if project.DisplayPrefix != "MFP2" {
		t.Errorf("expected prefix MFP2 after retry, but got %s", project.DisplayPrefix)
	}
}

func TestCreate_DoesNotRetryOtherUniqueViolations(t *testing.T) {
	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectBegin()
	expectNextDisplayPrefix(mockPool, 1, "MFP", 1)
	mockPool.ExpectExec(`SAVEPOINT project_create`).
		WillReturnResult(pgxmock.NewResult("SAVEPOINT", 0))
	mockPool.ExpectQuery(`INSERT INTO projects`).
		WithArgs(1, "My first project", "my-first-project", "MFP").
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "projects_workspace_slug_key"})

	tx, err := mockPool.Begin(context.Background())

	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	_, err = Create(context.Background(), tx, 1, "My first project")

	if err == nil {
		t.Fatal("expected Create to return an error, but got none")
	}
}

func expectNextDisplayPrefix(mockPool pgxmock.PgxPoolIface, workspaceID int, base string, next int) {
	mockPool.ExpectQuery(`COALESCE\(MAX\(suffix\)`).
		WithArgs(workspaceID, base, len(base)+1).
		WillReturnRows(pgxmock.NewRows([]string{"next"}).AddRow(next))
}
