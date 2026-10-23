package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
)

var (
	ErrStreamNameRequired = errors.New("stream name is required")
)

type StreamService struct {
	repo     repository.StreamRepository
	ingest   *ingest.IngestionService
	engine   *engine.Engine
	viewRepo repository.ViewRepository
	cache    *cache.RedisClient
}

// NewStreamService initializes a StreamService.
func NewStreamService(repo repository.StreamRepository, ingestSvc *ingest.IngestionService, eng *engine.Engine) *StreamService {
	return &StreamService{
		repo:   repo,
		ingest: ingestSvc,
		engine: eng,
	}
}

// SetViewRepo attaches a ViewRepository to persist aggregate states on event ingestion.
func (s *StreamService) SetViewRepo(viewRepo repository.ViewRepository) {
	s.viewRepo = viewRepo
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
	if s.cache != nil {
		var cached []*models.Stream
		if s.cache.Get(ctx, cache.KeyStreamsList, &cached) {
			return cached, nil
		}
	}

	streams, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}

	if s.cache != nil && len(streams) > 0 {
		s.cache.Set(ctx, cache.KeyStreamsList, streams, cache.TTLStreamsList)
	}

	return streams, nil
}

func (s *StreamService) GetStream(ctx context.Context, id string) (*models.Stream, error) {
	itemKey := cache.KeyStreamItem(id)
	if s.cache != nil {
		var cached models.Stream
		if s.cache.Get(ctx, itemKey, &cached) {
			return &cached, nil
		}
	}

	stream, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.Set(ctx, itemKey, stream, cache.TTLStreamItem)
	}

	return stream, nil
}

func (s *StreamService) DeleteStream(ctx context.Context, id string) error {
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
	event, err := s.ingest.Ingest(ctx, streamID, rawPayload)
	if err != nil {
		return nil, err
	}

	// Trigger real-time incremental materialization in the engine
	if s.engine != nil {
		s.engine.ProcessEvent(event)
	}

	// Persist aggregate state to PostgreSQL and invalidate view cache
	if s.viewRepo != nil && s.engine != nil {
		views := s.engine.ListViews()
		for _, v := range views {
			if v.StreamID == streamID {
				if state, err := s.engine.GetViewState(v.ID); err == nil {
					accumulators := state.ExportAccumulatorStates()
					_ = s.viewRepo.SaveAggregateStates(ctx, v.ID, accumulators)
					_ = s.viewRepo.UpdateEventsProcessed(ctx, v.ID, v.EventsProcessed)
				}
				if s.cache != nil {
					s.cache.Del(ctx, cache.KeyViewData(v.ID))
				}
			}
		}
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
	return s.ingest.GetEvents(ctx, streamID, limit)
}

func generateStreamID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s%s", prefix, hex.EncodeToString(b))
}
