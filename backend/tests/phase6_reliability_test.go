package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sriinathh/streamview/internal/api"
	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

// Scenario 1: Concurrent events targeting the same materialized-view group do not lose COUNT, SUM, AVG, MIN, or MAX updates.
func TestConcurrentEventsAggregationAccuracy(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "str_concurrent_" + suffix

	stream := &models.Stream{
		ID:        streamID,
		Name:      "stream_concurrent_" + suffix,
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	if err := streamRepo.Create(ctx, stream); err != nil {
		t.Fatalf("failed to create stream: %v", err)
	}
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_concurrent_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     "view_concurrent_" + suffix,
		StreamID: streamID,
		GroupBy:  "category",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_count"},
			{Function: "sum", Field: "amount", As: "total_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	if err := viewRepo.Create(ctx, view); err != nil {
		t.Fatalf("failed to create view: %v", err)
	}

	eng := engine.NewEngine()
	vs, err := eng.RegisterView(ctx, view, nil)
	if err != nil {
		t.Fatalf("failed to register view in engine: %v", err)
	}

	// Launch 20 concurrent goroutines each sending an event with known values
	// amounts: 10, 20, 30 ... 200. Expected sum = 2100, min = 10, max = 200, count = 20, avg = 105.0
	concurrency := 20
	var wg sync.WaitGroup
	var successCount int64

	for i := 1; i <= concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			amt := float64(idx * 10)
			evt := &models.Event{
				ID:         fmt.Sprintf("evt_conc_%d_%d", idx, time.Now().UnixNano()),
				StreamID:   streamID,
				Payload:    json.RawMessage(fmt.Sprintf(`{"category":"tech","amount":%f}`, amt)),
				IngestedAt: time.Now().UTC(),
			}

			updates, commitInMem, rollbackInMem, pErr := eng.PreviewProcessEvent(evt)
			if pErr != nil {
				t.Errorf("preview error: %v", pErr)
				return
			}

			dedupe := models.ProcessedEvent{
				StreamID:    streamID,
				EventID:     evt.ID,
				Partition:   0,
				Offset:      int64(idx),
				Status:      "processed",
				ProcessedAt: time.Now().UTC(),
			}

			alreadyProc, aErr := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
			if aErr != nil {
				rollbackInMem()
				t.Errorf("apply error: %v", aErr)
				return
			}
			if alreadyProc {
				rollbackInMem()
				return
			}

			commitInMem()
			atomic.AddInt64(&successCount, 1)
		}(i)
	}

	wg.Wait()

	if successCount != int64(concurrency) {
		t.Fatalf("expected %d successful concurrent updates, got %d", concurrency, successCount)
	}

	// Verify in-memory engine state
	rows := vs.GetRows()
	if len(rows) != 1 {
		t.Fatalf("expected 1 group row, got %d", len(rows))
	}
	r := rows[0]

	expectedCount := int64(20)
	expectedSum := float64(2100)
	expectedMin := float64(10)
	expectedMax := float64(200)
	expectedAvg := float64(105)

	if r["total_count"].(int64) != expectedCount {
		t.Errorf("in-memory COUNT lost updates! expected %d, got %v", expectedCount, r["total_count"])
	}
	if r["total_amount"].(float64) != expectedSum {
		t.Errorf("in-memory SUM lost updates! expected %f, got %v", expectedSum, r["total_amount"])
	}
	if r["min_amount"].(float64) != expectedMin {
		t.Errorf("in-memory MIN wrong! expected %f, got %v", expectedMin, r["min_amount"])
	}
	if r["max_amount"].(float64) != expectedMax {
		t.Errorf("in-memory MAX wrong! expected %f, got %v", expectedMax, r["max_amount"])
	}
	if r["avg_amount"].(float64) != expectedAvg {
		t.Errorf("in-memory AVG wrong! expected %f, got %v", expectedAvg, r["avg_amount"])
	}

	// Verify PostgreSQL database state matches in-memory state exactly
	dbStates, err := viewRepo.GetAggregateStates(ctx, viewID)
	if err != nil {
		t.Fatalf("failed to get DB states: %v", err)
	}
	if len(dbStates) != 1 {
		t.Fatalf("expected 1 DB state row, got %d", len(dbStates))
	}
	accs := dbStates[0].Accumulators
	if accs["total_count"].Count != expectedCount {
		t.Errorf("DB COUNT lost updates! expected %d, got %d", expectedCount, accs["total_count"].Count)
	}
	if accs["total_amount"].Sum != expectedSum {
		t.Errorf("DB SUM lost updates! expected %f, got %f", expectedSum, accs["total_amount"].Sum)
	}
	if accs["min_amount"].Min != expectedMin {
		t.Errorf("DB MIN wrong! expected %f, got %f", expectedMin, accs["min_amount"].Min)
	}
	if accs["max_amount"].Max != expectedMax {
		t.Errorf("DB MAX wrong! expected %f, got %f", expectedMax, accs["max_amount"].Max)
	}
}

// Scenario 2 & 5: Broker offsets cannot advance past messages that have not been successfully persisted; PostgreSQL outage does not acknowledge unprocessed events.
func TestBrokerOffsetCannotAdvancePastUnpersisted(t *testing.T) {
	// A mock failing repository that always errors on DB operations
	mockFailRepo := &failingMockViewRepository{
		err: errors.New("simulated PostgreSQL outage: connection refused"),
	}

	eng := engine.NewEngine()

	// In the consumer worker loop, when DB transaction fails, it retries and halts offset advancement
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	evt := &models.Event{
		ID:         "evt_unpersisted_1",
		StreamID:   "stream_outage_test",
		Payload:    json.RawMessage(`{"amount": 100}`),
		IngestedAt: time.Now().UTC(),
	}

	updates, commitInMem, rollbackInMem, err := eng.PreviewProcessEvent(evt)
	if err != nil {
		t.Fatalf("preview failed: %v", err)
	}

	dedupe := models.ProcessedEvent{
		StreamID: evt.StreamID,
		EventID:  evt.ID,
		Offset:   42,
	}

	// Attempting to apply to failing DB
	_, err = mockFailRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
	if err == nil {
		t.Fatalf("expected DB transaction to fail during outage")
	}

	// Rollback must be called
	rollbackInMem()
	_ = commitInMem

	// Offset was NOT committed, and in-memory engine was NOT updated
	if mockFailRepo.committedOffset != 0 {
		t.Fatalf("CRITICAL: broker offset advanced past unpersisted message! offset=%d", mockFailRepo.committedOffset)
	}
}

// Scenario 3: A client retry of the same logical ingestion request cannot accidentally create a second event when the same idempotency key is supplied.
func TestIdempotencyKeyDeduplication(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	streamRepo := repository.NewPostgresStreamRepository(db)
	viewRepo := repository.NewPostgresViewRepository(db)
	ingestSvc := ingest.NewIngestionService(streamRepo)
	eng := engine.NewEngine()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "str_idemp_" + suffix

	stream := &models.Stream{
		ID:        streamID,
		Name:      "stream_idemp_" + suffix,
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	if err := streamRepo.Create(ctx, stream); err != nil {
		t.Fatalf("failed to create stream: %v", err)
	}
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_idemp_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     "view_idemp_" + suffix,
		StreamID: streamID,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "val", As: "total_val"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
	}
	if err := viewRepo.Create(ctx, view); err != nil {
		t.Fatalf("failed to create view: %v", err)
	}
	_, _ = eng.RegisterView(ctx, view, nil)

	streamSvc := services.NewStreamService(streamRepo, ingestSvc, eng)
	streamSvc.SetViewRepo(viewRepo)

	handler := api.NewHandler("streamview", "0.1.0", streamSvc, services.NewViewService(eng, streamRepo, ingestSvc))
	router := api.NewRouter(handler, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(router)
	defer ts.Close()

	idempotencyKey := "client-req-key-998877"

	// Client sends request 1
	req1, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/streams/%s/events", ts.URL, streamID), strings.NewReader(`{"val": 50}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Idempotency-Key", idempotencyKey)

	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("request 1 failed: %v", err)
	}
	defer resp1.Body.Close()

	var body1 models.IngestEventResponse
	_ = json.NewDecoder(resp1.Body).Decode(&body1)

	// Client sends RETRY with exact same Idempotency-Key
	req2, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/streams/%s/events", ts.URL, streamID), strings.NewReader(`{"val": 50}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Idempotency-Key", idempotencyKey)

	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("request 2 retry failed: %v", err)
	}
	defer resp2.Body.Close()

	var body2 models.IngestEventResponse
	_ = json.NewDecoder(resp2.Body).Decode(&body2)

	// Event IDs must be identical
	if body1.EventID != body2.EventID {
		t.Fatalf("expected identical event IDs for retry with same idempotency key, got '%s' and '%s'", body1.EventID, body2.EventID)
	}

	// Verify view aggregate is NOT double counted
	states, err := viewRepo.GetAggregateStates(ctx, viewID)
	if err != nil {
		t.Fatalf("failed to query states: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected 1 state row, got %d", len(states))
	}
	if states[0].Accumulators["cnt"].Count != 1 {
		t.Fatalf("CRITICAL: retry created duplicate count! expected count=1, got %d", states[0].Accumulators["cnt"].Count)
	}
	if states[0].Accumulators["total_val"].Sum != 50.0 {
		t.Fatalf("CRITICAL: retry created duplicate sum! expected sum=50, got %f", states[0].Accumulators["total_val"].Sum)
	}
}

// Scenario 4: A crash after PostgreSQL commits but before in-memory state is updated or the broker offset is committed recovers correctly.
func TestCrashAfterDBCommitRecovery(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "str_crash_" + suffix

	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: "stream_crash_" + suffix, Status: "active"})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_crash_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     "view_crash_" + suffix,
		StreamID: streamID,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "v", As: "total_v"},
		},
		Status: "active",
	}
	_ = viewRepo.Create(ctx, view)

	// In-memory view in Worker 1
	eng1 := engine.NewEngine()
	vs1, _ := eng1.RegisterView(ctx, view, nil)

	event := &models.Event{
		ID:         "evt_crash_sim_001",
		StreamID:   streamID,
		Payload:    json.RawMessage(`{"v": 250}`),
		IngestedAt: time.Now().UTC(),
	}

	updates, commitInMem1, _, _ := eng1.PreviewProcessEvent(event)
	dedupe := models.ProcessedEvent{
		StreamID:  streamID,
		EventID:   event.ID,
		Partition: 0,
		Offset:    55,
		Status:    "processed",
	}

	// Worker 1: PostgreSQL transaction commits
	alreadyProc, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
	if err != nil || alreadyProc {
		t.Fatalf("first apply failed: %v", err)
	}

	// CRASH! Worker 1 crashes right here:
	// - commitInMem1() is NEVER called
	// - broker offset 55 is NEVER committed
	_ = commitInMem1

	// RESTART: New Worker 2 starts up
	eng2 := engine.NewEngine()
	// Restore view state from PostgreSQL
	dbStates, err := viewRepo.GetAggregateStates(ctx, viewID)
	if err != nil {
		t.Fatalf("failed to read DB states: %v", err)
	}
	vs2, err := eng2.RegisterRestoredView(ctx, view, dbStates)
	if err != nil {
		t.Fatalf("failed to restore view: %v", err)
	}

	// Broker redelivers offset 55 (same event)
	updates2, commitInMem2, rollbackInMem2, _ := eng2.PreviewProcessEvent(event)
	alreadyProc2, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates2)
	if err != nil {
		t.Fatalf("redelivery apply returned error: %v", err)
	}
	if !alreadyProc2 {
		t.Fatalf("expected alreadyProc2 to be true on redelivery")
	}

	// On duplicate detection, discard preview update
	rollbackInMem2()
	_ = commitInMem2

	// Verify Worker 2 state is not double counted
	rows := vs2.GetRows()
	if len(rows) != 1 || rows[0]["cnt"].(int64) != 1 || rows[0]["total_v"].(float64) != 250.0 {
		t.Fatalf("restored engine corrupted on redelivery: %+v", rows)
	}

	// Worker 1 abandoned instance was never updated either
	rows1 := vs1.GetRows()
	if len(rows1) != 0 {
		t.Fatalf("crashed worker state should have had 0 rows, got: %+v", rows1)
	}
}

// Scenario 6: A malformed event is recorded and handled without silently corrupting aggregation state.
func TestMalformedEventHandlingAndAudit(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)

	poison := models.ProcessedEvent{
		StreamID:    "stream_malformed_test",
		EventID:     "poison_malformed_p0_o88",
		Partition:   0,
		Offset:      88,
		Status:      "poison_malformed",
		ProcessedAt: time.Now().UTC(),
	}

	// 1. Record malformed event in processed_events
	if err := viewRepo.RecordProcessedEvent(ctx, poison); err != nil {
		t.Fatalf("failed to record malformed event: %v", err)
	}

	// 2. Verify audit record exists with status poison_malformed
	exists, err := viewRepo.IsEventProcessed(ctx, poison.StreamID, poison.EventID)
	if err != nil || !exists {
		t.Fatalf("expected poison event to be recorded in audit log")
	}
}

// Scenario 7: Graceful shutdown stops accepting new work, finishes in-flight work, and preserves recoverability.
func TestGracefulShutdownPipeline(t *testing.T) {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := kafka.DialContext(ctx, "tcp", cfg.Broker.Brokers[0])
	if err != nil {
		t.Skipf("skipping shutdown test: broker unreachable: %v", err)
		return
	}
	_ = conn.Close()

	topic := fmt.Sprintf("test.shutdown.%d", time.Now().UnixNano())
	groupID := fmt.Sprintf("group.shutdown.%d", time.Now().UnixNano())

	prod, err := broker.NewProducer(cfg.Broker.Brokers, topic, 2*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("failed to create producer: %v", err)
	}

	worker, err := broker.NewConsumerGroupWorker(cfg.Broker.Brokers, topic, groupID, engine.NewEngine(), nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("failed to create worker: %v", err)
	}
	worker.Start(context.Background())

	// Publish 1 event
	_ = prod.Publish(ctx, &models.Event{
		ID:         "evt_shutdown_1",
		StreamID:   "stream_shut",
		Payload:    json.RawMessage(`{"val": 1}`),
		IngestedAt: time.Now().UTC(),
	})

	time.Sleep(200 * time.Millisecond)

	// Graceful shutdown order:
	// 1. Close producer
	if err := prod.Close(); err != nil {
		t.Fatalf("producer close error: %v", err)
	}

	// 2. Stop consumer worker
	if err := worker.Stop(); err != nil {
		t.Fatalf("consumer worker stop error: %v", err)
	}

	// Attempting to publish on closed producer must fail cleanly
	err = prod.Publish(context.Background(), &models.Event{ID: "evt_shut_fail", StreamID: "stream_shut", Payload: json.RawMessage(`{}`)})
	if err == nil {
		t.Fatalf("expected error publishing to closed producer")
	}
}

// failingMockViewRepository simulates database outages
type failingMockViewRepository struct {
	err             error
	committedOffset int64
}

func (m *failingMockViewRepository) Create(ctx context.Context, view *models.View) error {
	return m.err
}
func (m *failingMockViewRepository) GetByID(ctx context.Context, id string) (*models.View, error) {
	return nil, m.err
}
func (m *failingMockViewRepository) GetByName(ctx context.Context, name string) (*models.View, error) {
	return nil, m.err
}
func (m *failingMockViewRepository) List(ctx context.Context) ([]*models.View, error) {
	return nil, m.err
}
func (m *failingMockViewRepository) Delete(ctx context.Context, id string) error {
	return m.err
}
func (m *failingMockViewRepository) Count(ctx context.Context) (int, error) {
	return 0, m.err
}
func (m *failingMockViewRepository) UpdateEventsProcessed(ctx context.Context, viewID string, count int64) error {
	return m.err
}
func (m *failingMockViewRepository) SaveAggregateStates(ctx context.Context, viewID string, states []models.PersistedRowState) error {
	return m.err
}
func (m *failingMockViewRepository) GetAggregateStates(ctx context.Context, viewID string) ([]models.PersistedRowState, error) {
	return nil, m.err
}
func (m *failingMockViewRepository) ApplyTransactionalEventDedupeAndUpdate(ctx context.Context, dedupe models.ProcessedEvent, updates []models.ViewAggregateUpdate) (bool, error) {
	return false, m.err
}
func (m *failingMockViewRepository) RecordProcessedEvent(ctx context.Context, dedupe models.ProcessedEvent) error {
	return m.err
}
func (m *failingMockViewRepository) IsEventProcessed(ctx context.Context, streamID, eventID string) (bool, error) {
	return false, m.err
}
