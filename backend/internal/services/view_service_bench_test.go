package services_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

func setupBenchViewService(numRows int) (*services.ViewService, string) {
	ctx := context.Background()
	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(ctx, &models.Stream{ID: "bench_stream", Name: "bench_stream"})

	eng := engine.NewEngine()
	viewID := "view_bench_svc"
	view := &models.View{
		ID:       viewID,
		Name:     "bench_view",
		StreamID: "bench_stream",
		GroupBy:  "region",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "val", As: "total_val"},
			{Function: "avg", Field: "val", As: "avg_val"},
			{Function: "min", Field: "val", As: "min_val"},
			{Function: "max", Field: "val", As: "max_val"},
		},
		Status: "active",
	}

	state, _ := eng.RegisterView(ctx, view, nil)
	for i := 0; i < numRows; i++ {
		region := fmt.Sprintf("region_%04d", i)
		_ = state.ProcessEvent(&models.Event{
			ID:       fmt.Sprintf("evt_%d", i),
			StreamID: "bench_stream",
			Payload:  []byte(fmt.Sprintf(`{"region":"%s","val":%.2f}`, region, float64(i*5))),
		})
	}

	viewSvc := services.NewViewService(eng, streamRepo, nil)
	return viewSvc, viewID
}

// BenchmarkGetViewData_10Rows measures in-memory GetViewData for 10 rows.
func BenchmarkGetViewData_10Rows(b *testing.B) {
	svc, viewID := setupBenchViewService(10)
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = svc.GetViewData(ctx, viewID)
	}
}

// BenchmarkGetViewData_100Rows measures in-memory GetViewData for 100 rows.
func BenchmarkGetViewData_100Rows(b *testing.B) {
	svc, viewID := setupBenchViewService(100)
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = svc.GetViewData(ctx, viewID)
	}
}

// BenchmarkGetViewData_1000Rows measures in-memory GetViewData for 1,000 rows.
func BenchmarkGetViewData_1000Rows(b *testing.B) {
	svc, viewID := setupBenchViewService(1000)
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = svc.GetViewData(ctx, viewID)
	}
}

// BenchmarkGetViewData_Concurrent measures concurrent GetViewData calls across 100 rows.
func BenchmarkGetViewData_Concurrent(b *testing.B) {
	svc, viewID := setupBenchViewService(100)

	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		ctx := context.Background()
		for pb.Next() {
			_, _ = svc.GetViewData(ctx, viewID)
		}
	})
}

// BenchmarkGetFilteredViewData_PointLookup measures O(1) point lookup on group_key from 1,000 rows.
func BenchmarkGetFilteredViewData_PointLookup(b *testing.B) {
	svc, viewID := setupBenchViewService(1000)
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = svc.GetFilteredViewData(ctx, viewID, "region", "region_0500", nil, 1)
	}
}

// BenchmarkGetFilteredViewData_ProjectedColumns measures pushdown projection with limit 10 from 1,000 rows.
func BenchmarkGetFilteredViewData_ProjectedColumns(b *testing.B) {
	svc, viewID := setupBenchViewService(1000)
	ctx := context.Background()
	cols := []string{"region", "total_val"}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = svc.GetFilteredViewData(ctx, viewID, "", "", cols, 10)
	}
}

