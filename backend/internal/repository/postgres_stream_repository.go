package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/tenant"
)

// PostgresStreamRepository implements StreamRepository with PostgreSQL persistence.
type PostgresStreamRepository struct {
	db *sql.DB
}

// NewPostgresStreamRepository creates a new PostgresStreamRepository.
func NewPostgresStreamRepository(db *sql.DB) *PostgresStreamRepository {
	return &PostgresStreamRepository{db: db}
}

// Create inserts a new stream into the streams table.
func (r *PostgresStreamRepository) Create(ctx context.Context, stream *models.Stream) error {
	fieldsJSON, err := json.Marshal(stream.Fields)
	if err != nil {
		return fmt.Errorf("failed to marshal stream fields: %w", err)
	}

	metadataJSON, err := json.Marshal(stream.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal stream metadata: %w", err)
	}

	workspaceID := tenant.WorkspaceID(ctx)
	query := `INSERT INTO streams (id, name, description, source, fields, status, metadata, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	args := []any{stream.ID, stream.Name, stream.Description, stream.Source, fieldsJSON, stream.Status, metadataJSON, stream.CreatedAt, stream.UpdatedAt}
	if workspaceID != "" {
		query = `INSERT INTO streams (id, name, description, source, fields, status, metadata, created_at, updated_at, workspace_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
		args = append(args, workspaceID)
		stream.WorkspaceID = workspaceID
	}
	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "23505") {
			return fmt.Errorf("%w: %s", ErrStreamAlreadyExists, stream.Name)
		}
		return fmt.Errorf("failed to insert stream: %w", err)
	}

	return nil
}

// GetByID retrieves a stream by its ID.
func (r *PostgresStreamRepository) GetByID(ctx context.Context, id string) (*models.Stream, error) {
	query := `
		SELECT id, name, description, source, fields, status, metadata, created_at, updated_at, workspace_id
		FROM streams
		WHERE id = $1
	`
	args := []any{id}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}

	var stream models.Stream
	var fieldsJSON, metadataJSON []byte

	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&stream.ID,
		&stream.Name,
		&stream.Description,
		&stream.Source,
		&fieldsJSON,
		&stream.Status,
		&metadataJSON,
		&stream.CreatedAt,
		&stream.UpdatedAt,
		&stream.WorkspaceID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrStreamNotFound
		}
		return nil, fmt.Errorf("failed to query stream by id: %w", err)
	}

	if len(fieldsJSON) > 0 {
		_ = json.Unmarshal(fieldsJSON, &stream.Fields)
	}
	if len(metadataJSON) > 0 {
		_ = json.Unmarshal(metadataJSON, &stream.Metadata)
	}

	return &stream, nil
}

// GetByName retrieves a stream by its unique name.
func (r *PostgresStreamRepository) GetByName(ctx context.Context, name string) (*models.Stream, error) {
	query := `
		SELECT id, name, description, source, fields, status, metadata, created_at, updated_at, workspace_id
		FROM streams
		WHERE name = $1
	`
	args := []any{name}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}

	var stream models.Stream
	var fieldsJSON, metadataJSON []byte

	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&stream.ID,
		&stream.Name,
		&stream.Description,
		&stream.Source,
		&fieldsJSON,
		&stream.Status,
		&metadataJSON,
		&stream.CreatedAt,
		&stream.UpdatedAt,
		&stream.WorkspaceID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrStreamNotFound
		}
		return nil, fmt.Errorf("failed to query stream by name: %w", err)
	}

	if len(fieldsJSON) > 0 {
		_ = json.Unmarshal(fieldsJSON, &stream.Fields)
	}
	if len(metadataJSON) > 0 {
		_ = json.Unmarshal(metadataJSON, &stream.Metadata)
	}

	return &stream, nil
}

// List returns all streams ordered by created_at DESC.
func (r *PostgresStreamRepository) List(ctx context.Context) ([]*models.Stream, error) {
	query := `
		SELECT id, name, description, source, fields, status, metadata, created_at, updated_at, workspace_id
		FROM streams
	`
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query streams list: %w", err)
	}
	defer rows.Close()

	var streams []*models.Stream
	for rows.Next() {
		var s models.Stream
		var fieldsJSON, metadataJSON []byte

		if err := rows.Scan(
			&s.ID,
			&s.Name,
			&s.Description,
			&s.Source,
			&fieldsJSON,
			&s.Status,
			&metadataJSON,
			&s.CreatedAt,
			&s.UpdatedAt,
			&s.WorkspaceID,
		); err != nil {
			return nil, fmt.Errorf("failed to scan stream row: %w", err)
		}

		if len(fieldsJSON) > 0 {
			_ = json.Unmarshal(fieldsJSON, &s.Fields)
		}
		if len(metadataJSON) > 0 {
			_ = json.Unmarshal(metadataJSON, &s.Metadata)
		}

		streams = append(streams, &s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	return streams, nil
}

// Delete removes a stream by its ID (cascade deletes related views in PostgreSQL).
func (r *PostgresStreamRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM streams WHERE id = $1`
	args := []any{id}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` AND workspace_id = $2`
		args = append(args, workspaceID)
	}
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to delete stream: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return ErrStreamNotFound
	}

	return nil
}

// Count returns the total number of streams in the table.
func (r *PostgresStreamRepository) Count(ctx context.Context) (int, error) {
	query := `SELECT COUNT(*) FROM streams`
	var count int
	args := []any{}
	if workspaceID := tenant.WorkspaceID(ctx); workspaceID != "" {
		query += ` WHERE workspace_id = $1`
		args = append(args, workspaceID)
	}
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count streams: %w", err)
	}
	return count, nil
}
