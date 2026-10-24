package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
)

// ConsumerGroupWorker consumes partitioned events from Redpanda/Kafka,
// executes transactional deduplication with PostgreSQL, updates in-memory views,
// and manually commits broker offsets.
type ConsumerGroupWorker struct {
	reader   *kafka.Reader
	engine   *engine.Engine
	viewRepo repository.ViewRepository
	cache    *cache.RedisClient
	log      *slog.Logger
	stopOnce sync.Once
	stopChan chan struct{}
	doneChan chan struct{}
}

// NewConsumerGroupWorker creates a new worker using explicit manual offset commits.
func NewConsumerGroupWorker(
	brokers []string,
	topic string,
	groupID string,
	eng *engine.Engine,
	viewRepo repository.ViewRepository,
	cache *cache.RedisClient,
	log *slog.Logger,
) (*ConsumerGroupWorker, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one broker address is required")
	}
	if topic == "" {
		return nil, fmt.Errorf("topic name cannot be empty")
	}
	if groupID == "" {
		return nil, fmt.Errorf("consumer group ID cannot be empty")
	}
	if log == nil {
		log = slog.Default()
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		Topic:          topic,
		MinBytes:       1,    // 1 byte
		MaxBytes:       10e6, // 10MB
		MaxWait:        500 * time.Millisecond,
		CommitInterval: 0, // Disable automatic commits: manual offset control is required!
		StartOffset:    kafka.FirstOffset,
	})

	log.Info("initialized Kafka/Redpanda consumer group worker", "brokers", brokers, "topic", topic, "group_id", groupID)

	return &ConsumerGroupWorker{
		reader:   reader,
		engine:   eng,
		viewRepo: viewRepo,
		cache:    cache,
		log:      log,
		stopChan: make(chan struct{}),
		doneChan: make(chan struct{}),
	}, nil
}

// Start begins the event processing consumption loop in a background goroutine.
func (c *ConsumerGroupWorker) Start(ctx context.Context) {
	go c.runLoop(ctx)
}

func (c *ConsumerGroupWorker) runLoop(ctx context.Context) {
	defer close(c.doneChan)
	metrics.Get().ActiveWorkers.Inc()
	defer metrics.Get().ActiveWorkers.Dec()
	c.log.Info("starting consumer group processing loop")

	for {
		select {
		case <-c.stopChan:
			c.log.Info("stopping consumer group loop via stopChan")
			return
		case <-ctx.Done():
			c.log.Info("stopping consumer group loop via context cancellation")
			return
		default:
		}

		// 1. Fetch message without auto-committing
		fetchCtx, fetchCancel := context.WithTimeout(ctx, 3*time.Second)
		msg, err := c.reader.FetchMessage(fetchCtx)
		fetchCancel()

		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
				return
			}
			if errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			c.log.Warn("broker fetch error", "error", err)
			time.Sleep(200 * time.Millisecond)
			continue
		}

		metrics.Get().BrokerMessagesConsumedTotal.Inc()
		metrics.Get().BrokerConsumerLag.Set(float64(c.reader.Stats().Lag))

		// 2. Process message safely with bounded retries and transactional deduplication
		c.processMessageWithRetry(ctx, msg)
	}
}

func (c *ConsumerGroupWorker) processMessageWithRetry(ctx context.Context, msg kafka.Message) {
	start := time.Now()
	streamIDKey := string(msg.Key)

	// A. Check for poison or malformed message
	var event models.Event
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		metrics.Get().ObserveEventProcessing(time.Since(start), "malformed")
		c.log.Error("poison message detected: failed to unmarshal event payload",
			"partition", msg.Partition,
			"offset", msg.Offset,
			"key", streamIDKey,
			"error", err,
		)

		// Record poison audit record to prevent partition stall
		if c.viewRepo != nil {
			poisonEvent := models.ProcessedEvent{
				StreamID:    streamIDKey,
				EventID:     fmt.Sprintf("poison_p%d_o%d", msg.Partition, msg.Offset),
				Partition:   msg.Partition,
				Offset:      msg.Offset,
				Status:      "poison_malformed",
				ProcessedAt: time.Now().UTC(),
			}
			_ = c.viewRepo.RecordProcessedEvent(ctx, poisonEvent)
		}

		// Commit offset so partition does not block forever
		if commitErr := c.reader.CommitMessages(ctx, msg); commitErr != nil {
			metrics.Get().BrokerOffsetCommitFailures.Inc()
		}
		return
	}

	// Validate event identity
	if event.StreamID == "" {
		event.StreamID = streamIDKey
	}
	if event.ID == "" {
		event.ID = fmt.Sprintf("evt_p%d_o%d", msg.Partition, msg.Offset)
	}

	// B. Retry loop for PostgreSQL transaction with graceful cancellation.
	// Never skip or abandon an unpersisted message; the offset must NOT advance past unpersisted data.
	attempt := 0
	baseBackoff := 50 * time.Millisecond

	for {
		attempt++
		select {
		case <-c.stopChan:
			return
		case <-ctx.Done():
			return
		default:
		}

		// Calculate proposed updates without mutating in-memory accumulators
		var updates []models.ViewAggregateUpdate
		var commitInMem func()
		var rollbackInMem func()
		var err error

		if c.engine != nil {
			updates, commitInMem, rollbackInMem, err = c.engine.PreviewProcessEvent(&event)
			if err != nil {
				c.log.Error("error calculating view preview updates; recording poison status", "event_id", event.ID, "error", err)
				if c.viewRepo != nil {
					poisonEvent := models.ProcessedEvent{
						StreamID:    event.StreamID,
						EventID:     event.ID,
						Partition:   msg.Partition,
						Offset:      msg.Offset,
						Status:      "poison_malformed",
						ProcessedAt: time.Now().UTC(),
					}
					_ = c.viewRepo.RecordProcessedEvent(ctx, poisonEvent)
				}
				_ = c.reader.CommitMessages(ctx, msg)
				return
			}
		}

		// If no view repo configured, fallback in-memory only (e.g. testing)
		if c.viewRepo == nil {
			if commitInMem != nil {
				commitInMem()
			}
			_ = c.reader.CommitMessages(ctx, msg)
			return
		}

		dedupe := models.ProcessedEvent{
			StreamID:    event.StreamID,
			EventID:     event.ID,
			Partition:   msg.Partition,
			Offset:      msg.Offset,
			Status:      "processed",
			ProcessedAt: time.Now().UTC(),
		}

		// Execute atomic PostgreSQL transaction: deduplication + view updates
		alreadyProcessed, err := c.viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
		if err != nil {
			metrics.Get().EventsRetries.Inc()
			if rollbackInMem != nil {
				rollbackInMem()
			}
			c.log.Warn("database transaction error during event processing; backing off and retrying",
				"stream_id", event.StreamID,
				"event_id", event.ID,
				"attempt", attempt,
				"error", err,
			)
			backoff := baseBackoff * time.Duration(1<<uint(attempt))
			if backoff > 1*time.Second {
				backoff = 1 * time.Second
			}
			select {
			case <-time.After(backoff):
			case <-c.stopChan:
				return
			case <-ctx.Done():
				return
			}
			continue
		}

		// If event was already processed (redelivery / duplicate):
		if alreadyProcessed {
			metrics.Get().ObserveEventProcessing(time.Since(start), "duplicate")
			if rollbackInMem != nil {
				rollbackInMem()
			}
			c.log.Debug("duplicate event detected; skipping aggregate update",
				"stream_id", event.StreamID,
				"event_id", event.ID,
			)
			// Commit offset to acknowledge skipping
			if commitErr := c.reader.CommitMessages(ctx, msg); commitErr != nil {
				metrics.Get().BrokerOffsetCommitFailures.Inc()
				c.log.Warn("failed to commit broker offset for duplicate event", "error", commitErr)
			}
			return
		}

		// C. Transaction succeeded: commit in-memory state and invalidate caches
		metrics.Get().ObserveEventProcessing(time.Since(start), "success")
		if commitInMem != nil {
			commitInMem()
		}

		if c.cache != nil {
			for _, u := range updates {
				c.cache.Del(ctx, cache.KeyViewData(u.ViewID))
			}
			c.cache.Publish(ctx, cache.ChannelEvents, map[string]any{
				"stream_id": event.StreamID,
				"event_id":  event.ID,
			})
		}

		// D. Finally, commit broker offset after database transaction succeeded
		if commitErr := c.reader.CommitMessages(ctx, msg); commitErr != nil {
			metrics.Get().BrokerOffsetCommitFailures.Inc()
			c.log.Warn("database transaction succeeded but broker offset commit failed (will deduplicate on redelivery)",
				"stream_id", event.StreamID,
				"event_id", event.ID,
				"error", commitErr,
			)
		}

		return
	}
}

// Stop gracefully signals the worker to finish and closes the underlying Kafka reader.
func (c *ConsumerGroupWorker) Stop() error {
	var closeErr error
	c.stopOnce.Do(func() {
		close(c.stopChan)
		closeErr = c.reader.Close()
		select {
		case <-c.doneChan:
		case <-time.After(5 * time.Second):
			c.log.Warn("timed out waiting for consumer group worker loop to exit")
		}
	})
	return closeErr
}
