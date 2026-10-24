package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
)

// HealthResponse represents the response for the GET /health endpoint.
type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

// StatusResponse represents the response for the GET /api/v1/status endpoint.
type StatusResponse struct {
	Service       string    `json:"service"`
	Version       string    `json:"version"`
	Status        string    `json:"status"`
	Uptime        string    `json:"uptime"`
	Timestamp     time.Time `json:"timestamp"`
	ActiveStreams int       `json:"active_streams"`
	ActiveViews   int       `json:"active_views"`
	Database      string    `json:"database,omitempty"`
	Redis         string    `json:"redis,omitempty"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type APIHandler struct {
	serviceName   string
	version       string
	startTime     time.Time
	streamService *services.StreamService
	viewService   *services.ViewService
	dbPinger      func(ctx context.Context) error
	redisPinger   func(ctx context.Context) error
	sqlCompiler   SQLCompiler
}

// SQLCompiler defines interface for compiling and executing SQL queries.
type SQLCompiler interface {
	CompileAndExecute(ctx context.Context, sqlStr string) (*sqlparser.SQLQueryResult, error)
}

// NewHandler initializes a new APIHandler with the given services.
func NewHandler(serviceName, version string, streamService *services.StreamService, viewService *services.ViewService) *APIHandler {
	return &APIHandler{
		serviceName:   serviceName,
		version:       version,
		startTime:     time.Now().UTC(),
		streamService: streamService,
		viewService:   viewService,
	}
}

// SetSQLCompiler sets the continuous SQL query compiler.
func (h *APIHandler) SetSQLCompiler(compiler SQLCompiler) {
	h.sqlCompiler = compiler
}

// SetPingers registers database and redis health check functions.
func (h *APIHandler) SetPingers(dbPing func(ctx context.Context) error, redisPing func(ctx context.Context) error) {
	h.dbPinger = dbPing
	h.redisPinger = redisPing
}

// HealthCheck handles GET /health.
func (h *APIHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	status := "ok"
	if h.dbPinger != nil {
		if err := h.dbPinger(r.Context()); err != nil {
			status = "degraded"
		}
	}

	resp := HealthResponse{
		Status:  status,
		Service: h.serviceName,
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetStatus handles GET /api/v1/status.
func (h *APIHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	activeStreams := 0
	if h.streamService != nil {
		if count, err := h.streamService.CountStreams(r.Context()); err == nil {
			activeStreams = count
		}
	}

	activeViews := 0
	if h.viewService != nil {
		activeViews = h.viewService.CountViews(r.Context())
	}

	dbStatus := "in_memory"
	if h.dbPinger != nil {
		if err := h.dbPinger(r.Context()); err == nil {
			dbStatus = "connected"
		} else {
			dbStatus = "disconnected"
		}
	}

	redisStatus := "disabled"
	if h.redisPinger != nil {
		if err := h.redisPinger(r.Context()); err == nil {
			redisStatus = "connected"
		} else {
			redisStatus = "disconnected"
		}
	}

	uptime := time.Since(h.startTime).Truncate(time.Millisecond).String()
	resp := StatusResponse{
		Service:       h.serviceName,
		Version:       h.version,
		Status:        "ok",
		Uptime:        uptime,
		Timestamp:     time.Now().UTC(),
		ActiveStreams: activeStreams,
		ActiveViews:   activeViews,
		Database:      dbStatus,
		Redis:         redisStatus,
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetStreams handles GET /api/v1/streams.
func (h *APIHandler) GetStreams(w http.ResponseWriter, r *http.Request) {
	if h.streamService == nil {
		writeJSON(w, http.StatusOK, make([]models.Stream, 0))
		return
	}

	streams, err := h.streamService.ListStreams(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list streams", err.Error())
		return
	}

	if len(streams) == 0 {
		writeJSON(w, http.StatusOK, make([]models.Stream, 0))
		return
	}

	writeJSON(w, http.StatusOK, streams)
}

// CreateStream handles POST /api/v1/streams.
func (h *APIHandler) CreateStream(w http.ResponseWriter, r *http.Request) {
	var req models.CreateStreamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	stream, err := h.streamService.CreateStream(r.Context(), req)
	if err != nil {
		if errors.Is(err, services.ErrStreamNameRequired) {
			writeError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		if errors.Is(err, repository.ErrStreamAlreadyExists) {
			writeError(w, http.StatusConflict, err.Error(), "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create stream", err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, stream)
}

// GetStreamByID handles GET /api/v1/streams/{id}.
func (h *APIHandler) GetStreamByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}

	stream, err := h.streamService.GetStream(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get stream", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, stream)
}

// DeleteStream handles DELETE /api/v1/streams/{id}.
func (h *APIHandler) DeleteStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}

	if err := h.streamService.DeleteStream(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete stream", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "stream deleted successfully"})
}

// IngestEvent handles POST /api/v1/streams/{id}/events.
func (h *APIHandler) IngestEvent(w http.ResponseWriter, r *http.Request) {
	streamID := r.PathValue("id")
	if streamID == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil || len(bodyBytes) == 0 {
		writeError(w, http.StatusBadRequest, "missing event payload", "")
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		idempotencyKey = strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	}

	event, err := h.streamService.IngestEventWithKey(r.Context(), streamID, bodyBytes, idempotencyKey)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		if errors.Is(err, ingest.ErrEmptyPayload) || errors.Is(err, ingest.ErrInvalidJSON) || errors.Is(err, ingest.ErrMissingField) {
			writeError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to ingest event", err.Error())
		return
	}

	resp := models.IngestEventResponse{
		EventID:    event.ID,
		StreamID:   event.StreamID,
		IngestedAt: event.IngestedAt,
		Status:     "accepted",
	}

	writeJSON(w, http.StatusAccepted, resp)
}

// GetStreamEvents handles GET /api/v1/streams/{id}/events.
func (h *APIHandler) GetStreamEvents(w http.ResponseWriter, r *http.Request) {
	streamID := r.PathValue("id")
	if streamID == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}

	limit := 100
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	events, err := h.streamService.GetStreamEvents(r.Context(), streamID, limit)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get events", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, events)
}

// GetViews handles GET /api/v1/views.
func (h *APIHandler) GetViews(w http.ResponseWriter, r *http.Request) {
	if h.viewService == nil {
		writeJSON(w, http.StatusOK, make([]models.View, 0))
		return
	}

	views, err := h.viewService.ListViews(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list views", err.Error())
		return
	}

	if len(views) == 0 {
		writeJSON(w, http.StatusOK, make([]models.View, 0))
		return
	}

	writeJSON(w, http.StatusOK, views)
}

// CreateView handles POST /api/v1/views.
func (h *APIHandler) CreateView(w http.ResponseWriter, r *http.Request) {
	var req models.CreateViewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	view, err := h.viewService.CreateView(r.Context(), req)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", err.Error())
			return
		}
		if errors.Is(err, engine.ErrViewAlreadyExists) {
			writeError(w, http.StatusConflict, err.Error(), "")
			return
		}
		if errors.Is(err, services.ErrViewNameRequired) || errors.Is(err, services.ErrViewStreamRequired) ||
			errors.Is(err, services.ErrViewAggregatesRequired) || errors.Is(err, services.ErrInvalidAggregateFunc) ||
			errors.Is(err, services.ErrAggregateAliasRequired) {
			writeError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create view", err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, view)
}

// GetViewByID handles GET /api/v1/views/{id}.
func (h *APIHandler) GetViewByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "view id is required", "")
		return
	}

	view, err := h.viewService.GetView(r.Context(), id)
	if err != nil {
		if errors.Is(err, engine.ErrViewNotFound) {
			writeError(w, http.StatusNotFound, "materialized view not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get view", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, view)
}

// DeleteView handles DELETE /api/v1/views/{id}.
func (h *APIHandler) DeleteView(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "view id is required", "")
		return
	}

	if err := h.viewService.DeleteView(r.Context(), id); err != nil {
		if errors.Is(err, engine.ErrViewNotFound) {
			writeError(w, http.StatusNotFound, "materialized view not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete view", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "materialized view deleted successfully"})
}

// GetViewData handles GET /api/v1/views/{id}/data.
func (h *APIHandler) GetViewData(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "view id is required", "")
		return
	}

	data, err := h.viewService.GetViewData(r.Context(), id)
	if err != nil {
		if errors.Is(err, engine.ErrViewNotFound) {
			writeError(w, http.StatusNotFound, "materialized view not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch view data", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, data)
}

func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, statusCode int, message, details string) {
	writeJSON(w, statusCode, ErrorResponse{
		Error:   message,
		Details: details,
	})
}

// QueryRequest represents a SQL statement execution or compilation payload.
type QueryRequest struct {
	SQL string `json:"sql"`
}

// ExecuteQuery handles POST /api/v1/query/execute.
func (h *APIHandler) ExecuteQuery(w http.ResponseWriter, r *http.Request) {
	if h.sqlCompiler == nil {
		writeError(w, http.StatusServiceUnavailable, "SQL query compiler is not configured", "")
		return
	}

	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SQL) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body", "must provide 'sql' string")
		return
	}

	start := time.Now()
	res, err := h.sqlCompiler.CompileAndExecute(r.Context(), req.SQL)
	duration := time.Since(start)
	metrics.Get().SQLQueryDuration.Observe(duration.Seconds())

	if err != nil {
		metrics.Get().SQLQueriesTotal.WithLabelValues("QUERY", "error").Inc()
		writeError(w, http.StatusBadRequest, "query execution error", err.Error())
		return
	}

	metrics.Get().SQLQueriesTotal.WithLabelValues("QUERY", "success").Inc()
	writeJSON(w, http.StatusOK, res)
}

// CompileQuery handles POST /api/v1/query/compile.
func (h *APIHandler) CompileQuery(w http.ResponseWriter, r *http.Request) {
	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SQL) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body", "must provide 'sql' string")
		return
	}

	parsed, err := sqlparser.ParseSQL(req.SQL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "syntax error", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"valid":          true,
		"statement_type": parsed.Type,
		"ast":            parsed,
	})
}
