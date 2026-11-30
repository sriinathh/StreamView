package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/tenant"
)

var (
	ErrStreamNotFound      = errors.New("stream not found")
	ErrStreamAlreadyExists = errors.New("stream with this name already exists")
)

// StreamRepository defines the data access contract for streams.
type StreamRepository interface {
	Create(ctx context.Context, stream *models.Stream) error
	GetByID(ctx context.Context, id string) (*models.Stream, error)
	GetByName(ctx context.Context, name string) (*models.Stream, error)
	List(ctx context.Context) ([]*models.Stream, error)
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int, error)
}

// InMemoryStreamRepository provides a thread-safe in-memory stream storage.
type InMemoryStreamRepository struct {
	mu      sync.RWMutex
	streams map[string]*models.Stream
	byName  map[string]string // name -> id index
}

// NewInMemoryStreamRepository creates and initializes an in-memory stream repository.
func NewInMemoryStreamRepository() *InMemoryStreamRepository {
	return &InMemoryStreamRepository{
		streams: make(map[string]*models.Stream),
		byName:  make(map[string]string),
	}
}

func (r *InMemoryStreamRepository) Create(ctx context.Context, stream *models.Stream) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	workspaceID := tenant.WorkspaceID(ctx)
	if _, exists := r.byName[streamNameKey(workspaceID, stream.Name)]; exists {
		return fmt.Errorf("%w: %s", ErrStreamAlreadyExists, stream.Name)
	}

	stream.WorkspaceID = workspaceID
	r.streams[stream.ID] = stream
	r.byName[streamNameKey(workspaceID, stream.Name)] = stream.ID
	return nil
}

func (r *InMemoryStreamRepository) GetByID(ctx context.Context, id string) (*models.Stream, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stream, exists := r.streams[id]
	if !exists || (tenant.WorkspaceID(ctx) != "" && stream.WorkspaceID != tenant.WorkspaceID(ctx)) {
		return nil, ErrStreamNotFound
	}
	return stream, nil
}

func (r *InMemoryStreamRepository) GetByName(ctx context.Context, name string) (*models.Stream, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	id, exists := r.byName[streamNameKey(tenant.WorkspaceID(ctx), name)]
	if !exists {
		return nil, ErrStreamNotFound
	}
	return r.streams[id], nil
}

func (r *InMemoryStreamRepository) List(ctx context.Context) ([]*models.Stream, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	list := make([]*models.Stream, 0, len(r.streams))
	for _, stream := range r.streams {
		if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" && stream.WorkspaceID != workspaceID {
			continue
		}
		list = append(list, stream)
	}
	return list, nil
}

func (r *InMemoryStreamRepository) Delete(ctx context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	stream, exists := r.streams[id]
	if !exists || (tenant.WorkspaceID(ctx) != "" && stream.WorkspaceID != tenant.WorkspaceID(ctx)) {
		return ErrStreamNotFound
	}

	delete(r.byName, streamNameKey(stream.WorkspaceID, stream.Name))
	delete(r.streams, id)
	return nil
}

func (r *InMemoryStreamRepository) Count(ctx context.Context) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		count := 0
		for _, stream := range r.streams {
			if stream.WorkspaceID == workspaceID {
				count++
			}
		}
		return count, nil
	}
	return len(r.streams), nil
}

func streamNameKey(workspaceID, name string) string {
	return workspaceID + "\x00" + name
}
