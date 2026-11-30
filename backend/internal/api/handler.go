package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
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
	Broker        string    `json:"broker,omitempty"`
	Mode          string    `json:"mode,omitempty"`
	WorkerID      string    `json:"worker_id,omitempty"`
}

type ObservabilityResponse struct {
	Status      StatusResponse                   `json:"status"`
	Metrics     map[string]metrics.SnapshotValue `json:"metrics"`
	MemoryBytes uint64                           `json:"memory_bytes"`
	Goroutines  int                              `json:"goroutines"`
	CPUSeconds  float64                          `json:"cpu_seconds"`
	CollectedAt time.Time                        `json:"collected_at"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type APIHandler struct {
	serviceName     string
	version         string
	mode            string
	workerID        string
	startTime       time.Time
	streamService   *services.StreamService
	viewService     *services.ViewService
	platformService *services.PlatformService
	dbPinger        func(ctx context.Context) error
	redisPinger     func(ctx context.Context) error
	brokerPinger    func(ctx context.Context) error
	sqlCompiler     SQLCompiler
	quotaChecker    func(r *http.Request, resource string) error
}

func (h *APIHandler) SetQuotaChecker(fn func(r *http.Request, resource string) error) {
	h.quotaChecker = fn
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

func (h *APIHandler) SetPlatformService(service *services.PlatformService) {
	h.platformService = service
}

// SetPingers registers database and redis health check functions.
func (h *APIHandler) SetPingers(dbPing func(ctx context.Context) error, redisPing func(ctx context.Context) error) {
	h.dbPinger = dbPing
	h.redisPinger = redisPing
}

func (h *APIHandler) SetBrokerPinger(ping func(ctx context.Context) error) {
	h.brokerPinger = ping
}

// SetMode sets the running mode and worker ID for diagnostics.
func (h *APIHandler) SetMode(mode, workerID string) {
	h.mode = mode
	h.workerID = workerID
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
	writeJSON(w, http.StatusOK, h.statusResponse(r))
}

func (h *APIHandler) statusResponse(r *http.Request) StatusResponse {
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

	brokerStatus := "disabled"
	if h.brokerPinger != nil {
		if err := h.brokerPinger(r.Context()); err == nil {
			brokerStatus = "connected"
		} else {
			brokerStatus = "disconnected"
		}
	}

	uptime := time.Since(h.startTime).Truncate(time.Millisecond).String()
	return StatusResponse{
		Service:       h.serviceName,
		Version:       h.version,
		Status:        "ok",
		Uptime:        uptime,
		Timestamp:     time.Now().UTC(),
		ActiveStreams: activeStreams,
		ActiveViews:   activeViews,
		Database:      dbStatus,
		Redis:         redisStatus,
		Broker:        brokerStatus,
		Mode:          h.mode,
		WorkerID:      h.workerID,
	}
}

// GetObservability exposes backend-reported telemetry for the dashboard and monitoring pages.
func (h *APIHandler) GetObservability(w http.ResponseWriter, r *http.Request) {
	snapshot, err := metrics.Get().Snapshot()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to collect observability metrics", err.Error())
		return
	}

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	response := ObservabilityResponse{
		Status:      h.statusResponse(r),
		Metrics:     snapshot,
		MemoryBytes: memStats.Alloc,
		Goroutines:  runtime.NumGoroutine(),
		CPUSeconds:  metricValue(snapshot, "process_cpu_seconds_total"),
		CollectedAt: time.Now().UTC(),
	}
	writeJSON(w, http.StatusOK, response)
}

// GetInsights derives actionable diagnostics from the current backend stream and view state.
func (h *APIHandler) GetInsights(w http.ResponseWriter, r *http.Request) {
	if h.streamService == nil || h.viewService == nil {
		writeJSON(w, http.StatusOK, map[string]any{"insights": []models.Insight{}, "generated_at": time.Now().UTC()})
		return
	}
	streams, err := h.streamService.ListStreams(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to collect stream insights", err.Error())
		return
	}
	views, err := h.viewService.ListViews(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to collect view insights", err.Error())
		return
	}
	items := make([]models.Insight, 0)
	add := func(id, category, severity, title, description, target, action, route string) {
		items = append(items, models.Insight{ID: id, Category: category, Severity: severity, Title: title, Description: description, MetricTarget: target, SuggestedAction: action, ActionRoute: route})
	}
	if len(streams) > 0 && len(views) == 0 {
		add("unprojected-streams", "anomaly", "high", "Streams have no materialized views", fmt.Sprintf("%d stream(s) are registered with no materialized views consuming them.", len(streams)), fmt.Sprintf("%d streams", len(streams)), "Create a materialized view", "/views")
	}
	unwindowed, globalViews := 0, 0
	maxProcessed, minProcessed := int64(0), int64(-1)
	for _, view := range views {
		if view.Window == nil {
			unwindowed++
		}
		if view.GroupBy == "" {
			globalViews++
		}
		if view.EventsProcessed > maxProcessed {
			maxProcessed = view.EventsProcessed
		}
		if minProcessed < 0 || view.EventsProcessed < minProcessed {
			minProcessed = view.EventsProcessed
		}
	}
	if unwindowed > 0 {
		add("unwindowed-views", "optimization", "medium", "Views retain lifetime state", fmt.Sprintf("%d view(s) have no event-time window and can retain state as traffic grows.", unwindowed), fmt.Sprintf("%d lifetime views", unwindowed), "Review continuous SQL windows", "/continuous-sql")
	}
	if globalViews > 0 {
		add("global-aggregates", "sql", "info", "Global aggregate views detected", fmt.Sprintf("%d view(s) have no group key. Verify that a single aggregate row is intended for each workload.", globalViews), fmt.Sprintf("%d global views", globalViews), "Review SQL definitions", "/sql-workbench")
	}
	if len(views) > 1 && maxProcessed > 0 && minProcessed >= 0 && maxProcessed > minProcessed*5 {
		add("view-workload-skew", "anomaly", "medium", "View processing counts are uneven", fmt.Sprintf("The busiest view has processed %d events; the least busy has processed %d.", maxProcessed, minProcessed), fmt.Sprintf("%d / %d processed", maxProcessed, minProcessed), "Inspect view telemetry", "/monitoring")
	}
	for _, stream := range streams {
		if len(stream.Fields) == 0 {
			add("untyped-"+stream.ID, "optimization", "low", "Stream has no declared fields", fmt.Sprintf("Stream %q accepts dynamic JSON without required-field checks.", stream.Name), stream.Name, "Review stream fields", "/streams")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"insights": items, "generated_at": time.Now().UTC()})
}

func metricValue(snapshot map[string]metrics.SnapshotValue, name string) float64 {
	return snapshot[name].Value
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
	if h.quotaChecker != nil {
		if err := h.quotaChecker(r, "stream"); err != nil {
			writeError(w, http.StatusForbidden, "plan quota exceeded", err.Error())
			return
		}
	}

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

	if _, err := h.streamService.GetStream(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get stream", err.Error())
		return
	}
	if h.viewService != nil {
		if err := h.viewService.DeleteViewsForStream(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to delete stream views", err.Error())
			return
		}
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
	var payloadKey string
	bodyBytes, payloadKey = unwrapIngestPayload(bodyBytes)
	if idempotencyKey == "" {
		idempotencyKey = payloadKey
	}
	if h.platformService != nil {
		stream, streamErr := h.streamService.GetStream(r.Context(), streamID)
		if streamErr != nil {
			if errors.Is(streamErr, repository.ErrStreamNotFound) {
				writeError(w, http.StatusNotFound, "stream not found", "")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load stream definition", streamErr.Error())
			return
		}
		if schemaName := strings.TrimSpace(stream.Metadata["schema_name"]); schemaName != "" {
			issues, validationErr := h.platformService.ValidatePayload(r.Context(), schemaName, bodyBytes)
			if validationErr != nil {
				writeError(w, http.StatusBadRequest, "stream schema validation failed", validationErr.Error())
				return
			}
			if len(issues) > 0 {
				message := strings.Join(issues, "; ")
				if _, storeErr := h.platformService.AddDeadLetter(r.Context(), streamID, bodyBytes, "schema_validation", message); storeErr != nil {
					writeError(w, http.StatusInternalServerError, "failed to record rejected event", storeErr.Error())
					return
				}
				writeError(w, http.StatusUnprocessableEntity, "event does not match the stream schema", message)
				return
			}
		}
	}

	event, err := h.streamService.IngestEventWithKey(r.Context(), streamID, bodyBytes, idempotencyKey)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		if errors.Is(err, ingest.ErrEmptyPayload) || errors.Is(err, ingest.ErrInvalidJSON) || errors.Is(err, ingest.ErrMissingField) {
			if h.platformService != nil {
				category := "validation"
				if errors.Is(err, ingest.ErrInvalidJSON) {
					category = "malformed_json"
				} else if errors.Is(err, ingest.ErrMissingField) {
					category = "schema_validation"
				}
				if _, storeErr := h.platformService.AddDeadLetter(r.Context(), streamID, bodyBytes, category, err.Error()); storeErr != nil {
					writeError(w, http.StatusInternalServerError, "failed to record rejected event", storeErr.Error())
					return
				}
			}
			writeError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to ingest event", err.Error())
		return
	}

	resp := models.IngestEventResponse{
		EventID:    event.ID,
		StreamID:   event.StreamID,
		EventTime:  event.EventTime,
		IngestedAt: event.IngestedAt,
		Status:     "accepted",
	}

	writeJSON(w, http.StatusAccepted, resp)
}

func unwrapIngestPayload(body []byte) ([]byte, string) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return body, ""
	}
	payload, exists := envelope["payload"]
	if !exists {
		return body, ""
	}
	for key := range envelope {
		if key != "payload" && key != "event_time" && key != "idempotency_key" {
			return body, ""
		}
	}
	var idempotencyKey string
	if raw, ok := envelope["idempotency_key"]; ok {
		_ = json.Unmarshal(raw, &idempotencyKey)
	}
	var eventTime json.RawMessage
	if raw, ok := envelope["event_time"]; ok {
		eventTime = raw
	}
	var payloadObject map[string]json.RawMessage
	if eventTime != nil && json.Unmarshal(payload, &payloadObject) == nil && payloadObject != nil {
		if _, exists := payloadObject["event_time"]; !exists {
			payloadObject["event_time"] = eventTime
		}
		if encoded, err := json.Marshal(payloadObject); err == nil {
			return encoded, idempotencyKey
		}
	}
	return payload, idempotencyKey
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
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeError(w, http.StatusBadRequest, "invalid limit", "limit must be between 1 and 1000")
			return
		}
		limit = parsed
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

// GetStreamEventStats handles GET /api/v1/streams/{id}/metrics.
func (h *APIHandler) GetStreamEventStats(w http.ResponseWriter, r *http.Request) {
	streamID := r.PathValue("id")
	if streamID == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}

	stats, err := h.streamService.GetStreamEventStats(r.Context(), streamID)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get stream metrics", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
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
	if h.quotaChecker != nil {
		if err := h.quotaChecker(r, "view"); err != nil {
			writeError(w, http.StatusForbidden, "plan quota exceeded", err.Error())
			return
		}
	}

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
		if errors.Is(err, engine.ErrViewNotFound) || errors.Is(err, repository.ErrViewNotFound) {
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
		if errors.Is(err, engine.ErrViewNotFound) || errors.Is(err, repository.ErrViewNotFound) {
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
		if errors.Is(err, engine.ErrViewNotFound) || errors.Is(err, repository.ErrViewNotFound) {
			writeError(w, http.StatusNotFound, "materialized view not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch view data", err.Error())
		return
	}

	// Optional filtering by window_start, window_end, group_key, or limit
	wStartFilter := r.URL.Query().Get("window_start")
	wEndFilter := r.URL.Query().Get("window_end")
	groupKeyFilter := r.URL.Query().Get("group_key")
	limitStr := r.URL.Query().Get("limit")

	filteredRows := data.Rows
	if wStartFilter != "" || wEndFilter != "" || groupKeyFilter != "" {
		filtered := make([]map[string]any, 0, len(filteredRows))
		for _, row := range filteredRows {
			if wStartFilter != "" {
				ws, ok := row["window_start"].(string)
				if !ok || ws != wStartFilter {
					continue
				}
			}
			if wEndFilter != "" {
				we, ok := row["window_end"].(string)
				if !ok || we != wEndFilter {
					continue
				}
			}
			if groupKeyFilter != "" {
				matched := false
				for _, v := range row {
					if fmt.Sprintf("%v", v) == groupKeyFilter {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			filtered = append(filtered, row)
		}
		filteredRows = filtered
	}

	if limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit < len(filteredRows) {
			filteredRows = filteredRows[:limit]
		}
	}

	resp := models.ViewDataResponse{
		ViewID:    data.ViewID,
		ViewName:  data.ViewName,
		UpdatedAt: data.UpdatedAt,
		TotalRows: len(filteredRows),
		Rows:      filteredRows,
	}

	writeJSON(w, http.StatusOK, resp)
}

// GetStreamWatermark handles GET /api/v1/streams/{id}/watermark.
func (h *APIHandler) GetStreamWatermark(w http.ResponseWriter, r *http.Request) {
	streamID := r.PathValue("id")
	if streamID == "" {
		writeError(w, http.StatusBadRequest, "stream id is required", "")
		return
	}
	if _, err := h.streamService.GetStream(r.Context(), streamID); err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, "stream not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get stream", err.Error())
		return
	}

	if h.viewService == nil || h.viewService.Engine() == nil || h.viewService.Engine().WatermarkManager() == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"stream_id": streamID,
			"watermark": nil,
		})
		return
	}

	wmMgr := h.viewService.Engine().WatermarkManager()
	wm := wmMgr.GetWatermark(streamID)
	allWM := wmMgr.GetAllWatermarks()
	sw, exists := allWM[streamID]

	resp := map[string]any{
		"stream_id": streamID,
		"watermark": nil,
	}
	if exists {
		resp["watermark"] = sw.Watermark.Format(time.RFC3339Nano)
		resp["max_event_time"] = sw.MaxEventTime.Format(time.RFC3339Nano)
		resp["watermark_seconds"] = sw.Watermark.Unix()
	} else if !wm.IsZero() {
		resp["watermark"] = wm.Format(time.RFC3339Nano)
		resp["watermark_seconds"] = wm.Unix()
	}

	writeJSON(w, http.StatusOK, resp)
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
	if res != nil {
		res.ExecutionDurationMS = float64(duration.Microseconds()) / 1000
	}
	metrics.Get().SQLQueryDuration.Observe(duration.Seconds())

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			metrics.Get().IncQueryTimeout()
		}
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
