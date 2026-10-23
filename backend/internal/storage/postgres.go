package storage

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/sriinathh/streamview/internal/config"
)

// PostgresDB manages connection pooling and health checks for PostgreSQL.
type PostgresDB struct {
	DB     *sql.DB
	logger *slog.Logger
}

// NewPostgresDB initializes and tests connection to PostgreSQL using pgx driver.
func NewPostgresDB(ctx context.Context, cfg config.DatabaseConfig, log *slog.Logger) (*PostgresDB, error) {
	dsn := cfg.DSN()

	// Safe connection log without exposing credentials
	log.Info("connecting to PostgreSQL",
		"host", cfg.Host,
		"port", cfg.Port,
		"database", cfg.Database,
		"sslmode", cfg.SSLMode,
		"max_open_conns", cfg.MaxOpenConns,
		"max_idle_conns", cfg.MaxIdleConns,
	)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database handle: %w", err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	// Verify connectivity within timeout
	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to ping PostgreSQL: %w", err)
	}

	log.Info("PostgreSQL connection established successfully", "host", cfg.Host, "database", cfg.Database)

	return &PostgresDB{
		DB:     db,
		logger: log,
	}, nil
}

// Ping checks whether PostgreSQL connection pool is alive and responding.
func (p *PostgresDB) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return p.DB.PingContext(ctx)
}

// Close gracefully closes all database connections in the pool.
func (p *PostgresDB) Close() error {
	p.logger.Info("closing PostgreSQL connection pool")
	return p.DB.Close()
}
