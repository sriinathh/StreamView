package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/tenant"
)

var (
	ErrStreamNameRequired = errors.New("stream name is required")
)

type StreamService struct {
	repo      repository.StreamRepository
	ingest    *ingest.IngestionService
	engine    *engine.Engine
	viewRepo  repository.ViewRepository
	eventRepo repository.EventRepository
	cache     *cache.RedisClient
	producer  *broker.Producer
}

// NewStreamService initializes a StreamService.
func NewStreamService(repo repository.StreamRepository, ingestSvc *ingest.IngestionService, eng *engine.Engine) *StreamService {
	return &StreamService{
		repo:   repo,
		ingest: ingestSvc,
		engine: eng,
	}
}

// SetBrokerProducer attaches a Redpanda/Kafka producer for durable event publishing.
func (s *StreamService) SetBrokerProducer(producer *broker.Producer) {
	s.producer = producer
}

// SetViewRepo attaches a ViewRepository to persist aggregate states on event ingestion.
func (s *StreamService) SetViewRepo(viewRepo repository.ViewRepository) {
	s.viewRepo = viewRepo
}

func (s *StreamService) SetEventRepository(eventRepo repository.EventRepository) {
	s.eventRepo = eventRepo
}

// SetCache attaches a Redis cache client for read-through caching and invalidation.
func (s *StreamService) SetCache(c *cache.RedisClient) {
	s.cache = c
}

func (s *StreamService) CreateStream(ctx context.Context, req models.CreateStreamRequest) (*models.Stream, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrStreamNameRequired
	}

	streamID := generateStreamID("strm_")
	now := time.Now().UTC()

	stream := &models.Stream{
		ID:          streamID,
		Name:        name,
		Description: req.Description,
		Source:      req.Source,
		Fields:      req.Fields,
		CreatedAt:   now,
		UpdatedAt:   now,
		Status:      "active",
		Metadata:    req.Metadata,
	}

	if err := s.repo.Create(ctx, stream); err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyStreamsList)
	}

	return stream, nil
}

func (s *StreamService) ListStreams(ctx context.Context) ([]*models.Stream, error) {
	workspaceID := tenant.WorkspaceID(ctx)
	if workspaceID == "" && s.cache != nil {
		var cached []*models.Stream
		if s.cache.Get(ctx, cache.KeyStreamsList, &cached) {
			return cached, nil
		}
	}

	streams, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}

	if workspaceID == "" && s.cache != nil && len(streams) > 0 {
		s.cache.Set(ctx, cache.KeyStreamsList, streams, cache.TTLStreamsList)
	}

	return streams, nil
}

func (s *StreamService) GetStream(ctx context.Context, id string) (*models.Stream, error) {
	itemKey := cache.KeyStreamItem(id)
	workspaceID := tenant.WorkspaceID(ctx)
	if workspaceID == "" && s.cache != nil {
		var cached models.Stream
		if s.cache.Get(ctx, itemKey, &cached) {
			return &cached, nil
		}
	}

	stream, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if workspaceID == "" && s.cache != nil {
		s.cache.Set(ctx, itemKey, stream, cache.TTLStreamItem)
	}

	return stream, nil
}

func (s *StreamService) DeleteStream(ctx context.Context, id string) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return err
	}
	if s.eventRepo != nil {
		if err := s.eventRepo.DeleteByStream(ctx, id); err != nil {
			return fmt.Errorf("delete stream event history: %w", err)
		}
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	if s.cache != nil {
		s.cache.Del(ctx, cache.KeyStreamsList, cache.KeyStreamItem(id), cache.KeyViewsList)
	}

	return nil
}

func (s *StreamService) CountStreams(ctx context.Context) (int, error) {
	return s.repo.Count(ctx)
}

func (s *StreamService) IngestEvent(ctx context.Context, streamID string, rawPayload []byte) (*models.Event, error) {
	return s.IngestEventWithKey(ctx, streamID, rawPayload, "")
}

// IngestEventWithKey accepts an optional idempotencyKey for deterministic deduplication across client retries.
func (s *StreamService) IngestEventWithKey(ctx context.Context, streamID string, rawPayload []byte, idempotencyKey string) (*models.Event, error) {
	event, err := s.ingest.IngestWithKey(ctx, streamID, rawPayload, idempotencyKey)
	if err != nil {
		metrics.Get().EventsRejected.WithLabelValues("validation").Inc()
		return nil, err
	}

	// When durable message broker is enabled, publish to Redpanda and wait for ack.
	// No silent in-memory fallback: if durable publishing fails, an error is returned.
	if s.producer != nil {
		if err := s.producer.Publish(ctx, event); err != nil {
			return nil, fmt.Errorf("durable broker ingestion failed: %w", err)
		}
		if err := s.persistEvent(ctx, event); err != nil {
			return nil, err
		}
		metrics.Get().EventsAccepted.Inc()
		return event, nil
	}

	// Standalone / direct mode (when broker is disabled)
	if s.viewRepo != nil && s.engine != nil {
		dedupe := models.ProcessedEvent{
			StreamID:    streamID,
			EventID:     event.ID,
			Status:      "processed",
			ProcessedAt: time.Now().UTC(),
		}

		updates, commitInMem, rollbackInMem, pErr := s.engine.PreviewProcessEvent(event)
		if pErr == nil {
			alreadyProcessed, err := s.viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
			if err == nil {
				if alreadyProcessed {
					rollbackInMem()
					return event, nil
				}
				commitInMem()
				if s.cache != nil {
					for _, u := range updates {
						s.cache.Del(ctx, cache.KeyViewData(u.ViewID))
					}
					s.cache.Publish(ctx, cache.ChannelEvents, map[string]any{
						"stream_id": streamID,
						"event_id":  event.ID,
					})
				}
				if err := s.persistEvent(ctx, event); err != nil {
					return nil, err
				}
				return event, nil
			}
			rollbackInMem()
		}
	}

	// In-memory fallback (e.g. unit tests without repository)
	if s.engine != nil {
		s.engine.ProcessEvent(event)
	}

	if err := s.persistEvent(ctx, event); err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.Publish(ctx, cache.ChannelEvents, map[string]any{
			"stream_id": streamID,
			"event_id":  event.ID,
		})
	}

	return event, nil
}

func (s *StreamService) GetStreamEvents(ctx context.Context, streamID string, limit int) ([]*models.Event, error) {
	if s.eventRepo != nil {
		if _, err := s.repo.GetByID(ctx, streamID); err != nil {
			return nil, repository.ErrStreamNotFound
		}
		return s.eventRepo.List(ctx, streamID, limit)
	}
	return s.ingest.GetEvents(ctx, streamID, limit)
}

func (s *StreamService) GetStreamEventStats(ctx context.Context, streamID string) (*models.StreamEventStats, error) {
	if _, err := s.repo.GetByID(ctx, streamID); err != nil {
		return nil, err
	}
	if s.eventRepo != nil {
		return s.eventRepo.GetStats(ctx, streamID)
	}

	events, err := s.ingest.GetEvents(ctx, streamID, 0)
	if err != nil {
		return nil, err
	}
	stats := &models.StreamEventStats{StreamID: streamID, EventCount: int64(len(events))}
	cutoff := time.Now().UTC().Add(-time.Minute)
	for _, event := range events {
		if event.IngestedAt.After(cutoff) {
			stats.EventsLastMinute++
		}
		if stats.LastEventAt == nil || event.IngestedAt.After(*stats.LastEventAt) {
			lastEventAt := event.IngestedAt
			stats.LastEventAt = &lastEventAt
		}
	}
	return stats, nil
}

func (s *StreamService) persistEvent(ctx context.Context, event *models.Event) error {
	if s.eventRepo == nil {
		return nil
	}
	if err := s.eventRepo.Save(ctx, event); err != nil {
		return fmt.Errorf("persist accepted stream event: %w", err)
	}
	return nil
}

func generateStreamID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s%s", prefix, hex.EncodeToString(b))
}
