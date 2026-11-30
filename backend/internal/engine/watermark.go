package engine

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
)

// LateEventDecision represents the outcome of evaluating an event against a window's watermark and lateness rules.
type LateEventDecision string

const (
	DecisionOnTime       LateEventDecision = "on_time"
	DecisionLateAccepted LateEventDecision = "late_accepted"
	DecisionDropped      LateEventDecision = "dropped"
	DecisionDeadLetter   LateEventDecision = "dead_letter"
)

// WindowLifecycleState classifies the operational lifecycle phase of a temporal window.
type WindowLifecycleState string

const (
	WindowStateOpen      WindowLifecycleState = "open"
	WindowStateClosing   WindowLifecycleState = "closing"
	WindowStateFinalized WindowLifecycleState = "finalized"
	WindowStateExpired   WindowLifecycleState = "expired"
)

// StreamWatermark tracks event-time progress for an active event stream.
type StreamWatermark struct {
	StreamID     string    `json:"stream_id"`
	Watermark    time.Time `json:"watermark"`
	MaxEventTime time.Time `json:"max_event_time"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// WatermarkManager manages event-time progression, out-of-order bounds, and window finalization per stream.
type WatermarkManager struct {
	mu           sync.RWMutex
	watermarks   map[string]*StreamWatermark
	defaultDelay time.Duration
	db           *sql.DB
}

// NewWatermarkManager creates a watermark manager with a specified out-of-order tolerance.
func NewWatermarkManager(defaultDelay time.Duration, db *sql.DB) *WatermarkManager {
	return &WatermarkManager{
		watermarks:   make(map[string]*StreamWatermark),
		defaultDelay: defaultDelay,
		db:           db,
	}
}

// ObserveEvent updates event-time progression for a stream based on an incoming event's event_time.
// Watermark monotonically advances: Watermark = max(MaxEventTime - outOfOrderDelay, previousWatermark).
func (wm *WatermarkManager) ObserveEvent(streamID string, eventTime time.Time) (time.Time, bool) {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	sw, exists := wm.watermarks[streamID]
	if !exists {
		sw = &StreamWatermark{
			StreamID:     streamID,
			MaxEventTime: eventTime.UTC(),
			Watermark:    eventTime.UTC().Add(-wm.defaultDelay),
			UpdatedAt:    time.Now().UTC(),
		}
		wm.watermarks[streamID] = sw
		metrics.Get().WatermarkSeconds.WithLabelValues(streamID).Set(float64(sw.Watermark.Unix()))
		return sw.Watermark, true
	}

	advanced := false
	if eventTime.UTC().After(sw.MaxEventTime) {
		sw.MaxEventTime = eventTime.UTC()
		newWM := sw.MaxEventTime.Add(-wm.defaultDelay)
		if newWM.After(sw.Watermark) {
			sw.Watermark = newWM
			advanced = true
			metrics.Get().WatermarkSeconds.WithLabelValues(streamID).Set(float64(sw.Watermark.Unix()))
		}
		sw.UpdatedAt = time.Now().UTC()
	}

	return sw.Watermark, advanced
}

// GetWatermark retrieves the current event-time watermark for a stream.
func (wm *WatermarkManager) GetWatermark(streamID string) time.Time {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	if sw, ok := wm.watermarks[streamID]; ok {
		return sw.Watermark
	}
	return time.Time{}
}

// GetAllWatermarks returns a snapshot of all active stream watermarks.
func (wm *WatermarkManager) GetAllWatermarks() map[string]StreamWatermark {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	snapshot := make(map[string]StreamWatermark, len(wm.watermarks))
	for k, v := range wm.watermarks {
		snapshot[k] = *v
	}
	return snapshot
}

// RestoreWatermark initializes or restores stream watermark state from persistence.
func (wm *WatermarkManager) RestoreWatermark(streamID string, maxEventTime, watermark time.Time) {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	wm.watermarks[streamID] = &StreamWatermark{
		StreamID:     streamID,
		MaxEventTime: maxEventTime.UTC(),
		Watermark:    watermark.UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	metrics.Get().WatermarkSeconds.WithLabelValues(streamID).Set(float64(watermark.UTC().Unix()))
}

// EvaluateWindowStatus determines the current lifecycle phase of a window given its interval and allowed lateness.
func (wm *WatermarkManager) EvaluateWindowStatus(streamID string, window models.Window, allowedLateness time.Duration) WindowLifecycleState {
	currentWM := wm.GetWatermark(streamID)
	if currentWM.IsZero() {
		return WindowStateOpen
	}

	if currentWM.Before(window.End) {
		return WindowStateOpen
	}

	finalizationThreshold := window.End.Add(allowedLateness)
	if currentWM.Before(finalizationThreshold) {
		return WindowStateClosing
	}

	return WindowStateFinalized
}

// EvaluateEvent checks an incoming event against a target window's boundary, watermark, and lateness policy.
func (wm *WatermarkManager) EvaluateEvent(
	streamID string,
	viewID string,
	eventID string,
	eventTime time.Time,
	window models.Window,
	windowDef *models.WindowDefinition,
) LateEventDecision {
	currentWM := wm.GetWatermark(streamID)
	if currentWM.IsZero() {
		return DecisionOnTime
	}

	// Case 1: Event arrived before or at nominal window end
	if !eventTime.UTC().Before(window.End) || currentWM.Before(window.End) {
		return DecisionOnTime
	}

	// Case 2: Watermark is past window.End
	allowedLateness := time.Duration(0)
	latePolicy := "update"
	if windowDef != nil {
		allowedLateness = windowDef.AllowedLateness
		if windowDef.LateEventPolicy != "" {
			latePolicy = windowDef.LateEventPolicy
		}
	}

	finalizationCutoff := window.End.Add(allowedLateness)

	if currentWM.Before(finalizationCutoff) {
		// Watermark is between window.End and window.End + AllowedLateness -> Late but accepted
		metrics.Get().LateEventsAccepted.WithLabelValues(streamID, latePolicy).Inc()
		return DecisionLateAccepted
	}

	// Case 3: Watermark is past finalizationCutoff -> Window is finalized
	switch latePolicy {
	case "update":
		metrics.Get().LateEventsAccepted.WithLabelValues(streamID, "update").Inc()
		return DecisionLateAccepted
	case "dead_letter":
		metrics.Get().LateEventsRejected.WithLabelValues(streamID, "dead_letter").Inc()
		wm.recordLateAudit(streamID, eventID, viewID, eventTime, currentWM, window.Key(), "late_after_finalization", "dead_letter")
		return DecisionDeadLetter
	default: // "drop"
		metrics.Get().LateEventsRejected.WithLabelValues(streamID, "finalized").Inc()
		wm.recordLateAudit(streamID, eventID, viewID, eventTime, currentWM, window.Key(), "late_after_finalization", "dropped")
		return DecisionDropped
	}
}

// recordLateAudit records an audit entry in PostgreSQL asynchronously if db is configured.
func (wm *WatermarkManager) recordLateAudit(streamID, eventID, viewID string, eventTime, watermark time.Time, windowKey, reason, action string) {
	if wm.db == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		query := `
			INSERT INTO late_event_audits (stream_id, event_id, view_id, event_time, watermark, window_key, reason, action, created_at, workspace_id)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, NOW(), workspace_id FROM streams WHERE id = $1
		`
		_, _ = wm.db.ExecContext(ctx, query, streamID, eventID, viewID, eventTime.UTC(), watermark.UTC(), windowKey, reason, action)
	}()
}

// SaveWatermark persists stream watermark state to PostgreSQL.
func (wm *WatermarkManager) SaveWatermark(ctx context.Context, streamID string, watermark, maxEventTime time.Time) error {
	if wm.db == nil {
		return nil
	}

	query := `
		INSERT INTO stream_watermarks (stream_id, watermark, max_event_time, updated_at, workspace_id)
		SELECT $1, $2, $3, NOW(), workspace_id FROM streams WHERE id = $1
		ON CONFLICT (stream_id)
		DO UPDATE SET
			watermark = EXCLUDED.watermark,
			max_event_time = EXCLUDED.max_event_time,
			updated_at = NOW()
	`
	_, err := wm.db.ExecContext(ctx, query, streamID, watermark.UTC(), maxEventTime.UTC())
	if err != nil {
		return fmt.Errorf("failed to persist stream watermark: %w", err)
	}
	return nil
}

// LoadWatermarks restores all stream watermarks from PostgreSQL.
func (wm *WatermarkManager) LoadWatermarks(ctx context.Context) error {
	if wm.db == nil {
		return nil
	}

	query := `SELECT stream_id, watermark, max_event_time FROM stream_watermarks`
	rows, err := wm.db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to query stream watermarks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var streamID string
		var watermark, maxEventTime time.Time
		if err := rows.Scan(&streamID, &watermark, &maxEventTime); err == nil {
			wm.RestoreWatermark(streamID, maxEventTime, watermark)
		}
	}
	return rows.Err()
}
