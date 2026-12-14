package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// fallbackPrefix is used when a project name contains no usable characters.
	fallbackPrefix = "PRJ"

	// prefixBaseLen is the number of initials taken from the project name.
	prefixBaseLen = 3

	// maxPrefixAttempts bounds retries when a concurrent caller claims the same
	// prefix between our lookup and our insert.
	maxPrefixAttempts = 5

	// displayPrefixConstraint is the unique constraint Create retries against.
	displayPrefixConstraint = "projects_workspace_display_prefix_key"
)

// Project is the minimal identifying shape returned by Create.
type Project struct {
	ID            int
	Slug          string
	DisplayPrefix string
}

type txIface interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// GenerateSlug turns a project name into a URL-safe slug. It is unique only
// within a workspace.
func GenerateSlug(name string) string {
	var b strings.Builder

	separator := false

	for _, r := range strings.ToLower(name) {
		if isASCIIAlnum(r) {
			if separator && b.Len() > 0 {
				b.WriteByte('-')
			}

			b.WriteByte(byte(r))
			separator = false

			continue
		}

		separator = true
	}

	if b.Len() == 0 {
		return "project"
	}

	return b.String()
}

// GenerateDisplayPrefix returns the human-readable stem for a project's IDs,
// for example "My first project" -> "MFP". It is not unique on its own; Create
// appends an incrementing number when the stem is already taken.
func GenerateDisplayPrefix(name string) string {
	return displayPrefixBase(name)
}

// Create inserts a project into the caller's transaction, generating its slug
// and a unique display prefix. Taken prefixes are numbered from 2 upwards. The
// insert runs behind a savepoint, because a uniqueness violation would
// otherwise abort the caller's transaction.
func Create(ctx context.Context, tx txIface, workspaceID int, name string) (*Project, error) {
	slug := GenerateSlug(name)
	base := GenerateDisplayPrefix(name)

	for attempt := 0; attempt < maxPrefixAttempts; attempt++ {
		prefix, err := nextDisplayPrefix(ctx, tx, workspaceID, base)
		if err != nil {
			return nil, err
		}

		if _, err := tx.Exec(ctx, "SAVEPOINT project_create"); err != nil {
			return nil, fmt.Errorf("creating savepoint: %w", err)
		}

		var id int

		err = tx.QueryRow(ctx, `
			INSERT INTO projects (workspace_id, name, slug, display_prefix)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, workspaceID, name, slug, prefix).Scan(&id)

		if err != nil {
			if isDisplayPrefixConflict(err) {
				if _, rollbackErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT project_create"); rollbackErr != nil {
					return nil, fmt.Errorf("rolling back prefix attempt: %w", rollbackErr)
				}

				continue
			}

			return nil, fmt.Errorf("inserting project: %w", err)
		}

		if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT project_create"); err != nil {
			return nil, fmt.Errorf("releasing savepoint: %w", err)
		}

		return &Project{ID: id, Slug: slug, DisplayPrefix: prefix}, nil
	}

	return nil, fmt.Errorf("allocating display prefix: %s still taken after %d attempts", base, maxPrefixAttempts)
}

// nextDisplayPrefix returns base when it is free within the workspace, otherwise
// base followed by one more than the highest numeric suffix in use, so "DGR" ->
// "DGR2". Prefixes are scoped to the workspace: another organisation using the
// same stem does not shift this workspace's numbering.
func nextDisplayPrefix(ctx context.Context, tx txIface, workspaceID int, base string) (string, error) {
	var next int

	err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(suffix), 0) + 1
		FROM (
			SELECT CASE
				WHEN display_prefix = $2 THEN 1
				ELSE SUBSTRING(display_prefix FROM $3)::int
			END AS suffix
			FROM projects
			WHERE workspace_id = $1
			  AND (
				display_prefix = $2
				OR (display_prefix LIKE $2 || '%' AND SUBSTRING(display_prefix FROM $3) ~ '^[0-9]+$')
			  )
		) taken
	`, workspaceID, base, len(base)+1).Scan(&next)

	if err != nil {
		return "", fmt.Errorf("looking up display prefix: %w", err)
	}

	if next <= 1 {
		return base, nil
	}

	return fmt.Sprintf("%s%d", base, next), nil
}

func displayPrefixBase(name string) string {
	var b strings.Builder

	for _, field := range strings.Fields(name) {
		for _, r := range field {
			if isASCIIAlnum(r) {
				b.WriteByte(byte(toUpper(r)))

				break
			}
		}

		if b.Len() >= prefixBaseLen {
			break
		}
	}

	if b.Len() == 0 {
		return fallbackPrefix
	}

	return b.String()
}

func isDisplayPrefixConflict(err error) bool {
	var pgErr *pgconn.PgError

	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == "23505" && pgErr.ConstraintName == displayPrefixConstraint
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func toUpper(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}

	return r
}
