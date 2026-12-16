package auth

import "context"

type contextKey string

const keyWorkspaceID contextKey = "workspace_id"
const keyProjectID contextKey = "project_id"
const keyKeyID contextKey = "key_id"
const keyUserID contextKey = "user_id"
const keyIdentity contextKey = "supabase_identity"

// Identity is the verified Supabase JWT subject. It is populated by
// NewJWTMiddleware and consumed by NewRequireUser and the session handler.
type Identity struct {
	SupabaseID string
	Email      string
	Name       string
	AvatarURL  string
}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, keyIdentity, identity)
}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(keyIdentity).(Identity)

	return identity, ok
}

func SupabaseUserIDFromContext(ctx context.Context) (string, bool) {
	identity, ok := IdentityFromContext(ctx)

	if !ok || identity.SupabaseID == "" {
		return "", false
	}

	return identity.SupabaseID, true
}

func EmailFromContext(ctx context.Context) (string, bool) {
	identity, ok := IdentityFromContext(ctx)

	if !ok || identity.Email == "" {
		return "", false
	}

	return identity.Email, true
}

func WithUserID(ctx context.Context, userID int) context.Context {
	return context.WithValue(ctx, keyUserID, userID)
}

func UserIDFromContext(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(keyUserID).(int)

	return id, ok
}

func WithWorkspaceID(ctx context.Context, workspaceID int) context.Context {
	return context.WithValue(ctx, keyWorkspaceID, workspaceID)
}

func WorkspaceIDFromContext(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(keyWorkspaceID).(int)

	return id, ok
}

func WithProjectID(ctx context.Context, projectID int) context.Context {
	return context.WithValue(ctx, keyProjectID, projectID)
}

func ProjectIDFromContext(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(keyProjectID).(int)

	return id, ok
}

func WithKeyID(ctx context.Context, keyID int) context.Context {
	return context.WithValue(ctx, keyKeyID, keyID)
}

func KeyIDFromContext(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(keyKeyID).(int)

	return id, ok
}
