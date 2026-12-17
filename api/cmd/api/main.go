package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/mbaquerizo/dagger/internal/db"
	"github.com/mbaquerizo/dagger/internal/docs"
	"github.com/mbaquerizo/dagger/internal/httpx"
	"github.com/mbaquerizo/dagger/internal/issues"
	"github.com/mbaquerizo/dagger/internal/mcp"
	"github.com/mbaquerizo/dagger/internal/publish"
	"github.com/mbaquerizo/dagger/internal/search"
	"github.com/mbaquerizo/dagger/internal/session"
)

type routerPool interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func main() {
	godotenv.Load()

	databaseURL := os.Getenv("DB_URL")

	if databaseURL == "" {
		log.Fatal("DB_URL environment variable is required")
	}

	baseURL := os.Getenv("BASE_URL")

	if baseURL == "" {
		log.Fatalf("BASE_URL environment variable is required")
	}

	supabaseURL := os.Getenv("SUPABASE_URL")

	if supabaseURL == "" {
		log.Fatal("SUPABASE_URL environment variable is required")
	}

	allowedOrigin := os.Getenv("ALLOWED_ORIGIN")

	pool, err := db.Connect(databaseURL)

	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}

	defer pool.Close()

	logger := httpx.NewLoggerFromEnv()

	r := newRouter(pool, baseURL, supabaseURL, allowedOrigin, logger)

	log.Println("server starting on :8080")

	http.ListenAndServe(":8080", r)
}

func newRouter(pool routerPool, baseURL, supabaseURL, allowedOrigin string, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	// Must stay first: it covers /healthz, and logging (DGR-41) registered
	// before it would miss the request ID.
	r.Use(httpx.RequestID())
	// Before auth so /healthz and 401 responses are logged too.
	r.Use(httpx.Logging(logger))
	r.Use(httpx.CORS(allowedOrigin))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Agent routes: dgr_* API keys. Workspace-scoped, or project-scoped when
	// the key is project-scoped. No user in context.
	r.Group(func(r chi.Router) {
		r.Use(auth.NewMiddleware(pool))

		r.Post("/api/v1/publish", publish.NewHandler(pool, baseURL))

		r.Get("/api/v1/agent/issues/{displayId}", issues.NewGetIssueHandler(pool))

		r.Get("/api/v1/agent/docs/{displayId}", docs.NewGetDocHandler(pool))

		r.Patch("/api/v1/docs/{displayId}", docs.NewUpdateDocHandler(pool))

		r.Post("/api/v1/agent/mcp", mcp.NewMCPHandler(pool, baseURL))

		r.Get("/api/v1/issues", issues.NewListIssuesHandler(pool))

		r.Patch("/api/v1/issues/{displayId}/status", issues.NewUpdateIssueStatusHandler(pool))

		r.Patch("/api/v1/issues/{displayId}", issues.NewUpdateIssueHandler(pool))

		r.Post("/api/v1/issues/relations", issues.NewAddIssueRelationHandler(pool))
	})

	// Read routes shared by agents (dgr_ API keys) and humans (Supabase JWT).
	// Each path is registered exactly once: chi shares one routing tree across
	// groups and silently overwrites a duplicate method+pattern registration.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAPIKeyOrUser(pool, supabaseURL))

		r.Get("/api/v1/docs", docs.NewListDocsHandler(pool))
		r.Get("/api/v1/docs/{displayId}", docs.NewGetDocJSONHandler(pool))
		r.Get("/api/v1/issues/{displayId}", issues.NewGetIssueJSONHandler(pool))
		r.Get("/api/v1/search", search.NewSearchHandler(pool))
	})

	jwtMiddleware := auth.NewJWTMiddleware(supabaseURL)

	// Human workspace routes: Supabase JWT, workspace in context, no project.
	r.Group(func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Use(auth.NewRequireUser(pool))

		r.Get("/api/v1/me", session.NewMeHandler(pool))

		r.Post("/api/v1/session", session.NewSessionHandler(pool))
	})

	// Human project routes: Supabase JWT, workspace + project in context.
	r.Group(func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Use(auth.NewRequireProject(pool))

		r.Get("/api/v1/projects/{projectSlug}/issues", issues.NewListIssuesHandler(pool))
	})

	return r
}
