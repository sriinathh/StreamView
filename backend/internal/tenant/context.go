package tenant

import "context"

type identityKey struct{}

type Identity struct {
	UserID      string
	WorkspaceID string
	Role        string
}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, identity)
}

func FromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey{}).(Identity)
	return identity, ok && identity.WorkspaceID != ""
}

func WorkspaceID(ctx context.Context) string {
	identity, ok := FromContext(ctx)
	if !ok {
		return ""
	}
	return identity.WorkspaceID
}
