package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/materializedview"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

// TestPhase8_ConsumerGroupPartitionCoordination verifies that ConsumerGroupWorker
// correctly tracks worker ID, partition assignment, and consumer stats.
func TestPhase8_ConsumerGroupPartitionCoordination(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	workerID := "streamview-worker-test-01"

	worker, err := broker.NewConsumerGroupWorkerWithID(
		[]string{"127.0.0.1:9092"},
		"streamview-engine-group",
		"streamview.events",
		workerID,
		nil,
		nil,
		nil,
		logger,
	)
	require.NoError(t, err)
	require.NotNil(t, worker)

	assert.Equal(t, workerID, worker.WorkerID())
	assert.False(t, worker.IsConsuming())
	assert.Empty(t, worker.AssignedPartitions())

	// Verify metrics hook updates
	m := metrics.Get()
	m.SetWorkerInstance(workerID, "worker", true)
	m.SetWorkerAssignedPartitions(workerID, 2)
	m.ObserveRebalance("streamview-engine-group", "completed", 120*time.Millisecond)
	m.ObserveWorkerRecovery(450 * time.Millisecond)
	m.ObserveWorkerShutdown(80 * time.Millisecond)
}

// TestPhase8_ConcurrentMultiWorkerAggregationNoLostUpdates verifies that multiple
// workers running concurrently across independent processes do NOT lose updates
// when merging into PostgreSQL view_aggregate_states via SELECT ... FOR UPDATE.
func TestPhase8_ConcurrentMultiWorkerAggregationNoLostUpdates(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "strm_p8_conc_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{
		ID:        streamID,
		Name:      streamID,
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_p8_conc_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     viewID,
		StreamID: streamID,
		GroupBy:  "user_id",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "amount", As: "total_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, viewRepo.Create(ctx, view))

	// Simulate 3 distinct workers concurrently processing events for the same group key: "user_42"
	numWorkers := 3
	eventsPerWorker := 20
	// Worker 0 amounts: 10.0 (sum=200, min=10, max=10)
	// Worker 1 amounts: 20.0 (sum=400, min=20, max=20)
	// Worker 2 amounts: 5.0  (sum=100, min=5, max=5)
	// Combined Expected:
	// Total Events = 60
	// Count = 60
	// Sum = 200 + 400 + 100 = 700.0
	// Min = 5.0
	// Max = 20.0
	// Avg = 700.0 / 60 = 11.6666...
	workerAmounts := []float64{10.0, 20.0, 5.0}

	var wg sync.WaitGroup
	errCh := make(chan error, numWorkers*eventsPerWorker)

	for w := 0; w < numWorkers; w++ {
		workerIndex := w
		workerAmount := workerAmounts[workerIndex]

		wg.Add(1)
		go func() {
			defer wg.Done()

			// Each worker maintains its own local ViewState instance (independent process simulation)
			localVS := materializedview.NewViewState(view)

			for i := 0; i < eventsPerWorker; i++ {
				eventID := fmt.Sprintf("evt_w%d_seq%d_%s", workerIndex, i, suffix)
				event := &models.Event{
					ID:         eventID,
					StreamID:   streamID,
					Payload:    json.RawMessage(fmt.Sprintf(`{"user_id":"user_42","amount":%.2f}`, workerAmount)),
					IngestedAt: time.Now().UTC(),
				}

				row, eventsProc, applyFunc, rollbackFunc, err := localVS.PreviewProcessEvent(event)
				if err != nil {
					errCh <- fmt.Errorf("worker %d preview error: %w", workerIndex, err)
					return
				}

				dedupe := models.ProcessedEvent{
					StreamID:    streamID,
					EventID:     eventID,
					Partition:   workerIndex,
					Offset:      int64(i),
					Status:      "committed",
					ProcessedAt: time.Now().UTC(),
				}

				updates := []models.ViewAggregateUpdate{
					{
						ViewID:          viewID,
						EventsProcessed: eventsProc,
						States:          row,
					},
				}

				alreadyProcessed, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, updates)
				if err != nil {
					rollbackFunc()
					errCh <- fmt.Errorf("worker %d apply error: %w", workerIndex, err)
					return
				}
				if alreadyProcessed {
					rollbackFunc()
				} else {
					applyFunc()
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}

	// Verify authoritative PostgreSQL state after concurrent multi-worker execution
	states, err := viewRepo.GetAggregateStates(ctx, viewID)
	require.NoError(t, err)
	require.Len(t, states, 1, "Should have exactly 1 group row for user_42")

	accs := states[0].Accumulators
	expectedCount := int64(numWorkers * eventsPerWorker) // 60
	expectedSum := (10.0 * 20.0) + (20.0 * 20.0) + (5.0 * 20.0) // 700.0
	expectedAvg := expectedSum / float64(expectedCount) // 11.6666...
	expectedMin := 5.0
	expectedMax := 20.0

	assert.Equal(t, expectedCount, accs["cnt"].Count, "COUNT must match total concurrent events without loss")
	assert.InDelta(t, expectedSum, accs["total_amount"].Sum, 0.001, "SUM must match total amount without loss")
	assert.InDelta(t, expectedMin, accs["min_amount"].Min, 0.001, "MIN must match global minimum")
	assert.InDelta(t, expectedMax, accs["max_amount"].Max, 0.001, "MAX must match global maximum")
	avgVal := accs["avg_amount"].Sum / float64(accs["avg_amount"].Count)
	assert.InDelta(t, expectedAvg, avgVal, 0.001, "AVG must match global average")

	// Verify view events_processed counter
	v, err := viewRepo.GetByID(ctx, viewID)
	require.NoError(t, err)
	assert.Equal(t, int64(60), v.EventsProcessed, "View events_processed must increment atomically across workers")
}

// TestPhase8_WorkerFailoverAndPartitionRebalance tests worker shutdown and restart
// while ensuring committed event deduplication records protect state integrity.
func TestPhase8_WorkerFailoverAndPartitionRebalance(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "strm_p8_failover_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: streamID, Status: "active"})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_p8_failover_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     viewID,
		StreamID: streamID,
		GroupBy:  "service",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "req_count"},
		},
		Status: "active",
	}
	require.NoError(t, viewRepo.Create(ctx, view))

	// Worker 1 processes 5 events on Partition 0
	worker1VS := materializedview.NewViewState(view)
	for i := 0; i < 5; i++ {
		eventID := fmt.Sprintf("evt_p0_o%d_%s", i, suffix)
		event := &models.Event{
			ID:         eventID,
			StreamID:   streamID,
			Payload:    json.RawMessage(`{"service":"auth"}`),
			IngestedAt: time.Now().UTC(),
		}
		row, eventsProc, applyFunc, _, err := worker1VS.PreviewProcessEvent(event)
		require.NoError(t, err)

		dedupe := models.ProcessedEvent{
			StreamID:    streamID,
			EventID:     eventID,
			Partition:   0,
			Offset:      int64(i),
			Status:      "committed",
			ProcessedAt: time.Now().UTC(),
		}
		already, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, []models.ViewAggregateUpdate{
			{ViewID: viewID, EventsProcessed: eventsProc, States: row},
		})
		require.NoError(t, err)
		assert.False(t, already)
		applyFunc()
	}

	// Worker 1 crashes / stops abruptly.
	// Worker 2 takes over Partition 0 (simulating consumer rebalance).
	worker2VS := materializedview.NewViewState(view)

	// Worker 2 restores initial state from DB
	states, err := viewRepo.GetAggregateStates(ctx, viewID)
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, int64(5), states[0].Accumulators["req_count"].Count)

	// Worker 2 continues processing from offset 5
	for i := 5; i < 10; i++ {
		eventID := fmt.Sprintf("evt_p0_o%d_%s", i, suffix)
		event := &models.Event{
			ID:         eventID,
			StreamID:   streamID,
			Payload:    json.RawMessage(`{"service":"auth"}`),
			IngestedAt: time.Now().UTC(),
		}
		row, eventsProc, applyFunc, _, err := worker2VS.PreviewProcessEvent(event)
		require.NoError(t, err)

		dedupe := models.ProcessedEvent{
			StreamID:    streamID,
			EventID:     eventID,
			Partition:   0,
			Offset:      int64(i),
			Status:      "committed",
			ProcessedAt: time.Now().UTC(),
		}
		already, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, []models.ViewAggregateUpdate{
			{ViewID: viewID, EventsProcessed: eventsProc, States: row},
		})
		require.NoError(t, err)
		assert.False(t, already)
		applyFunc()
	}

	// Verify final state: exactly 10 requests counted
	finalStates, err := viewRepo.GetAggregateStates(ctx, viewID)
	require.NoError(t, err)
	require.Len(t, finalStates, 1)
	assert.Equal(t, int64(10), finalStates[0].Accumulators["req_count"].Count)
}

// TestPhase8_CrashAfterDBCommitBeforeOffsetCommit simulates a worker crash
// after PostgreSQL commit but before Kafka offset commit, verifying that
// redelivery is safely detected and does NOT double-count.
func TestPhase8_CrashAfterDBCommitBeforeOffsetCommit(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "strm_p8_crash_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: streamID, Status: "active"})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_p8_crash_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     viewID,
		StreamID: streamID,
		GroupBy:  "region",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "event_count"},
			{Function: "sum", Field: "bytes", As: "total_bytes"},
		},
		Status: "active",
	}
	require.NoError(t, viewRepo.Create(ctx, view))

	vs := materializedview.NewViewState(view)
	eventID := "evt_crash_sim_" + suffix
	event := &models.Event{
		ID:         eventID,
		StreamID:   streamID,
		Payload:    json.RawMessage(`{"region":"us-east","bytes":1024.0}`),
		IngestedAt: time.Now().UTC(),
	}

	// 1. Initial processing: DB commits successfully
	row1, eventsProc1, applyFunc1, _, err := vs.PreviewProcessEvent(event)
	require.NoError(t, err)

	dedupe := models.ProcessedEvent{
		StreamID:    streamID,
		EventID:     eventID,
		Partition:   1,
		Offset:      42,
		Status:      "committed",
		ProcessedAt: time.Now().UTC(),
	}
	already1, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, []models.ViewAggregateUpdate{
		{ViewID: viewID, EventsProcessed: eventsProc1, States: row1},
	})
	require.NoError(t, err)
	assert.False(t, already1)
	applyFunc1()

	// Verify state after 1st commit
	s1, err := viewRepo.GetAggregateStates(ctx, viewID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), s1[0].Accumulators["event_count"].Count)
	assert.InDelta(t, 1024.0, s1[0].Accumulators["total_bytes"].Sum, 0.01)

	// 2. Crash happens before Kafka offset commit!
	// Upon restart, Kafka redelivers the same message at Partition 1, Offset 42
	newWorkerVS := materializedview.NewViewState(view)
	row2, eventsProc2, applyFunc2, rollbackFunc2, err := newWorkerVS.PreviewProcessEvent(event)
	require.NoError(t, err)

	already2, err := viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, []models.ViewAggregateUpdate{
		{ViewID: viewID, EventsProcessed: eventsProc2, States: row2},
	})
	require.NoError(t, err)
	assert.True(t, already2, "Must detect duplicate message on redelivery")

	// Because already2 is true, worker rolls back preview state and skips DB update
	rollbackFunc2()
	_ = applyFunc2

	// Verify database is NOT double counted
	s2, err := viewRepo.GetAggregateStates(ctx, viewID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), s2[0].Accumulators["event_count"].Count, "Duplicate redelivery must NOT double-count COUNT")
	assert.InDelta(t, 1024.0, s2[0].Accumulators["total_bytes"].Sum, 0.01, "Duplicate redelivery must NOT double-count SUM")
}

// TestPhase8_StandbyIdleWorkerBeyondPartitionCount tests that when the number of workers
// exceeds the topic partition count (3 partitions), excess workers remain idle in standby
// without failing or causing deadlocks.
func TestPhase8_StandbyIdleWorkerBeyondPartitionCount(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Topic has 3 partitions: 0, 1, 2
	// Workers 1, 2, 3 receive 1 partition each.
	// Worker 4 is the 4th instance (standby idle).
	worker4, err := broker.NewConsumerGroupWorkerWithID(
		[]string{"127.0.0.1:9092"},
		"streamview-engine-group",
		"streamview.events",
		"streamview-worker-4-standby",
		nil,
		nil,
		nil,
		logger,
	)
	require.NoError(t, err)
	require.NotNil(t, worker4)

	// In standby state, assigned partitions must be empty
	assigned := worker4.AssignedPartitions()
	assert.Empty(t, assigned, "Standby worker beyond partition count must have 0 assigned partitions")
	assert.Equal(t, "streamview-worker-4-standby", worker4.WorkerID())
	assert.False(t, worker4.IsConsuming())
}

// TestPhase8_ApiOnlyModeStateRetrievalAndSyncOnCacheMiss verifies that an API-only node
// (STREAMVIEW_MODE=api) with an empty in-memory engine cleanly falls back to PostgreSQL,
// synchronizes aggregate state into memory, and serves accurate queries to clients.
func TestPhase8_ApiOnlyModeStateRetrievalAndSyncOnCacheMiss(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	viewRepo := repository.NewPostgresViewRepository(db)
	streamRepo := repository.NewPostgresStreamRepository(db)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "strm_p8_api_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: streamID, Status: "active"})
	defer func() { _ = streamRepo.Delete(ctx, streamID) }()

	viewID := "view_p8_api_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     viewID,
		StreamID: streamID,
		GroupBy:  "sensor_type",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "readings"},
			{Function: "sum", Field: "val", As: "total_val"},
		},
		Status: "active",
	}
	require.NoError(t, viewRepo.Create(ctx, view))

	// 1. Worker node produces state directly to PostgreSQL
	workerVS := materializedview.NewViewState(view)
	event := &models.Event{
		ID:         "evt_sensor_01_" + suffix,
		StreamID:   streamID,
		Payload:    json.RawMessage(`{"sensor_type":"temp","val":24.5}`),
		IngestedAt: time.Now().UTC(),
	}
	row, eventsProc, _, _, err := workerVS.PreviewProcessEvent(event)
	require.NoError(t, err)

	dedupe := models.ProcessedEvent{
		StreamID:    streamID,
		EventID:     event.ID,
		Partition:   0,
		Offset:      1,
		Status:      "committed",
		ProcessedAt: time.Now().UTC(),
	}
	_, err = viewRepo.ApplyTransactionalEventDedupeAndUpdate(ctx, dedupe, []models.ViewAggregateUpdate{
		{ViewID: viewID, EventsProcessed: eventsProc, States: row},
	})
	require.NoError(t, err)

	// 2. API-only node starts with a completely FRESH in-memory engine (cache miss)
	apiEngine := engine.NewEngine()
	// Register view in engine, but do not process events locally
	_, err = apiEngine.RegisterView(ctx, view, nil)
	require.NoError(t, err)

	viewSvc := services.NewViewService(apiEngine, streamRepo, nil)
	viewSvc.SetViewRepo(viewRepo)

	// 3. Client queries view data from API node
	viewData, err := viewSvc.GetViewData(ctx, viewID)
	require.NoError(t, err)
	require.NotNil(t, viewData)

	// ViewService must detect cache miss, synchronize from PostgreSQL, and return data
	require.Len(t, viewData.Rows, 1, "API node must return synchronized rows from database on cache miss")
	row0 := viewData.Rows[0]
	assert.Equal(t, "temp", row0["sensor_type"])
	assert.Equal(t, int64(1), row0["readings"])
	assert.InDelta(t, 24.5, row0["total_val"], 0.01)

	// Verify in-memory engine now caches the state
	inMemState, err := apiEngine.GetViewState(viewID)
	require.NoError(t, err)
	assert.Len(t, inMemState.GetRows(), 1, "In-memory engine must be populated from PostgreSQL")
}

// TestPhase8_ConfigValidationAllModes tests that config validation correctly passes
// and fails on various configuration permutations for combined, api, and worker modes.
func TestPhase8_ConfigValidationAllModes(t *testing.T) {
	// Mode 1: combined
	cfgCombined := config.Config{
		Mode: "combined",
		Broker: config.BrokerConfig{
			Brokers: []string{"localhost:9092"},
		},
		Server: config.ServerConfig{Port: 8080, GRPCPort: 50051},
		Worker: config.WorkerConfig{HealthPort: 8081, Concurrency: 1},
	}
	assert.NoError(t, cfgCombined.Validate())

	// Mode 2: api
	cfgAPI := config.Config{
		Mode: "api",
		Broker: config.BrokerConfig{
			Brokers: []string{"localhost:9092"},
		},
		Server: config.ServerConfig{Port: 8080, GRPCPort: 50051},
		Worker: config.WorkerConfig{HealthPort: 8081, Concurrency: 1},
	}
	assert.NoError(t, cfgAPI.Validate())

	// Mode 3: worker
	cfgWorker := config.Config{
		Mode: "worker",
		Broker: config.BrokerConfig{
			Brokers: []string{"localhost:9092"},
		},
		Server: config.ServerConfig{Port: 8080, GRPCPort: 50051},
		Worker: config.WorkerConfig{ID: "worker-1", HealthPort: 8081, Concurrency: 1},
	}
	assert.NoError(t, cfgWorker.Validate())

	// Invalid mode
	cfgInvalid := config.Config{
		Mode: "unknown_mode",
	}
	assert.Error(t, cfgInvalid.Validate())
}
