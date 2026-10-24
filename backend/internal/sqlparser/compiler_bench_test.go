package sqlparser_test

import (
	"context"
	"testing"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
)

func BenchmarkSQLParseSelect(b *testing.B) {
	query := "SELECT category, count(*) AS total_orders, sum(amount) AS total_revenue FROM orders_view GROUP BY category"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

func BenchmarkSQLParseCreateView(b *testing.B) {
	query := "CREATE MATERIALIZED VIEW sales_summary AS SELECT category, sum(price) AS revenue, count(*) AS sales_count FROM orders GROUP BY category"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = sqlparser.ParseSQL(query)
	}
}

func BenchmarkSQLCompileAndExecuteSelect(b *testing.B) {
	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(context.Background(), &models.Stream{
		ID:   "stream_orders",
		Name: "orders",
	})
	viewSvc := services.NewViewService(nil, streamRepo, nil)
	compiler := sqlparser.NewCompiler(streamRepo, nil, viewSvc)

	query := "SELECT category, count(*) AS total_orders FROM orders_view GROUP BY category"
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = compiler.CompileAndExecute(ctx, query)
	}
}
