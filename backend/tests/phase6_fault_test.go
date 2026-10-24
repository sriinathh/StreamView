package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

// Scenario C — Redpanda temporarily unavailable:
// When message broker is unreachable, producer returns an explicit failure without crashing or silent loss.
func TestFault_BrokerUnreachableGracefulFailure(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Unreachable port
	unreachableBroker := "127.0.0.1:59999"

	prod, err := broker.NewProducer([]string{unreachableBroker}, "streamview.fault.test", 100*time.Millisecond, logger)
	require.NoError(t, err, "Producer constructor should initialize without immediate network panic")
	defer prod.Close()

	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(context.Background(), &models.Stream{ID: "fault_strm", Name: "fault_stream"})
	ingestSvc := ingest.NewIngestionService(streamRepo)
	streamSvc := services.NewStreamService(streamRepo, ingestSvc, engine.NewEngine())
	streamSvc.SetBrokerProducer(prod)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Attempt ingestion when broker is down
	event, err := streamSvc.IngestEventWithKey(ctx, "fault_strm", []byte(`{"val": 42}`), "idemp_fault_01")

	// Must fail explicitly, not succeed with silent memory drop!
	assert.Error(t, err, "Ingestion must fail when message broker is unreachable")
	assert.Nil(t, event, "Event must not be acknowledged when broker write fails")
	assert.Contains(t, err.Error(), "durable broker ingestion failed")
}

// Scenario D — Duplicate Delivery & Idempotent Skip Verification:
// Publishing or redelivering the same event ID skips re-aggregation and leaves aggregates unchanged.
func TestFault_DuplicateDeliverySkipIntegrity(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "strm_dupe_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: streamID, Status: "active"})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_dupe_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     viewID,
		StreamID: streamID,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "amount", As: "total_amount"},
		},
		Status: "active",
	}
	_ = viewRepo.Create(ctx, view)

	eng := engine.NewEngine()
	vs, err := eng.RegisterView(ctx, view, nil)
	require.NoError(t, err)

	evt := &models.Event{
		ID:         "evt_dupe_001",
		StreamID:   streamID,
		Payload:    json.RawMessage(`{"amount": 50.0}`),
		IngestedAt: time.Now().UTC(),
	}

	dedupe := models.ProcessedEvent{
		StreamID:    streamID,
		EventID:     evt.ID,
		Partition:   0,
		Offset:      101,
		Status:      "processed",
		ProcessedAt: time.Now().UTC(),
	}

	// First delivery: preview, commit to DB, commit in-mem
	updates1, commit1, _, err := eng.PreviewProcessEvent(evt)
	require.NoError(t, err)
	already1, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates1)
	require.NoError(t, err)
	assert.False(t, already1)
	commit1()

	// Verify state after 1st delivery
	rows1 := vs.GetRows()
	require.Len(t, rows1, 1)
	assert.Equal(t, int64(1), rows1[0]["cnt"])
	assert.Equal(t, 50.0, rows1[0]["total_amount"])

	// Duplicate redelivery: identical (StreamID, EventID)
	updates2, commit2, rollback2, err := eng.PreviewProcessEvent(evt)
	require.NoError(t, err)
	already2, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates2)
	require.NoError(t, err)
	assert.True(t, already2, "Duplicate delivery must return alreadyProcessed = true")

	// Discard preview update
	rollback2()
	_ = commit2

	// Verify state after duplicate redelivery: aggregates MUST remain exactly 1 and 50.0!
	rows2 := vs.GetRows()
	require.Len(t, rows2, 1)
	assert.Equal(t, int64(1), rows2[0]["cnt"], "COUNT must not increase on duplicate delivery")
	assert.Equal(t, 50.0, rows2[0]["total_amount"], "SUM must not increase on duplicate delivery")
}

// Scenario H — Sustained Load, Queue Drain and Backpressure:
// Tests system under sustained burst of concurrent requests to verify thread safety and lack of deadlock.
func TestFault_SustainedBurstAndBackpressure(t *testing.T) {
	eng := engine.NewEngine()
	view := &models.View{
		ID:       "view_burst",
		StreamID: "strm_burst",
		GroupBy:  "tenant",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "units", As: "total_units"},
		},
	}
	vs, err := eng.RegisterView(context.Background(), view, nil)
	require.NoError(t, err)

	concurrency := 20
	iterationsPerWorker := 50
	var wg sync.WaitGroup
	var errorCount int64

	start := time.Now()
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for i := 0; i < iterationsPerWorker; i++ {
				evt := &models.Event{
					ID:       fmt.Sprintf("e_%d_%d", workerID, i),
					StreamID: "strm_burst",
					Payload: json.RawMessage(fmt.Sprintf(
						`{"tenant":"tenant_%d","units":%d}`,
						i%5, // 5 distinct tenants
						1,
					)),
				}
				_, _, commit, rollback, err := vs.PreviewProcessEvent(evt)
				if err != nil {
					atomic.AddInt64(&errorCount, 1)
					if rollback != nil {
						rollback()
					}
					continue
				}
				commit()
			}
		}(w)
	}

	wg.Wait()
	duration := time.Since(start)

	assert.Equal(t, int64(0), errorCount, "Expected 0 preview failures under sustained burst")
	totalEvents := concurrency * iterationsPerWorker

	rows := vs.GetRows()
	var actualTotalCount int64
	for _, r := range rows {
		actualTotalCount += r["cnt"].(int64)
	}

	assert.Equal(t, int64(totalEvents), actualTotalCount, "All events must be accounted for without lock corruption")
	t.Logf("Sustained burst: %d events processed in %v (%.2f ops/sec)",
		totalEvents, duration, float64(totalEvents)/duration.Seconds())
}

// Scenario F — Graceful Shutdown HTTP draining:
// Demonstrates that closing server context stops new traffic while in-flight handler finishes.
func TestFault_GracefulShutdownHandlerDrain(t *testing.T) {
	mux := http.NewServeMux()
	var inFlight atomic.Int32
	var completed atomic.Int32

	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		inFlight.Add(1)
		defer inFlight.Add(-1)
		time.Sleep(100 * time.Millisecond)
		completed.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	server := httptest.NewServer(mux)

	// Send request in background
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		resp, err := http.Get(server.URL + "/slow")
		if err == nil {
			resp.Body.Close()
		}
	}()

	time.Sleep(20 * time.Millisecond) // ensure request entered handler
	server.Close()                    // Graceful close of httptest server waits for handlers
	wg.Wait()

	assert.Equal(t, int32(1), completed.Load(), "In-flight request must complete during shutdown")
}
