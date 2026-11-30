package ingest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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
	eventRepo  repository.EventRepository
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

func (s *IngestionService) SetEventRepository(eventRepo repository.EventRepository) {
	s.eventRepo = eventRepo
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

	ingestedAt := time.Now().UTC()
	eventTime := ingestedAt

	// Extract event_time from payload if present (support "event_time", "timestamp", "occurred_at")
	for _, key := range []string{"event_time", "timestamp", "occurred_at"} {
		if rawVal, ok := payloadMap[key]; ok && rawVal != nil {
			if parsed, ok := parseEventTime(rawVal); ok {
				eventTime = parsed
				break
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
		EventTime:      eventTime,
		IngestedAt:     ingestedAt,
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

// IngestWithTime ingests an event with an explicit event time override if provided.
func (s *IngestionService) IngestWithTime(ctx context.Context, streamID string, rawPayload json.RawMessage, idempotencyKey string, explicitEventTime *time.Time) (*models.Event, error) {
	evt, err := s.IngestWithKey(ctx, streamID, rawPayload, idempotencyKey)
	if err != nil {
		return nil, err
	}
	if explicitEventTime != nil && !explicitEventTime.IsZero() {
		evt.EventTime = explicitEventTime.UTC()
	}
	return evt, nil
}

func parseEventTime(val any) (time.Time, bool) {
	switch v := val.(type) {
	case string:
		if v == "" {
			return time.Time{}, false
		}
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05Z07:00",
			"2006-01-02 15:04:05",
			"2006-01-02",
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, v); err == nil {
				return t.UTC(), true
			}
		}
		if num, err := strconv.ParseInt(v, 10, 64); err == nil {
			return parseEpoch(num), true
		}
	case float64:
		return parseEpoch(int64(v)), true
	case int64:
		return parseEpoch(v), true
	case int:
		return parseEpoch(int64(v)), true
	}
	return time.Time{}, false
}

func parseEpoch(num int64) time.Time {
	if num > 1e18 {
		return time.Unix(0, num).UTC()
	}
	if num > 1e14 {
		return time.Unix(0, num*1e3).UTC()
	}
	if num > 1e11 {
		return time.Unix(0, num*1e6).UTC()
	}
	return time.Unix(num, 0).UTC()
}

// GetEvents returns recent buffered events for a stream up to the given limit.
func (s *IngestionService) GetEvents(ctx context.Context, streamID string, limit int) ([]*models.Event, error) {
	// Verify stream exists
	if _, err := s.streamRepo.GetByID(ctx, streamID); err != nil {
		return nil, ErrStreamNotFound
	}
	if s.eventRepo != nil {
		return s.eventRepo.List(ctx, streamID, limit)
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
