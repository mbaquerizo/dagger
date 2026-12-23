-- Full-text search over docs and issues. The tsvector columns are GENERATED
-- ALWAYS ... STORED, so Postgres recomputes them on every INSERT/UPDATE of
-- title or body; application code must never write them.
ALTER TABLE docs
  ADD COLUMN IF NOT EXISTS search_tsv tsvector
  GENERATED ALWAYS AS (
    to_tsvector('english', coalesce(title, '') || ' ' || coalesce(body, ''))
  ) STORED;

CREATE INDEX IF NOT EXISTS idx_docs_search_tsv ON docs USING GIN (search_tsv);

ALTER TABLE issues
  ADD COLUMN IF NOT EXISTS search_tsv tsvector
  GENERATED ALWAYS AS (
    to_tsvector('english', coalesce(title, '') || ' ' || coalesce(body, ''))
  ) STORED;

CREATE INDEX IF NOT EXISTS idx_issues_search_tsv ON issues USING GIN (search_tsv);
