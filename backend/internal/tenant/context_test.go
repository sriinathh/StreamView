package tenant

import (
	"context"
	"testing"
)

func TestWorkspaceIDRequiresIdentity(t *testing.T) {
	if got := WorkspaceID(context.Background()); got != "" {
		t.Fatalf("expected no workspace for an anonymous context, got %q", got)
	}

	ctx := WithIdentity(context.Background(), Identity{
		UserID: "user-1", WorkspaceID: "workspace-1", Role: "owner",
	})
	identity, ok := FromContext(ctx)
	if !ok {
		t.Fatal("expected identity in context")
	}
	if identity.WorkspaceID != "workspace-1" || WorkspaceID(ctx) != "workspace-1" {
		t.Fatalf("unexpected identity scope: %#v", identity)
	}
}
