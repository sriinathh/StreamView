package storage

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
)

type migration struct {
	version int
	name    string
	upSQL   string
}

var migrations = []migration{
	{
		version: 1,
		name:    "init_streams_views_aggregates",
		upSQL: `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS streams (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    source VARCHAR(255) NOT NULL DEFAULT '',
    fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(64) NOT NULL DEFAULT 'active',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_streams_name ON streams(name);

CREATE TABLE IF NOT EXISTS views (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    stream_id VARCHAR(64) NOT NULL REFERENCES streams(id) ON DELETE CASCADE,
    group_by VARCHAR(255) NOT NULL DEFAULT '',
    aggregates JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(64) NOT NULL DEFAULT 'active',
    events_processed BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_views_stream_id ON views(stream_id);
CREATE INDEX IF NOT EXISTS idx_views_name ON views(name);

CREATE TABLE IF NOT EXISTS view_aggregate_states (
    view_id VARCHAR(64) NOT NULL REFERENCES views(id) ON DELETE CASCADE,
    group_key VARCHAR(512) NOT NULL,
    group_val JSONB,
    accumulators JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (view_id, group_key)
);

CREATE INDEX IF NOT EXISTS idx_view_aggregate_states_view_id ON view_aggregate_states(view_id);
`,
	},
	{
		version: 2,
		name:    "create_processed_events",
		upSQL: `
CREATE TABLE IF NOT EXISTS processed_events (
    stream_id VARCHAR(64) NOT NULL,
    event_id VARCHAR(64) NOT NULL,
    partition INT NOT NULL DEFAULT 0,
    offset_num BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'processed',
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_id, event_id)
);

CREATE INDEX IF NOT EXISTS idx_processed_events_stream_offset ON processed_events(stream_id, partition, offset_num);
CREATE INDEX IF NOT EXISTS idx_processed_events_status ON processed_events(status);
`,
	},
	{
		version: 3,
		name:    "create_view_window_aggregate_states_and_view_window",
		upSQL: `
ALTER TABLE views ADD COLUMN IF NOT EXISTS "window" JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE IF NOT EXISTS view_window_aggregate_states (
    view_id VARCHAR(64) NOT NULL REFERENCES views(id) ON DELETE CASCADE,
    window_start TIMESTAMPTZ NOT NULL,
    window_end TIMESTAMPTZ NOT NULL,
    window_key VARCHAR(128) NOT NULL,
    group_key VARCHAR(512) NOT NULL,
    group_val JSONB,
    accumulators JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (view_id, window_start, window_end, group_key)
);

CREATE INDEX IF NOT EXISTS idx_view_window_agg_view_id ON view_window_aggregate_states(view_id);
CREATE INDEX IF NOT EXISTS idx_view_window_agg_window ON view_window_aggregate_states(view_id, window_start, window_end);
CREATE INDEX IF NOT EXISTS idx_view_window_agg_expiration ON view_window_aggregate_states(window_end);
`,
	},
	{
		version: 4,
		name:    "create_stream_watermarks_and_late_event_audits",
		upSQL: `
CREATE TABLE IF NOT EXISTS stream_watermarks (
    stream_id VARCHAR(64) PRIMARY KEY,
    watermark TIMESTAMPTZ NOT NULL,
    max_event_time TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE view_window_aggregate_states ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'open';
CREATE INDEX IF NOT EXISTS idx_view_window_agg_status ON view_window_aggregate_states(view_id, status);

CREATE TABLE IF NOT EXISTS late_event_audits (
    id BIGSERIAL PRIMARY KEY,
    stream_id VARCHAR(64) NOT NULL,
    event_id VARCHAR(64) NOT NULL,
    view_id VARCHAR(64) NOT NULL,
    event_time TIMESTAMPTZ NOT NULL,
    watermark TIMESTAMPTZ NOT NULL,
    window_key VARCHAR(128) NOT NULL,
    reason VARCHAR(64) NOT NULL,
    action VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_late_event_audits_stream ON late_event_audits(stream_id, created_at);
`,
	},
	{
		version: 5,
		name:    "persist_stream_events_and_platform_modules",
		upSQL: `
CREATE TABLE IF NOT EXISTS stream_events (
    stream_id VARCHAR(64) NOT NULL REFERENCES streams(id) ON DELETE CASCADE,
    event_id VARCHAR(128) NOT NULL,
    payload JSONB NOT NULL,
    event_time TIMESTAMPTZ NOT NULL,
    ingested_at TIMESTAMPTZ NOT NULL,
    idempotency_key VARCHAR(255) NOT NULL DEFAULT '',
    PRIMARY KEY (stream_id, event_id)
);
CREATE INDEX IF NOT EXISTS idx_stream_events_recent ON stream_events(stream_id, ingested_at DESC);

CREATE TABLE IF NOT EXISTS event_schemas (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    version INT NOT NULL,
    definition JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (name, version)
);

CREATE TABLE IF NOT EXISTS pipeline_definitions (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    nodes JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dead_letter_events (
    id VARCHAR(64) PRIMARY KEY,
    stream_id VARCHAR(64) NOT NULL,
    payload TEXT NOT NULL,
    category VARCHAR(64) NOT NULL,
    error_message TEXT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    attempts INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_attempt_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dead_letter_events_pending ON dead_letter_events(status, created_at DESC);
`,
	},
	{
		version: 6,
		name:    "add_workspaces_auth_and_tenant_ownership",
		upSQL: `
CREATE TABLE IF NOT EXISTS workspaces (
    id UUID PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    workspace_type VARCHAR(24) NOT NULL DEFAULT 'customer',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT workspaces_type_check CHECK (workspace_type IN ('customer', 'legacy'))
);

INSERT INTO workspaces (id, name, workspace_type)
VALUES ('00000000-0000-4000-8000-000000000001', 'Legacy data (unassigned)', 'legacy')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    email VARCHAR(254) NOT NULL,
    password_hash TEXT NOT NULL,
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower ON users (LOWER(email));

CREATE TABLE IF NOT EXISTS workspace_memberships (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    role VARCHAR(24) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, workspace_id),
    CONSTRAINT workspace_memberships_role_check CHECK (role IN ('owner', 'admin', 'member', 'viewer'))
);
CREATE INDEX IF NOT EXISTS idx_workspace_memberships_workspace ON workspace_memberships(workspace_id, role);

CREATE TABLE IF NOT EXISTS auth_codes (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose VARCHAR(24) NOT NULL,
    code_hash CHAR(64) NOT NULL,
    attempts SMALLINT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT auth_codes_purpose_check CHECK (purpose IN ('verify_email', 'reset_password'))
);
CREATE INDEX IF NOT EXISTS idx_auth_codes_lookup ON auth_codes(purpose, code_hash, expires_at) WHERE consumed_at IS NULL;

CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    access_token_hash CHAR(64) NOT NULL UNIQUE,
    refresh_token_hash CHAR(64) NOT NULL UNIQUE,
    access_expires_at TIMESTAMPTZ NOT NULL,
    refresh_expires_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (user_id, workspace_id)
        REFERENCES workspace_memberships(user_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_access ON auth_sessions(access_token_hash, access_expires_at) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_auth_sessions_refresh ON auth_sessions(refresh_token_hash, refresh_expires_at) WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS auth_rate_limits (
    bucket_key CHAR(64) PRIMARY KEY,
    window_start TIMESTAMPTZ NOT NULL,
    request_count INT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_auth_rate_limits_updated ON auth_rate_limits(updated_at);

CREATE TABLE IF NOT EXISTS audit_logs (
    id BIGSERIAL PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces(id),
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action VARCHAR(120) NOT NULL,
    resource_type VARCHAR(80) NOT NULL DEFAULT '',
    resource_id VARCHAR(128) NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    remote_addr INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_workspace_created ON audit_logs(workspace_id, created_at DESC);

ALTER TABLE streams ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE views ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE stream_events ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE event_schemas ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE pipeline_definitions ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE dead_letter_events ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE processed_events ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE stream_watermarks ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE late_event_audits ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE view_aggregate_states ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE view_window_aggregate_states ADD COLUMN IF NOT EXISTS workspace_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES workspaces(id);

ALTER TABLE streams DROP CONSTRAINT IF EXISTS streams_name_key;
ALTER TABLE views DROP CONSTRAINT IF EXISTS views_name_key;
ALTER TABLE event_schemas DROP CONSTRAINT IF EXISTS event_schemas_name_version_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_streams_workspace_name ON streams(workspace_id, name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_views_workspace_name ON views(workspace_id, name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_event_schemas_workspace_version ON event_schemas(workspace_id, name, version);
CREATE INDEX IF NOT EXISTS idx_streams_workspace ON streams(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_views_workspace ON views(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stream_events_workspace ON stream_events(workspace_id, stream_id, ingested_at DESC);
CREATE INDEX IF NOT EXISTS idx_event_schemas_workspace ON event_schemas(workspace_id, name, version DESC);
CREATE INDEX IF NOT EXISTS idx_pipeline_definitions_workspace ON pipeline_definitions(workspace_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_dead_letter_events_workspace ON dead_letter_events(workspace_id, created_at DESC);
`,
	},
	{
		version: 7,
		name:    "add_subscriptions_billing_and_api_keys",
		upSQL: `
ALTER TABLE users ADD COLUMN IF NOT EXISTS full_name VARCHAR(120) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_super_admin BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS company_name VARCHAR(120) NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS contact_email VARCHAR(254) NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS website VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS country VARCHAR(64) NOT NULL DEFAULT 'IN';

CREATE TABLE IF NOT EXISTS subscription_plans (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    price_monthly_inr INT NOT NULL DEFAULT 0,
    price_yearly_inr INT NOT NULL DEFAULT 0,
    max_streams INT NOT NULL DEFAULT 2,
    max_views INT NOT NULL DEFAULT 3,
    max_events_per_sec INT NOT NULL DEFAULT 1000,
    history_days INT NOT NULL DEFAULT 7,
    features JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO subscription_plans (id, name, description, price_monthly_inr, price_yearly_inr, max_streams, max_views, max_events_per_sec, history_days, features)
VALUES
('free', 'Free Developer', 'Ideal for testing, development and exploring continuous streaming views.', 0, 0, 2, 3, 1000, 7, '["Up to 2 active streams", "Up to 3 materialized views", "1,000 events/sec throughput", "Continuous SQL engine", "Community support"]'::jsonb),
('starter', 'Starter', 'For production startups and early products building live dashboards.', 3999, 39990, 10, 20, 25000, 30, '["Up to 10 active streams", "Up to 20 materialized views", "25,000 events/sec throughput", "Event replay & Dead Letter Queue", "Email & webhook alerts", "Standard business support"]'::jsonb),
('pro', 'Professional', 'High throughput event processing for scaling businesses and analytics.', 9999, 99990, 50, 100, 100000, 90, '["Up to 50 active streams", "Up to 100 materialized views", "100,000 events/sec throughput", "Multi-region replication", "Automated anomaly insights", "Priority 24/7 support"]'::jsonb),
('enterprise', 'Enterprise', 'Dedicated cloud infrastructure, custom SLAs and unlimited scale.', 29999, 299990, -1, -1, -1, 365, '["Unlimited streams & materialized views", "Custom throughput SLAs", "Dedicated tenant cluster", "Custom data retention & archival", "SSO, SAML & audit exports", "Dedicated solutions architect"]'::jsonb)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    price_monthly_inr = EXCLUDED.price_monthly_inr,
    price_yearly_inr = EXCLUDED.price_yearly_inr,
    max_streams = EXCLUDED.max_streams,
    max_views = EXCLUDED.max_views,
    max_events_per_sec = EXCLUDED.max_events_per_sec,
    history_days = EXCLUDED.history_days,
    features = EXCLUDED.features;

CREATE TABLE IF NOT EXISTS subscriptions (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    plan_id VARCHAR(64) NOT NULL REFERENCES subscription_plans(id),
    billing_cycle VARCHAR(16) NOT NULL DEFAULT 'monthly',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    current_period_start TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    current_period_end TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '30 days'),
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT FALSE,
    razorpay_subscription_id VARCHAR(128) NOT NULL DEFAULT '',
    razorpay_customer_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT subscriptions_billing_cycle_check CHECK (billing_cycle IN ('monthly', 'yearly')),
    CONSTRAINT subscriptions_status_check CHECK (status IN ('active', 'past_due', 'canceled', 'trialing'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_subscriptions_workspace ON subscriptions(workspace_id);

INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end)
SELECT
    md5(w.id::text || 'sub')::uuid,
    w.id,
    'free',
    'monthly',
    'active',
    NOW(),
    NOW() + INTERVAL '10 years'
FROM workspaces w
WHERE NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.workspace_id = w.id)
ON CONFLICT (workspace_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS payment_transactions (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL,
    razorpay_payment_id VARCHAR(128) NOT NULL DEFAULT '',
    razorpay_order_id VARCHAR(128) NOT NULL DEFAULT '',
    razorpay_signature VARCHAR(256) NOT NULL DEFAULT '',
    amount_inr INT NOT NULL DEFAULT 0,
    currency VARCHAR(8) NOT NULL DEFAULT 'INR',
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    error_code VARCHAR(64) NOT NULL DEFAULT '',
    error_description TEXT NOT NULL DEFAULT '',
    invoice_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_payment_transactions_workspace ON payment_transactions(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_payment_transactions_payment_id ON payment_transactions(razorpay_payment_id);

CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    key_prefix VARCHAR(16) NOT NULL,
    key_hash CHAR(64) NOT NULL UNIQUE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_api_keys_workspace ON api_keys(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_api_keys_hash ON api_keys(key_hash) WHERE revoked_at IS NULL;
`,
	},
}

// RunMigrations executes pending schema migrations sequentially in a single transaction per migration.
func RunMigrations(ctx context.Context, db *sql.DB, log *slog.Logger) error {
	// Create schema_migrations table first if not exists
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INT PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to ensure schema_migrations table: %w", err)
	}

	for _, m := range migrations {
		var exists bool
		err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)", m.version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("failed to check migration version %d: %w", m.version, err)
		}

		if exists {
			continue
		}

		log.Info("applying database migration", "version", m.version, "name", m.name)

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("failed to begin transaction for migration %d: %w", m.version, err)
		}

		if _, err := tx.ExecContext(ctx, m.upSQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d (%s) failed: %w", m.version, m.name, err)
		}

		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version, name, applied_at) VALUES ($1, $2, NOW())", m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed to record migration %d: %w", m.version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration %d: %w", m.version, err)
		}

		log.Info("database migration applied successfully", "version", m.version, "name", m.name)
	}

	return nil
}
