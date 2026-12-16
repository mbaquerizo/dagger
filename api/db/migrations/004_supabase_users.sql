-- Links application users to Supabase Auth identities and stores the profile
-- fields the web UI needs. supabase_id mirrors auth.users.id from the JWT sub
-- claim; there is no cross-schema foreign key.
ALTER TABLE users ADD COLUMN supabase_id UUID UNIQUE;

ALTER TABLE users ADD COLUMN avatar_url TEXT;

-- workspace_members is keyed on (workspace_id, user_id); resolving a user's
-- memberships by user_id alone would otherwise seq-scan.
CREATE INDEX IF NOT EXISTS workspace_members_user_id_idx ON workspace_members (user_id);
