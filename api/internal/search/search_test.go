package search

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v5"
)

func TestSearch_ShortQueryTooShort(t *testing.T) {
	queries := []string{"", " ", "a", " a ", "é"}

	for _, q := range queries {
		t.Run(q, func(t *testing.T) {
			pool := newSearchPool(t)

			results, err := Search(context.Background(), pool, q, 1, nil, 50, 0)

			if !errors.Is(err, ErrQueryTooShort) {
				t.Fatalf("expected ErrQueryTooShort, got %v", err)
			}

			if results != nil {
				t.Errorf("expected nil results, got %v", results)
			}

			if err := pool.ExpectationsWereMet(); err != nil {
				t.Errorf("unexpected database calls: %v", err)
			}
		})
	}
}

func TestSearch_EmptyResultsNonNil(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns))

	results, err := Search(context.Background(), pool, "bug", 1, nil, 50, 0)

	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	if results == nil {
		t.Fatal("expected non-nil empty slice")
	}

	if len(results) != 0 {
		t.Fatalf("expected empty slice, got %d results", len(results))
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSearch_ScanError(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns).
			AddRow("issue", "not-an-int", "DGR-1", "Title", "open", 1, float32(0.1), "snippet"))

	results, err := Search(context.Background(), pool, "bug", 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected scan error, got nil")
	}

	if results != nil {
		t.Errorf("expected nil results on error, got %v", results)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSearch_RowsError(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns).
			AddRow("issue", 1, "DGR-1", "Title", "open", 1, float32(0.1), "snippet").
			CloseError(errors.New("stream broken")))

	results, err := Search(context.Background(), pool, "bug", 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected rows error, got nil")
	}

	if results != nil {
		t.Errorf("expected nil results on error, got %v", results)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSearch_QueryError(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 50, 0).
		WillReturnError(errors.New("connection lost"))

	results, err := Search(context.Background(), pool, "bug", 1, nil, 50, 0)

	if err == nil {
		t.Fatal("expected query error, got nil")
	}

	if results != nil {
		t.Errorf("expected nil results on error, got %v", results)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSearch_ProjectScopedArgs(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 3, 7, 10, 20).
		WillReturnRows(pgxmock.NewRows(searchColumns).
			AddRow("doc", 4, "MFP-4", "Bug doc", "proposed", 7, float32(0.4), "A <b>bug</b>."))

	projectID := 7

	results, err := Search(context.Background(), pool, " bug ", 3, &projectID, 10, 20)

	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	if len(results) != 1 || results[0].Type != "doc" {
		t.Fatalf("unexpected results: %+v", results)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSearch_NegativeLimitReturnsNoRows(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 0, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns))

	results, err := Search(context.Background(), pool, "bug", 1, nil, -5, 0)

	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	if results == nil {
		t.Fatal("expected non-nil empty slice")
	}

	if len(results) != 0 {
		t.Fatalf("expected no results, got %d", len(results))
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
