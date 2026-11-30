package models

import (
	"encoding/json"
	"time"
)

// StreamField represents the schema definition of an individual field in a stream.
type StreamField struct {
	Name     string `json:"name"`
	Type     string `json:"type"` // e.g. "string", "int", "float", "bool", "timestamp"
	Required bool   `json:"required,omitempty"`
}

// Stream represents an incoming or ingested event stream definition.
type Stream struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"-"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Source      string            `json:"source,omitempty"`
	Fields      []StreamField     `json:"fields,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Status      string            `json:"status"` // e.g. "active", "paused"
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// CreateStreamRequest represents the request body to create a new stream.
type CreateStreamRequest struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Source      string            `json:"source,omitempty"`
	Fields      []StreamField     `json:"fields,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// Event represents an individual record ingested into a stream.
type Event struct {
	ID             string          `json:"id"`
	StreamID       string          `json:"stream_id"`
	Payload        json.RawMessage `json:"payload"`
	EventTime      time.Time       `json:"event_time"`  // Event occurrence time (UTC)
	IngestedAt     time.Time       `json:"ingested_at"` // Server reception time (UTC)
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
}

type StreamEventStats struct {
	StreamID         string     `json:"stream_id"`
	EventCount       int64      `json:"event_count"`
	EventsLastMinute int64      `json:"events_last_minute"`
	LastEventAt      *time.Time `json:"last_event_at"`
}

// IngestEventRequest represents the request body to ingest an event.
type IngestEventRequest struct {
	Payload        json.RawMessage `json:"payload"`
	EventTime      *time.Time      `json:"event_time,omitempty"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
}

// IngestEventResponse represents the response after successful event ingestion.
type IngestEventResponse struct {
	EventID    string    `json:"event_id"`
	StreamID   string    `json:"stream_id"`
	EventTime  time.Time `json:"event_time"`
	IngestedAt time.Time `json:"ingested_at"`
	Status     string    `json:"status"`
}

// AggregateDefinition defines an aggregation calculation for a materialized view.
type AggregateDefinition struct {
	Function string `json:"function"`        // "count", "sum", "avg", "min", "max"
	Field    string `json:"field,omitempty"` // field name in event payload to aggregate (optional for count)
	As       string `json:"as"`              // output column name in the materialized view table
}

// View represents a materialized view definition and its runtime status.
type View struct {
	ID              string                `json:"id"`
	WorkspaceID     string                `json:"-"`
	Name            string                `json:"name"`
	Description     string                `json:"description,omitempty"`
	StreamID        string                `json:"stream_id"`
	GroupBy         string                `json:"group_by,omitempty"` // field to group by; if empty, global aggregation
	Aggregates      []AggregateDefinition `json:"aggregates"`
	Window          *WindowDefinition     `json:"window,omitempty"` // nil for lifetime views, defined for windowed views
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	Status          string                `json:"status"` // e.g. "active", "building", "paused"
	EventsProcessed int64                 `json:"events_processed"`
}

// CreateViewRequest represents the request body to create a new materialized view.
type CreateViewRequest struct {
	Name        string                `json:"name"`
	Description string                `json:"description,omitempty"`
	StreamID    string                `json:"stream_id"`
	GroupBy     string                `json:"group_by,omitempty"`
	Aggregates  []AggregateDefinition `json:"aggregates"`
	Window      *WindowDefinition     `json:"window,omitempty"`
}

// ViewDataResponse represents the live materialized view table data.
type ViewDataResponse struct {
	ViewID    string           `json:"view_id"`
	ViewName  string           `json:"view_name"`
	UpdatedAt time.Time        `json:"updated_at"`
	TotalRows int              `json:"total_rows"`
	Rows      []map[string]any `json:"rows"`
}

// EngineStatus represents the operational status of the stream engine.
type EngineStatus struct {
	Status        string    `json:"status"`
	Engine        string    `json:"engine"`
	Version       string    `json:"version"`
	UptimeSeconds float64   `json:"uptime_seconds"`
	Timestamp     time.Time `json:"timestamp"`
	ActiveStreams int       `json:"active_streams"`
	ActiveViews   int       `json:"active_views"`
}

// AccumulatorSnapshot captures the state of an accumulator for persistence and recovery.
type AccumulatorSnapshot struct {
	Count  int64   `json:"count"`
	Sum    float64 `json:"sum"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	HasVal bool    `json:"has_val"`
}

// PersistedRowState holds the aggregate accumulators for a specific group key or windowed bucket.
type PersistedRowState struct {
	GroupKey     string                         `json:"group_key"`
	GroupVal     any                            `json:"group_val"`
	WindowStart  *time.Time                     `json:"window_start,omitempty"`
	WindowEnd    *time.Time                     `json:"window_end,omitempty"`
	WindowKey    string                         `json:"window_key,omitempty"`
	Accumulators map[string]AccumulatorSnapshot `json:"accumulators"`
	Deltas       map[string]AccumulatorSnapshot `json:"deltas,omitempty"`
}

// ProcessedEvent represents a deduplication record stored in PostgreSQL.
type ProcessedEvent struct {
	StreamID    string    `json:"stream_id"`
	EventID     string    `json:"event_id"`
	Partition   int       `json:"partition"`
	Offset      int64     `json:"offset"`
	Status      string    `json:"status"` // e.g. "processed", "poison_malformed", "skipped"
	ProcessedAt time.Time `json:"processed_at"`
}

// ViewAggregateUpdate bundles an atomic aggregate state update for a single view.
type ViewAggregateUpdate struct {
	ViewID          string              `json:"view_id"`
	EventsProcessed int64               `json:"events_processed"`
	States          []PersistedRowState `json:"states"`
}
