-- Project slugs are unique per workspace; display IDs are no longer derived
-- from the slug but from an immutable display_prefix.
ALTER TABLE projects ADD COLUMN display_prefix TEXT;

-- Backfill verbatim: existing display IDs were generated from slug, so this
-- keeps every historical ID byte-identical.
UPDATE projects SET display_prefix = slug;

ALTER TABLE projects ALTER COLUMN display_prefix SET NOT NULL;

ALTER TABLE projects ADD CONSTRAINT projects_workspace_display_prefix_key UNIQUE (workspace_id, display_prefix);

ALTER TABLE projects DROP CONSTRAINT projects_slug_key;

ALTER TABLE projects ADD CONSTRAINT projects_workspace_slug_key UNIQUE (workspace_id, slug);
