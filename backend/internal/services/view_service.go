package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/tenant"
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
	engine          *engine.Engine
	streamRepo      repository.StreamRepository
	viewRepo        repository.ViewRepository
	ingestSvc       *ingest.IngestionService
	backfillHistory bool
	cache           *cache.RedisClient
	listenersMu     sync.RWMutex
	changeListeners []func(viewName string)
}

func NewViewService(eng *engine.Engine, streamRepo repository.StreamRepository, ingestSvc *ingest.IngestionService) *ViewService {
	return &ViewService{
		engine:          eng,
		streamRepo:      streamRepo,
		ingestSvc:       ingestSvc,
		backfillHistory: true,
	}
}

func (s *ViewService) SetHistoryBackfillEnabled(enabled bool) {
	s.backfillHistory = enabled
}

// RegisterChangeListener registers a callback invoked on view creation or deletion.
func (s *ViewService) RegisterChangeListener(fn func(viewName string)) {
	s.listenersMu.Lock()
	defer s.listenersMu.Unlock()
	s.changeListeners = append(s.changeListeners, fn)
}

func (s *ViewService) notifyViewChange(viewName string) {
	s.listenersMu.RLock()
	listeners := make([]func(string), len(s.changeListeners))
	copy(listeners, s.changeListeners)
	s.listenersMu.RUnlock()
	for _, fn := range listeners {
		fn(viewName)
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

// Cache returns the attached Redis client, if any.
func (s *ViewService) Cache() *cache.RedisClient {
	return s.cache
}

// Engine returns the streaming engine instance.
func (s *ViewService) Engine() *engine.Engine {
	return s.engine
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

	// Validate window if present
	if req.Window != nil {
		if err := req.Window.Validate(); err != nil {
			return nil, err
		}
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
		WorkspaceID: tenant.WorkspaceID(ctx),
		Name:        name,
		Description: req.Description,
		StreamID:    req.StreamID,
		GroupBy:     strings.TrimSpace(req.GroupBy),
		Aggregates:  req.Aggregates,
		Window:      req.Window,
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
	var history []*models.Event
	if s.backfillHistory {
		var historyErr error
		history, historyErr = s.ingestSvc.GetEvents(ctx, req.StreamID, 0)
		if historyErr != nil {
			if s.viewRepo != nil {
				_ = s.viewRepo.Delete(ctx, view.ID)
			}
			return nil, fmt.Errorf("load stream history for view: %w", historyErr)
		}
	}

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
		if err := s.viewRepo.SaveAggregateStates(ctx, view.ID, accumulators); err != nil {
			_ = s.engine.DeleteView(view.ID)
			_ = s.viewRepo.Delete(ctx, view.ID)
			return nil, fmt.Errorf("persist initial aggregate state: %w", err)
		}
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyViewsList)
		s.cache.Publish(ctx, cache.ChannelViewInvalidation, name)
	}

	s.notifyViewChange(name)

	return view, nil
}

func (s *ViewService) ListViews(ctx context.Context) ([]*models.View, error) {
	workspaceID := tenant.WorkspaceID(ctx)
	if workspaceID == "" && s.cache != nil {
		var cached []*models.View
		if s.cache.Get(ctx, cache.KeyViewsList, &cached) {
			return cached, nil
		}
	}

	var views []*models.View
	if workspaceID != "" && s.viewRepo != nil {
		var err error
		views, err = s.viewRepo.List(ctx)
		if err != nil {
			return nil, err
		}
	} else {
		views = s.engine.ListViews()
	}

	if workspaceID == "" && s.cache != nil && len(views) > 0 {
		s.cache.Set(ctx, cache.KeyViewsList, views, cache.TTLViewsList)
	}

	return views, nil
}

func (s *ViewService) GetView(ctx context.Context, id string) (*models.View, error) {
	if tenant.WorkspaceID(ctx) != "" {
		if s.viewRepo == nil {
			return nil, repository.ErrViewNotFound
		}
		if _, err := s.viewRepo.GetByID(ctx, id); err != nil {
			return nil, err
		}
	}
	if s.engine != nil {
		if state, err := s.engine.GetViewState(id); err == nil {
			v := state.GetView()
			return &v, nil
		}
	}
	// Fallback to database if engine does not have view in memory
	if s.viewRepo != nil {
		return s.viewRepo.GetByID(ctx, id)
	}
	return nil, engine.ErrViewNotFound
}

// GetViewByNameOrID resolves a materialized view by unique name or ID in O(1) time without full scans.
func (s *ViewService) GetViewByNameOrID(ctx context.Context, identifier string) (*models.View, error) {
	if tenant.WorkspaceID(ctx) != "" {
		if s.viewRepo == nil {
			return nil, repository.ErrViewNotFound
		}
		if v, err := s.viewRepo.GetByID(ctx, identifier); err == nil {
			return v, nil
		}
		if v, err := s.viewRepo.GetByName(ctx, identifier); err == nil {
			return v, nil
		}
		return nil, fmt.Errorf("%w: '%s'", engine.ErrViewNotFound, identifier)
	}
	// 1. In-memory check by ID
	if s.engine != nil {
		if state, err := s.engine.GetViewState(identifier); err == nil {
			v := state.GetView()
			return &v, nil
		}
		// 2. In-memory check by Name
		if state, err := s.engine.GetViewStateByName(identifier); err == nil {
			v := state.GetView()
			return &v, nil
		}
	}

	// 3. PostgreSQL fallback by ID
	if s.viewRepo != nil {
		if v, err := s.viewRepo.GetByID(ctx, identifier); err == nil {
			return v, nil
		}
		// 4. PostgreSQL fallback by Name
		if v, err := s.viewRepo.GetByName(ctx, identifier); err == nil {
			return v, nil
		}
	}

	return nil, fmt.Errorf("%w: '%s'", engine.ErrViewNotFound, identifier)
}

func (s *ViewService) DeleteView(ctx context.Context, id string) error {
	view, err := s.GetView(ctx, id)
	if err != nil {
		return err
	}
	viewName := id
	if view != nil {
		viewName = view.Name
	}

	if err := s.engine.DeleteView(id); err != nil {
		return err
	}

	if s.viewRepo != nil {
		if err := s.viewRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("delete persisted view: %w", err)
		}
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyViewsList, cache.KeyViewData(id))
		s.cache.Publish(ctx, cache.ChannelViewInvalidation, viewName)
	}

	s.notifyViewChange(viewName)

	return nil
}

func (s *ViewService) DeleteViewsForStream(ctx context.Context, streamID string) error {
	views, err := s.ListViews(ctx)
	if err != nil {
		return fmt.Errorf("list views for stream deletion: %w", err)
	}
	for _, view := range views {
		if view.StreamID == streamID {
			if err := s.DeleteView(ctx, view.ID); err != nil {
				return fmt.Errorf("delete view %q for stream deletion: %w", view.ID, err)
			}
		}
	}
	return nil
}

func (s *ViewService) GetViewData(ctx context.Context, id string) (*models.ViewDataResponse, error) {
	workspaceID := tenant.WorkspaceID(ctx)
	if workspaceID != "" {
		if s.viewRepo == nil {
			return nil, repository.ErrViewNotFound
		}
		if _, err := s.viewRepo.GetByID(ctx, id); err != nil {
			return nil, err
		}
	}
	dataKey := cache.KeyViewData(id)
	if workspaceID == "" && s.cache != nil {
		var cached models.ViewDataResponse
		start := time.Now()
		hit := s.cache.Get(ctx, dataKey, &cached)
		metrics.Get().ObserveCacheLookup(time.Since(start), hit)
		if hit {
			return &cached, nil
		}
	}

	state, err := s.engine.GetViewState(id)
	if err != nil {
		// Fallback to database if view state is not yet in engine (e.g. API node)
		if s.viewRepo != nil {
			v, vErr := s.viewRepo.GetByID(ctx, id)
			if vErr != nil {
				return nil, vErr
			}
			states, sErr := s.viewRepo.GetAggregateStates(ctx, id)
			if sErr != nil {
				return nil, sErr
			}
			st, regErr := s.engine.RegisterRestoredView(ctx, v, states)
			if regErr != nil {
				return nil, regErr
			}
			state = st
		} else {
			return nil, err
		}
	} else if s.viewRepo != nil {
		// In a multi-worker cluster, synchronize local view state from PostgreSQL
		// to incorporate updates committed by other worker processes on other partitions
		if states, sErr := s.viewRepo.GetAggregateStates(ctx, id); sErr == nil {
			state.RestoreAccumulatorStates(states)
		}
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

	if workspaceID == "" && s.cache != nil {
		s.cache.Set(ctx, dataKey, resp, cache.TTLViewData)
	}

	return resp, nil
}

// GetFilteredViewData fetches view data with pushdown filtering, column projection, and limit.
func (s *ViewService) GetFilteredViewData(ctx context.Context, id string, filterCol, filterVal string, columns []string, limit int) (*models.ViewDataResponse, error) {
	if _, err := s.GetView(ctx, id); err != nil {
		return nil, err
	}
	// If no filter or projection is requested, use standard GetViewData (which leverages Redis cache)
	allCols := len(columns) == 0 || (len(columns) == 1 && columns[0] == "*")
	if filterCol == "" && filterVal == "" && allCols && limit <= 0 {
		return s.GetViewData(ctx, id)
	}

	state, err := s.engine.GetViewState(id)
	if err != nil {
		// Sync from DB via GetViewData if not present in memory
		if _, syncErr := s.GetViewData(ctx, id); syncErr != nil {
			return nil, syncErr
		}
		state, err = s.engine.GetViewState(id)
		if err != nil {
			return nil, err
		}
	}

	v := state.GetView()
	rows := state.GetFilteredRows(filterCol, filterVal, columns, limit)

	return &models.ViewDataResponse{
		ViewID:    v.ID,
		ViewName:  v.Name,
		UpdatedAt: v.UpdatedAt,
		TotalRows: len(rows),
		Rows:      rows,
	}, nil
}

func (s *ViewService) CountViews(ctx context.Context) int {
	if tenant.WorkspaceID(ctx) != "" && s.viewRepo != nil {
		count, err := s.viewRepo.Count(ctx)
		if err != nil {
			return 0
		}
		return count
	}
	return s.engine.CountViews()
}

func generateViewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s%s", prefix, hex.EncodeToString(b))
}
