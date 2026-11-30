package sqlparser_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
)

// BenchmarkSQLParse_SimpleSelect measures parsing a simple SELECT * query.
func BenchmarkSQLParse_SimpleSelect(b *testing.B) {
	query := "SELECT * FROM sales_view"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

// BenchmarkSQLParse_FilteredSelect measures parsing a SELECT query with a WHERE clause.
func BenchmarkSQLParse_FilteredSelect(b *testing.B) {
	query := "SELECT category, total_amount FROM sales_view WHERE category = 'electronics' LIMIT 50"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

// BenchmarkSQLParse_CreateViewLifetime measures parsing a lifetime CREATE MATERIALIZED VIEW statement.
func BenchmarkSQLParse_CreateViewLifetime(b *testing.B) {
	query := "CREATE MATERIALIZED VIEW sales_summary AS SELECT category, sum(price) AS revenue, count(*) AS sales_count, min(price) AS min_price, max(price) AS max_price, avg(price) AS avg_price FROM orders GROUP BY category"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

// BenchmarkSQLParse_CreateViewWindowed measures parsing a windowed CREATE MATERIALIZED VIEW statement.
func BenchmarkSQLParse_CreateViewWindowed(b *testing.B) {
	query := "CREATE MATERIALIZED VIEW hourly_sales AS SELECT category, sum(price) AS revenue, count(*) AS orders_count FROM orders GROUP BY category TUMBLING WINDOW 1 HOUR"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

// BenchmarkSQLParse_InvalidSQL measures rejection latency and allocations for malformed SQL.
func BenchmarkSQLParse_InvalidSQL(b *testing.B) {
	query := "SELECT FROM WHERE INVALID SYNTAX !!!"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

// setupBenchCompiler creates an in-memory compiler environment with pre-populated view data.
func setupBenchCompiler(numRows int) (*sqlparser.Compiler, *models.View, func()) {
	ctx := context.Background()
	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(ctx, &models.Stream{
		ID:   "stream_orders",
		Name: "orders",
	})

	eng := engine.NewEngine()
	view := &models.View{
		ID:       "view_orders_bench",
		Name:     "orders_view",
		StreamID: "stream_orders",
		GroupBy:  "category",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_orders"},
			{Function: "sum", Field: "amount", As: "total_revenue"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
		},
		Status: "active",
	}

	state, _ := eng.RegisterView(ctx, view, nil)

	// Pre-populate state with numRows distinct categories
	for i := 0; i < numRows; i++ {
		cat := fmt.Sprintf("cat_%04d", i)
		_ = state.ProcessEvent(&models.Event{
			ID:       fmt.Sprintf("evt_%d", i),
			StreamID: "stream_orders",
			Payload:  []byte(fmt.Sprintf(`{"category":"%s","amount":%.2f}`, cat, float64(i*10))),
		})
	}

	viewSvc := services.NewViewService(eng, streamRepo, nil)
	compiler := sqlparser.NewCompiler(streamRepo, nil, viewSvc)

	cleanup := func() {}
	return compiler, view, cleanup
}

// BenchmarkSQLExec_SimpleSelect_Small measures executing SELECT * against 10 rows.
func BenchmarkSQLExec_SimpleSelect_Small(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(10)
	defer cleanup()
	ctx := context.Background()
	query := "SELECT * FROM orders_view"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}

// BenchmarkSQLExec_FilteredSelect_Small measures executing filtered SELECT against 10 rows.
func BenchmarkSQLExec_FilteredSelect_Small(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(10)
	defer cleanup()
	ctx := context.Background()
	query := "SELECT category, total_revenue FROM orders_view WHERE category = 'cat_0005'"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}

// BenchmarkSQLExec_SimpleSelect_Medium measures executing SELECT * against 100 rows.
func BenchmarkSQLExec_SimpleSelect_Medium(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(100)
	defer cleanup()
	ctx := context.Background()
	query := "SELECT * FROM orders_view"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}

// BenchmarkSQLExec_FilteredSelect_Medium measures executing filtered SELECT against 100 rows.
func BenchmarkSQLExec_FilteredSelect_Medium(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(100)
	defer cleanup()
	ctx := context.Background()
	query := "SELECT category, total_revenue, avg_amount FROM orders_view WHERE category = 'cat_0050'"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}

// BenchmarkSQLExec_FilteredSelect_Large measures executing filtered SELECT against 1,000 rows.
func BenchmarkSQLExec_FilteredSelect_Large(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(1000)
	defer cleanup()
	ctx := context.Background()
	query := "SELECT category, total_revenue FROM orders_view WHERE category = 'cat_0500'"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}

// BenchmarkSQLExec_ParallelConcurrentQueries measures concurrent execution under multi-goroutine load.
func BenchmarkSQLExec_ParallelConcurrentQueries(b *testing.B) {
	compiler, _, cleanup := setupBenchCompiler(100)
	defer cleanup()
	query := "SELECT category, total_revenue FROM orders_view WHERE category = 'cat_0025'"

	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		ctx := context.Background()
		for pb.Next() {
			_, _ = compiler.CompileAndExecute(ctx, query)
		}
	})
}
