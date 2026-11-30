# StreamView Phase 7: Advanced Stream Processing Specification & Architecture

## 1. Executive Summary

StreamView Phase 7 extends the custom Go streaming materialized view engine with production-grade event-time processing, tumbling and sliding temporal windows, monotonic watermark progression, configurable late-event policies, durable multi-window transactional persistence in PostgreSQL, background window expiration, and end-to-end dashboard integration.

---

## 2. Architecture & Data Flow

```
[Producers / Clients]
        │
        ▼ (HTTP REST / gRPC)
[Event Ingestion Service]
  - Validates Event Identity, Stream, and Deterministic EventTime
  - Fallback: UTC IngestedAt
        │
        ▼
[Durable Redpanda / Kafka Broker (Port 9092)]
  - Topic: streamview.events
  - Partitioning by stream_id
        │
        ▼
[Consumer Group Worker]
  - Monotonic Watermark Tracker: Watermark = max(EventTime) - OutOfOrderDelay
  - Temporal Window Assignment: [window_start, window_end)
  - Late Event Evaluation (Policy: Drop / Update / Dead-Letter)
  - Incremental Window Accumulators (COUNT, SUM, AVG, MIN, MAX)
        │
        ▼
[PostgreSQL Atomic Transaction (Isolation: ReadCommitted)]
  - processed_events (Deduplication record with ON CONFLICT DO NOTHING)
  - view_window_aggregate_states (Multi-window upserts)
  - stream_watermarks (Persisted stream watermarks)
  - late_event_audits (Audited dropped / dead-letter events)
        │
        ▼
[In-Memory ViewState Commit] (Only after DB Tx Success)
        │
        ▼
[Redis Cache Invalidation] (view:data:{view_id})
        │
        ▼
[REST API (Port 8080) & gRPC (Port 50051)]
        │
        ▼
[React 19 + TypeScript Dashboard (Port 5173)]
```

---

## 3. Window Semantics & Mathematical Foundations

All temporal windows follow **half-open interval semantics**:
$$\text{Window} = [\text{window\_start}, \text{window\_end})$$
An event with event time $t$ belongs to the window if and only if:
$$\text{window\_start} \le t < \text{window\_end}$$

Timestamps are normalized and formatted strictly in **UTC RFC 3339 Nano**.

### 3.1. Tumbling Windows (Fixed, Non-overlapping)
For a duration $D$:
$$\text{window\_start} = \lfloor \frac{t - \text{epoch}}{D} \rfloor \times D + \text{epoch}$$
$$\text{window\_end} = \text{window\_start} + D$$

### 3.2. Sliding Windows (Overlapping Intervals)
For a window duration $D$ and slide interval $S$ (where $S \le D$):
- First applicable window start:
  $$W_{\text{first}} = \lfloor \frac{t - D + S - \text{epoch}}{S} \rfloor \times S + \text{epoch}$$
- An event at timestamp $t$ belongs to all windows $W_k = [W_{\text{start}, k}, W_{\text{start}, k} + D)$ that satisfy:
  $$W_{\text{start}, k} \le t < W_{\text{start}, k} + D \quad \text{and} \quad W_{\text{start}, k} \equiv 0 \pmod S$$

---

## 4. Watermarks, Allowed Lateness, & Late Event Policies

### 4.1. Watermark Model
Stream watermarks advance monotonically per stream:
$$\text{Watermark} = \max(\text{MaxEventTime} - \text{OutOfOrderDelay}, \text{PreviousWatermark})$$

### 4.2. Window Lifecycle States
- **Open**: $\text{Watermark} < \text{window\_end}$
- **Closing**: $\text{window\_end} \le \text{Watermark} < \text{window\_end} + \text{AllowedLateness}$
- **Finalized**: $\text{Watermark} \ge \text{window\_end} + \text{AllowedLateness}$
- **Expired**: $\text{window\_end} + \text{Retention} < \text{Now}$

### 4.3. Configurable Policies for Events Arriving at Finalized Windows
1. **Policy B (Drop - Default)**: Discard event, increment `streamview_late_events_rejected_total{reason="finalized"}`.
2. **Policy A (Update)**: Incorporate event into aggregate accumulator, update DB state, increment `streamview_late_events_accepted_total{policy="update"}`.
3. **Policy C (Dead-Letter)**: Record unapplied event to `late_event_audits` table, increment `streamview_late_events_rejected_total{reason="dead_letter"}`.

---

## 5. Database Schema & Migrations

### Migration 3: `create_view_window_aggregate_states_and_view_window`
```sql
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
```

### Migration 4: `create_stream_watermarks_and_late_event_audits`
```sql
CREATE TABLE IF NOT EXISTS stream_watermarks (
    stream_id VARCHAR(64) PRIMARY KEY,
    watermark TIMESTAMPTZ NOT NULL,
    max_event_time TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE view_window_aggregate_states ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'open';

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
```

---

## 6. SQL Grammar Extension

### 6.1. Tumbling Window Query Syntax
```sql
CREATE MATERIALIZED VIEW hourly_sales AS 
SELECT 
    region, 
    COUNT(*) AS order_count, 
    SUM(amount) AS total_amount,
    AVG(amount) AS avg_amount,
    MIN(amount) AS min_amount,
    MAX(amount) AS max_amount
FROM orders 
GROUP BY region 
TUMBLING WINDOW 1 MINUTE;
```

### 6.2. Sliding Window Query Syntax
```sql
CREATE MATERIALIZED VIEW rolling_sales AS 
SELECT 
    region, 
    AVG(amount) AS avg_amount,
    MAX(amount) AS max_amount
FROM orders 
GROUP BY region 
SLIDING WINDOW 5 MINUTES SLIDE 1 MINUTE;
```

---

## 7. Section 38 Deterministic Verification

Dataset:
- Event A: `12:00:01 UTC`, region `US-EAST`, amount `100`
- Event B: `12:00:04 UTC`, region `US-EAST`, amount `200`
- Event C: `12:00:10 UTC`, region `US-EAST`, amount `300`
- Event D: `12:00:08 UTC`, region `EU-WEST`, amount `50`

Verified Results:
- Window `[12:00:00, 12:00:10)`:
  - `EU-WEST`: COUNT 1, SUM 50, AVG 50, MIN 50, MAX 50
  - `US-EAST`: COUNT 2, SUM 300, AVG 150, MIN 100, MAX 200
- Window `[12:00:10, 12:00:20)`:
  - `US-EAST`: COUNT 1, SUM 300, AVG 300, MIN 300, MAX 300

---

## 8. Verification Commands

```powershell
# 1. Run all Go tests
cd backend
go test ./...

# 2. Run static analysis
go vet ./...

# 3. Build backend binary
go build -o server.exe ./cmd/server

# 4. Build frontend production bundle
cd ../frontend
npm run build
```
