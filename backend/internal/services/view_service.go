package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
)

var (
	ErrViewNameRequired       = errors.New("view name is required")
	ErrViewStreamRequired     = errors.New("stream_id is required")
	ErrViewAggregatesRequired = errors.New("at least one aggregate function is required")
	ErrInvalidAggregateFunc   = errors.New("unsupported aggregate function (allowed: count, sum, avg, min, max)")
	ErrAggregateAliasRequired = errors.New("aggregate 'as' alias name is required")
)

var validFuncs = map[string]bool{
	"count": true,
	"sum":   true,
	"avg":   true,
	"min":   true,
	"max":   true,
}

type ViewService struct {
	engine     *engine.Engine
	streamRepo repository.StreamRepository
	viewRepo   repository.ViewRepository
	ingestSvc  *ingest.IngestionService
	cache      *cache.RedisClient
}

func NewViewService(eng *engine.Engine, streamRepo repository.StreamRepository, ingestSvc *ingest.IngestionService) *ViewService {
	return &ViewService{
		engine:     eng,
		streamRepo: streamRepo,
		ingestSvc:  ingestSvc,
	}
}

// SetViewRepo attaches a ViewRepository for PostgreSQL persistence.
func (s *ViewService) SetViewRepo(viewRepo repository.ViewRepository) {
	s.viewRepo = viewRepo
}

// SetCache attaches a Redis cache client.
func (s *ViewService) SetCache(c *cache.RedisClient) {
	s.cache = c
}

func (s *ViewService) CreateView(ctx context.Context, req models.CreateViewRequest) (*models.View, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrViewNameRequired
	}
	if req.StreamID == "" {
		return nil, ErrViewStreamRequired
	}
	if len(req.Aggregates) == 0 {
		return nil, ErrViewAggregatesRequired
	}

	// Verify stream exists
	if _, err := s.streamRepo.GetByID(ctx, req.StreamID); err != nil {
		return nil, repository.ErrStreamNotFound
	}

	// Validate aggregate definitions
	for _, agg := range req.Aggregates {
		fn := strings.ToLower(agg.Function)
		if !validFuncs[fn] {
			return nil, fmt.Errorf("%w: '%s'", ErrInvalidAggregateFunc, agg.Function)
		}
		if strings.TrimSpace(agg.As) == "" {
			return nil, ErrAggregateAliasRequired
		}
	}

	viewID := generateViewID("view_")
	now := time.Now().UTC()

	view := &models.View{
		ID:          viewID,
		Name:        name,
		Description: req.Description,
		StreamID:    req.StreamID,
		GroupBy:     strings.TrimSpace(req.GroupBy),
		Aggregates:  req.Aggregates,
		CreatedAt:   now,
		UpdatedAt:   now,
		Status:      "active",
	}

	// Persist view metadata to PostgreSQL first if repository is available
	if s.viewRepo != nil {
		if err := s.viewRepo.Create(ctx, view); err != nil {
			return nil, err
		}
	}

	// Fetch existing historical events to backfill/bootstrap view state
	history, _ := s.ingestSvc.GetEvents(ctx, req.StreamID, 0)

	state, err := s.engine.RegisterView(ctx, view, history)
	if err != nil {
		if s.viewRepo != nil {
			_ = s.viewRepo.Delete(ctx, view.ID)
		}
		return nil, err
	}

	// Persist initial aggregate accumulators to PostgreSQL
	if s.viewRepo != nil && state != nil {
		accumulators := state.ExportAccumulatorStates()
		_ = s.viewRepo.SaveAggregateStates(ctx, view.ID, accumulators)
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyViewsList)
	}

	return view, nil
}

func (s *ViewService) ListViews(ctx context.Context) ([]*models.View, error) {
	if s.cache != nil {
		var cached []*models.View
		if s.cache.Get(ctx, cache.KeyViewsList, &cached) {
			return cached, nil
		}
	}

	views := s.engine.ListViews()

	if s.cache != nil && len(views) > 0 {
		s.cache.Set(ctx, cache.KeyViewsList, views, cache.TTLViewsList)
	}

	return views, nil
}

func (s *ViewService) GetView(ctx context.Context, id string) (*models.View, error) {
	state, err := s.engine.GetViewState(id)
	if err != nil {
		// Fallback to database if engine does not have view in memory
		if s.viewRepo != nil {
			return s.viewRepo.GetByID(ctx, id)
		}
		return nil, err
	}
	v := state.GetView()
	return &v, nil
}

func (s *ViewService) DeleteView(ctx context.Context, id string) error {
	if err := s.engine.DeleteView(id); err != nil {
		return err
	}

	if s.viewRepo != nil {
		_ = s.viewRepo.Delete(ctx, id)
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyViewsList, cache.KeyViewData(id))
	}

	return nil
}

func (s *ViewService) GetViewData(ctx context.Context, id string) (*models.ViewDataResponse, error) {
	dataKey := cache.KeyViewData(id)
	if s.cache != nil {
		var cached models.ViewDataResponse
		if s.cache.Get(ctx, dataKey, &cached) {
			return &cached, nil
		}
	}

	state, err := s.engine.GetViewState(id)
	if err != nil {
		return nil, err
	}

	v := state.GetView()
	rows := state.GetRows()

	resp := &models.ViewDataResponse{
		ViewID:    v.ID,
		ViewName:  v.Name,
		UpdatedAt: v.UpdatedAt,
		TotalRows: len(rows),
		Rows:      rows,
	}

	if s.cache != nil {
		s.cache.Set(ctx, dataKey, resp, cache.TTLViewData)
	}

	return resp, nil
}

func (s *ViewService) CountViews(ctx context.Context) int {
	return s.engine.CountViews()
}

func generateViewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s%s", prefix, hex.EncodeToString(b))
}
