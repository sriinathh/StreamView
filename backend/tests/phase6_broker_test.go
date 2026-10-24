package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/materializedview"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/storage"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pg, err := storage.NewPostgresDB(ctx, cfg.Database, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Skipf("skipping test: PostgreSQL not reachable at %s:%d: %v", cfg.Database.Host, cfg.Database.Port, err)
		return nil, func() {}
	}

	if err := storage.RunMigrations(ctx, pg.DB, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	cleanup := func() {
		_ = pg.Close()
	}
	return pg.DB, cleanup
}

func TestTransactionalDeduplicationAndNoDoubleCounting(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "str_dedupe_" + suffix

	// 1. Create test stream
	stream := &models.Stream{
		ID:        streamID,
		Name:      "stream_dedupe_" + suffix,
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := streamRepo.Create(ctx, stream); err != nil {
		t.Fatalf("failed to create stream: %v", err)
	}
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	// 2. Create test view
	viewID := "view_dedupe_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     "view_dedupe_" + suffix,
		StreamID: streamID,
		GroupBy:  "category",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_count"},
			{Function: "sum", Field: "amount", As: "total_amount"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := viewRepo.Create(ctx, view); err != nil {
		t.Fatalf("failed to create view: %v", err)
	}

	// In-memory view state
	vs := materializedview.NewViewState(view)

	event := &models.Event{
		ID:         "evt_duplicate_001",
		StreamID:   streamID,
		Payload:    json.RawMessage(`{"category":"tech","amount":150.0}`),
		IngestedAt: time.Now().UTC(),
	}

	// First pass: Preview and commit to DB
	row, eventsProc, applyFunc, _, err := vs.PreviewProcessEvent(event)
	if err != nil {
		t.Fatalf("preview failed: %v", err)
	}

	dedupe := models.ProcessedEvent{
		StreamID:  streamID,
		EventID:   event.ID,
		Partition: 0,
		Offset:    101,
		Status:    "processed",
	}
	updates := []models.ViewAggregateUpdate{
		{
			ViewID:          viewID,
			EventsProcessed: eventsProc,
			States:          []models.PersistedRowState{row},
		},
	}

	alreadyProcessed, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
	if err != nil {
		t.Fatalf("first apply failed: %v", err)
	}
	if alreadyProcessed {
		t.Fatalf("expected alreadyProcessed to be false on first delivery")
	}
	applyFunc() // commit in-memory

	// Verify DB state
	states, err := viewRepo.GetAggregateStates(ctx, viewID)
	if err != nil {
		t.Fatalf("failed to get aggregate states: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected 1 row, got %d", len(states))
	}
	if states[0].Accumulators["total_count"].Count != 1 || states[0].Accumulators["total_amount"].Sum != 150.0 {
		t.Fatalf("unexpected state after first event: %+v", states[0].Accumulators)
	}

	// 3. Second pass (REDELIVERY / CRASH SIMULATION):
	// The exact same event is redelivered with identical (stream_id, event_id).
	row2, eventsProc2, _, rollbackFunc2, err := vs.PreviewProcessEvent(event)
	if err != nil {
		t.Fatalf("second preview failed: %v", err)
	}
	updates2 := []models.ViewAggregateUpdate{
		{
			ViewID:          viewID,
			EventsProcessed: eventsProc2,
			States:          []models.PersistedRowState{row2},
		},
	}

	alreadyProcessed2, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates2)
	if err != nil {
		t.Fatalf("second apply returned error: %v", err)
	}
	if !alreadyProcessed2 {
		t.Fatalf("expected alreadyProcessed to be true on redelivery")
	}

	// Roll back preview state because event was already processed
	rollbackFunc2()

	// Verify that DB aggregate state was NOT updated again
	statesAfterRedelivery, err := viewRepo.GetAggregateStates(ctx, viewID)
	if err != nil {
		t.Fatalf("failed to get aggregate states after redelivery: %v", err)
	}
	if statesAfterRedelivery[0].Accumulators["total_count"].Count != 1 {
		t.Fatalf("CRITICAL: duplicate event caused count to be %d (expected 1)", statesAfterRedelivery[0].Accumulators["total_count"].Count)
	}
	if statesAfterRedelivery[0].Accumulators["total_amount"].Sum != 150.0 {
		t.Fatalf("CRITICAL: duplicate event caused sum to be %f (expected 150.0)", statesAfterRedelivery[0].Accumulators["total_amount"].Sum)
	}

	// Verify in-memory engine was also NOT double-counted
	rows := vs.GetRows()
	if len(rows) != 1 || rows[0]["total_count"].(int64) != 1 || rows[0]["total_amount"].(float64) != 150.0 {
		t.Fatalf("in-memory state corrupted: %+v", rows)
	}
}

func TestPoisonMessageResilience(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)

	poison := models.ProcessedEvent{
		StreamID:    "test_stream_poison",
		EventID:     "poison_p1_o999",
		Partition:   1,
		Offset:      999,
		Status:      "poison_malformed",
		ProcessedAt: time.Now().UTC(),
	}

	// Record poison message
	if err := viewRepo.RecordProcessedEvent(ctx, poison); err != nil {
		t.Fatalf("failed to record poison message: %v", err)
	}

	// Verify poison event is recorded in deduplication table
	exists, err := viewRepo.IsEventProcessed(ctx, poison.StreamID, poison.EventID)
	if err != nil {
		t.Fatalf("error checking poison event: %v", err)
	}
	if !exists {
		t.Fatalf("expected poison event to exist in processed_events table")
	}
}

func TestNoSilentFallbackWhenBrokerUnreachable(t *testing.T) {
	repo := repository.NewInMemoryStreamRepository()
	ingestSvc := ingest.NewIngestionService(repo)
	streamEngine := engine.NewEngine()
	streamSvc := services.NewStreamService(repo, ingestSvc, streamEngine)

	ctx := context.Background()
	stream := &models.Stream{
		ID:        "str_fail_broker",
		Name:      "stream_fail_broker",
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	_ = repo.Create(ctx, stream)

	// Attach producer pointing to invalid broker port
	badProducer, err := broker.NewProducer([]string{"127.0.0.1:19999"}, "invalid_topic", 200*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		streamSvc.SetBrokerProducer(badProducer)
		defer badProducer.Close()

		// Attempting ingestion MUST return an error and NOT silently succeed in memory
		_, ingestErr := streamSvc.IngestEvent(ctx, stream.ID, []byte(`{"value": 10}`))
		if ingestErr == nil {
			t.Fatalf("expected ingestion to fail when broker is unreachable, but it succeeded silently!")
		}
	}
}

func TestEndToEndRedpandaBrokerPublishAndConsume(t *testing.T) {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Check if Redpanda is reachable on localhost:9092
	conn, err := kafka.DialContext(ctx, "tcp", cfg.Broker.Brokers[0])
	if err != nil {
		t.Skipf("skipping end-to-end Redpanda test: broker unreachable at %v: %v", cfg.Broker.Brokers, err)
		return
	}
	_ = conn.Close()

	db, cleanup := setupTestDB(t)
	defer cleanup()

	testTopic := fmt.Sprintf("test.events.%d", time.Now().UnixNano())
	testGroupID := fmt.Sprintf("test-group-%d", time.Now().UnixNano())

	prod, err := broker.NewProducer(cfg.Broker.Brokers, testTopic, 5*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("failed to create test producer: %v", err)
	}
	defer prod.Close()

	eng := engine.NewEngine()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	worker, err := broker.NewConsumerGroupWorker(cfg.Broker.Brokers, testTopic, testGroupID, eng, viewRepo, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("failed to create consumer worker: %v", err)
	}
	worker.Start(context.Background())
	defer func() { _ = worker.Stop() }()

	streamID := fmt.Sprintf("str_e2e_%d", time.Now().UnixNano())
	_ = streamRepo.Create(ctx, &models.Stream{
		ID:        streamID,
		Name:      "stream_e2e_" + streamID,
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_e2e_" + streamID
	view := &models.View{
		ID:       viewID,
		Name:     "view_e2e_" + streamID,
		StreamID: streamID,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "val", As: "total_val"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	_ = viewRepo.Create(ctx, view)
	_, _ = eng.RegisterView(ctx, view, nil)

	// Publish 3 events through Redpanda
	for i := 1; i <= 3; i++ {
		evt := &models.Event{
			ID:         fmt.Sprintf("e2e_evt_%d", i),
			StreamID:   streamID,
			Payload:    json.RawMessage(fmt.Sprintf(`{"val": %d}`, i*10)),
			IngestedAt: time.Now().UTC(),
		}
		if err := prod.Publish(ctx, evt); err != nil {
			t.Fatalf("failed to publish event %d: %v", i, err)
		}
	}

	// Wait up to 5 seconds for consumer group to process and commit to PostgreSQL
	var finalCnt int64
	var finalSum float64
	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		states, err := viewRepo.GetAggregateStates(ctx, viewID)
		if err == nil && len(states) > 0 {
			finalCnt = states[0].Accumulators["cnt"].Count
			finalSum = states[0].Accumulators["total_val"].Sum
			if finalCnt == 3 {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	if finalCnt != 3 {
		t.Fatalf("expected count 3, got %d (sum: %f)", finalCnt, finalSum)
	}
	if finalSum != 60.0 {
		t.Fatalf("expected sum 60.0, got %f", finalSum)
	}
}
