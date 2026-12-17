package search

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type poolIface interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Search runs one full-text query across issues and docs and returns the hits
// ranked by cover density, so terms that appear close together score higher.
// The query is passed through websearch_to_tsquery, which never raises a syntax
// error on user input. A negative limit is treated as zero and returns no rows;
// handlers reject it before calling.
func Search(ctx context.Context, pool poolIface, q string, workspaceID int, authProjectID *int, limit, offset int) ([]SearchResult, error) {
	query := strings.TrimSpace(q)

	if utf8.RuneCountInString(query) < MinQueryLength {
		return nil, ErrQueryTooShort
	}

	if limit < 0 {
		limit = 0
	}

	var projectArg any

	if authProjectID != nil {
		projectArg = *authProjectID
	}

	rows, err := pool.Query(ctx, `
		WITH matches AS (
			SELECT 'issue'::text AS type, i.id, i.display_id, i.title, i.status, i.project_id,
			       ts_rank_cd(i.search_tsv, websearch_to_tsquery('english', $1)) AS rank,
			       ts_headline('english', coalesce(i.body, i.title),
			                   websearch_to_tsquery('english', $1),
			                   'MaxWords=35,StartSel=<b>,StopSel=</b>') AS snippet
			FROM issues i
			WHERE i.workspace_id = $2
			  AND ($3::int IS NULL OR i.project_id = $3)
			  AND i.search_tsv @@ websearch_to_tsquery('english', $1)
			UNION ALL
			SELECT 'doc', d.id, d.display_id, d.title, d.status, d.project_id,
			       ts_rank_cd(d.search_tsv, websearch_to_tsquery('english', $1)),
			       ts_headline('english', coalesce(d.body, d.title),
			                   websearch_to_tsquery('english', $1),
			                   'MaxWords=35,StartSel=<b>,StopSel=</b>')
			FROM docs d
			WHERE d.workspace_id = $2
			  AND ($3::int IS NULL OR d.project_id = $3)
			  AND d.search_tsv @@ websearch_to_tsquery('english', $1)
		)
		SELECT type, id, display_id, title, status, project_id, rank, snippet
		FROM matches
		ORDER BY rank DESC, type ASC, id ASC
		LIMIT $4 OFFSET $5
	`, query, workspaceID, projectArg, limit, offset)

	if err != nil {
		return nil, fmt.Errorf("querying search matches: %w", err)
	}

	defer rows.Close()

	results := make([]SearchResult, 0, limit)

	for rows.Next() {
		var result SearchResult

		err := rows.Scan(
			&result.Type,
			&result.ID,
			&result.DisplayID,
			&result.Title,
			&result.Status,
			&result.ProjectID,
			&result.Rank,
			&result.Snippet,
		)

		if err != nil {
			return nil, fmt.Errorf("scanning search match: %w", err)
		}

		results = append(results, result)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating search matches: %w", err)
	}

	return results, nil
}
