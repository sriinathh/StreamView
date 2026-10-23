package tests

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/storage"
)

func TestPostgresPersistenceAndEngineRecovery(t *testing.T) {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// 1. Verify PostgreSQL connection
	pgDB, err := storage.NewPostgresDB(ctx, cfg.Database, log)
	if err != nil {
		t.Skipf("Skipping real PostgreSQL test: database unreachable (%v)", err)
		return
	}
	defer pgDB.Close()

	if err := storage.RunMigrations(ctx, pgDB.DB, log); err != nil {
		t.Fatalf("Failed to run migrations: %v", err)
	}

	streamRepo := repository.NewPostgresStreamRepository(pgDB.DB)
	viewRepo := repository.NewPostgresViewRepository(pgDB.DB)

	testStreamID := "test_strm_recovery"
	_ = streamRepo.Delete(ctx, testStreamID)

	// 2. Create stream in PostgreSQL
	stream := &models.Stream{
		ID:          testStreamID,
		Name:        "integration_recovery_stream",
		Description: "Stream for recovery verification",
		Source:      "test-source",
		Fields: []models.StreamField{
			{Name: "account_id", Type: "string", Required: true},
			{Name: "amount", Type: "float", Required: true},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err := streamRepo.Create(ctx, stream); err != nil {
		t.Fatalf("Failed to create stream in PostgreSQL: %v", err)
	}

	// 3. Verify duplicate name constraint
	if err := streamRepo.Create(ctx, stream); err == nil {
		t.Errorf("Expected duplicate stream creation error, got nil")
	}

	// 4. Retrieve stream from PostgreSQL
	retrievedStream, err := streamRepo.GetByID(ctx, testStreamID)
	if err != nil {
		t.Fatalf("Failed to retrieve stream from PostgreSQL: %v", err)
	}
	if retrievedStream.Name != stream.Name {
		t.Errorf("Expected stream name %s, got %s", stream.Name, retrievedStream.Name)
	}

	// 5. Create View definition
	testViewID := "test_view_recovery"
	_ = viewRepo.Delete(ctx, testViewID)

	view := &models.View{
		ID:          testViewID,
		Name:        "integration_recovery_view",
		Description: "View for aggregate state recovery",
		StreamID:    testStreamID,
		GroupBy:     "account_id",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "tx_count"},
			{Function: "sum", Field: "amount", As: "total_amount"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
		},
		Status:    "active",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err := viewRepo.Create(ctx, view); err != nil {
		t.Fatalf("Failed to persist view in PostgreSQL: %v", err)
	}

	// 6. Simulate Engine processing 3 events
	eng1 := engine.NewEngine()
	vs1, err := eng1.RegisterView(ctx, view, nil)
	if err != nil {
		t.Fatalf("Failed to register view in engine 1: %v", err)
	}

	_ = vs1.ProcessEvent(&models.Event{
		ID:       "e1",
		StreamID: testStreamID,
		Payload:  []byte(`{"account_id":"acc_1","amount":100.0}`),
	})
	_ = vs1.ProcessEvent(&models.Event{
		ID:       "e2",
		StreamID: testStreamID,
		Payload:  []byte(`{"account_id":"acc_1","amount":200.0}`),
	})
	_ = vs1.ProcessEvent(&models.Event{
		ID:       "e3",
		StreamID: testStreamID,
		Payload:  []byte(`{"account_id":"acc_1","amount":600.0}`),
	})

	// 7. Persist accumulator states to PostgreSQL
	states := vs1.ExportAccumulatorStates()
	if err := viewRepo.SaveAggregateStates(ctx, testViewID, states); err != nil {
		t.Fatalf("Failed to save aggregate states to PostgreSQL: %v", err)
	}

	// 8. CRASH SIMULATION: Discard eng1 completely.
	// Create eng2 from scratch and recover state from PostgreSQL
	eng2 := engine.NewEngine()
	restoredStates, err := viewRepo.GetAggregateStates(ctx, testViewID)
	if err != nil {
		t.Fatalf("Failed to load aggregate states from PostgreSQL: %v", err)
	}

	vs2, err := eng2.RegisterRestoredView(ctx, view, restoredStates)
	if err != nil {
		t.Fatalf("Failed to register restored view in engine 2: %v", err)
	}

	// 9. Verify aggregate calculations match exactly
	rows := vs2.GetRows()
	if len(rows) != 1 {
		t.Fatalf("Expected 1 restored aggregate row, got %d", len(rows))
	}

	row := rows[0]
	if row["account_id"] != "acc_1" {
		t.Errorf("Expected account_id 'acc_1', got %v", row["account_id"])
	}
	if row["tx_count"].(int64) != 3 {
		t.Errorf("Expected count 3, got %v", row["tx_count"])
	}
	if row["total_amount"].(float64) != 900.0 {
		t.Errorf("Expected sum 900.0, got %v", row["total_amount"])
	}
	if row["avg_amount"].(float64) != 300.0 {
		t.Errorf("Expected avg 300.0, got %v", row["avg_amount"])
	}
	if row["min_amount"].(float64) != 100.0 {
		t.Errorf("Expected min 100.0, got %v", row["min_amount"])
	}
	if row["max_amount"].(float64) != 600.0 {
		t.Errorf("Expected max 600.0, got %v", row["max_amount"])
	}

	// 10. Verify Redis Caching & Invalidation
	redisClient, err := cache.NewRedisClient(ctx, cfg.Redis, log)
	if err == nil && redisClient.IsAvailable() {
		defer redisClient.Close()

		cacheKey := "test:streamview:key"
		redisClient.Set(ctx, cacheKey, map[string]string{"state": "valid"}, 10*time.Second)

		var cachedMap map[string]string
		if !redisClient.Get(ctx, cacheKey, &cachedMap) || cachedMap["state"] != "valid" {
			t.Errorf("Redis Get failed to return stored value")
		}

		redisClient.Del(ctx, cacheKey)
		if redisClient.Get(ctx, cacheKey, &cachedMap) {
			t.Errorf("Expected cache miss after deletion, but got hit")
		}
	}

	// Clean up integration test records
	_ = viewRepo.Delete(ctx, testViewID)
	_ = streamRepo.Delete(ctx, testStreamID)
}
