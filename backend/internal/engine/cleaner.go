package engine

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
)

// CleanerConfig configures the window retention and cleanup worker.
type CleanerConfig struct {
	Interval         time.Duration // frequency of cleanup sweep, e.g. 1 minute
	DefaultRetention time.Duration // default window retention, e.g. 24 hours
}

// WindowCleaner periodically identifies and prunes expired windowed states from DB and engine.
type WindowCleaner struct {
	cfg    CleanerConfig
	engine *Engine
	db     *sql.DB
	log    *slog.Logger
	stopCh chan struct{}
	doneCh chan struct{}
}

// NewWindowCleaner constructs a WindowCleaner instance with default or custom settings.
func NewWindowCleaner(cfg CleanerConfig, engine *Engine, db *sql.DB, log *slog.Logger) *WindowCleaner {
	if cfg.Interval <= 0 {
		cfg.Interval = 1 * time.Minute
	}
	if cfg.DefaultRetention <= 0 {
		cfg.DefaultRetention = 30 * 24 * time.Hour
	}
	if log == nil {
		log = slog.Default()
	}
	return &WindowCleaner{
		cfg:    cfg,
		engine: engine,
		db:     db,
		log:    log,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
}

// Start launches the cleanup loop in a background goroutine.
func (c *WindowCleaner) Start(ctx context.Context) {
	go func() {
		defer close(c.doneCh)
		ticker := time.NewTicker(c.cfg.Interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-c.stopCh:
				return
			case now := <-ticker.C:
				_, _ = c.PruneExpired(ctx, now)
			}
		}
	}()
}

// Stop gracefully signals the cleaner to terminate.
func (c *WindowCleaner) Stop() {
	select {
	case <-c.stopCh:
	default:
		close(c.stopCh)
		<-c.doneCh
	}
}

// PruneExpired executes an idempotent sweep across in-memory views and PostgreSQL.
func (c *WindowCleaner) PruneExpired(ctx context.Context, now time.Time) (int, error) {
	cutoff := now.UTC().Add(-c.cfg.DefaultRetention)
	totalPruned := 0

	// 1. Prune in-memory state for all registered views
	views := c.engine.ListViews()
	for _, v := range views {
		if v.Window == nil {
			continue
		}
		st, err := c.engine.GetViewState(v.ID)
		if err == nil {
			pruned := st.PruneExpiredWindows(cutoff)
			totalPruned += pruned
		}
	}

	// 2. Prune persisted records in PostgreSQL
	if c.db != nil {
		query := `DELETE FROM view_window_aggregate_states WHERE window_end < $1`
		res, err := c.db.ExecContext(ctx, query, cutoff)
		if err != nil {
			c.log.Warn("failed to delete expired windows from postgres", "error", err, "cutoff", cutoff)
			return totalPruned, fmt.Errorf("failed to prune db: %w", err)
		}
		if rows, err := res.RowsAffected(); err == nil && rows > 0 {
			metrics.Get().WindowsExpired.Add(float64(rows))
			c.log.Info("pruned expired window aggregate states from database", "deleted_rows", rows, "cutoff", cutoff)
		}
	}

	return totalPruned, nil
}
