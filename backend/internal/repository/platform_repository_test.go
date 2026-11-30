package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

func TestInMemoryEventRepositoryGetStatsUsesRollingMinute(t *testing.T) {
	repo := NewInMemoryEventRepository()
	now := time.Now().UTC()
	events := []*models.Event{
		{
			ID:         "old",
			StreamID:   "stream-1",
			Payload:    json.RawMessage(`{"value":1}`),
			IngestedAt: now.Add(-2 * time.Minute),
		},
		{
			ID:         "recent",
			StreamID:   "stream-1",
			Payload:    json.RawMessage(`{"value":2}`),
			IngestedAt: now,
		},
	}
	for _, event := range events {
		if err := repo.Save(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}

	stats, err := repo.GetStats(context.Background(), "stream-1")
	if err != nil {
		t.Fatal(err)
	}
	if stats.EventCount != 2 {
		t.Errorf("expected 2 total events, got %d", stats.EventCount)
	}
	if stats.EventsLastMinute != 1 {
		t.Errorf("expected 1 recent event, got %d", stats.EventsLastMinute)
	}
	if stats.LastEventAt == nil || !stats.LastEventAt.Equal(now) {
		t.Errorf("expected latest event at %s, got %v", now, stats.LastEventAt)
	}

	stats, err = repo.GetStats(context.Background(), "missing-stream")
	if err != nil {
		t.Fatal(err)
	}
	if stats.EventCount != 0 || stats.EventsLastMinute != 0 || stats.LastEventAt != nil {
		t.Errorf("expected empty metrics for missing stream, got %+v", stats)
	}
}
