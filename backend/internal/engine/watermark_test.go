package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

func TestWatermarkAdvancement(t *testing.T) {
	delay := 5 * time.Second
	wm := NewWatermarkManager(delay, nil)

	t0 := time.Date(2026, 1, 1, 12, 0, 10, 0, time.UTC)
	watermark, advanced := wm.ObserveEvent("stream1", t0)
	if !advanced {
		t.Errorf("Expected initial watermark observation to advance watermark")
	}

	expectedWM := t0.Add(-delay)
	if !watermark.Equal(expectedWM) {
		t.Errorf("Expected watermark %v, got %v", expectedWM, watermark)
	}

	// Earlier event arriving out-of-order should NOT regress watermark
	tEarlier := time.Date(2026, 1, 1, 12, 0, 8, 0, time.UTC)
	watermark2, advanced2 := wm.ObserveEvent("stream1", tEarlier)
	if advanced2 {
		t.Errorf("Out-of-order earlier event must not advance watermark")
	}
	if !watermark2.Equal(expectedWM) {
		t.Errorf("Watermark should remain %v, got %v", expectedWM, watermark2)
	}

	// Later event advances watermark
	tLater := time.Date(2026, 1, 1, 12, 0, 20, 0, time.UTC)
	watermark3, advanced3 := wm.ObserveEvent("stream1", tLater)
	if !advanced3 {
		t.Errorf("Later event must advance watermark")
	}
	expectedWM3 := tLater.Add(-delay)
	if !watermark3.Equal(expectedWM3) {
		t.Errorf("Expected watermark %v, got %v", expectedWM3, watermark3)
	}
}

func TestWindowLifecycleAndLatePolicies(t *testing.T) {
	delay := 2 * time.Second
	wm := NewWatermarkManager(delay, nil)

	window := models.Window{
		Start: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 1, 1, 12, 0, 10, 0, time.UTC),
	}

	winDef := &models.WindowDefinition{
		Type:            models.WindowTypeTumbling,
		Duration:        10 * time.Second,
		AllowedLateness: 5 * time.Second,
		LateEventPolicy: "drop",
	}

	// 1. Watermark is at 12:00:05 -> Window [12:00:00, 12:00:10) is OPEN
	wm.ObserveEvent("orders", time.Date(2026, 1, 1, 12, 0, 7, 0, time.UTC)) // wm = 12:00:05
	status := wm.EvaluateWindowStatus("orders", window, winDef.AllowedLateness)
	if status != WindowStateOpen {
		t.Errorf("Expected status Open, got %v", status)
	}

	// 2. Watermark advances to 12:00:12 (past End, but before End + AllowedLateness 12:00:15) -> CLOSING
	wm.ObserveEvent("orders", time.Date(2026, 1, 1, 12, 0, 14, 0, time.UTC)) // wm = 12:00:12
	status = wm.EvaluateWindowStatus("orders", window, winDef.AllowedLateness)
	if status != WindowStateClosing {
		t.Errorf("Expected status Closing, got %v", status)
	}

	// Late event for window arrives (event_time 12:00:08) -> Accepted because within allowed lateness
	decision := wm.EvaluateEvent("orders", "view1", "evt-late-1", time.Date(2026, 1, 1, 12, 0, 8, 0, time.UTC), window, winDef)
	if decision != DecisionLateAccepted {
		t.Errorf("Expected DecisionLateAccepted, got %v", decision)
	}

	// 3. Watermark advances to 12:00:18 (past 12:00:15) -> FINALIZED
	wm.ObserveEvent("orders", time.Date(2026, 1, 1, 12, 0, 20, 0, time.UTC)) // wm = 12:00:18
	status = wm.EvaluateWindowStatus("orders", window, winDef.AllowedLateness)
	if status != WindowStateFinalized {
		t.Errorf("Expected status Finalized, got %v", status)
	}

	// Event for finalized window with policy 'drop' -> DROPPED
	decision = wm.EvaluateEvent("orders", "view1", "evt-late-2", time.Date(2026, 1, 1, 12, 0, 8, 0, time.UTC), window, winDef)
	if decision != DecisionDropped {
		t.Errorf("Expected DecisionDropped for finalized window, got %v", decision)
	}

	// Event with policy 'update' -> ACCEPTED
	winDefUpdate := &models.WindowDefinition{
		Type:            models.WindowTypeTumbling,
		Duration:        10 * time.Second,
		AllowedLateness: 5 * time.Second,
		LateEventPolicy: "update",
	}
	decision = wm.EvaluateEvent("orders", "view1", "evt-late-3", time.Date(2026, 1, 1, 12, 0, 8, 0, time.UTC), window, winDefUpdate)
	if decision != DecisionLateAccepted {
		t.Errorf("Expected DecisionLateAccepted under update policy, got %v", decision)
	}

	// Event with policy 'dead_letter' -> DEAD_LETTER
	winDefDL := &models.WindowDefinition{
		Type:            models.WindowTypeTumbling,
		Duration:        10 * time.Second,
		AllowedLateness: 5 * time.Second,
		LateEventPolicy: "dead_letter",
	}
	decision = wm.EvaluateEvent("orders", "view1", "evt-late-4", time.Date(2026, 1, 1, 12, 0, 8, 0, time.UTC), window, winDefDL)
	if decision != DecisionDeadLetter {
		t.Errorf("Expected DecisionDeadLetter under dead_letter policy, got %v", decision)
	}
}

func TestEngineLateEventDropEndToEnd(t *testing.T) {
	eng := NewEngine()
	// Set 0 out-of-order delay for precise boundary test
	eng.SetWatermarkManager(NewWatermarkManager(0, nil))

	viewDef := &models.View{
		ID:       "view_late_test",
		Name:     "late_orders",
		StreamID: "stream_orders",
		GroupBy:  "region",
		Window: &models.WindowDefinition{
			Type:            models.WindowTypeTumbling,
			Duration:        10 * time.Second,
			AllowedLateness: 2 * time.Second,
			LateEventPolicy: "drop",
		},
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "cnt"},
			{Function: "sum", Field: "amount", As: "total"},
		},
	}

	state, err := eng.RegisterView(nil, viewDef, nil)
	if err != nil {
		t.Fatalf("RegisterView failed: %v", err)
	}

	tBase := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	// Event 1 at 12:00:05 (window [12:00:00, 12:00:10))
	p1, _ := json.Marshal(map[string]interface{}{"region": "US", "amount": 10.0})
	evt1 := &models.Event{ID: "e1", StreamID: "stream_orders", Payload: p1, EventTime: tBase.Add(5 * time.Second)}
	eng.ProcessEvent(evt1)

	rows := state.GetRows()
	if len(rows) != 1 || rows[0]["cnt"] != int64(1) {
		t.Fatalf("Expected 1 row with cnt 1, got %+v", rows)
	}

	// Advance stream watermark past finalization threshold (12:00:10 + 2s = 12:00:12)
	// Event 2 at 12:00:20 (window [12:00:20, 12:00:30)), watermark advances to 12:00:20
	p2, _ := json.Marshal(map[string]interface{}{"region": "US", "amount": 20.0})
	evt2 := &models.Event{ID: "e2", StreamID: "stream_orders", Payload: p2, EventTime: tBase.Add(20 * time.Second)}
	eng.ProcessEvent(evt2)

	rows = state.GetRows()
	if len(rows) != 2 {
		t.Fatalf("Expected 2 windows, got %d", len(rows))
	}

	// Event 3 at 12:00:06 (belongs to window [12:00:00, 12:00:10)).
	// Current watermark is 12:00:20 > 12:00:12. Window is finalized and policy is drop.
	p3, _ := json.Marshal(map[string]interface{}{"region": "US", "amount": 999.0})
	evt3 := &models.Event{ID: "e3", StreamID: "stream_orders", Payload: p3, EventTime: tBase.Add(6 * time.Second)}
	eng.ProcessEvent(evt3)

	// First window MUST NOT have changed: count must remain 1, total must remain 10.0
	rows = state.GetRows()
	for _, r := range rows {
		if r["window_start"] == tBase.Format(time.RFC3339) {
			if r["cnt"] != int64(1) {
				t.Errorf("Late event should have been dropped! cnt expected 1, got %v", r["cnt"])
			}
			if r["total"] != 10.0 {
				t.Errorf("Late event should have been dropped! total expected 10.0, got %v", r["total"])
			}
		}
	}
}
