package session

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/mbaquerizo/dagger/internal/projects"
)

const defaultProjectName = "My first project"

type User struct {
	ID        int    `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

type Workspace struct {
	ID   int    `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Project struct {
	ID            int    `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	DisplayPrefix string `json:"displayPrefix"`
}

type Envelope struct {
	User      User      `json:"user"`
	Workspace Workspace `json:"workspace"`
	Projects  []Project `json:"projects"`
}

type poolIface interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowsQuerier interface {
	rowQuerier
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Load reads the session envelope for an already-provisioned user. It issues
// only SELECT statements.
func Load(ctx context.Context, q rowsQuerier, userID int, workspaceID int) (*Envelope, error) {
	var user User

	err := q.QueryRow(ctx,
		`SELECT id, email, COALESCE(name, ''), COALESCE(avatar_url, '') FROM users WHERE id = $1`,
		userID).Scan(&user.ID, &user.Email, &user.Name, &user.AvatarURL)

	if err != nil {
		return nil, err
	}

	return loadEnvelope(ctx, q, user, workspaceID)
}

// Provision upserts the user by supabase_id and, when the user has no workspace
// membership, creates a personal workspace, an admin membership and a default
// project. A transaction-scoped advisory lock keyed on supabase_id serialises
// concurrent first logins so nothing is duplicated.
func Provision(ctx context.Context, pool poolIface, identity auth.Identity) (*Envelope, error) {
	tx, err := pool.Begin(ctx)

	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		identity.SupabaseID); err != nil {
		return nil, fmt.Errorf("acquiring advisory lock: %w", err)
	}

	var user User

	err = tx.QueryRow(ctx, `
		INSERT INTO users (supabase_id, email, name, avatar_url, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (supabase_id) DO UPDATE SET
			email = EXCLUDED.email,
			name = EXCLUDED.name,
			avatar_url = EXCLUDED.avatar_url,
			updated_at = NOW()
		RETURNING id, email, COALESCE(name, ''), COALESCE(avatar_url, '')
	`, identity.SupabaseID, identity.Email, identity.Name, identity.AvatarURL).
		Scan(&user.ID, &user.Email, &user.Name, &user.AvatarURL)

	if err != nil {
		return nil, fmt.Errorf("upserting user: %w", err)
	}

	var workspaceID int

	err = tx.QueryRow(ctx,
		`SELECT workspace_id FROM workspace_members WHERE user_id = $1 ORDER BY workspace_id LIMIT 1`,
		user.ID).Scan(&workspaceID)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		workspaceID, err = provisionPersonalWorkspace(ctx, tx, user.ID, identity.Email)

		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("reading workspace membership: %w", err)
	}

	envelope, err := loadEnvelope(ctx, tx, user, workspaceID)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	return envelope, nil
}

func provisionPersonalWorkspace(ctx context.Context, tx pgx.Tx, userID int, email string) (int, error) {
	local := localPart(email)
	shortID, err := newShortID()

	if err != nil {
		return 0, fmt.Errorf("generating workspace id: %w", err)
	}

	slug := slugify(local) + "-" + shortID

	var workspaceID int

	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (name, slug) VALUES ($1, $2) RETURNING id`,
		local, slug).Scan(&workspaceID)

	if err != nil {
		return 0, fmt.Errorf("creating workspace: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'admin')`,
		workspaceID, userID); err != nil {
		return 0, fmt.Errorf("creating workspace membership: %w", err)
	}

	if _, err := projects.Create(ctx, tx, workspaceID, defaultProjectName); err != nil {
		return 0, fmt.Errorf("creating default project: %w", err)
	}

	return workspaceID, nil
}

func loadEnvelope(ctx context.Context, q rowsQuerier, user User, workspaceID int) (*Envelope, error) {
	var workspace Workspace

	err := q.QueryRow(ctx, `
		SELECT w.id, w.slug, w.name, m.role
		FROM workspaces w
		JOIN workspace_members m ON m.workspace_id = w.id
		WHERE w.id = $1 AND m.user_id = $2
	`, workspaceID, user.ID).Scan(&workspace.ID, &workspace.Slug, &workspace.Name, &workspace.Role)

	if err != nil {
		return nil, fmt.Errorf("reading workspace: %w", err)
	}

	rows, err := q.Query(ctx,
		`SELECT id, slug, name, display_prefix FROM projects WHERE workspace_id = $1 ORDER BY id`,
		workspaceID)

	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}

	defer rows.Close()

	projectList := []Project{}

	for rows.Next() {
		project := Project{Role: workspace.Role}

		if err := rows.Scan(&project.ID, &project.Slug, &project.Name, &project.DisplayPrefix); err != nil {
			return nil, fmt.Errorf("scanning project: %w", err)
		}

		projectList = append(projectList, project)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating projects: %w", err)
	}

	return &Envelope{User: user, Workspace: workspace, Projects: projectList}, nil
}

func localPart(email string) string {
	if at := strings.Index(email, "@"); at > 0 {
		return email[:at]
	}

	if email == "" {
		return "user"
	}

	return email
}

func slugify(value string) string {
	var b strings.Builder

	separator := false

	for _, r := range strings.ToLower(value) {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')

		if isAlnum {
			if separator && b.Len() > 0 {
				b.WriteByte('-')
			}

			b.WriteRune(r)
			separator = false

			continue
		}

		separator = true
	}

	if b.Len() == 0 {
		return "user"
	}

	return b.String()
}

func newShortID() (string, error) {
	buf := make([]byte, 5)

	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)

	return strings.ToLower(encoded), nil
}
