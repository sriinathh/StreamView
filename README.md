# 🌊 StreamView — A Self-Hosted Streaming Materialized View Engine

https://stream-view-bice.vercel.app

[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![React Version](https://img.shields.io/badge/React-19.3-61DAFB?style=flat&logo=react)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-6.0-3178C6?style=flat&logo=typescript)](https://www.typescriptlang.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-336791?style=flat&logo=postgresql)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7-DC382D?style=flat&logo=redis)](https://redis.io/)
[![Redpanda](https://img.shields.io/badge/Redpanda-v24.2-FF3B00?style=flat&logo=redpanda)](https://redpanda.com/)
[![Prometheus](https://img.shields.io/badge/Prometheus-v2.54-E6522C?style=flat&logo=prometheus)](https://prometheus.io/)
[![Grafana](https://img.shields.io/badge/Grafana-11.2-F46800?style=flat&logo=grafana)](https://grafana.com/)

> **StreamView** is a high-performance, self-hosted streaming materialized view engine written in **Go** with an interactive **React 19 + TypeScript** dashboard. It continuously ingests high-velocity JSON event streams over REST, gRPC, or Kafka/Redpanda, incrementally maintains aggregate states in memory with zero row locks across independent group keys, durably snapshots state to **PostgreSQL 16**, invalidates caches in **Redis 7**, and delivers sub-millisecond query results via an optimized SQL engine.

---

## 📑 Table of Contents

- [The Problem StreamView Solves](#-the-problem-streamview-solves)
- [Core Architecture & Capabilities](#-core-architecture--capabilities)
- [System Architecture Diagram](#-system-architecture-diagram)
- [End-to-End Data Flow](#-end-to-end-data-flow)
- [Technology Stack](#-technology-stack)
- [Implementation Status](#-implementation-status)
- [Repository Directory Structure](#-repository-directory-structure)
- [Prerequisites](#-prerequisites)
- [Quick Start Guide](#-quick-start-guide)
- [Local Service Endpoints](#-local-service-endpoints)
- [Configuration Reference](#-configuration-reference)
- [Realistic Startup Example (RideFlow Uber-Like)](#-realistic-startup-example-rideflow-uber-like)
- [Supported Continuous SQL Syntax](#-supported-continuous-sql-syntax)
- [Testing & Benchmark Commands](#-testing--benchmark-commands)
- [Observability: Prometheus & Grafana](#-observability-prometheus--grafana)
- [REST & gRPC API Overview](#-rest--grpc-api-overview)
- [Known Limitations & Security Considerations](#-known-limitations--security-considerations)
- [Documentation Index](#-documentation-index)

---

## 🎯 The Problem StreamView Solves

Traditional web applications query operational metrics by scanning massive transactional database tables using expensive aggregate SQL:

```sql
-- The Slow, Expensive Way: Full Table Scan on every dashboard refresh
SELECT city, COUNT(*), SUM(fare), AVG(fare)
FROM rides
WHERE status = 'completed'
GROUP BY city;
```

As event volume grows to millions of events per day, running `GROUP BY` aggregates on relational databases causes high CPU utilization, memory pressure, connection pool exhaustion, and slow page loads (hundreds of milliseconds or seconds).

### The StreamView Approach
Instead of recomputing aggregations from scratch on every read:
1. **Incremental Precomputation**: StreamView processes each event **as it arrives**, updating compact numeric accumulators (`count`, `sum`, `min`, `max`, `avg`) in memory in constant $O(1)$ time (~650 nanoseconds).
2. **Sub-Millisecond Point Lookups**: When a dashboard or API client queries a materialized view, StreamView serves the precomputed accumulator state directly from memory or Redis without scanning historical event logs.
3. **Durable Snapshotting**: State is periodically snapshotted to PostgreSQL with transactional event deduplication (`processed_events`), guaranteeing that restarts or worker rebalances resume without loss or corruption.
4. **Self-Hosted Simplicity**: StreamView runs as a lightweight, single Go binary or small worker cluster without the operational overhead of heavy distributed frameworks like Apache Flink or Apache Spark.

---

## ⚡ Core Architecture & Capabilities

- **Incremental Aggregations**: Supports `COUNT(*)`, `COUNT(field)`, `SUM(field)`, `AVG(field)`, `MIN(field)`, and `MAX(field)` across user-defined group keys.
- **Continuous SQL Compiler & AST**: Built-in SQL lexer, recursive-descent parser, compiler, and query optimizer supporting `CREATE MATERIALIZED VIEW` DDL and filtered `SELECT` queries.
- **Pushdown Query Planning & Bounded Plan Cache**: Translates SQL statements into optimized execution plans (`SelectPlan`), pushing equality filters down to memory map lookups with a 60-second TTL plan cache that auto-invalidates on schema changes.
- **Distributed Worker Scaling (Phase 8)**: Dedicated worker mode (`STREAMVIEW_MODE=worker`) coordinate across Kafka/Redpanda partitions using consumer groups with automatic rebalance detection and graceful shutdown.
- **Transactional Event Deduplication**: Enforces exactly-once processing semantics per stream partition via PostgreSQL atomic transactions (`processed_events` composite primary key).
- **Time Window Semantics (Phase 7)**: Supports **Tumbling Windows** (fixed, non-overlapping) and **Sliding Windows** (overlapping, sliding step) with event-time watermarking, allowed lateness policies, and background window cleanup.
- **Dual API Protocols**: Full-featured REST API (HTTP on `:8080`) and high-throughput gRPC service (HTTP/2 on `:50051`) with unary and client-streaming RPCs.
- **Enterprise Observability**: Native Prometheus `/metrics` instrumentation tracking ingestion rates, consumer lag, DB pool stats, query latency, and worker partitions, visualized via pre-provisioned Grafana dashboards.

---

## 🏗️ System Architecture Diagram

```mermaid
flowchart TD
    subgraph Producers ["External Applications & Producers"]
        P1["Ride Dispatch Service"]
        P2["Payment Gateway"]
        P3["IoT / Driver Mobile App"]
    end

    subgraph Ingestion ["Ingestion & Broker Layer"]
        API["StreamView API Node<br/>(Port 8080 HTTP / 50051 gRPC)"]
        RP["Redpanda / Kafka Cluster<br/>(Topic: streamview.events :9092)"]
    end

    subgraph Workers ["Distributed Worker Cluster (Phase 8)"]
        W1["Worker 1 (worker-1)<br/>Partition 0, 1"]
        W2["Worker 2 (worker-2)<br/>Partition 2, 3"]
    end

    subgraph Engine ["Continuous Stream Engine"]
        MEM["In-Memory Accumulator State<br/>(Zero-Lock Sharded Map)"]
        WM["Watermark Manager<br/>(Allowed Lateness & Time Windows)"]
    end

    subgraph Storage ["Durable Storage & Caching Layer"]
        PG[("PostgreSQL 16<br/>- streams & views catalogs<br/>- view_aggregate_states<br/>- processed_events dedup")]
        RD[("Redis 7<br/>- Cached View Snapshots<br/>- Invalidation Pub/Sub")]
    end

    subgraph Query ["Query Serving & Frontend"]
        QC["SQL Compiler & Plan Cache<br/>(Pushdown Plan, 60s TTL)"]
        DASH["React 19 Dashboard<br/>(Vite @ http://localhost:5173)"]
        OBS["Observability<br/>Prometheus (:9090) -> Grafana (:3001)"]
    end

    P1 & P2 & P3 -->|POST /api/v1/streams/:id/events| API
    P1 & P2 & P3 -.->|Direct Publish| RP
    API -->|Synchronous Publish| RP
    RP -->|Partition 0, 1| W1
    RP -->|Partition 2, 3| W2
    W1 & W2 -->|Preview Event| MEM
    W1 & W2 -->|Atomic TX: Dedup + Snapshot| PG
    W1 & W2 -->|Invalidate & Set| RD
    W1 & W2 -->|Advance Event Time| WM
    DASH -->|Execute Query / Inspect Views| API
    API -->|Compile & Execute| QC
    QC -->|Sub-millisecond Read| MEM
    QC -.->|Fallback Cache Read| RD
    API -->|Scrape Telemetry /metrics| OBS
```

---

## 🔄 End-to-End Data Flow

1. **Event Ingestion**: A client sends a JSON payload to `POST /api/v1/streams/{id}/events` (or streams records via gRPC `StreamEvents`).
2. **Broker Dispatch**: The API validates the JSON payload against the stream's registered schema, attaches an event ID and timestamp, and writes the event to **Redpanda** using Murmur2 hashing on `stream_id`.
3. **Partition Consumption**: A background worker in consumer group `streamview-engine-group` fetches the message.
4. **State Calculation & Preview**: The engine computes proposed aggregate delta updates in memory without mutating active accumulators.
5. **Transactional Deduplication**: The worker opens a PostgreSQL transaction:
   - Inserts `(stream_id, event_id)` into `processed_events`. If a collision occurs (`ON CONFLICT DO NOTHING`), the event is marked duplicate and skipped.
   - Upserts accumulator states into `view_aggregate_states`.
   - Commits the transaction.
6. **In-Memory & Cache Commit**: If the database commit succeeds, in-memory accumulators advance, Redis caches update, and the Kafka broker offset is manually committed.
7. **Query Execution**: An analyst queries `SELECT * FROM city_revenue WHERE city = 'SanFrancisco';`. The SQL compiler checks its bounded plan cache, finds the compiled plan, executes an $O(1)$ memory lookup, and returns results in **under 1 millisecond**.

---

## 💻 Technology Stack

### Backend
- **Language**: Go `1.22+` / `1.26`
- **HTTP Routing**: Go Standard Library `net/http` (Go 1.22+ pattern routing with method matching)
- **gRPC & Protobuf**: `google.golang.org/grpc v1.84.0`, `google.golang.org/protobuf v1.36.12`
- **Database Driver**: `github.com/jackc/pgx/v5 v5.11.0` (standard `database/sql` pool)
- **Redis Client**: `github.com/redis/go-redis/v9 v9.23.0`
- **Kafka / Redpanda Client**: `github.com/segmentio/kafka-go v0.4.51`
- **Metrics Telemetry**: `github.com/prometheus/client_golang v1.21.0`
- **Testing & Assertions**: `github.com/stretchr/testify v1.12.1`

### Frontend Dashboard
- **Framework**: React `19.3.1`
- **Language**: TypeScript `~6.0.3`
- **Bundler & Dev Server**: Vite `8.3.4` (Rolldown engine support)
- **Routing**: React Router DOM `v7.18.4`
- **Visualizations & Charts**: Apache ECharts `6.1.0` via `echarts-for-react 3.0.6`
- **Icons**: Lucide React `v1.61.0`
- **HTTP Client**: Axios `v1.20.0`
- **Styling**: Vanilla CSS (Custom property design tokens with Dark/Light mode support)

### Infrastructure & Backing Services
- **PostgreSQL**: `postgres:16-alpine` (Durable catalog and state snapshotting)
- **Redis**: `redis:7-alpine` (Distributed view cache and invalidation Pub/Sub)
- **Redpanda**: `docker.redpanda.com/redpandadata/redpanda:v24.2.14` (Kafka wire-protocol distributed commit log)
- **Prometheus**: `prom/prometheus:v2.54.1` (Time-series metrics collection)
- **Grafana**: `grafana/grafana:11.2.0` (Pre-provisioned observability dashboards)

---

## 📊 Implementation Status

| Feature / Subsystem | Status | Evidence / Implementation Details |
| :--- | :---: | :--- |
| **REST API Server** | **Fully Implemented** | `backend/internal/api/router.go`, `handler.go` |
| **gRPC Server** | **Fully Implemented** | `backend/internal/grpc/server.go`, `streamview.proto` |
| **Incremental Aggregation Engine** | **Fully Implemented** | `COUNT`, `SUM`, `AVG`, `MIN`, `MAX` in `backend/internal/engine/` |
| **Continuous SQL Parser** | **Fully Implemented** | Lexer, AST, Parser in `backend/internal/sqlparser/` |
| **Query Engine Optimization** | **Fully Implemented** | Pushdown filters, bounded plan cache (Phase 9) |
| **Transactional Event Deduplication** | **Fully Implemented** | Atomic `processed_events` PK check in `backend/internal/repository/` |
| **Distributed Worker Scaling** | **Fully Implemented** | `STREAMVIEW_MODE=worker` partition balancing in `backend/internal/broker/` |
| **Time Windows & Watermarking** | **Fully Implemented** | Tumbling & sliding windows, late event audits (Phase 7) |
| **In-Memory Graceful Fallback** | **Fully Implemented** | Engine runs in-memory if Postgres/Redis/Redpanda are unreachable |
| **React 19 Web Dashboard** | **Fully Implemented** | 6 pages (`Overview`, `Streams`, `Views`, `Query`, `Monitor`, `Settings`) |
| **Grafana Dashboard** | **Fully Implemented** | Pre-provisioned in `deployments/grafana/dashboards/` |
| **Distributed Plan Invalidation** | **Partially Implemented** | Redis pub/sub invalidates plans; disconnected node recovery via version check |
| **SQL JOIN / Multi-column GroupBy** | *Planned / Out of Scope* | Single group-by column currently supported; JOINs not implemented |

---

## 📁 Repository Directory Structure

```
StreamView/
├── backend/
│   ├── api/proto/v1/         # Protobuf definitions and generated Go code
│   │   ├── streamview.proto  # Canonical gRPC service and message contracts
│   │   ├── streamview.pb.go
│   │   └── streamview_grpc.pb.go
│   ├── cmd/
│   │   └── server/main.go    # Application entry point, flags, bootstrap
│   ├── internal/
│   │   ├── api/              # HTTP REST router, middleware, handlers
│   │   ├── broker/           # Redpanda producer and consumer group worker
│   │   ├── cache/            # Redis connection, caching, and invalidation
│   │   ├── config/           # Environment variable loading and validation
│   │   ├── engine/           # Core streaming engine, accumulators, watermarks
│   │   ├── grpc/             # gRPC server implementation and interceptors
│   │   ├── ingest/           # Ingestion validation and JSON parsing
│   │   ├── logger/           # Structured slog setup
│   │   ├── materializedview/ # View state, projection, accumulator math
│   │   ├── metrics/          # Prometheus metrics registration and collectors
│   │   ├── models/           # Data models (Stream, Event, View, Window)
│   │   ├── repository/       # PostgreSQL and In-Memory persistence adapters
│   │   ├── services/         # Stream and Materialized View domain logic
│   │   ├── sqlparser/        # SQL lexer, parser, plan optimizer, plan cache
│   │   └── storage/          # PostgreSQL connection pool and migrations
│   ├── go.mod
│   └── go.sum
├── deployments/
│   ├── docker-compose.yml    # Postgres, Redis, Redpanda, Prometheus, Grafana
│   ├── grafana/              # Grafana datasources and dashboard JSON
│   └── prometheus/           # Prometheus scraper configuration (2s interval)
├── docs/
│   ├── USER_GUIDE.md         # Comprehensive UI Dashboard walkthrough
│   ├── OPERATIONS_GUIDE.md   # Step-by-step local startup, shutdown, cluster
│   ├── UBER_LIKE_USE_CASE.md # Real-world RideFlow startup tutorial
│   ├── TROUBLESHOOTING.md    # Non-destructive diagnostics and runbooks
│   └── API_AND_GRPC_GUIDE.md # Complete REST & gRPC developer reference
├── frontend/
│   ├── src/
│   │   ├── components/       # Reusable UI widgets, Modals, Badges, Charts
│   │   ├── context/          # Engine status and Theme (Dark/Light) providers
│   │   ├── pages/            # Overview, Streams, Views, Query, Monitor, Settings
│   │   ├── services/         # Axios API client and CSV/JSON export utilities
│   │   ├── types/            # TypeScript interfaces matching backend models
│   │   └── index.css         # Vanilla CSS design tokens and theme rules
│   ├── package.json
│   └── vite.config.ts
├── scripts/
│   ├── run-cluster.ps1       # Launches 1 API node + 2 distributed workers
│   └── stop-cluster.ps1      # Gracefully terminates distributed cluster
├── explain.md                # Student developer architectural tour
└── README.md                 # Primary project documentation
```

---

## ⚙️ Prerequisites

Before running StreamView locally, verify that your machine has the following tools installed:

1. **Go**: Version `1.22` or higher (`go version`)
2. **Node.js & npm**: Node `18.x` or higher, npm `9.x` or higher (`node -v`, `npm -v`)
3. **Docker Desktop**: Docker Engine `v24+` with Docker Compose (`docker --version`)
4. **PowerShell**: Version `5.1` or `PowerShell 7+` (on Windows)
5. **(Optional) grpcurl**: For command-line testing of gRPC endpoints

---

## 🚀 Quick Start Guide

### Step 1: Clone Repository and Navigate to Workspace
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView
```

### Step 2: Start Backing Services via Docker Compose
Start PostgreSQL, Redis, Redpanda, Prometheus, and Grafana in the background:
```powershell
docker compose -f deployments/docker-compose.yml up -d
```

Verify that all containers are healthy:
```powershell
docker compose -f deployments/docker-compose.yml ps
```

### Step 3: Build and Run the Backend Server
```powershell
cd backend
go build -o server.exe ./cmd/server
.\server.exe
```
*The backend automatically binds HTTP REST to `0.0.0.0:8080` and gRPC to `0.0.0.0:50051`.*

### Step 4: Start the Frontend Dashboard
In a **new terminal window**:
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend
npm install
npm run dev
```
*The dashboard will be available at `http://localhost:5173`.*

---

## 🌐 Local Service Endpoints

| Service | Protocol / Port | Local URL / Access | Description |
| :--- | :--- | :--- | :--- |
| **Frontend UI** | HTTP `:5173` | [http://localhost:5173](http://localhost:5173) | Interactive React 19 web dashboard |
| **REST API** | HTTP `:8080` | [http://localhost:8080/api/v1/status](http://localhost:8080/api/v1/status) | Core REST API, ingestion, queries |
| **gRPC Server** | gRPC `:50051` | `localhost:50051` | High-throughput unary & streaming RPCs |
| **Prometheus** | HTTP `:9090` | [http://localhost:9090](http://localhost:9090) | Time-series metrics & target status |
| **Grafana** | HTTP `:3001` | [http://localhost:3001](http://localhost:3001) | Dashboards (`admin` / `admin`) |
| **PostgreSQL** | TCP `:5433` (host) | `127.0.0.1:5433` (DB: `streamview_dev`) | Relational persistence & deduplication |
| **Redis** | TCP `:6380` (host) | `127.0.0.1:6380` | View caching & Pub/Sub invalidation |
| **Redpanda** | TCP `:9092` (host) | `127.0.0.1:9092` | Kafka-compatible distributed event log |

---

## 🔧 Configuration Reference

All settings can be configured using environment variables. When running locally, StreamView loads `.env` automatically:

| Variable | Default Value | Description |
| :--- | :--- | :--- |
| `STREAMVIEW_MODE` | `combined` | Execution mode: `combined`, `api`, or `worker` |
| `SERVER_PORT` | `8080` | Port for the HTTP REST API server |
| `GRPC_PORT` | `50051` | Port for the gRPC server |
| `POSTGRES_HOST` | `localhost` | PostgreSQL host address |
| `POSTGRES_PORT` | `5432` / `5433` | PostgreSQL port |
| `POSTGRES_USER` | `streamview_user` | PostgreSQL username |
| `POSTGRES_PASSWORD` | `StreamView@2026` | PostgreSQL password |
| `POSTGRES_DB` | `streamview_dev` | PostgreSQL database name |
| `REDIS_URL` | `redis://localhost:6380/0`| Full Redis connection URI |
| `KAFKA_BROKERS` | `localhost:9092` | Comma-separated list of Kafka/Redpanda brokers |
| `KAFKA_TOPIC` | `streamview.events` | Ingestion event log topic name |
| `KAFKA_GROUP_ID` | `streamview-engine-group`| Consumer group identifier for worker scaling |
| `WORKER_ID` | `worker-<host>-<pid>` | Unique worker instance identifier |
| `WORKER_HEALTH_PORT` | `8081` | Dedicated health and metrics port for worker nodes |

---

## 🚕 Realistic Startup Example (RideFlow Uber-Like)

Imagine a ride-hailing startup called **RideFlow**. Every time a ride finishes, the mobile app emits an event:

### 1. Register the Stream
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams" -Method POST -ContentType "application/json" -Body '{
  "name": "completed_rides",
  "description": "Stream of completed passenger trips",
  "source": "ride-dispatch-service",
  "fields": [
    {"name": "ride_id", "type": "string", "required": true},
    {"name": "city", "type": "string", "required": true},
    {"name": "fare_amount", "type": "float", "required": true},
    {"name": "driver_id", "type": "string", "required": false}
  ]
}'
```

### 2. Create the Materialized View
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" -Method POST -ContentType "application/json" -Body '{
  "sql": "CREATE MATERIALIZED VIEW city_ride_revenue AS SELECT city, COUNT(*) AS total_trips, SUM(fare_amount) AS total_revenue, AVG(fare_amount) AS avg_fare FROM completed_rides GROUP BY city;"
}'
```

### 3. Ingest Events
```powershell
$streamId = (Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams" -Method GET | Where-Object { $_.name -eq "completed_rides" }).id

# Trip 1: San Francisco
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" -Method POST -ContentType "application/json" -Body '{
  "payload": {"ride_id": "ride_101", "city": "SanFrancisco", "fare_amount": 35.50, "driver_id": "drv_88"}
}'

# Trip 2: San Francisco
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" -Method POST -ContentType "application/json" -Body '{
  "payload": {"ride_id": "ride_102", "city": "SanFrancisco", "fare_amount": 24.50, "driver_id": "drv_92"}
}'
```

### 4. Query Real-Time Aggregates
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" -Method POST -ContentType "application/json" -Body '{
  "sql": "SELECT city, total_trips, total_revenue, avg_fare FROM city_ride_revenue WHERE city = '\''SanFrancisco'\'';"
}'
```

**Instant Result (<1ms):**
```json
{
  "statement_type": "SELECT",
  "data": {
    "view_name": "city_ride_revenue",
    "total_rows": 1,
    "rows": [
      {
        "city": "SanFrancisco",
        "total_trips": 2,
        "total_revenue": 60,
        "avg_fare": 30
      }
    ]
  },
  "execution_plan": "SelectPlan: ScanView('city_ride_revenue') -> PushdownFilter(city=SanFrancisco) -> Projection([city, total_trips, total_revenue, avg_fare]) -> Limit(100)",
  "plan_cached": true
}
```

---

## 📝 Supported Continuous SQL Syntax

StreamView features a custom parser designed specifically for continuous streaming workflows:

### 1. Create Lifetime Materialized View
```sql
CREATE MATERIALIZED VIEW view_name
[WITH (description = 'Optional text')]
AS SELECT
  group_column,
  COUNT(*) AS count_alias,
  SUM(field_name) AS sum_alias,
  AVG(field_name) AS avg_alias,
  MIN(field_name) AS min_alias,
  MAX(field_name) AS max_alias
FROM stream_name
GROUP BY group_column;
```

### 2. Create Tumbling Window View (Fixed Windows)
```sql
CREATE MATERIALIZED VIEW hourly_orders
AS SELECT
  region,
  COUNT(*) AS orders_count,
  SUM(total) AS revenue
FROM orders
GROUP BY region
TUMBLING WINDOW 1 HOUR;
```

### 3. Create Sliding Window View (Overlapping Windows)
```sql
CREATE MATERIALIZED VIEW rolling_metrics
AS SELECT
  country,
  AVG(latency) AS avg_latency
FROM telemetry
GROUP BY country
SLIDING WINDOW 5 MINUTES SLIDE 1 MINUTE;
```

### 4. Ad-Hoc Fast-Path Queries
```sql
-- Query all rows
SELECT * FROM view_name;

-- Query specific columns with pushdown filter
SELECT group_column, sum_alias FROM view_name WHERE group_column = 'target_value' LIMIT 10;
```

---

## 🧪 Testing & Benchmark Commands

### Run Unit and Integration Tests
```powershell
cd backend
go test -v ./...
```

### Verify Code Hygiene (`go vet`)
```powershell
cd backend
go vet ./...
```

### Run Performance Benchmarks
To run the automated query engine and memory benchmarks:
```powershell
cd backend
go test -run '^$' -bench . -benchmem ./internal/sqlparser
go test -run '^$' -bench . -benchmem ./internal/services
```

*Recent Benchmark Highlights:*
- **Pushdown Point Lookup**: `658 ns/op`, `472 B/op`, `8 allocs/op` (**751x speedup** over unoptimized scan).
- **Concurrent 8-Way Execution**: `2,453 ns/op` (~407,000 QPS) with 0 data races.
- **Plan Cache Lookup**: `44.7 ns/op` (`0 B/op`, `0 allocs/op`).

---

## 📈 Observability: Prometheus & Grafana

StreamView emits production-grade Prometheus metrics on `GET /metrics`.

- **Prometheus UI**: Open `http://localhost:9090`. Verify active targets under **Status > Targets**.
- **Grafana Dashboards**: Open `http://localhost:3001` (login: `admin` / `admin`).
- **Pre-provisioned Dashboard**: Navigate to **Dashboards > StreamView Engine Observability** to monitor:
  - Ingestion vs. processing throughput
  - Broker consumer group lag across partitions
  - Subsystem latencies (preview calculation, DB tx, offset commit)
  - Query engine QPS and plan-cache hit ratios
  - PostgreSQL connection pool utilization

---

## 🔌 REST & gRPC API Overview

### REST API Highlights
- `GET /api/v1/status` — Cluster operational status, active entities, storage health.
- `GET /api/v1/streams` / `POST /api/v1/streams` — Manage event stream catalogs.
- `POST /api/v1/streams/{id}/events` — Publish JSON events (supports `Idempotency-Key` header).
- `GET /api/v1/views` / `POST /api/v1/views` — Manage materialized views.
- `GET /api/v1/views/{id}/data` — Query live precomputed table data.
- `POST /api/v1/query/execute` — Execute ad-hoc or DDL SQL statements.

### gRPC API Highlights
- Service: `streamview.v1.StreamViewService` on port `50051`.
- Fast unary RPCs: `HealthCheck`, `GetStatus`, `CreateStream`, `IngestEvent`, `GetViewData`.
- High-throughput streaming RPC: `StreamEvents(stream StreamEventsRequest) returns (StreamEventsSummary)`.
- *Note: Server reflection is disabled. Use `grpcurl -proto backend/api/proto/v1/streamview.proto ...`.*

---

## ⚠️ Known Limitations & Security Considerations

1. **Security in Production**:
   - The default development configuration uses plain text credentials (`StreamView@2026`) and anonymous viewer access in Grafana. In production, provide strong secrets via environment variables or a secret vault.
   - The REST API currently operates without authentication middleware. Place StreamView behind a secure API gateway (e.g., Envoy, Kong, or Traefik) with mTLS or JWT validation.
2. **SQL Language Constraints**:
   - StreamView is an incremental stream processor, not a full OLAP database. It supports single group-by fields and single equality filters. `JOIN`, `ORDER BY`, `HAVING`, and nested subqueries are not supported.
3. **Partition Co-location**:
   - For materialized views grouped by a specific field, events should ideally be partitioned on that key in Redpanda so that a single worker owns all updates for a given group key.

---

## 📚 Documentation Index

For in-depth guides and tutorials, see the complete documentation suite in `docs/`:

- 📖 [**Dashboard User Guide**](docs/USER_GUIDE.md) — Step-by-step walkthrough of all 6 dashboard pages.
- 🛠️ [**Operations & Cluster Guide**](docs/OPERATIONS_GUIDE.md) — How to start, stop, scale, and manage StreamView nodes.
- 🚕 [**RideFlow Startup Use Case**](docs/UBER_LIKE_USE_CASE.md) — End-to-end tutorial using an Uber-like ride-hailing architecture.
- 🩺 [**Troubleshooting Runbook**](docs/TROUBLESHOOTING.md) — Non-destructive diagnostic workflows and error fixes.
- 📡 [**API & gRPC Developer Guide**](docs/API_AND_GRPC_GUIDE.md) — Complete endpoint schemas, Protobuf contracts, and code samples.
- 🎓 [**Architectural Deep Dive (`explain.md`)**](explain.md) — Comprehensive technical walkthrough for student developers.

---

*StreamView is developed and maintained as an advanced educational streaming materialized view engine.*
