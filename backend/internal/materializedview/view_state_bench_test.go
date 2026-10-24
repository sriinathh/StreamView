package materializedview_test

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/materializedview"
	"github.com/sriinathh/streamview/internal/models"
)

func createTestView(aggregates []models.AggregateDefinition, groupBy string) *models.View {
	return &models.View{
		ID:         "bench_view",
		StreamID:   "bench_stream",
		Name:       "Benchmark View",
		GroupBy:    groupBy,
		Aggregates: aggregates,
	}
}

func makeEvent(streamID string, id string, category string, amount float64) *models.Event {
	payload, _ := json.Marshal(map[string]any{
		"category": category,
		"amount":   amount,
		"status":   "completed",
	})
	return &models.Event{
		ID:         id,
		StreamID:   streamID,
		Payload:    payload,
		IngestedAt: time.Now().UTC(),
	}
}

// BenchmarkCountAggregation benchmarks O(1) COUNT incremental updates.
func BenchmarkCountAggregation(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "count", Field: "*", As: "total_events"},
	}, "category")
	vs := materializedview.NewViewState(view)
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), fmt.Sprintf("cat_%d", i%10), float64(i))
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkSumAggregation benchmarks O(1) SUM incremental updates.
func BenchmarkSumAggregation(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "sum", Field: "amount", As: "total_amount"},
	}, "category")
	vs := materializedview.NewViewState(view)
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), fmt.Sprintf("cat_%d", i%10), float64(i))
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkAvgAggregation benchmarks O(1) AVG incremental updates (count and sum accumulators).
func BenchmarkAvgAggregation(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "avg", Field: "amount", As: "avg_amount"},
	}, "category")
	vs := materializedview.NewViewState(view)
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), fmt.Sprintf("cat_%d", i%10), float64(i))
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkMinMaxAggregation benchmarks O(1) MIN and MAX tracking updates.
func BenchmarkMinMaxAggregation(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "min", Field: "amount", As: "min_amount"},
		{Function: "max", Field: "amount", As: "max_amount"},
	}, "category")
	vs := materializedview.NewViewState(view)
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), fmt.Sprintf("cat_%d", i%10), float64(i))
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkCombinedAggregations benchmarks a realistic production view calculating COUNT, SUM, AVG, MIN, MAX together.
func BenchmarkCombinedAggregations(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "count", Field: "*", As: "cnt"},
		{Function: "sum", Field: "amount", As: "total"},
		{Function: "avg", Field: "amount", As: "average"},
		{Function: "min", Field: "amount", As: "minimum"},
		{Function: "max", Field: "amount", As: "maximum"},
	}, "category")
	vs := materializedview.NewViewState(view)
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), fmt.Sprintf("cat_%d", i%20), float64(i%500))
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkPreviewProcessEvent benchmarks the transactional preview mechanism with atomic rollback/commit.
func BenchmarkPreviewProcessEvent(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "count", Field: "*", As: "cnt"},
		{Function: "sum", Field: "amount", As: "total"},
	}, "category")
	vs := materializedview.NewViewState(view)
	event := makeEvent("bench_stream", "e_preview", "electronics", 99.5)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, commit, _, err := vs.PreviewProcessEvent(event)
		if err == nil && commit != nil {
			commit()
		}
	}
}

// BenchmarkGroupKeyLookup benchmarks high cardinality group-key lookup and dictionary management.
func BenchmarkGroupKeyLookup(b *testing.B) {
	view := createTestView([]models.AggregateDefinition{
		{Function: "count", Field: "*", As: "cnt"},
	}, "category")
	vs := materializedview.NewViewState(view)
	keys := make([]string, 10000)
	for i := 0; i < 10000; i++ {
		keys[i] = fmt.Sprintf("merchant_%d", i)
	}

	r := rand.New(rand.NewSource(42))
	events := make([]*models.Event, 1000)
	for i := 0; i < 1000; i++ {
		events[i] = makeEvent("bench_stream", fmt.Sprintf("e_%d", i), keys[r.Intn(len(keys))], 10.0)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vs.ProcessEvent(events[i%1000])
	}
}

// BenchmarkJSONPayloadUnmarshal benchmarks raw event payload parsing in the ingestion pipeline.
func BenchmarkJSONPayloadUnmarshal(b *testing.B) {
	raw := []byte(`{"category":"groceries","amount":42.75,"customer_id":"c_123","tags":["fresh","sale"],"active":true}`)
	var target map[string]any

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = json.Unmarshal(raw, &target)
	}
}
