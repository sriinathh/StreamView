package ingest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
)

var (
	ErrEmptyPayload   = errors.New("event payload cannot be empty")
	ErrInvalidJSON    = errors.New("event payload must be a valid JSON object")
	ErrMissingField   = errors.New("missing required field defined by stream schema")
	ErrStreamNotFound = repository.ErrStreamNotFound
)

const maxEventsPerStream = 1000

// IngestionService coordinates event validation, ID generation, and memory buffering.
type IngestionService struct {
	streamRepo repository.StreamRepository
	mu         sync.RWMutex
	buffers    map[string][]*models.Event // streamID -> list of events
}

// NewIngestionService initializes an IngestionService.
func NewIngestionService(streamRepo repository.StreamRepository) *IngestionService {
	return &IngestionService{
		streamRepo: streamRepo,
		buffers:    make(map[string][]*models.Event),
	}
}

// Ingest validates and enqueues a raw event for the specified stream.
func (s *IngestionService) Ingest(ctx context.Context, streamID string, rawPayload json.RawMessage) (*models.Event, error) {
	return s.IngestWithKey(ctx, streamID, rawPayload, "")
}

// IngestWithKey validates and enqueues an event, utilizing a deterministic idempotency key if supplied.
func (s *IngestionService) IngestWithKey(ctx context.Context, streamID string, rawPayload json.RawMessage, idempotencyKey string) (*models.Event, error) {
	if len(rawPayload) == 0 {
		return nil, ErrEmptyPayload
	}

	// Verify the target stream exists
	stream, err := s.streamRepo.GetByID(ctx, streamID)
	if err != nil {
		return nil, ErrStreamNotFound
	}

	// Validate JSON format
	var payloadMap map[string]any
	if err := json.Unmarshal(rawPayload, &payloadMap); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}

	// Extract idempotency key from payload if not passed as header/argument
	if idempotencyKey == "" {
		if k, ok := payloadMap["idempotency_key"].(string); ok && k != "" {
			idempotencyKey = k
		} else if k, ok := payloadMap["event_id"].(string); ok && k != "" {
			idempotencyKey = k
		}
	}

	// Validate schema required fields if specified
	for _, field := range stream.Fields {
		if field.Required {
			if _, ok := payloadMap[field.Name]; !ok {
				return nil, fmt.Errorf("%w: '%s'", ErrMissingField, field.Name)
			}
		}
	}

	var eventID string
	if idempotencyKey != "" {
		if strings.HasPrefix(idempotencyKey, "evt_") {
			eventID = idempotencyKey
		} else {
			eventID = fmt.Sprintf("evt_idemp_%s", idempotencyKey)
		}
	} else {
		eventID = generateID("evt_")
	}

	event := &models.Event{
		ID:             eventID,
		StreamID:       streamID,
		Payload:        rawPayload,
		IngestedAt:     time.Now().UTC(),
		IdempotencyKey: idempotencyKey,
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	buf := s.buffers[streamID]
	if len(buf) >= maxEventsPerStream {
		// Evict oldest event when buffer capacity is reached
		buf = buf[1:]
	}
	s.buffers[streamID] = append(buf, event)

	return event, nil
}

// GetEvents returns recent buffered events for a stream up to the given limit.
func (s *IngestionService) GetEvents(ctx context.Context, streamID string, limit int) ([]*models.Event, error) {
	// Verify stream exists
	if _, err := s.streamRepo.GetByID(ctx, streamID); err != nil {
		return nil, ErrStreamNotFound
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	buf, exists := s.buffers[streamID]
	if !exists {
		return make([]*models.Event, 0), nil
	}

	if limit <= 0 || limit > len(buf) {
		limit = len(buf)
	}

	// Return a copy of the slice starting from the most recent events
	start := len(buf) - limit
	result := make([]*models.Event, limit)
	copy(result, buf[start:])

	return result, nil
}

// generateID generates a random unique ID with the given prefix.
func generateID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s%d%s", prefix, time.Now().UnixNano()/1e6, hex.EncodeToString(b[:4]))
}
