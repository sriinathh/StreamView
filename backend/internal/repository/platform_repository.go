package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/tenant"
)

type EventRepository interface {
	Save(ctx context.Context, event *models.Event) error
	List(ctx context.Context, streamID string, limit int) ([]*models.Event, error)
	GetStats(ctx context.Context, streamID string) (*models.StreamEventStats, error)
	DeleteByStream(ctx context.Context, streamID string) error
}

type PlatformRepository interface {
	ListSchemas(ctx context.Context) ([]*models.EventSchema, error)
	CreateSchema(ctx context.Context, schema *models.EventSchema) error
	ListPipelines(ctx context.Context) ([]*models.Pipeline, error)
	SavePipeline(ctx context.Context, pipeline *models.Pipeline) error
	AddDeadLetter(ctx context.Context, event *models.DeadLetterEvent) error
	ListDeadLetters(ctx context.Context, limit int) ([]*models.DeadLetterEvent, error)
	GetDeadLetter(ctx context.Context, id string) (*models.DeadLetterEvent, error)
	UpdateDeadLetterRetry(ctx context.Context, id string, status string, message string) error
}

var ErrPipelineNotFound = errors.New("pipeline not found")

type InMemoryEventRepository struct {
	mu                sync.RWMutex
	events            map[string][]*models.Event
	eventCounts       map[string]int64
	recentIngestedAt  map[string][]time.Time
	lastEventIngested map[string]time.Time
}

func NewInMemoryEventRepository() *InMemoryEventRepository {
	return &InMemoryEventRepository{
		events:            make(map[string][]*models.Event),
		eventCounts:       make(map[string]int64),
		recentIngestedAt:  make(map[string][]time.Time),
		lastEventIngested: make(map[string]time.Time),
	}
}

func (r *InMemoryEventRepository) Save(_ context.Context, event *models.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, current := range r.events[event.StreamID] {
		if current.ID == event.ID {
			return nil
		}
	}
	copyEvent := *event
	if copyEvent.IngestedAt.IsZero() {
		copyEvent.IngestedAt = time.Now().UTC()
	}
	copyEvent.Payload = append(json.RawMessage(nil), event.Payload...)
	r.events[event.StreamID] = append(r.events[event.StreamID], &copyEvent)
	r.eventCounts[event.StreamID]++

	cutoff := time.Now().UTC().Add(-time.Minute)
	recent := r.recentIngestedAt[event.StreamID]
	firstRecent := 0
	for firstRecent < len(recent) && recent[firstRecent].Before(cutoff) {
		firstRecent++
	}
	recent = recent[firstRecent:]
	if !copyEvent.IngestedAt.Before(cutoff) {
		recent = append(recent, copyEvent.IngestedAt)
	}
	r.recentIngestedAt[event.StreamID] = recent

	if last, ok := r.lastEventIngested[event.StreamID]; !ok || copyEvent.IngestedAt.After(last) {
		r.lastEventIngested[event.StreamID] = copyEvent.IngestedAt
	}

	if len(r.events[event.StreamID]) > 1000 {
		r.events[event.StreamID] = r.events[event.StreamID][len(r.events[event.StreamID])-1000:]
	}
	return nil
}

func (r *InMemoryEventRepository) List(_ context.Context, streamID string, limit int) ([]*models.Event, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	events := r.events[streamID]
	start := 0
	if limit > 0 && len(events) > limit {
		start = len(events) - limit
	}
	result := make([]*models.Event, 0, len(events)-start)
	for _, event := range events[start:] {
		copyEvent := *event
		copyEvent.Payload = append(json.RawMessage(nil), event.Payload...)
		result = append(result, &copyEvent)
	}
	return result, nil
}

func (r *InMemoryEventRepository) GetStats(_ context.Context, streamID string) (*models.StreamEventStats, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cutoff := time.Now().UTC().Add(-time.Minute)
	var recentCount int64
	for _, ingestedAt := range r.recentIngestedAt[streamID] {
		if !ingestedAt.Before(cutoff) {
			recentCount++
		}
	}
	stats := &models.StreamEventStats{
		StreamID:         streamID,
		EventCount:       r.eventCounts[streamID],
		EventsLastMinute: recentCount,
	}
	if last, ok := r.lastEventIngested[streamID]; ok {
		lastEventAt := last
		stats.LastEventAt = &lastEventAt
	}
	return stats, nil
}

func (r *InMemoryEventRepository) DeleteByStream(_ context.Context, streamID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.events, streamID)
	delete(r.eventCounts, streamID)
	delete(r.recentIngestedAt, streamID)
	delete(r.lastEventIngested, streamID)
	return nil
}

type InMemoryPlatformRepository struct {
	mu      sync.RWMutex
	schemas []*models.EventSchema
	pipes   map[string]*models.Pipeline
	dlq     []*models.DeadLetterEvent
}

func NewInMemoryPlatformRepository() *InMemoryPlatformRepository {
	return &InMemoryPlatformRepository{pipes: make(map[string]*models.Pipeline)}
}

func (r *InMemoryPlatformRepository) ListSchemas(_ context.Context) ([]*models.EventSchema, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*models.EventSchema, len(r.schemas))
	for i, schema := range r.schemas {
		copySchema := *schema
		result[i] = &copySchema
	}
	return result, nil
}

func (r *InMemoryPlatformRepository) CreateSchema(_ context.Context, schema *models.EventSchema) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	version := 1
	for _, current := range r.schemas {
		if current.Name == schema.Name && current.Version >= version {
			version = current.Version + 1
		}
	}
	schema.Version = version
	copySchema := *schema
	r.schemas = append(r.schemas, &copySchema)
	return nil
}

func (r *InMemoryPlatformRepository) ListPipelines(_ context.Context) ([]*models.Pipeline, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*models.Pipeline, 0, len(r.pipes))
	for _, pipeline := range r.pipes {
		copyPipeline := *pipeline
		copyPipeline.Nodes = append([]models.PipelineNode(nil), pipeline.Nodes...)
		result = append(result, &copyPipeline)
	}
	return result, nil
}

func (r *InMemoryPlatformRepository) SavePipeline(_ context.Context, pipeline *models.Pipeline) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copyPipeline := *pipeline
	copyPipeline.Nodes = append([]models.PipelineNode(nil), pipeline.Nodes...)
	r.pipes[pipeline.ID] = &copyPipeline
	return nil
}

func (r *InMemoryPlatformRepository) AddDeadLetter(_ context.Context, event *models.DeadLetterEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copyEvent := *event
	r.dlq = append(r.dlq, &copyEvent)
	return nil
}

func (r *InMemoryPlatformRepository) ListDeadLetters(_ context.Context, limit int) ([]*models.DeadLetterEvent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	start := 0
	if limit > 0 && len(r.dlq) > limit {
		start = len(r.dlq) - limit
	}
	result := make([]*models.DeadLetterEvent, 0, len(r.dlq)-start)
	for i := len(r.dlq) - 1; i >= start; i-- {
		copyEvent := *r.dlq[i]
		result = append(result, &copyEvent)
	}
	return result, nil
}

func (r *InMemoryPlatformRepository) GetDeadLetter(_ context.Context, id string) (*models.DeadLetterEvent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, event := range r.dlq {
		if event.ID == id {
			copyEvent := *event
			return &copyEvent, nil
		}
	}
	return nil, ErrDeadLetterNotFound
}

func (r *InMemoryPlatformRepository) UpdateDeadLetterRetry(_ context.Context, id string, status string, message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, event := range r.dlq {
		if event.ID == id {
			event.Attempts++
			now := time.Now().UTC()
			event.LastAttemptAt = &now
			event.Status = status
			if message != "" {
				event.Error = message
			}
			return nil
		}
	}
	return ErrDeadLetterNotFound
}

var ErrDeadLetterNotFound = errors.New("dead letter event not found")

type PostgresEventRepository struct {
	db *sql.DB
}

func NewPostgresEventRepository(db *sql.DB) *PostgresEventRepository {
	return &PostgresEventRepository{db: db}
}

func (r *PostgresEventRepository) Save(ctx context.Context, event *models.Event) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO stream_events (stream_id, event_id, payload, event_time, ingested_at, idempotency_key, workspace_id)
		SELECT $1, $2, $3, $4, $5, $6, s.workspace_id
		FROM streams s WHERE s.id = $1
		ON CONFLICT (stream_id, event_id) DO NOTHING`,
		event.StreamID, event.ID, []byte(event.Payload), event.EventTime, event.IngestedAt, event.IdempotencyKey)
	if err != nil {
		return fmt.Errorf("save stream event: %w", err)
	}
	return nil
}

func (r *PostgresEventRepository) List(ctx context.Context, streamID string, limit int) ([]*models.Event, error) {
	baseQuery := `SELECT event_id, stream_id, payload, event_time, ingested_at, idempotency_key
		FROM stream_events WHERE stream_id = $1`
	args := []any{streamID}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		baseQuery += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	query := baseQuery + ` ORDER BY ingested_at ASC`
	if limit > 0 {
		limitArg := len(args) + 1
		args = append(args, limit)
		query = fmt.Sprintf(`SELECT event_id, stream_id, payload, event_time, ingested_at, idempotency_key
			FROM (%s ORDER BY ingested_at DESC LIMIT $%d) recent
			ORDER BY ingested_at ASC`, baseQuery, limitArg)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list stream events: %w", err)
	}
	defer rows.Close()
	events := make([]*models.Event, 0)
	for rows.Next() {
		event := new(models.Event)
		if err := rows.Scan(&event.ID, &event.StreamID, &event.Payload, &event.EventTime, &event.IngestedAt, &event.IdempotencyKey); err != nil {
			return nil, fmt.Errorf("scan stream event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stream events: %w", err)
	}
	return events, nil
}

func (r *PostgresEventRepository) GetStats(ctx context.Context, streamID string) (*models.StreamEventStats, error) {
	stats := &models.StreamEventStats{StreamID: streamID}
	var lastEventAt sql.NullTime
	query := `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE ingested_at >= NOW() - INTERVAL '1 minute'),
		       MAX(ingested_at)
		FROM stream_events
		WHERE stream_id = $1`
	args := []any{streamID}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&stats.EventCount, &stats.EventsLastMinute, &lastEventAt)
	if err != nil {
		return nil, fmt.Errorf("get stream event stats: %w", err)
	}
	if lastEventAt.Valid {
		stats.LastEventAt = &lastEventAt.Time
	}
	return stats, nil
}

func (r *PostgresEventRepository) DeleteByStream(ctx context.Context, streamID string) error {
	query := `DELETE FROM stream_events WHERE stream_id = $1`
	args := []any{streamID}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("delete stream events: %w", err)
	}
	return nil
}

type PostgresPlatformRepository struct {
	db *sql.DB
}

func NewPostgresPlatformRepository(db *sql.DB) *PostgresPlatformRepository {
	return &PostgresPlatformRepository{db: db}
}

func (r *PostgresPlatformRepository) ListSchemas(ctx context.Context) ([]*models.EventSchema, error) {
	query := `SELECT id, name, version, definition, created_at FROM event_schemas`
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	query += ` ORDER BY name, version DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list event schemas: %w", err)
	}
	defer rows.Close()
	result := make([]*models.EventSchema, 0)
	for rows.Next() {
		schema := new(models.EventSchema)
		if err := rows.Scan(&schema.ID, &schema.Name, &schema.Version, &schema.Definition, &schema.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan event schema: %w", err)
		}
		result = append(result, schema)
	}
	return result, rows.Err()
}

func (r *PostgresPlatformRepository) CreateSchema(ctx context.Context, schema *models.EventSchema) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema version transaction: %w", err)
	}
	defer tx.Rollback()
	workspaceID := tenant.WorkspaceID(ctx)
	lockName := workspaceID + ":" + schema.Name
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockName); err != nil {
		return fmt.Errorf("lock schema version allocation: %w", err)
	}
	versionQuery := `SELECT COALESCE(MAX(version), 0) + 1 FROM event_schemas WHERE name = $1`
	versionArgs := []any{schema.Name}
	if workspaceID != "" {
		versionQuery += ` AND workspace_id = $2`
		versionArgs = append(versionArgs, workspaceID)
	}
	if err := tx.QueryRowContext(ctx, versionQuery, versionArgs...).Scan(&schema.Version); err != nil {
		return fmt.Errorf("allocate schema version: %w", err)
	}
	insertQuery := `INSERT INTO event_schemas (id, name, version, definition, created_at) VALUES ($1, $2, $3, $4, $5)`
	insertArgs := []any{schema.ID, schema.Name, schema.Version, []byte(schema.Definition), schema.CreatedAt}
	if workspaceID != "" {
		insertQuery = `INSERT INTO event_schemas (id, name, version, definition, created_at, workspace_id) VALUES ($1, $2, $3, $4, $5, $6)`
		insertArgs = append(insertArgs, workspaceID)
	}
	_, err = tx.ExecContext(ctx, insertQuery, insertArgs...)
	if err != nil {
		return fmt.Errorf("insert event schema: %w", err)
	}
	return tx.Commit()
}

func (r *PostgresPlatformRepository) ListPipelines(ctx context.Context) ([]*models.Pipeline, error) {
	query := `SELECT id, name, nodes, created_at, updated_at FROM pipeline_definitions`
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pipelines: %w", err)
	}
	defer rows.Close()
	result := make([]*models.Pipeline, 0)
	for rows.Next() {
		pipeline := new(models.Pipeline)
		var nodes []byte
		if err := rows.Scan(&pipeline.ID, &pipeline.Name, &nodes, &pipeline.CreatedAt, &pipeline.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan pipeline: %w", err)
		}
		if err := json.Unmarshal(nodes, &pipeline.Nodes); err != nil {
			return nil, fmt.Errorf("decode pipeline nodes: %w", err)
		}
		result = append(result, pipeline)
	}
	return result, rows.Err()
}

func (r *PostgresPlatformRepository) SavePipeline(ctx context.Context, pipeline *models.Pipeline) error {
	nodes, err := json.Marshal(pipeline.Nodes)
	if err != nil {
		return fmt.Errorf("encode pipeline nodes: %w", err)
	}
	query := `INSERT INTO pipeline_definitions (id, name, nodes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, nodes = EXCLUDED.nodes, updated_at = EXCLUDED.updated_at`
	args := []any{pipeline.ID, pipeline.Name, nodes, pipeline.CreatedAt, pipeline.UpdatedAt}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query = `INSERT INTO pipeline_definitions (id, name, nodes, created_at, updated_at, workspace_id)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, nodes = EXCLUDED.nodes, updated_at = EXCLUDED.updated_at
			WHERE pipeline_definitions.workspace_id = EXCLUDED.workspace_id`
		args = append(args, workspaceID)
	}
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("save pipeline: %w", err)
	}
	if tenant.WorkspaceID(ctx) != "" {
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("check pipeline update: %w", err)
		}
		if rows == 0 {
			return ErrPipelineNotFound
		}
	}
	return nil
}

func (r *PostgresPlatformRepository) AddDeadLetter(ctx context.Context, event *models.DeadLetterEvent) error {
	query := `INSERT INTO dead_letter_events (id, stream_id, payload, category, error_message, status, attempts, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	args := []any{event.ID, event.StreamID, string(event.Payload), event.Category, event.Error, event.Status, event.Attempts, event.CreatedAt}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query = `INSERT INTO dead_letter_events (id, stream_id, payload, category, error_message, status, attempts, created_at, workspace_id)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, s.workspace_id FROM streams s WHERE s.id = $2 AND s.workspace_id = $9`
		args = append(args, workspaceID)
	}
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("persist dead letter event: %w", err)
	}
	if tenant.WorkspaceID(ctx) != "" {
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("check dead letter insert: %w", err)
		}
		if rows == 0 {
			return ErrStreamNotFound
		}
	}
	return nil
}

func (r *PostgresPlatformRepository) ListDeadLetters(ctx context.Context, limit int) ([]*models.DeadLetterEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT id, stream_id, payload, category, error_message, status, attempts, created_at, last_attempt_at
		FROM dead_letter_events`
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	args = append(args, limit)
	if len(args) == 1 {
		query += ` ORDER BY created_at DESC LIMIT $1`
	} else {
		query += ` ORDER BY created_at DESC LIMIT $2`
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list dead letter events: %w", err)
	}
	defer rows.Close()
	result := make([]*models.DeadLetterEvent, 0)
	for rows.Next() {
		event := new(models.DeadLetterEvent)
		var payload string
		if err := rows.Scan(&event.ID, &event.StreamID, &payload, &event.Category, &event.Error, &event.Status, &event.Attempts, &event.CreatedAt, &event.LastAttemptAt); err != nil {
			return nil, fmt.Errorf("scan dead letter event: %w", err)
		}
		event.Payload = payload
		result = append(result, event)
	}
	return result, rows.Err()
}

func (r *PostgresPlatformRepository) GetDeadLetter(ctx context.Context, id string) (*models.DeadLetterEvent, error) {
	event := new(models.DeadLetterEvent)
	var payload string
	query := `
		SELECT id, stream_id, payload, category, error_message, status, attempts, created_at, last_attempt_at
		FROM dead_letter_events WHERE id = $1`
	args := []any{id}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&event.ID, &event.StreamID, &payload, &event.Category, &event.Error, &event.Status, &event.Attempts, &event.CreatedAt, &event.LastAttemptAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDeadLetterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get dead letter event: %w", err)
	}
	event.Payload = payload
	return event, nil
}

func (r *PostgresPlatformRepository) UpdateDeadLetterRetry(ctx context.Context, id string, status string, message string) error {
	query := `
		UPDATE dead_letter_events
		SET attempts = attempts + 1, status = $2, error_message = $3, last_attempt_at = NOW()
		WHERE id = $1`
	args := []any{id, status, message}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $4`
		args = append(args, workspaceID)
	}
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update dead letter retry: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check dead letter retry update: %w", err)
	}
	if count == 0 {
		return ErrDeadLetterNotFound
	}
	return nil
}
