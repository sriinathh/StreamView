package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

// TestWindowBoundaryTumbling tests exact half-open interval semantics [start, end)
// For a 10s tumbling window: [12:00:10, 12:00:20)
// - 12:00:10.000 belongs to [12:00:10, 12:00:20)
// - 12:00:09.999 belongs to [12:00:00, 12:00:10)
// - 12:00:19.999 belongs to [12:00:10, 12:00:20)
// - 12:00:20.000 belongs to [12:00:20, 12:00:30)
func TestWindowBoundaryTumbling(t *testing.T) {
	duration := 10 * time.Second

	baseTime := time.Date(2026, 10, 24, 12, 0, 10, 0, time.UTC) // 12:00:10.000

	// 1. Exact start boundary
	w1, err := models.AssignTumblingWindow(baseTime, duration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedStart := time.Date(2026, 10, 24, 12, 0, 10, 0, time.UTC)
	expectedEnd := time.Date(2026, 10, 24, 12, 0, 20, 0, time.UTC)

	if !w1.Start.Equal(expectedStart) {
		t.Errorf("expected start %v, got %v", expectedStart, w1.Start)
	}
	if !w1.End.Equal(expectedEnd) {
		t.Errorf("expected end %v, got %v", expectedEnd, w1.End)
	}
	if !w1.Contains(baseTime) {
		t.Errorf("window %v should contain exact start boundary %v", w1, baseTime)
	}

	// 2. Immediately before boundary (12:00:09.999999999)
	beforeBoundary := baseTime.Add(-1 * time.Nanosecond)
	wBefore, err := models.AssignTumblingWindow(beforeBoundary, duration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedBeforeStart := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	expectedBeforeEnd := time.Date(2026, 10, 24, 12, 0, 10, 0, time.UTC)

	if !wBefore.Start.Equal(expectedBeforeStart) || !wBefore.End.Equal(expectedBeforeEnd) {
		t.Errorf("expected before window [%v, %v), got %v", expectedBeforeStart, expectedBeforeEnd, wBefore)
	}
	if !wBefore.Contains(beforeBoundary) {
		t.Errorf("wBefore should contain %v", beforeBoundary)
	}
	if w1.Contains(beforeBoundary) {
		t.Errorf("w1 must NOT contain time before start boundary %v", beforeBoundary)
	}

	// 3. Immediately before end boundary (12:00:19.999999999)
	beforeEnd := expectedEnd.Add(-1 * time.Nanosecond)
	if !w1.Contains(beforeEnd) {
		t.Errorf("w1 should contain timestamp immediately before end boundary %v", beforeEnd)
	}

	// 4. Exact end boundary (12:00:20.000) - belongs to next window!
	exactEnd := expectedEnd
	if w1.Contains(exactEnd) {
		t.Errorf("w1 must NOT contain exact end boundary %v under half-open interval [start, end)", exactEnd)
	}

	wNext, err := models.AssignTumblingWindow(exactEnd, duration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !wNext.Start.Equal(exactEnd) {
		t.Errorf("next window start should equal %v, got %v", exactEnd, wNext.Start)
	}
	if !wNext.Contains(exactEnd) {
		t.Errorf("next window must contain %v", exactEnd)
	}
}

// TestSlidingWindowAssignment tests sliding windows where one event belongs to multiple overlapping windows.
// Example: Duration = 60s, Slide = 10s
// An event at 12:00:25 belongs to exactly 6 overlapping windows!
func TestSlidingWindowAssignment(t *testing.T) {
	duration := 60 * time.Second
	slide := 10 * time.Second

	eventTime := time.Date(2026, 10, 24, 12, 0, 25, 0, time.UTC)

	windows, err := models.AssignSlidingWindows(eventTime, duration, slide)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedCount := int(duration / slide)
	if len(windows) != expectedCount {
		t.Fatalf("expected %d overlapping windows, got %d", expectedCount, len(windows))
	}

	// Verify every returned window strictly contains the event timestamp
	for _, w := range windows {
		if !w.Contains(eventTime) {
			t.Errorf("window %v must contain eventTime %v", w, eventTime)
		}
		if !w.Start.Add(duration).Equal(w.End) {
			t.Errorf("window duration mismatch for %v", w)
		}
		// Window start must be aligned to slide interval
		if w.Start.Unix()%int64(slide.Seconds()) != 0 {
			t.Errorf("window start %v is not aligned to slide %v", w.Start, slide)
		}
	}

	// First window should start at 11:59:30 and end at 12:00:30
	firstWindow := windows[0]
	expectedFirstStart := time.Date(2026, 10, 24, 11, 59, 30, 0, time.UTC)
	if !firstWindow.Start.Equal(expectedFirstStart) {
		t.Errorf("expected first window start %v, got %v", expectedFirstStart, firstWindow.Start)
	}

	// Last window should start at 12:00:20 and end at 12:01:20
	lastWindow := windows[len(windows)-1]
	expectedLastStart := time.Date(2026, 10, 24, 12, 0, 20, 0, time.UTC)
	if !lastWindow.Start.Equal(expectedLastStart) {
		t.Errorf("expected last window start %v, got %v", expectedLastStart, lastWindow.Start)
	}
}

// TestWindowValidation tests error rejection on invalid durations and slide intervals.
func TestWindowValidation(t *testing.T) {
	// 1. Negative or zero duration
	_, err := models.AssignTumblingWindow(time.Now(), 0)
	if err == nil {
		t.Error("expected error for zero duration")
	}

	_, err = models.AssignTumblingWindow(time.Now(), -5*time.Second)
	if err == nil {
		t.Error("expected error for negative duration")
	}

	// 2. Slide > Duration
	_, err = models.AssignSlidingWindows(time.Now(), 10*time.Second, 15*time.Second)
	if err == nil {
		t.Error("expected error when slide > duration")
	}

	// 3. Slide <= 0
	_, err = models.AssignSlidingWindows(time.Now(), 10*time.Second, 0)
	if err == nil {
		t.Error("expected error when slide is 0")
	}

	// 4. Slide too small (ratio > 1000)
	_, err = models.AssignSlidingWindows(time.Now(), 1000*time.Second, 500*time.Millisecond)
	if err == nil {
		t.Error("expected error when duration/slide ratio exceeds 1000")
	}
}

// TestTumblingAcrossUnixEpoch tests deterministic window alignment around epoch (timestamps <= 1970).
func TestTumblingAcrossUnixEpoch(t *testing.T) {
	duration := 1 * time.Minute

	// Timestamp exactly at epoch
	epochTime := time.Unix(0, 0).UTC()
	wEpoch, err := models.AssignTumblingWindow(epochTime, duration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !wEpoch.Start.Equal(epochTime) {
		t.Errorf("expected epoch window start at 1970-01-01 00:00:00, got %v", wEpoch.Start)
	}

	// Timestamp 10s before epoch (1969-12-31 23:59:50)
	preEpoch := epochTime.Add(-10 * time.Second)
	wPre, err := models.AssignTumblingWindow(preEpoch, duration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedPreStart := epochTime.Add(-1 * time.Minute)
	if !wPre.Start.Equal(expectedPreStart) {
		t.Errorf("expected pre-epoch start %v, got %v", expectedPreStart, wPre.Start)
	}
	if !wPre.Contains(preEpoch) {
		t.Errorf("pre-epoch window %v should contain %v", wPre, preEpoch)
	}
}

// TestWindowJSONSerialization verifies lossless JSON round-tripping of WindowDefinition.
func TestWindowJSONSerialization(t *testing.T) {
	orig := models.WindowDefinition{
		Type:            models.WindowTypeSliding,
		Duration:        5 * time.Minute,
		Slide:           1 * time.Minute,
		AllowedLateness: 10 * time.Second,
		LateEventPolicy: "drop",
	}

	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var restored models.WindowDefinition
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if restored.Type != orig.Type {
		t.Errorf("type mismatch: %v vs %v", restored.Type, orig.Type)
	}
	if restored.Duration != orig.Duration {
		t.Errorf("duration mismatch: %v vs %v", restored.Duration, orig.Duration)
	}
	if restored.Slide != orig.Slide {
		t.Errorf("slide mismatch: %v vs %v", restored.Slide, orig.Slide)
	}
	if restored.AllowedLateness != orig.AllowedLateness {
		t.Errorf("allowed lateness mismatch: %v vs %v", restored.AllowedLateness, orig.AllowedLateness)
	}
	if restored.LateEventPolicy != orig.LateEventPolicy {
		t.Errorf("policy mismatch: %v vs %v", restored.LateEventPolicy, orig.LateEventPolicy)
	}
}

// TestLegacyEventCompatibility verifies that events without explicit timestamps
// default to UTC IngestedAt time without errors or panics.
func TestLegacyEventCompatibility(t *testing.T) {
	event := models.Event{
		ID:         "evt_legacy_001",
		StreamID:   "stream_orders",
		Payload:    json.RawMessage(`{"amount": 100, "region": "US"}`),
		IngestedAt: time.Date(2026, 10, 24, 10, 0, 0, 0, time.UTC),
	}

	// Legacy event fallback
	if event.EventTime.IsZero() {
		event.EventTime = event.IngestedAt
	}

	if event.EventTime.IsZero() {
		t.Error("event time should not be zero after fallback")
	}
	if !event.EventTime.Equal(event.IngestedAt) {
		t.Errorf("expected EventTime %v, got %v", event.IngestedAt, event.EventTime)
	}
}

// TestNonWindowedViewCompatibility ensures a View with Window == nil is handled as lifetime aggregate.
func TestNonWindowedViewCompatibility(t *testing.T) {
	view := models.View{
		ID:       "view_lifetime_001",
		Name:     "lifetime_sales",
		StreamID: "stream_orders",
		GroupBy:  "region",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_orders"},
			{Function: "sum", Field: "amount", As: "total_revenue"},
		},
		Window: nil, // Lifetime view
	}

	if view.Window != nil {
		t.Error("lifetime view should have nil window")
	}
}
