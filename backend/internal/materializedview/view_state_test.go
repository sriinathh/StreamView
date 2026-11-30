package materializedview

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

// Section 38: Required SQL Correctness Examples
// Event A: 12:00:01 UTC, region US-EAST, amount 100
// Event B: 12:00:04 UTC, region US-EAST, amount 200
// Event C: 12:00:10 UTC, region US-EAST, amount 300
// Event D: 12:00:08 UTC, region EU-WEST, amount 50
//
// 10-second tumbling windows under [start, end) semantics:
// Window [12:00:00, 12:00:10):
// - US-EAST: COUNT 2, SUM 300, AVG 150, MIN 100, MAX 200
// - EU-WEST: COUNT 1, SUM 50, AVG 50, MIN 50, MAX 50
//
// Window [12:00:10, 12:00:20):
// - US-EAST: COUNT 1, SUM 300, AVG 300, MIN 300, MAX 300
func TestTumblingWindowAggregation_Section38DeterministicDataset(t *testing.T) {
	windowDef := &models.WindowDefinition{
		Type:     models.WindowTypeTumbling,
		Duration: 10 * time.Second,
	}

	view := &models.View{
		ID:       "view_sales_tumbling",
		Name:     "hourly_sales",
		StreamID: "orders",
		GroupBy:  "region",
		Window:   windowDef,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "order_count"},
			{Function: "sum", Field: "amount", As: "total_amount"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
		},
	}

	state := NewViewState(view)

	tBase := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	events := []struct {
		name   string
		time   time.Time
		region string
		amount float64
	}{
		{"Event A", tBase.Add(1 * time.Second), "US-EAST", 100.0},
		{"Event B", tBase.Add(4 * time.Second), "US-EAST", 200.0},
		{"Event C", tBase.Add(10 * time.Second), "US-EAST", 300.0},
		{"Event D", tBase.Add(8 * time.Second), "EU-WEST", 50.0},
	}

	for _, e := range events {
		payloadBytes, _ := json.Marshal(map[string]interface{}{
			"region": e.region,
			"amount": e.amount,
		})
		event := &models.Event{
			ID:        e.name,
			StreamID:  "orders",
			Payload:   payloadBytes,
			EventTime: e.time,
		}

		// Verify PreviewProcessEvent produces matching persisted row states
		previewRows, _, commitFunc, _, err := state.PreviewProcessEvent(event)
		if err != nil {
			t.Fatalf("PreviewProcessEvent failed for %s: %v", e.name, err)
		}
		if len(previewRows) != 1 {
			t.Fatalf("Expected 1 preview row for tumbling window, got %d", len(previewRows))
		}

		// Apply commitFunc
		commitFunc()
	}

	rows := state.GetRows()
	if len(rows) != 3 {
		t.Fatalf("Expected 3 window rows, got %d: %+v", len(rows), rows)
	}

	// Verify Window [12:00:00, 12:00:10) US-EAST
	foundUSEastW1 := false
	foundEUWestW1 := false
	foundUSEastW2 := false

	w1Start := tBase.Format(time.RFC3339)
	w1End := tBase.Add(10 * time.Second).Format(time.RFC3339)
	w2Start := tBase.Add(10 * time.Second).Format(time.RFC3339)
	w2End := tBase.Add(20 * time.Second).Format(time.RFC3339)

	for _, r := range rows {
		region := r["region"].(string)
		start := r["window_start"].(string)
		end := r["window_end"].(string)

		if region == "US-EAST" && start == w1Start && end == w1End {
			foundUSEastW1 = true
			if r["order_count"] != int64(2) {
				t.Errorf("US-EAST W1 count expected 2, got %v", r["order_count"])
			}
			if r["total_amount"] != 300.0 {
				t.Errorf("US-EAST W1 sum expected 300, got %v", r["total_amount"])
			}
			if r["avg_amount"] != 150.0 {
				t.Errorf("US-EAST W1 avg expected 150, got %v", r["avg_amount"])
			}
			if r["min_amount"] != 100.0 {
				t.Errorf("US-EAST W1 min expected 100, got %v", r["min_amount"])
			}
			if r["max_amount"] != 200.0 {
				t.Errorf("US-EAST W1 max expected 200, got %v", r["max_amount"])
			}
		}

		if region == "EU-WEST" && start == w1Start && end == w1End {
			foundEUWestW1 = true
			if r["order_count"] != int64(1) {
				t.Errorf("EU-WEST W1 count expected 1, got %v", r["order_count"])
			}
			if r["total_amount"] != 50.0 {
				t.Errorf("EU-WEST W1 sum expected 50, got %v", r["total_amount"])
			}
			if r["avg_amount"] != 50.0 {
				t.Errorf("EU-WEST W1 avg expected 50, got %v", r["avg_amount"])
			}
			if r["min_amount"] != 50.0 {
				t.Errorf("EU-WEST W1 min expected 50, got %v", r["min_amount"])
			}
			if r["max_amount"] != 50.0 {
				t.Errorf("EU-WEST W1 max expected 50, got %v", r["max_amount"])
			}
		}

		if region == "US-EAST" && start == w2Start && end == w2End {
			foundUSEastW2 = true
			if r["order_count"] != int64(1) {
				t.Errorf("US-EAST W2 count expected 1, got %v", r["order_count"])
			}
			if r["total_amount"] != 300.0 {
				t.Errorf("US-EAST W2 sum expected 300, got %v", r["total_amount"])
			}
			if r["avg_amount"] != 300.0 {
				t.Errorf("US-EAST W2 avg expected 300, got %v", r["avg_amount"])
			}
			if r["min_amount"] != 300.0 {
				t.Errorf("US-EAST W2 min expected 300, got %v", r["min_amount"])
			}
			if r["max_amount"] != 300.0 {
				t.Errorf("US-EAST W2 max expected 300, got %v", r["max_amount"])
			}
		}
	}

	if !foundUSEastW1 {
		t.Errorf("Missing US-EAST for window [12:00:00, 12:00:10)")
	}
	if !foundEUWestW1 {
		t.Errorf("Missing EU-WEST for window [12:00:00, 12:00:10)")
	}
	if !foundUSEastW2 {
		t.Errorf("Missing US-EAST for window [12:00:10, 12:00:20)")
	}
}

func TestSlidingWindowAggregation_MultiWindowMembership(t *testing.T) {
	// Window duration: 30s, Slide: 10s -> an event falls into 3 overlapping windows
	windowDef := &models.WindowDefinition{
		Type:     models.WindowTypeSliding,
		Duration: 30 * time.Second,
		Slide:    10 * time.Second,
	}

	view := &models.View{
		ID:       "view_sliding",
		Name:     "sliding_view",
		StreamID: "orders",
		GroupBy:  "sensor",
		Window:   windowDef,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "val", As: "total_val"},
		},
	}

	state := NewViewState(view)

	eventTime := time.Date(2026, 1, 1, 12, 0, 15, 0, time.UTC)
	payloadBytes, _ := json.Marshal(map[string]interface{}{
		"sensor": "s1",
		"val":    42.0,
	})
	event := &models.Event{
		ID:        "evt-sliding-1",
		StreamID:  "orders",
		Payload:   payloadBytes,
		EventTime: eventTime,
	}

	// 1. Preview multi-window updates
	previewRows, _, commitFunc, _, err := state.PreviewProcessEvent(event)
	if err != nil {
		t.Fatalf("PreviewProcessEvent failed: %v", err)
	}
	if len(previewRows) != 3 {
		t.Fatalf("Expected 3 windows for 30s duration / 10s slide, got %d", len(previewRows))
	}

	// 2. Commit in-memory
	commitFunc()

	rows := state.GetRows()
	if len(rows) != 3 {
		t.Fatalf("Expected 3 rows in view, got %d", len(rows))
	}

	for _, r := range rows {
		if r["sensor"] != "s1" {
			t.Errorf("Expected sensor s1, got %v", r["sensor"])
		}
		if r["cnt"] != int64(1) {
			t.Errorf("Expected count 1 in each window, got %v", r["cnt"])
		}
		if r["total_val"] != 42.0 {
			t.Errorf("Expected sum 42.0 in each window, got %v", r["total_val"])
		}
	}
}

func TestWindowedStateRestoration(t *testing.T) {
	windowDef := &models.WindowDefinition{
		Type:     models.WindowTypeTumbling,
		Duration: 1 * time.Minute,
	}

	view := &models.View{
		ID:       "view_restore_test",
		Name:     "restore_test",
		StreamID: "orders",
		GroupBy:  "category",
		Window:   windowDef,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_items"},
			{Function: "sum", Field: "price", As: "revenue"},
		},
	}

	state := NewViewState(view)

	wStart := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	wEnd := time.Date(2026, 1, 1, 10, 1, 0, 0, time.UTC)

	persistedRows := []models.PersistedRowState{
		{
			GroupKey:    "electronics",
			GroupVal:    "electronics",
			WindowStart: &wStart,
			WindowEnd:   &wEnd,
			WindowKey:   models.Window{Start: wStart, End: wEnd}.Key(),
			Accumulators: map[string]models.AccumulatorSnapshot{
				"total_items": {
					Count:  5,
					HasVal: true,
				},
				"revenue": {
					Count:  5,
					Sum:    1250.0,
					Min:    50.0,
					Max:    500.0,
					HasVal: true,
				},
			},
		},
	}

	state.RestoreAccumulatorStates(persistedRows)

	rows := state.GetRows()
	if len(rows) != 1 {
		t.Fatalf("Expected 1 restored row, got %d", len(rows))
	}

	row := rows[0]
	if row["category"] != "electronics" {
		t.Errorf("Expected category electronics, got %v", row["category"])
	}
	if row["total_items"] != int64(5) {
		t.Errorf("Expected count 5, got %v", row["total_items"])
	}
	if row["revenue"] != 1250.0 {
		t.Errorf("Expected sum 1250.0, got %v", row["revenue"])
	}
	if row["window_start"] != wStart.Format(time.RFC3339) {
		t.Errorf("Expected window_start %v, got %v", wStart.Format(time.RFC3339), row["window_start"])
	}
}
