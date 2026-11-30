package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/materializedview"
	"github.com/sriinathh/streamview/internal/models"
)

var (
	ErrViewNotFound      = errors.New("materialized view not found")
	ErrViewAlreadyExists = errors.New("materialized view with this name already exists")
)

// Engine manages live materialized views and incremental stream processing.
type Engine struct {
	mu           sync.RWMutex
	views        map[string]*materializedview.ViewState // viewID -> ViewState
	viewsByName  map[string]string                      // viewName -> viewID
	streamViews  map[string][]string                    // streamID -> []viewID
	watermarkMgr *WatermarkManager                      // stream event-time watermark tracker
}

// NewEngine initializes the streaming materialized view engine.
func NewEngine() *Engine {
	return &Engine{
		views:        make(map[string]*materializedview.ViewState),
		viewsByName:  make(map[string]string),
		streamViews:  make(map[string][]string),
		watermarkMgr: NewWatermarkManager(5*time.Second, nil),
	}
}

// WatermarkManager returns the engine's watermark manager.
func (e *Engine) WatermarkManager() *WatermarkManager {
	return e.watermarkMgr
}

// SetWatermarkManager sets the watermark manager for the engine.
func (e *Engine) SetWatermarkManager(wm *WatermarkManager) {
	e.watermarkMgr = wm
}

// RegisterView initializes a new materialized view state, replays historical events, and registers it for live events.
func (e *Engine) RegisterView(ctx context.Context, view *models.View, historyEvents []*models.Event) (*materializedview.ViewState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	nameKey := viewNameKey(view.WorkspaceID, view.Name)
	if _, exists := e.viewsByName[nameKey]; exists {
		return nil, fmt.Errorf("%w: %s", ErrViewAlreadyExists, view.Name)
	}

	state := materializedview.NewViewState(view)
	if e.watermarkMgr != nil {
		if wm := e.watermarkMgr.GetWatermark(view.StreamID); !wm.IsZero() {
			state.SetWatermark(wm)
		}
	}

	// Backfill / bootstrap view state from existing buffered events
	for _, evt := range historyEvents {
		_ = state.ProcessEvent(evt)
	}

	e.views[view.ID] = state
	e.viewsByName[nameKey] = view.ID
	e.streamViews[view.StreamID] = append(e.streamViews[view.StreamID], view.ID)

	return state, nil
}

// RegisterRestoredView registers a persisted view and restores its pre-computed accumulator state.
func (e *Engine) RegisterRestoredView(ctx context.Context, view *models.View, states []models.PersistedRowState) (*materializedview.ViewState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	nameKey := viewNameKey(view.WorkspaceID, view.Name)
	if _, exists := e.viewsByName[nameKey]; exists {
		return nil, fmt.Errorf("%w: %s", ErrViewAlreadyExists, view.Name)
	}

	state := materializedview.NewViewState(view)
	if e.watermarkMgr != nil {
		if wm := e.watermarkMgr.GetWatermark(view.StreamID); !wm.IsZero() {
			state.SetWatermark(wm)
		}
	}
	state.RestoreAccumulatorStates(states)

	e.views[view.ID] = state
	e.viewsByName[nameKey] = view.ID
	e.streamViews[view.StreamID] = append(e.streamViews[view.StreamID], view.ID)

	return state, nil
}

// ProcessEvent dispatches an ingested event to all subscribed materialized views in real time.
func (e *Engine) ProcessEvent(event *models.Event) {
	if e.watermarkMgr != nil && !event.EventTime.IsZero() {
		wm, _ := e.watermarkMgr.ObserveEvent(event.StreamID, event.EventTime)
		e.mu.RLock()
		for _, vid := range e.streamViews[event.StreamID] {
			if st, ok := e.views[vid]; ok {
				st.SetWatermark(wm)
			}
		}
		e.mu.RUnlock()
	}

	e.mu.RLock()
	viewIDs := append([]string(nil), e.streamViews[event.StreamID]...)
	e.mu.RUnlock()

	for _, vid := range viewIDs {
		e.mu.RLock()
		state, ok := e.views[vid]
		e.mu.RUnlock()
		if ok {
			_ = state.ProcessEvent(event)
		}
	}
}

// PreviewProcessEvent calculates aggregate updates for all subscribed views without mutating in-memory state.
// It returns a slice of ViewAggregateUpdate to persist in PostgreSQL, commitInMem (to call after DB commit),
// and rollbackInMem (to call if DB transaction fails or aborts).
func (e *Engine) PreviewProcessEvent(event *models.Event) ([]models.ViewAggregateUpdate, func(), func(), error) {
	if e.watermarkMgr != nil && !event.EventTime.IsZero() {
		wm, _ := e.watermarkMgr.ObserveEvent(event.StreamID, event.EventTime)
		e.mu.RLock()
		for _, vid := range e.streamViews[event.StreamID] {
			if st, ok := e.views[vid]; ok {
				st.SetWatermark(wm)
			}
		}
		e.mu.RUnlock()
	}

	e.mu.RLock()
	viewIDs := append([]string(nil), e.streamViews[event.StreamID]...)
	e.mu.RUnlock()

	var updates []models.ViewAggregateUpdate
	var commitFuncs []func()
	var rollbackFuncs []func()

	for _, vid := range viewIDs {
		e.mu.RLock()
		state, ok := e.views[vid]
		e.mu.RUnlock()
		if !ok {
			continue
		}

		persistedRows, newEventsProcessed, commit, rollback, err := state.PreviewProcessEvent(event)
		if err != nil {
			// Roll back any previously acquired locks
			for _, fn := range rollbackFuncs {
				fn()
			}
			return nil, nil, nil, err
		}

		if len(persistedRows) > 0 {
			updates = append(updates, models.ViewAggregateUpdate{
				ViewID:          vid,
				EventsProcessed: newEventsProcessed,
				States:          persistedRows,
			})
		}
		commitFuncs = append(commitFuncs, commit)
		rollbackFuncs = append(rollbackFuncs, rollback)
	}

	commitInMem := func() {
		for _, fn := range commitFuncs {
			fn()
		}
	}

	rollbackInMem := func() {
		for _, fn := range rollbackFuncs {
			fn()
		}
	}

	return updates, commitInMem, rollbackInMem, nil
}

// GetViewState returns the ViewState for a given view ID.
func (e *Engine) GetViewState(viewID string) (*materializedview.ViewState, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	state, ok := e.views[viewID]
	if !ok {
		return nil, ErrViewNotFound
	}
	return state, nil
}

// GetViewStateByName returns the ViewState for a given view name.
func (e *Engine) GetViewStateByName(name string) (*materializedview.ViewState, error) {
	return e.GetViewStateByWorkspaceAndName("", name)
}

func (e *Engine) GetViewStateByWorkspaceAndName(workspaceID, name string) (*materializedview.ViewState, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	id, ok := e.viewsByName[viewNameKey(workspaceID, name)]
	if !ok {
		return nil, ErrViewNotFound
	}
	state, ok := e.views[id]
	if !ok {
		return nil, ErrViewNotFound
	}
	return state, nil
}

// ListViews returns all registered view metadata snapshots.
func (e *Engine) ListViews() []*models.View {
	e.mu.RLock()
	defer e.mu.RUnlock()

	list := make([]*models.View, 0, len(e.views))
	for _, state := range e.views {
		v := state.GetView()
		list = append(list, &v)
	}
	return list
}

// DeleteView unregisters a view from the engine.
func (e *Engine) DeleteView(viewID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	state, ok := e.views[viewID]
	if !ok {
		return ErrViewNotFound
	}

	v := state.GetView()
	delete(e.viewsByName, viewNameKey(v.WorkspaceID, v.Name))
	delete(e.views, viewID)

	// Remove from stream subscription map
	streamViews := e.streamViews[v.StreamID]
	for i, vid := range streamViews {
		if vid == viewID {
			e.streamViews[v.StreamID] = append(streamViews[:i], streamViews[i+1:]...)
			break
		}
	}

	return nil
}

func viewNameKey(workspaceID, name string) string {
	return workspaceID + "\x00" + name
}

// CountViews returns the total number of registered views.
func (e *Engine) CountViews() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.views)
}
