package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/storage"
)

func setupBenchDB(b *testing.B) (*sql.DB, *repository.PostgresViewRepository, string, func()) {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pg, err := storage.NewPostgresDB(ctx, cfg.Database, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		b.Skipf("skipping benchmark: PostgreSQL not reachable: %v", err)
		return nil, nil, "", func() {}
	}

	_ = storage.RunMigrations(ctx, pg.DB, slog.New(slog.NewTextHandler(io.Discard, nil)))
	viewRepo := repository.NewPostgresViewRepository(pg.DB)
	streamRepo := repository.NewPostgresStreamRepository(pg.DB)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	streamID := "bench_strm_" + suffix
	_ = streamRepo.Create(ctx, &models.Stream{ID: streamID, Name: streamID, Status: "active"})

	viewID := "bench_view_" + suffix
	view := &models.View{
		ID:       viewID,
		Name:     "view_" + suffix,
		StreamID: streamID,
		GroupBy:  "category",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "amount", As: "tot"},
		},
		Status: "active",
	}
	_ = viewRepo.Create(ctx, view)

	// Seed 50 aggregate rows
	states := make([]models.PersistedRowState, 50)
	for i := 0; i < 50; i++ {
		states[i] = models.PersistedRowState{
			GroupKey: fmt.Sprintf("cat_%04d", i),
			GroupVal: fmt.Sprintf("cat_%04d", i),
			Accumulators: map[string]models.AccumulatorSnapshot{
				"cnt": {Count: int64(i + 1), HasVal: true},
				"tot": {Count: int64(i + 1), Sum: float64((i + 1) * 25), HasVal: true},
			},
		}
	}
	_ = viewRepo.SaveAggregateStates(ctx, viewID, states)

	cleanup := func() {
		_ = viewRepo.Delete(context.Background(), viewID)
		_ = streamRepo.Delete(context.Background(), streamID)
		_ = pg.Close()
	}

	return pg.DB, viewRepo, viewID, cleanup
}

// BenchmarkPostgres_GetByID measures single view lookup by primary key ID.
func BenchmarkPostgres_GetByID(b *testing.B) {
	_, viewRepo, viewID, cleanup := setupBenchDB(b)
	defer cleanup()
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = viewRepo.GetByID(ctx, viewID)
	}
}

// BenchmarkPostgres_GetByName measures view lookup by UNIQUE name index.
func BenchmarkPostgres_GetByName(b *testing.B) {
	_, viewRepo, viewID, cleanup := setupBenchDB(b)
	defer cleanup()
	ctx := context.Background()
	view, _ := viewRepo.GetByID(ctx, viewID)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = viewRepo.GetByName(ctx, view.Name)
	}
}

// BenchmarkPostgres_GetAggregateStates measures retrieval of all 50 aggregate rows.
func BenchmarkPostgres_GetAggregateStates(b *testing.B) {
	_, viewRepo, viewID, cleanup := setupBenchDB(b)
	defer cleanup()
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = viewRepo.GetAggregateStates(ctx, viewID)
	}
}
