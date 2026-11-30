package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/tenant"
)

var (
	ErrViewNotFound      = errors.New("materialized view not found")
	ErrViewAlreadyExists = errors.New("materialized view with this name already exists")
)

// AccumulatorSnapshot captures the state of an accumulator for persistence.
type AccumulatorSnapshot = models.AccumulatorSnapshot

// PersistedRowState holds the aggregate accumulators for a specific group key.
type PersistedRowState = models.PersistedRowState

// ViewRepository defines data access methods for materialized view definitions and persisted state.
type ViewRepository interface {
	Create(ctx context.Context, view *models.View) error
	GetByID(ctx context.Context, id string) (*models.View, error)
	GetByName(ctx context.Context, name string) (*models.View, error)
	List(ctx context.Context) ([]*models.View, error)
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int, error)
	UpdateEventsProcessed(ctx context.Context, viewID string, count int64) error
	SaveAggregateStates(ctx context.Context, viewID string, states []PersistedRowState) error
	GetAggregateStates(ctx context.Context, viewID string) ([]PersistedRowState, error)
	GetAggregateStateByGroupKey(ctx context.Context, viewID, groupKey string) (*PersistedRowState, error)
	ApplyTransactionalEventDedupeAndUpdate(ctx context.Context, dedupe models.ProcessedEvent, updates []models.ViewAggregateUpdate) (alreadyProcessed bool, err error)
	RecordProcessedEvent(ctx context.Context, dedupe models.ProcessedEvent) error
	IsEventProcessed(ctx context.Context, streamID, eventID string) (bool, error)
}

// PostgresViewRepository implements ViewRepository backed by PostgreSQL.
type PostgresViewRepository struct {
	db *sql.DB
}

// NewPostgresViewRepository creates a new PostgresViewRepository.
func NewPostgresViewRepository(db *sql.DB) *PostgresViewRepository {
	return &PostgresViewRepository{db: db}
}

// Create stores a new materialized view definition.
func (r *PostgresViewRepository) Create(ctx context.Context, view *models.View) error {
	aggsJSON, err := json.Marshal(view.Aggregates)
	if err != nil {
		return fmt.Errorf("failed to marshal view aggregates: %w", err)
	}

	windowJSON := []byte("{}")
	if view.Window != nil {
		if wj, err := json.Marshal(view.Window); err == nil {
			windowJSON = wj
		}
	}

	query := `INSERT INTO views (id, name, description, stream_id, group_by, aggregates, "window", status, events_processed, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	args := []any{view.ID, view.Name, view.Description, view.StreamID, view.GroupBy, aggsJSON, windowJSON, view.Status, view.EventsProcessed, view.CreatedAt, view.UpdatedAt}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query = `INSERT INTO views (id, name, description, stream_id, group_by, aggregates, "window", status, events_processed, created_at, updated_at, workspace_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
		args = append(args, workspaceID)
		view.WorkspaceID = workspaceID
	}
	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "23505") {
			return fmt.Errorf("%w: %s", ErrViewAlreadyExists, view.Name)
		}
		return fmt.Errorf("failed to insert view: %w", err)
	}

	return nil
}

// GetByID returns a view definition by ID.
func (r *PostgresViewRepository) GetByID(ctx context.Context, id string) (*models.View, error) {
	query := `
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at, COALESCE("window", '{}'::jsonb), workspace_id
		FROM views
		WHERE id = $1
	`
	args := []any{id}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}

	var v models.View
	var aggsJSON, windowJSON []byte

	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&v.ID,
		&v.Name,
		&v.Description,
		&v.StreamID,
		&v.GroupBy,
		&aggsJSON,
		&v.Status,
		&v.EventsProcessed,
		&v.CreatedAt,
		&v.UpdatedAt,
		&windowJSON,
		&v.WorkspaceID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrViewNotFound
		}
		return nil, fmt.Errorf("failed to query view by id: %w", err)
	}

	if len(aggsJSON) > 0 {
		_ = json.Unmarshal(aggsJSON, &v.Aggregates)
	}
	if len(windowJSON) > 0 && string(windowJSON) != "{}" && string(windowJSON) != "null" {
		var w models.WindowDefinition
		if err := json.Unmarshal(windowJSON, &w); err == nil && w.Type != "" {
			v.Window = &w
		}
	}

	return &v, nil
}

// GetByName returns a view definition by Name.
func (r *PostgresViewRepository) GetByName(ctx context.Context, name string) (*models.View, error) {
	query := `
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at, COALESCE("window", '{}'::jsonb), workspace_id
		FROM views
		WHERE name = $1
	`
	args := []any{name}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}

	var v models.View
	var aggsJSON, windowJSON []byte

	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&v.ID,
		&v.Name,
		&v.Description,
		&v.StreamID,
		&v.GroupBy,
		&aggsJSON,
		&v.Status,
		&v.EventsProcessed,
		&v.CreatedAt,
		&v.UpdatedAt,
		&windowJSON,
		&v.WorkspaceID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrViewNotFound
		}
		return nil, fmt.Errorf("failed to query view by name: %w", err)
	}

	if len(aggsJSON) > 0 {
		_ = json.Unmarshal(aggsJSON, &v.Aggregates)
	}
	if len(windowJSON) > 0 && string(windowJSON) != "{}" && string(windowJSON) != "null" {
		var w models.WindowDefinition
		if err := json.Unmarshal(windowJSON, &w); err == nil && w.Type != "" {
			v.Window = &w
		}
	}

	return &v, nil
}

// List returns all views ordered by created_at DESC.
func (r *PostgresViewRepository) List(ctx context.Context) ([]*models.View, error) {
	query := `
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at, COALESCE("window", '{}'::jsonb), workspace_id
		FROM views
	`
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query views: %w", err)
	}
	defer rows.Close()

	var views []*models.View
	for rows.Next() {
		var v models.View
		var aggsJSON, windowJSON []byte

		if err := rows.Scan(
			&v.ID,
			&v.Name,
			&v.Description,
			&v.StreamID,
			&v.GroupBy,
			&aggsJSON,
			&v.Status,
			&v.EventsProcessed,
			&v.CreatedAt,
			&v.UpdatedAt,
			&windowJSON,
			&v.WorkspaceID,
		); err != nil {
			return nil, fmt.Errorf("failed to scan view row: %w", err)
		}

		if len(aggsJSON) > 0 {
			_ = json.Unmarshal(aggsJSON, &v.Aggregates)
		}
		if len(windowJSON) > 0 && string(windowJSON) != "{}" && string(windowJSON) != "null" {
			var w models.WindowDefinition
			if err := json.Unmarshal(windowJSON, &w); err == nil && w.Type != "" {
				v.Window = &w
			}
		}

		views = append(views, &v)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("views rows iteration error: %w", err)
	}

	return views, nil
}

// Delete deletes a view and cascades to view_aggregate_states.
func (r *PostgresViewRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM views WHERE id = $1`
	args := []any{id}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to delete view: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return ErrViewNotFound
	}

	return nil
}

// Count returns the total number of views.
func (r *PostgresViewRepository) Count(ctx context.Context) (int, error) {
	query := `SELECT COUNT(*) FROM views`
	var count int
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count views: %w", err)
	}
	return count, nil
}

// UpdateEventsProcessed updates the events_processed counter and updated_at.
func (r *PostgresViewRepository) UpdateEventsProcessed(ctx context.Context, viewID string, count int64) error {
	query := `UPDATE views SET events_processed = $1, updated_at = NOW() WHERE id = $2`
	_, err := r.db.ExecContext(ctx, query, count, viewID)
	return err
}

// SaveAggregateStates atomically upserts the current accumulator rows for a view.
func (r *PostgresViewRepository) SaveAggregateStates(ctx context.Context, viewID string, states []PersistedRowState) error {
	if len(states) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin tx for aggregate states: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO view_aggregate_states (view_id, group_key, group_val, accumulators, updated_at, workspace_id)
		SELECT $1, $2, $3, $4, NOW(), workspace_id FROM views WHERE id = $1
		ON CONFLICT (view_id, group_key)
		DO UPDATE SET
			group_val = EXCLUDED.group_val,
			accumulators = EXCLUDED.accumulators,
			updated_at = NOW()
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare upsert aggregate state statement: %w", err)
	}
	defer stmt.Close()

	for _, s := range states {
		groupValJSON, err := json.Marshal(s.GroupVal)
		if err != nil {
			groupValJSON = []byte("null")
		}

		accumulatorsJSON, err := json.Marshal(s.Accumulators)
		if err != nil {
			return fmt.Errorf("failed to marshal accumulators for group %s: %w", s.GroupKey, err)
		}

		if _, err := stmt.ExecContext(ctx, viewID, s.GroupKey, groupValJSON, accumulatorsJSON); err != nil {
			return fmt.Errorf("failed to upsert aggregate state for group %s: %w", s.GroupKey, err)
		}
	}

	return tx.Commit()
}

// GetAggregateStates retrieves all persisted accumulator rows for a view (both lifetime and windowed).
func (r *PostgresViewRepository) GetAggregateStates(ctx context.Context, viewID string) ([]PersistedRowState, error) {
	var states []PersistedRowState

	// 1. Query lifetime states
	query := `
		SELECT group_key, group_val, accumulators
		FROM view_aggregate_states
		WHERE view_id = $1
		ORDER BY group_key ASC
	`
	rows, err := r.db.QueryContext(ctx, query, viewID)
	if err == nil {
		for rows.Next() {
			var s PersistedRowState
			var groupValJSON, accumulatorsJSON []byte
			if err := rows.Scan(&s.GroupKey, &groupValJSON, &accumulatorsJSON); err == nil {
				if len(groupValJSON) > 0 {
					_ = json.Unmarshal(groupValJSON, &s.GroupVal)
				}
				if len(accumulatorsJSON) > 0 {
					_ = json.Unmarshal(accumulatorsJSON, &s.Accumulators)
				}
				states = append(states, s)
			}
		}
		rows.Close()
	}

	// Optimization (Phase 9): If lifetime states exist for this view, it is a non-windowed view.
	// Return immediately to avoid a redundant second round-trip query on view_window_aggregate_states.
	if len(states) > 0 {
		return states, nil
	}

	// 2. Query windowed states only if no lifetime states were found
	windowQuery := `
		SELECT window_start, window_end, window_key, group_key, group_val, accumulators
		FROM view_window_aggregate_states
		WHERE view_id = $1
		ORDER BY window_start ASC, group_key ASC
	`
	wRows, err := r.db.QueryContext(ctx, windowQuery, viewID)
	if err == nil {
		for wRows.Next() {
			var s PersistedRowState
			var wStart, wEnd time.Time
			var groupValJSON, accumulatorsJSON []byte
			if err := wRows.Scan(&wStart, &wEnd, &s.WindowKey, &s.GroupKey, &groupValJSON, &accumulatorsJSON); err == nil {
				s.WindowStart = &wStart
				s.WindowEnd = &wEnd
				if len(groupValJSON) > 0 {
					_ = json.Unmarshal(groupValJSON, &s.GroupVal)
				}
				if len(accumulatorsJSON) > 0 {
					_ = json.Unmarshal(accumulatorsJSON, &s.Accumulators)
				}
				states = append(states, s)
			}
		}
		wRows.Close()
	}

	return states, nil
}

// GetAggregateStateByGroupKey retrieves a single group's accumulator row via the composite primary key index in O(1) time.
func (r *PostgresViewRepository) GetAggregateStateByGroupKey(ctx context.Context, viewID, groupKey string) (*PersistedRowState, error) {
	query := `
		SELECT group_key, group_val, accumulators
		FROM view_aggregate_states
		WHERE view_id = $1 AND group_key = $2
	`
	var s PersistedRowState
	var groupValJSON, accumulatorsJSON []byte
	err := r.db.QueryRowContext(ctx, query, viewID, groupKey).Scan(&s.GroupKey, &groupValJSON, &accumulatorsJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query aggregate state for group %s: %w", groupKey, err)
	}
	if len(groupValJSON) > 0 {
		_ = json.Unmarshal(groupValJSON, &s.GroupVal)
	}
	if len(accumulatorsJSON) > 0 {
		_ = json.Unmarshal(accumulatorsJSON, &s.Accumulators)
	}
	return &s, nil
}

// ApplyTransactionalEventDedupeAndUpdate atomically checks deduplication in processed_events,
// inserts the dedupe record, and applies all aggregate updates within a single PostgreSQL transaction.
// If the event was already processed (unique constraint conflict), it rolls back and returns alreadyProcessed = true.
func (r *PostgresViewRepository) ApplyTransactionalEventDedupeAndUpdate(ctx context.Context, dedupe models.ProcessedEvent, updates []models.ViewAggregateUpdate) (bool, error) {
	start := time.Now()
	recordMetrics := func(status string) {
		metrics.Get().DBTransactionDuration.Observe(time.Since(start).Seconds())
		metrics.Get().DBTransactionsTotal.WithLabelValues(status).Inc()
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		recordMetrics("error")
		return false, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// 1. Transactional deduplication insert with ON CONFLICT DO NOTHING
	dedupeQuery := `
		INSERT INTO processed_events (stream_id, event_id, partition, offset_num, status, processed_at, workspace_id)
		SELECT $1, $2, $3, $4, $5, NOW(), workspace_id FROM streams WHERE id = $1
		ON CONFLICT (stream_id, event_id) DO NOTHING
	`
	res, err := tx.ExecContext(ctx, dedupeQuery, dedupe.StreamID, dedupe.EventID, dedupe.Partition, dedupe.Offset, dedupe.Status)
	if err != nil {
		recordMetrics("error")
		return false, fmt.Errorf("failed to insert deduplication record: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		recordMetrics("error")
		return false, fmt.Errorf("failed to check deduplication rows affected: %w", err)
	}

	if rowsAffected == 0 {
		// Event was already processed!
		recordMetrics("success")
		return true, nil
	}

	// 2. Apply all aggregate states updates inside the same transaction with row-level locking & atomic merge
	if len(updates) > 0 {
		// Lifetime state queries
		initLifetimeQuery := `
			INSERT INTO view_aggregate_states (view_id, group_key, group_val, accumulators, updated_at, workspace_id)
			SELECT $1, $2, $3, '{}'::jsonb, NOW(), workspace_id FROM views WHERE id = $1
			ON CONFLICT (view_id, group_key) DO NOTHING
		`
		initLifetimeStmt, err := tx.PrepareContext(ctx, initLifetimeQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare init aggregate state statement: %w", err)
		}
		defer initLifetimeStmt.Close()

		lockLifetimeQuery := `
			SELECT accumulators
			FROM view_aggregate_states
			WHERE view_id = $1 AND group_key = $2
			FOR UPDATE
		`
		lockLifetimeStmt, err := tx.PrepareContext(ctx, lockLifetimeQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare lock aggregate state statement: %w", err)
		}
		defer lockLifetimeStmt.Close()

		updateLifetimeQuery := `
			UPDATE view_aggregate_states
			SET group_val = $1, accumulators = $2, updated_at = NOW()
			WHERE view_id = $3 AND group_key = $4
		`
		updateLifetimeStmt, err := tx.PrepareContext(ctx, updateLifetimeQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare update aggregate state statement: %w", err)
		}
		defer updateLifetimeStmt.Close()

		// Windowed state queries
		initWindowQuery := `
			INSERT INTO view_window_aggregate_states (view_id, window_start, window_end, window_key, group_key, group_val, accumulators, updated_at, workspace_id)
			SELECT $1, $2, $3, $4, $5, $6, '{}'::jsonb, NOW(), workspace_id FROM views WHERE id = $1
			ON CONFLICT (view_id, window_start, window_end, group_key) DO NOTHING
		`
		initWindowStmt, err := tx.PrepareContext(ctx, initWindowQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare init window aggregate state statement: %w", err)
		}
		defer initWindowStmt.Close()

		lockWindowQuery := `
			SELECT accumulators
			FROM view_window_aggregate_states
			WHERE view_id = $1 AND window_start = $2 AND window_end = $3 AND group_key = $4
			FOR UPDATE
		`
		lockWindowStmt, err := tx.PrepareContext(ctx, lockWindowQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare lock window aggregate state statement: %w", err)
		}
		defer lockWindowStmt.Close()

		updateWindowQuery := `
			UPDATE view_window_aggregate_states
			SET group_val = $1, accumulators = $2, updated_at = NOW()
			WHERE view_id = $3 AND window_start = $4 AND window_end = $5 AND group_key = $6
		`
		updateWindowStmt, err := tx.PrepareContext(ctx, updateWindowQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare update window aggregate state statement: %w", err)
		}
		defer updateWindowStmt.Close()

		updateViewQuery := `UPDATE views SET events_processed = events_processed + 1, updated_at = NOW() WHERE id = $1`
		viewStmt, err := tx.PrepareContext(ctx, updateViewQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare update view statement: %w", err)
		}
		defer viewStmt.Close()

		for _, update := range updates {
			for _, s := range update.States {
				groupValJSON, err := json.Marshal(s.GroupVal)
				if err != nil {
					groupValJSON = []byte("null")
				}

				if s.WindowStart != nil && s.WindowEnd != nil {
					// 1. Ensure windowed row exists
					if _, err := initWindowStmt.ExecContext(ctx, update.ViewID, *s.WindowStart, *s.WindowEnd, s.WindowKey, s.GroupKey, groupValJSON); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to init window aggregate state: %w", err)
					}

					// 2. Select FOR UPDATE to lock row against concurrent workers
					var existingJSON []byte
					if err := lockWindowStmt.QueryRowContext(ctx, update.ViewID, *s.WindowStart, *s.WindowEnd, s.GroupKey).Scan(&existingJSON); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to lock window aggregate state for update: %w", err)
					}

					var dbAccs map[string]models.AccumulatorSnapshot
					if len(existingJSON) > 0 && string(existingJSON) != "{}" {
						_ = json.Unmarshal(existingJSON, &dbAccs)
					}

					mergedAccs := mergeAccumulators(dbAccs, s.Accumulators, s.Deltas)
					mergedJSON, err := json.Marshal(mergedAccs)
					if err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to marshal merged window accumulators: %w", err)
					}

					// 3. Update locked windowed row
					if _, err := updateWindowStmt.ExecContext(ctx, groupValJSON, mergedJSON, update.ViewID, *s.WindowStart, *s.WindowEnd, s.GroupKey); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to update window aggregate state: %w", err)
					}
				} else {
					// 1. Ensure lifetime row exists
					if _, err := initLifetimeStmt.ExecContext(ctx, update.ViewID, s.GroupKey, groupValJSON); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to init aggregate state: %w", err)
					}

					// 2. Select FOR UPDATE to lock row against concurrent workers
					var existingJSON []byte
					if err := lockLifetimeStmt.QueryRowContext(ctx, update.ViewID, s.GroupKey).Scan(&existingJSON); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to lock aggregate state for update: %w", err)
					}

					var dbAccs map[string]models.AccumulatorSnapshot
					if len(existingJSON) > 0 && string(existingJSON) != "{}" {
						_ = json.Unmarshal(existingJSON, &dbAccs)
					}

					mergedAccs := mergeAccumulators(dbAccs, s.Accumulators, s.Deltas)
					mergedJSON, err := json.Marshal(mergedAccs)
					if err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to marshal merged accumulators: %w", err)
					}

					// 3. Update locked lifetime row
					if _, err := updateLifetimeStmt.ExecContext(ctx, groupValJSON, mergedJSON, update.ViewID, s.GroupKey); err != nil {
						recordMetrics("error")
						return false, fmt.Errorf("failed to update aggregate state: %w", err)
					}
				}
			}

			if _, err := viewStmt.ExecContext(ctx, update.ViewID); err != nil {
				recordMetrics("error")
				return false, fmt.Errorf("failed to update events_processed for view %s: %w", update.ViewID, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		recordMetrics("error")
		return false, fmt.Errorf("failed to commit transaction: %w", err)
	}

	recordMetrics("success")
	return false, nil
}

// RecordProcessedEvent inserts a record into processed_events (e.g. for poison messages or standalone deduplication).
func (r *PostgresViewRepository) RecordProcessedEvent(ctx context.Context, dedupe models.ProcessedEvent) error {
	query := `
		INSERT INTO processed_events (stream_id, event_id, partition, offset_num, status, processed_at, workspace_id)
		SELECT $1, $2, $3, $4, $5, NOW(), workspace_id FROM streams WHERE id = $1
		ON CONFLICT (stream_id, event_id) DO UPDATE SET
			status = EXCLUDED.status,
			processed_at = NOW()
	`
	_, err := r.db.ExecContext(ctx, query, dedupe.StreamID, dedupe.EventID, dedupe.Partition, dedupe.Offset, dedupe.Status)
	return err
}

// IsEventProcessed checks if an event has already been recorded in processed_events.
func (r *PostgresViewRepository) IsEventProcessed(ctx context.Context, streamID, eventID string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM processed_events WHERE stream_id = $1 AND event_id = $2)`
	var exists bool
	err := r.db.QueryRowContext(ctx, query, streamID, eventID).Scan(&exists)
	return exists, err
}

// mergeAccumulators atomically blends existing database accumulators with incoming event deltas.
func mergeAccumulators(dbAccs map[string]models.AccumulatorSnapshot, newAccs map[string]models.AccumulatorSnapshot, deltas map[string]models.AccumulatorSnapshot) map[string]models.AccumulatorSnapshot {
	if len(dbAccs) == 0 {
		return newAccs
	}

	result := make(map[string]models.AccumulatorSnapshot, len(dbAccs))
	for k, v := range dbAccs {
		result[k] = v
	}

	if len(deltas) > 0 {
		for alias, d := range deltas {
			curr, exists := result[alias]
			if !exists {
				result[alias] = d
				continue
			}
			curr.Count += d.Count
			curr.Sum += d.Sum
			if d.HasVal {
				if !curr.HasVal || d.Min < curr.Min {
					curr.Min = d.Min
				}
				if !curr.HasVal || d.Max > curr.Max {
					curr.Max = d.Max
				}
				curr.HasVal = true
			}
			result[alias] = curr
		}
		return result
	}

	for alias, n := range newAccs {
		curr, exists := result[alias]
		if !exists {
			result[alias] = n
			continue
		}
		curr.Count += n.Count
		curr.Sum += n.Sum
		if n.HasVal {
			if !curr.HasVal || n.Min < curr.Min {
				curr.Min = n.Min
			}
			if !curr.HasVal || n.Max > curr.Max {
				curr.Max = n.Max
			}
			curr.HasVal = true
		}
		result[alias] = curr
	}
	return result
}
