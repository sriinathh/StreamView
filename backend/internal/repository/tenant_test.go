package repository

import (
	"context"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/tenant"
)

func TestInMemoryStreamsAreScopedByWorkspace(t *testing.T) {
	repo := NewInMemoryStreamRepository()
	firstCtx := tenant.WithIdentity(context.Background(), tenant.Identity{WorkspaceID: "workspace-a"})
	secondCtx := tenant.WithIdentity(context.Background(), tenant.Identity{WorkspaceID: "workspace-b"})
	stream := &models.Stream{
		ID: "stream-1", Name: "events", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := repo.Create(firstCtx, stream); err != nil {
		t.Fatalf("create stream: %v", err)
	}
	if _, err := repo.GetByID(secondCtx, stream.ID); err != ErrStreamNotFound {
		t.Fatalf("expected cross-workspace lookup to be hidden, got %v", err)
	}
	if _, err := repo.GetByName(secondCtx, stream.Name); err != ErrStreamNotFound {
		t.Fatalf("expected cross-workspace name lookup to be hidden, got %v", err)
	}
	streams, err := repo.List(secondCtx)
	if err != nil {
		t.Fatalf("list streams: %v", err)
	}
	if len(streams) != 0 {
		t.Fatalf("expected no streams for another workspace, got %d", len(streams))
	}
	if err := repo.Delete(secondCtx, stream.ID); err != ErrStreamNotFound {
		t.Fatalf("expected cross-workspace delete to be hidden, got %v", err)
	}
}

func TestInMemoryStreamsAllowDuplicateNamesAcrossWorkspaces(t *testing.T) {
	repo := NewInMemoryStreamRepository()
	for i, workspaceID := range []string{"workspace-a", "workspace-b"} {
		ctx := tenant.WithIdentity(context.Background(), tenant.Identity{WorkspaceID: workspaceID})
		stream := &models.Stream{
			ID: "stream-" + workspaceID, Name: "events", CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		if err := repo.Create(ctx, stream); err != nil {
			t.Fatalf("create workspace %d stream: %v", i, err)
		}
		if got, err := repo.GetByName(ctx, "events"); err != nil || got.ID != stream.ID {
			t.Fatalf("workspace %q could not retrieve its stream: got %#v, err %v", workspaceID, got, err)
		}
	}
}
