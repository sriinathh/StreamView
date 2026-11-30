package engine

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

func TestWindowCleanerPrunesExpiredWindows(t *testing.T) {
	eng := NewEngine()

	viewDef := &models.View{
		ID:       "view_cleaner_test",
		Name:     "cleaner_view",
		StreamID: "s1",
		GroupBy:  "cat",
		Window: &models.WindowDefinition{
			Type:     models.WindowTypeTumbling,
			Duration: 1 * time.Minute,
		},
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
		},
	}

	state, err := eng.RegisterView(nil, viewDef, nil)
	if err != nil {
		t.Fatalf("RegisterView failed: %v", err)
	}

	// 1. Process an old event at 10:00:00 (window [10:00:00, 10:01:00))
	tOld := time.Date(2026, 1, 1, 10, 0, 10, 0, time.UTC)
	pOld, _ := json.Marshal(map[string]any{"cat": "c1"})
	eng.ProcessEvent(&models.Event{
		ID:        "evt-old",
		StreamID:  "s1",
		Payload:   pOld,
		EventTime: tOld,
	})

	// 2. Process a newer event at 12:00:00 (window [12:00:00, 12:01:00))
	tNew := time.Date(2026, 1, 1, 12, 0, 10, 0, time.UTC)
	pNew, _ := json.Marshal(map[string]any{"cat": "c1"})
	eng.ProcessEvent(&models.Event{
		ID:        "evt-new",
		StreamID:  "s1",
		Payload:   pNew,
		EventTime: tNew,
	})

	rows := state.GetRows()
	if len(rows) != 2 {
		t.Fatalf("Expected 2 windows before cleanup, got %d", len(rows))
	}

	// 3. Run WindowCleaner with 1-hour retention evaluated at 12:00:00
	// Cutoff = 12:00:00 - 1h = 11:00:00
	// Window ending at 10:01:00 is before cutoff (11:00:00) -> pruned!
	// Window ending at 12:01:00 is after cutoff -> retained!
	cleaner := NewWindowCleaner(CleanerConfig{
		DefaultRetention: 1 * time.Hour,
	}, eng, nil, nil)

	evalNow := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	pruned, err := cleaner.PruneExpired(context.Background(), evalNow)
	if err != nil {
		t.Fatalf("PruneExpired failed: %v", err)
	}
	if pruned != 1 {
		t.Errorf("Expected 1 pruned window, got %d", pruned)
	}

	rowsAfter := state.GetRows()
	if len(rowsAfter) != 1 {
		t.Fatalf("Expected 1 window remaining after cleanup, got %d", len(rowsAfter))
	}

	// Verify the remaining window is the 12:00 window
	expectedStart := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	if rowsAfter[0]["window_start"] != expectedStart {
		t.Errorf("Expected remaining window start %s, got %v", expectedStart, rowsAfter[0]["window_start"])
	}
}
