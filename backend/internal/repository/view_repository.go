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

	query := `
		INSERT INTO views (id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`

	_, err = r.db.ExecContext(ctx, query,
		view.ID,
		view.Name,
		view.Description,
		view.StreamID,
		view.GroupBy,
		aggsJSON,
		view.Status,
		view.EventsProcessed,
		view.CreatedAt,
		view.UpdatedAt,
	)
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
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at
		FROM views
		WHERE id = $1
	`

	var v models.View
	var aggsJSON []byte

	err := r.db.QueryRowContext(ctx, query, id).Scan(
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

	return &v, nil
}

// GetByName returns a view definition by Name.
func (r *PostgresViewRepository) GetByName(ctx context.Context, name string) (*models.View, error) {
	query := `
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at
		FROM views
		WHERE name = $1
	`

	var v models.View
	var aggsJSON []byte

	err := r.db.QueryRowContext(ctx, query, name).Scan(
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

	return &v, nil
}

// List returns all views ordered by created_at DESC.
func (r *PostgresViewRepository) List(ctx context.Context) ([]*models.View, error) {
	query := `
		SELECT id, name, description, stream_id, group_by, aggregates, status, events_processed, created_at, updated_at
		FROM views
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query views: %w", err)
	}
	defer rows.Close()

	var views []*models.View
	for rows.Next() {
		var v models.View
		var aggsJSON []byte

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
		); err != nil {
			return nil, fmt.Errorf("failed to scan view row: %w", err)
		}

		if len(aggsJSON) > 0 {
			_ = json.Unmarshal(aggsJSON, &v.Aggregates)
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
	res, err := r.db.ExecContext(ctx, query, id)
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
	if err := r.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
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
		INSERT INTO view_aggregate_states (view_id, group_key, group_val, accumulators, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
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

// GetAggregateStates retrieves all persisted accumulator rows for a view.
func (r *PostgresViewRepository) GetAggregateStates(ctx context.Context, viewID string) ([]PersistedRowState, error) {
	query := `
		SELECT group_key, group_val, accumulators
		FROM view_aggregate_states
		WHERE view_id = $1
		ORDER BY group_key ASC
	`

	rows, err := r.db.QueryContext(ctx, query, viewID)
	if err != nil {
		return nil, fmt.Errorf("failed to query aggregate states: %w", err)
	}
	defer rows.Close()

	var states []PersistedRowState
	for rows.Next() {
		var s PersistedRowState
		var groupValJSON, accumulatorsJSON []byte

		if err := rows.Scan(&s.GroupKey, &groupValJSON, &accumulatorsJSON); err != nil {
			return nil, fmt.Errorf("failed to scan aggregate state: %w", err)
		}

		if len(groupValJSON) > 0 {
			_ = json.Unmarshal(groupValJSON, &s.GroupVal)
		}
		if len(accumulatorsJSON) > 0 {
			_ = json.Unmarshal(accumulatorsJSON, &s.Accumulators)
		}

		states = append(states, s)
	}

	return states, nil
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
		INSERT INTO processed_events (stream_id, event_id, partition, offset_num, status, processed_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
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

	// 2. Apply all aggregate states updates inside the same transaction
	if len(updates) > 0 {
		upsertStateQuery := `
			INSERT INTO view_aggregate_states (view_id, group_key, group_val, accumulators, updated_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT (view_id, group_key)
			DO UPDATE SET
				group_val = EXCLUDED.group_val,
				accumulators = EXCLUDED.accumulators,
				updated_at = NOW()
		`
		stateStmt, err := tx.PrepareContext(ctx, upsertStateQuery)
		if err != nil {
			recordMetrics("error")
			return false, fmt.Errorf("failed to prepare upsert aggregate state statement: %w", err)
		}
		defer stateStmt.Close()

		updateViewQuery := `UPDATE views SET events_processed = $1, updated_at = NOW() WHERE id = $2`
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
				accumulatorsJSON, err := json.Marshal(s.Accumulators)
				if err != nil {
					recordMetrics("error")
					return false, fmt.Errorf("failed to marshal accumulators for view %s group %s: %w", update.ViewID, s.GroupKey, err)
				}

				if _, err := stateStmt.ExecContext(ctx, update.ViewID, s.GroupKey, groupValJSON, accumulatorsJSON); err != nil {
					recordMetrics("error")
					return false, fmt.Errorf("failed to upsert aggregate state: %w", err)
				}
			}

			if _, err := viewStmt.ExecContext(ctx, update.EventsProcessed, update.ViewID); err != nil {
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
		INSERT INTO processed_events (stream_id, event_id, partition, offset_num, status, processed_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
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

