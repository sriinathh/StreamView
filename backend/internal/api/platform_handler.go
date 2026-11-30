package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

func (h *APIHandler) ListSchemas(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	schemas, err := h.platformService.ListSchemas(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list schemas", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, schemas)
}

func (h *APIHandler) RegisterSchema(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	var req struct {
		Name       string          `json:"name"`
		Definition json.RawMessage `json:"definition"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	schema, err := h.platformService.RegisterSchema(r.Context(), req.Name, string(req.Definition))
	if err != nil {
		if errors.Is(err, services.ErrSchemaNameRequired) || errors.Is(err, services.ErrInvalidSchema) {
			writeError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to register schema", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, schema)
}

func (h *APIHandler) ValidateSchemaPayload(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	var req struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Payload) == 0 {
		writeError(w, http.StatusBadRequest, "invalid request body", "must provide 'payload'")
		return
	}
	issues, err := h.platformService.ValidatePayload(r.Context(), r.PathValue("name"), req.Payload)
	if errors.Is(err, services.ErrSchemaNotFound) {
		writeError(w, http.StatusNotFound, "schema not found", "")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to validate payload", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": len(issues) == 0, "errors": issues})
}

func (h *APIHandler) ListPipelines(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	pipelines, err := h.platformService.ListPipelines(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list pipelines", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pipelines)
}

func (h *APIHandler) SavePipeline(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	var pipeline models.Pipeline
	if err := json.NewDecoder(r.Body).Decode(&pipeline); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	if issues := services.ValidatePipeline(&pipeline); len(issues) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "pipeline validation failed", "details": strings.Join(issues, "; "), "valid": false, "errors": issues})
		return
	}
	if err := h.platformService.SavePipeline(r.Context(), &pipeline); err != nil {
		if errors.Is(err, repository.ErrPipelineNotFound) {
			writeError(w, http.StatusNotFound, "pipeline not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save pipeline", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pipeline)
}

func (h *APIHandler) ValidatePipeline(w http.ResponseWriter, r *http.Request) {
	var pipeline models.Pipeline
	if err := json.NewDecoder(r.Body).Decode(&pipeline); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	issues := services.ValidatePipeline(&pipeline)
	writeJSON(w, http.StatusOK, map[string]any{"valid": len(issues) == 0, "errors": issues})
}

func (h *APIHandler) ListDeadLetters(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeError(w, http.StatusBadRequest, "invalid limit", "limit must be between 1 and 1000")
			return
		}
		limit = parsed
	}
	events, err := h.platformService.ListDeadLetters(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list dead letter events", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (h *APIHandler) RetryDeadLetter(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body", "must provide 'id'")
		return
	}
	event, err := h.platformService.RetryDeadLetter(r.Context(), req.ID)
	if errors.Is(err, repository.ErrDeadLetterNotFound) {
		writeError(w, http.StatusNotFound, "dead letter event not found", "")
		return
	}
	if err != nil {
		if event != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"event": event, "error": err.Error()})
			return
		}
		writeError(w, http.StatusConflict, "dead letter retry failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, event)
}

func (h *APIHandler) StartReplay(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	var req struct {
		StreamID   string `json:"stream_id"`
		FromOffset int    `json:"from_offset"`
		ToOffset   int    `json:"to_offset"`
		Speed      string `json:"speed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.StreamID) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body", "must provide 'stream_id'")
		return
	}
	job, err := h.platformService.StartReplay(r.Context(), req.StreamID, req.FromOffset, req.ToOffset, req.Speed)
	if errors.Is(err, repository.ErrStreamNotFound) {
		writeError(w, http.StatusNotFound, "stream not found", "")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not start event replay", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (h *APIHandler) GetReplay(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	job, err := h.platformService.GetReplayForWorkspace(r.Context(), r.PathValue("id"))
	if errors.Is(err, services.ErrReplayNotFound) {
		writeError(w, http.StatusNotFound, "replay job not found", "")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get replay job", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *APIHandler) StopReplay(w http.ResponseWriter, r *http.Request) {
	if h.platformService == nil {
		writeError(w, http.StatusServiceUnavailable, "platform APIs are not configured", "")
		return
	}
	job, err := h.platformService.StopReplayForWorkspace(r.Context(), r.PathValue("id"))
	if errors.Is(err, services.ErrReplayNotFound) {
		writeError(w, http.StatusNotFound, "replay job not found", "")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to stop replay job", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}
