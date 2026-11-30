package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/tenant"
)

var (
	ErrSchemaNameRequired = errors.New("schema name is required")
	ErrInvalidSchema      = errors.New("schema definition must be a JSON object")
	ErrReplayNotFound     = errors.New("replay job not found")
	ErrSchemaNotFound     = errors.New("event schema not found")
)

type PlatformService struct {
	repo        repository.PlatformRepository
	streams     *StreamService
	mu          sync.RWMutex
	replayJobs  map[string]*models.ReplayJob
	replayStops map[string]context.CancelFunc
}

func NewPlatformService(repo repository.PlatformRepository, streams *StreamService) *PlatformService {
	return &PlatformService{
		repo:        repo,
		streams:     streams,
		replayJobs:  make(map[string]*models.ReplayJob),
		replayStops: make(map[string]context.CancelFunc),
	}
}

func (s *PlatformService) ListSchemas(ctx context.Context) ([]*models.EventSchema, error) {
	return s.repo.ListSchemas(ctx)
}

func (s *PlatformService) RegisterSchema(ctx context.Context, name, definition string) (*models.EventSchema, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrSchemaNameRequired
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(definition), &decoded); err != nil || decoded == nil {
		return nil, ErrInvalidSchema
	}
	schema := &models.EventSchema{
		ID:         generateViewID("schema_"),
		Name:       name,
		Definition: definition,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.repo.CreateSchema(ctx, schema); err != nil {
		return nil, err
	}
	return schema, nil
}

func (s *PlatformService) ValidatePayload(ctx context.Context, name string, payload json.RawMessage) ([]string, error) {
	schemas, err := s.repo.ListSchemas(ctx)
	if err != nil {
		return nil, err
	}
	var latest *models.EventSchema
	for _, schema := range schemas {
		if schema.Name == name && (latest == nil || schema.Version > latest.Version) {
			latest = schema
		}
	}
	if latest == nil {
		return nil, ErrSchemaNotFound
	}
	var schemaValue, payloadValue any
	if err := json.Unmarshal([]byte(latest.Definition), &schemaValue); err != nil {
		return nil, fmt.Errorf("stored schema is invalid JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &payloadValue); err != nil {
		return []string{"payload is not valid JSON"}, nil
	}
	errors := make([]string, 0)
	validateJSONSchema(schemaValue, payloadValue, "$", &errors)
	return errors, nil
}

func validateJSONSchema(schemaValue, payloadValue any, path string, errors *[]string) {
	schema, ok := schemaValue.(map[string]any)
	if !ok {
		*errors = append(*errors, path+": schema must be an object")
		return
	}
	if expected, ok := schema["type"].(string); ok && !matchesJSONType(expected, payloadValue) {
		*errors = append(*errors, fmt.Sprintf("%s: expected %s", path, expected))
		return
	}
	if values, ok := schema["enum"].([]any); ok {
		matches := false
		for _, candidate := range values {
			if reflect.DeepEqual(candidate, payloadValue) {
				matches = true
				break
			}
		}
		if !matches {
			*errors = append(*errors, path+": value is not in the allowed enum")
		}
	}
	if object, ok := payloadValue.(map[string]any); ok {
		if required, ok := schema["required"].([]any); ok {
			for _, name := range required {
				if key, ok := name.(string); ok {
					if _, exists := object[key]; !exists {
						*errors = append(*errors, path+"."+key+": required property is missing")
					}
				}
			}
		}
		if properties, ok := schema["properties"].(map[string]any); ok {
			for name, childSchema := range properties {
				if value, exists := object[name]; exists {
					validateJSONSchema(childSchema, value, path+"."+name, errors)
				}
			}
		}
	}
	if values, ok := payloadValue.([]any); ok {
		if itemSchema, exists := schema["items"]; exists {
			for i, value := range values {
				validateJSONSchema(itemSchema, value, fmt.Sprintf("%s[%d]", path, i), errors)
			}
		}
	}
	if number, ok := payloadValue.(float64); ok {
		if minimum, valid := schema["minimum"].(float64); valid && number < minimum {
			*errors = append(*errors, fmt.Sprintf("%s: value must be at least %v", path, minimum))
		}
		if maximum, valid := schema["maximum"].(float64); valid && number > maximum {
			*errors = append(*errors, fmt.Sprintf("%s: value must be at most %v", path, maximum))
		}
		if expected, _ := schema["type"].(string); expected == "integer" && math.Trunc(number) != number {
			*errors = append(*errors, path+": expected an integer")
		}
	}
}

func matchesJSONType(expected string, value any) bool {
	switch expected {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "number", "integer":
		_, ok := value.(float64)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "null":
		return value == nil
	default:
		return true
	}
}

func (s *PlatformService) ListPipelines(ctx context.Context) ([]*models.Pipeline, error) {
	return s.repo.ListPipelines(ctx)
}

func (s *PlatformService) SavePipeline(ctx context.Context, pipeline *models.Pipeline) error {
	if pipeline.ID == "" {
		pipeline.ID = generateViewID("pipe_")
	}
	pipeline.Name = strings.TrimSpace(pipeline.Name)
	if pipeline.Name == "" {
		pipeline.Name = "StreamView Pipeline"
	}
	now := time.Now().UTC()
	if pipeline.CreatedAt.IsZero() {
		pipeline.CreatedAt = now
	}
	pipeline.UpdatedAt = now
	return s.repo.SavePipeline(ctx, pipeline)
}

func ValidatePipeline(pipeline *models.Pipeline) []string {
	issues := make([]string, 0)
	if len(pipeline.Nodes) == 0 {
		return []string{"pipeline must contain at least one node"}
	}
	seen := make(map[string]struct{}, len(pipeline.Nodes))
	for i, node := range pipeline.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			issues = append(issues, fmt.Sprintf("node %d is missing an id", i+1))
		} else if _, exists := seen[node.ID]; exists {
			issues = append(issues, fmt.Sprintf("duplicate node id %q", node.ID))
		} else {
			seen[node.ID] = struct{}{}
		}
		if strings.TrimSpace(node.Label) == "" {
			issues = append(issues, fmt.Sprintf("node %d is missing a label", i+1))
		}
	}
	if len(pipeline.Nodes) > 0 {
		first := strings.ToLower(pipeline.Nodes[0].Label)
		if first != "event source" && first != "stream input" {
			issues = append(issues, "the first node must be Event Source or Stream Input")
		}
		last := strings.ToLower(pipeline.Nodes[len(pipeline.Nodes)-1].Label)
		if last != "materialized view" && last != "output" {
			issues = append(issues, "the last node must be Materialized View or Output")
		}
	}
	return issues
}

func (s *PlatformService) AddDeadLetter(ctx context.Context, streamID string, payload []byte, category, message string) (*models.DeadLetterEvent, error) {
	event := &models.DeadLetterEvent{
		ID:        generateViewID("dlq_"),
		StreamID:  streamID,
		Payload:   string(payload),
		Category:  category,
		Error:     message,
		Status:    "pending",
		CreatedAt: time.Now().UTC(),
	}
	if err := s.repo.AddDeadLetter(ctx, event); err != nil {
		return nil, err
	}
	return event, nil
}

func (s *PlatformService) ListDeadLetters(ctx context.Context, limit int) ([]*models.DeadLetterEvent, error) {
	return s.repo.ListDeadLetters(ctx, limit)
}

func (s *PlatformService) RetryDeadLetter(ctx context.Context, id string) (*models.DeadLetterEvent, error) {
	event, err := s.repo.GetDeadLetter(ctx, id)
	if err != nil {
		return nil, err
	}
	if event.Status == "succeeded" {
		return nil, errors.New("dead letter event was already retried successfully")
	}
	_, ingestErr := s.streams.IngestEventWithKey(ctx, event.StreamID, []byte(event.Payload), event.ID)
	status, message := "succeeded", ""
	if ingestErr != nil {
		status, message = "failed", ingestErr.Error()
	}
	if err := s.repo.UpdateDeadLetterRetry(ctx, id, status, message); err != nil {
		return nil, err
	}
	event.Attempts++
	now := time.Now().UTC()
	event.LastAttemptAt = &now
	event.Status = status
	if message != "" {
		event.Error = message
	}
	if ingestErr != nil {
		return event, ingestErr
	}
	return event, nil
}

func (s *PlatformService) StartReplay(ctx context.Context, streamID string, fromOffset, toOffset int, speed string) (*models.ReplayJob, error) {
	events, err := s.streams.GetStreamEvents(ctx, streamID, 1000)
	if err != nil {
		return nil, err
	}
	if fromOffset < 0 {
		return nil, errors.New("from_offset must be zero or greater")
	}
	if toOffset < 0 {
		toOffset = len(events) - 1
	}
	if fromOffset > toOffset || fromOffset >= len(events) || toOffset >= len(events) {
		return nil, errors.New("replay offsets are outside the retained event range")
	}
	if speed != "0.5x" && speed != "1x" && speed != "2x" {
		return nil, errors.New("speed must be 0.5x, 1x, or 2x")
	}
	job := &models.ReplayJob{
		ID:         generateViewID("replay_"),
		WorkspaceID: tenant.WorkspaceID(ctx),
		StreamID:   streamID,
		Status:     "running",
		Total:      toOffset - fromOffset + 1,
		FromOffset: fromOffset,
		ToOffset:   toOffset,
		Speed:      speed,
		StartedAt:  time.Now().UTC(),
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.replayJobs[job.ID] = job
	s.replayStops[job.ID] = cancel
	s.mu.Unlock()
	replayEvents := append([]*models.Event(nil), events[fromOffset:toOffset+1]...)
	go s.runReplay(jobCtx, job.ID, streamID, speed, replayEvents)
	return job, nil
}

func (s *PlatformService) runReplay(ctx context.Context, id, streamID, speed string, events []*models.Event) {
	interval := 100 * time.Millisecond
	if speed == "0.5x" {
		interval = 200 * time.Millisecond
	} else if speed == "2x" {
		interval = 50 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for _, event := range events {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			if job := s.replayJobs[id]; job != nil && job.Status == "running" {
				job.Status = "stopped"
				job.CompletedAt = time.Now().UTC()
			}
			delete(s.replayStops, id)
			s.mu.Unlock()
			return
		case <-ticker.C:
		}
		key := fmt.Sprintf("replay_%s_%s", id, event.ID)
		if _, err := s.streams.IngestEventWithKey(ctx, streamID, event.Payload, key); err != nil {
			s.mu.Lock()
			if job := s.replayJobs[id]; job != nil && job.Status == "running" {
				job.Status = "failed"
				job.Error = err.Error()
				job.CompletedAt = time.Now().UTC()
			}
			delete(s.replayStops, id)
			s.mu.Unlock()
			return
		}
		s.mu.Lock()
		job := s.replayJobs[id]
		if job == nil || job.Status != "running" {
			s.mu.Unlock()
			return
		}
		job.Processed++
		if job.Processed >= job.Total {
			job.Status = "completed"
			job.CompletedAt = time.Now().UTC()
			delete(s.replayStops, id)
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	if job := s.replayJobs[id]; job != nil && job.Status == "running" {
		job.Status = "completed"
		job.CompletedAt = time.Now().UTC()
	}
	delete(s.replayStops, id)
	s.mu.Unlock()
}

func (s *PlatformService) GetReplay(id string) (*models.ReplayJob, error) {
	return s.GetReplayForWorkspace(context.Background(), id)
}

func (s *PlatformService) GetReplayForWorkspace(ctx context.Context, id string) (*models.ReplayJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.replayJobs[id]
	if job == nil || (tenant.WorkspaceID(ctx) != "" && job.WorkspaceID != tenant.WorkspaceID(ctx)) {
		return nil, ErrReplayNotFound
	}
	copyJob := *job
	return &copyJob, nil
}

func (s *PlatformService) StopReplay(id string) (*models.ReplayJob, error) {
	return s.StopReplayForWorkspace(context.Background(), id)
}

func (s *PlatformService) StopReplayForWorkspace(ctx context.Context, id string) (*models.ReplayJob, error) {
	s.mu.Lock()
	cancel := s.replayStops[id]
	job := s.replayJobs[id]
	if job != nil && tenant.WorkspaceID(ctx) != "" && job.WorkspaceID != tenant.WorkspaceID(ctx) {
		s.mu.Unlock()
		return nil, ErrReplayNotFound
	}
	if job != nil && cancel != nil && job.Status == "running" {
		job.Status = "stopped"
		job.CompletedAt = time.Now().UTC()
		delete(s.replayStops, id)
	}
	s.mu.Unlock()
	if job == nil {
		return nil, ErrReplayNotFound
	}
	if cancel != nil {
		cancel()
	}
	return s.GetReplayForWorkspace(ctx, id)
}
