# 🎓 StreamView — The Complete Beginner-Friendly Architectural & Operational Tour

Welcome to **StreamView**! This document is written specifically for you as a student developer. It explains the entire project in clear, approachable English—starting with fundamental concepts, progressing through our real-world ride-hailing startup example (**RideFlow**), and breaking down how every layer of the system works together under the hood.

---

## 📑 Table of Contents

1. [The Big Picture: What is StreamView and Why Does It Exist?](#1-the-big-picture-what-is-streamview-and-why-does-it-exist)
2. [The Mental Model: Streams vs. Tables vs. Materialized Views](#2-the-mental-model-streams-vs-tables-vs-materialized-views)
3. [The RideFlow Running Example (Uber-Like Startup)](#3-the-rideflow-running-example-uber-like-startup)
4. [Layer-by-Layer Architectural Tour](#4-layer-by-layer-architectural-tour)
   - [Layer 1: The Go Backend Entry Point & Lifecycle](#layer-1-the-go-backend-entry-point--lifecycle)
   - [Layer 2: REST & gRPC Ingestion Layer](#layer-2-rest--grpc-ingestion-layer)
   - [Layer 3: Redpanda (Kafka) Event Log & Partitions](#layer-3-redpanda-kafka-event-log--partitions)
   - [Layer 4: Distributed Workers & Partition Balancing (Phase 8)](#layer-4-distributed-workers--partition-balancing-phase-8)
   - [Layer 5: In-Memory Incremental Streaming Engine](#layer-5-in-memory-incremental-streaming-engine)
   - [Layer 6: PostgreSQL Deduplication & State Snapshotting](#layer-6-postgresql-deduplication--state-snapshotting)
   - [Layer 7: Redis Caching & Invalidation](#layer-7-redis-caching--invalidation)
   - [Layer 8: The Continuous SQL Parser, Plan Optimizer & Cache (Phase 9)](#layer-8-the-continuous-sql-parser-plan-optimizer--cache-phase-9)
   - [Layer 9: Prometheus & Grafana Observability](#layer-9-prometheus--grafana-observability)
   - [Layer 10: The React 19 + TypeScript Dashboard](#layer-10-the-react-19--typescript-dashboard)
5. [Step-by-Step Hands-On Operations Handbook](#5-step-by-step-hands-on-operations-handbook)
6. [Continuous SQL Dialect & Syntax Guide](#6-continuous-sql-dialect--syntax-guide)
7. [Testing, Benchmarking, and Verifying the System](#7-testing-benchmarking-and-verifying-the-system)
8. [Troubleshooting & Student Developer FAQ](#8-troubleshooting--student-developer-faq)
9. [Summary Checklist for Interviews & Demos](#9-summary-checklist-for-interviews--demos)

---

## 1. The Big Picture: What is StreamView and Why Does It Exist?

To understand StreamView, let's look at how web applications traditionally calculate business metrics.

### The Old Way: Request-Time Batch Calculation
Imagine you run an on-demand ride-hailing company. You have a database table called `rides` with millions of completed passenger trips:

```
+------------+---------------+-------------+-----------+
| ride_id    | city          | fare_amount | status    |
+------------+---------------+-------------+-----------+
| sf_101     | SanFrancisco  | 35.50       | completed |
| ny_204     | NewYork       | 42.00       | completed |
| sf_102     | SanFrancisco  | 14.50       | completed |
| ... 5M more rows ...                                 |
+------------+---------------+-------------+-----------+
```

Every time the city operations manager opens their dashboard, the frontend runs this SQL query:
```sql
SELECT city, COUNT(*), SUM(fare_amount), AVG(fare_amount)
FROM rides
WHERE status = 'completed'
GROUP BY city;
```

#### What goes wrong?
1. **Full Table Scans**: The database has to scan millions of rows from disk to calculate the sum.
2. **High Latency**: The query takes 3 to 10 seconds to execute.
3. **Database Meltdown**: If 50 operations managers refresh their dashboards simultaneously, the database runs out of connections and CPU reaches 100%.

### The StreamView Way: Incremental Streaming Materialized Views
Instead of recomputing totals from scratch on every page load:
1. An event happens (e.g., driver finishes a ride for $35.50 in San Francisco).
2. The event arrives at **StreamView**.
3. StreamView holds a tiny data structure (an **accumulator**) in RAM for San Francisco:
   ```
   SanFrancisco: count = 100, sum = $3,500.00
   ```
4. StreamView updates the accumulator **in constant time ($O(1)$)**:
   ```
   count becomes 101
   sum becomes $3,535.50
   avg is calculated instantly: $3,535.50 / 101 = $35.00
   ```
5. When the dashboard asks for San Francisco's revenue, StreamView answers in **650 nanoseconds** ($0.00065$ milliseconds)!

---

## 2. The Mental Model: Streams vs. Tables vs. Materialized Views

| Concept | What It Is | Analogy | In StreamView |
| :--- | :--- | :--- | :--- |
| **Stream** | An unbounded, append-only log of immutable events ordered by time. | A rushing river where each water droplet is an event. | `completed_rides` stream |
| **Table** | The current state of the world at a single snapshot in time. | A photograph of the river. | PostgreSQL `streams`, `views` |
| **Materialized View** | A precomputed summary table continuously updated by incoming stream events. | A water gauge measuring the river's height in real time. | `city_ride_revenue` view |

---

## 3. The RideFlow Running Example (Uber-Like Startup)

Throughout this document, we use a fictional ride-hailing startup called **RideFlow**.

### RideFlow's Event Lifecycle:
1. `ride.requested` — Rider opens app and requests a car in San Francisco.
2. `ride.accepted` — Nearby driver accepts the trip.
3. `ride.started` — Rider gets into vehicle; trip timer starts.
4. `ride.completed` — Vehicle reaches destination; trip duration and fare are finalized.
5. `payment.completed` — Rider's credit card is charged.

### The Problem RideFlow Solves with StreamView:
RideFlow's dispatch and payment systems emit `ride.completed` JSON events. RideFlow needs to see:
- Real-time city revenue and trip volumes.
- 5-minute rolling surge pricing metrics.
- Driver earnings without overloading the production dispatch database.

---

## 4. Layer-by-Layer Architectural Tour

```
[Producers: RideFlow Dispatch]
              │ (HTTP POST / gRPC)
              ▼
[Layer 2: StreamView Ingestion API (:8080 / :50051)]
              │
              ▼
[Layer 3: Redpanda Distributed Broker (:9092)]
              │
              ▼ (Partition assignment)
[Layer 4: Distributed Workers (Phase 8)]
              │
              ├─► [Layer 5: In-Memory Incremental Engine] (O(1) Accumulators)
              │
              ├─► [Layer 6: PostgreSQL Persistence] (processed_events dedup)
              │
              └─► [Layer 7: Redis Cache & Invalidation]
              ▲
              │
[Layer 8: SQL Compiler & Plan Cache (Phase 9)] ◄── [Layer 10: React 19 Dashboard]
              │
[Layer 9: Prometheus (:9090) & Grafana (:3001)]
```

---

### Layer 1: The Go Backend Entry Point & Lifecycle
- **Source File**: [`backend/cmd/server/main.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/cmd/server/main.go)
- **Role**: Bootstraps configuration, connects to PostgreSQL and Redis, restores persisted views, starts background window cleaners, and launches HTTP/gRPC servers.
- **Graceful Fallback**: If PostgreSQL or Redis is not running locally, the server logs a warning and automatically falls back to thread-safe in-memory maps. It never crashes on startup.
- **Graceful Shutdown**: Catches `SIGINT` / `SIGTERM` (e.g. `Ctrl+C`), stops accepting requests, flushes broker writers, finishes in-flight database transactions, and closes connection pools safely.

---

### Layer 2: REST & gRPC Ingestion Layer
- **Source Files**: [`backend/internal/api/router.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/api/router.go), [`backend/internal/grpc/server.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/grpc/server.go)
- **REST Port**: `8080` (HTTP/1.1)
- **gRPC Port**: `50051` (HTTP/2 with Protobuf)
- **Schema Validation**: When an event arrives, the ingestion service checks that all fields marked `required: true` in the stream definition exist in the payload.
- **Idempotency**: Clients can pass an `Idempotency-Key` header (e.g., trip ID).

---

### Layer 3: Redpanda (Kafka) Event Log & Partitions
- **Source File**: [`backend/internal/broker/producer.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/broker/producer.go)
- **Broker**: Redpanda (a C++ drop-in replacement for Apache Kafka running on port `9092`).
- **Topic**: `streamview.events`.
- **Partitioning**: Events are partitioned by hashing the `stream_id`. All events for a stream flow into deterministic partitions to preserve order.
- **Durability**: Uses `RequiredAcks = RequireAll (-1)` and `Snappy` compression.

---

### Layer 4: Distributed Workers & Partition Balancing (Phase 8)
- **Source File**: [`backend/internal/broker/consumer.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/broker/consumer.go)
- **Modes**:
  - `combined`: 1 node does everything (API + Worker).
  - `api`: Ingests and routes events to Redpanda only.
  - `worker`: Consumes from Redpanda and updates materialized views.
- **Consumer Group**: `streamview-engine-group`. When you add a second worker, Redpanda automatically rebalances partitions between `worker-1` and `worker-2`.
- **Manual Offset Commit**: StreamView disables auto-commit (`CommitInterval: 0`). The worker only advances its Kafka offset **after** the PostgreSQL transaction successfully commits.

---

### Layer 5: In-Memory Incremental Streaming Engine
- **Source Files**: [`backend/internal/engine/engine.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/engine/engine.go), [`backend/internal/materializedview/view_state.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/materializedview/view_state.go)
- **Math**:
  - `COUNT`: $C_{new} = C_{old} + 1$
  - `SUM`: $S_{new} = S_{old} + X$
  - `AVG`: Calculated on read as $S / C$
  - `MIN`: $M_{new} = \min(M_{old}, X)$
  - `MAX`: $M_{new} = \max(M_{old}, X)$
- **Time Complexity**: $O(1)$ constant time. No locks are held across different group keys.

---

### Layer 6: PostgreSQL Deduplication & State Snapshotting
- **Source Files**: [`backend/internal/repository/postgres_view_repository.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/repository/postgres_view_repository.go), [`backend/internal/storage/migrations.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/storage/migrations.go)
- **Tables**:
  - `streams`: Stream catalogs and schema field definitions.
  - `views`: View metadata, group-by columns, and aggregate functions.
  - `view_aggregate_states`: Durable snapshot of accumulator JSON per `(view_id, group_key)`.
  - `processed_events`: Composite primary key `(stream_id, event_id)` preventing duplicate processing.
  - `view_window_aggregate_states`: Time-bucketed states for tumbling/sliding windows.

---

### Layer 7: Redis Caching & Invalidation
- **Source File**: [`backend/internal/cache/redis.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/cache/redis.go)
- **Role**: Caches materialized view JSON snapshots.
- **Pub/Sub Invalidation**: When a worker updates a view, it publishes an invalidation message on channel `streamview:channel:view_invalidation` so peer API nodes purge their local caches.

---

### Layer 8: The Continuous SQL Parser, Plan Optimizer & Cache (Phase 9)
- **Source Files**: [`backend/internal/sqlparser/parser.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/sqlparser/parser.go), [`backend/internal/sqlparser/compiler.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/sqlparser/compiler.go), [`backend/internal/sqlparser/plan.go`](file:///c:/Users/srinath/Downloads/Kali-Project/StreamView/backend/internal/sqlparser/plan.go)
- **Pushdown Plan**: When you query `WHERE city = 'SanFrancisco'`, StreamView skips scanning all cities and performs a single hash map lookup directly on key `SanFrancisco`.
- **Bounded Plan Cache**: Caches compiled plans with a 60-second TTL. Point lookups take **~650 nanoseconds**.
- **Stale-Plan Prevention**: Each cached plan checks `currentView.ID == p.TargetViewID && currentView.UpdatedAt.Equal(p.TargetViewUpdatedAt)`. If a peer node dropped and recreated the view, StreamView detects `ErrStalePlan` and self-heals by recompiling automatically.

---

### Layer 9: Prometheus & Grafana Observability
- **Prometheus UI**: `http://localhost:9090` (Scrapes `/metrics` every 2 seconds).
- **Grafana UI**: `http://localhost:3001` (Pre-provisioned dashboard: **StreamView Engine Observability**).
- **Key Metrics**:
  - `streamview_events_accepted_total`: Ingestion rate.
  - `streamview_events_processed_total`: Worker throughput.
  - `streamview_broker_consumer_lag`: Unread Kafka queue depth.
  - `streamview_plan_cache_lookups_total{result="hit"}`: Plan cache hits.

---

### Layer 10: The React 19 + TypeScript Dashboard
- **Dev Server**: `http://localhost:5173`
- **Pages**:
  1. **Overview**: Executive summaries and ECharts distribution charts.
  2. **Streams**: Schema inspector and interactive event publisher.
  3. **Materialized Views**: Aggregated table rows and live data charts.
  4. **Query Explorer**: Interactive SQL editor with execution plan viewer.
  5. **Monitoring**: Telemetry, lag, worker counts, and connection pools.
  6. **Settings**: Custom API URL, light/dark mode, and printable reports.

---

## 5. Step-by-Step Hands-On Operations Handbook

Follow these exact steps in your Windows PowerShell terminal:

### Step 1: Start Backing Services (Docker)
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView
docker compose -f deployments/docker-compose.yml up -d
```
Verify all 5 containers show `healthy`:
```powershell
docker compose -f deployments/docker-compose.yml ps
```

### Step 2: Build & Start Backend
```powershell
cd backend
go build -o server.exe ./cmd/server
.\server.exe
```

### Step 3: Start Frontend (New Terminal)
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend
npm install
npm run dev
```
Open **`http://localhost:5173`** in your browser.

### Step 4: Run Multi-Worker Cluster (Optional)
To test distributed worker scaling:
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView
.\scripts\run-cluster.ps1
```
To stop the cluster:
```powershell
.\scripts\stop-cluster.ps1
```

---

## 6. Continuous SQL Dialect & Syntax Guide

### 1. Creating a View
```sql
CREATE MATERIALIZED VIEW city_ride_revenue
AS SELECT
  city,
  COUNT(*) AS total_trips,
  SUM(fare_amount) AS total_revenue,
  AVG(fare_amount) AS avg_fare,
  MIN(fare_amount) AS min_fare,
  MAX(fare_amount) AS max_fare
FROM completed_rides
GROUP BY city;
```

### 2. Creating a Tumbling Window View
```sql
CREATE MATERIALIZED VIEW hourly_city_revenue
AS SELECT
  city,
  COUNT(*) AS trips_1h,
  SUM(fare_amount) AS revenue_1h
FROM completed_rides
GROUP BY city
TUMBLING WINDOW 1 HOUR;
```

### 3. Querying with Pushdown Filter
```sql
SELECT city, total_revenue, avg_fare
FROM city_ride_revenue
WHERE city = 'SanFrancisco'
LIMIT 10;
```

---

## 7. Testing, Benchmarking, and Verifying the System

### Run All Unit and Integration Tests
```powershell
cd backend
go test -v ./...
```
*100% of tests pass across all packages.*

### Run Static Analysis (`go vet`)
```powershell
cd backend
go vet ./...
```
*Exits with code 0 (clean).*

### Run Performance Benchmarks
```powershell
cd backend
go test -run '^$' -bench . -benchmem ./internal/sqlparser
```
*Results: Filtered point lookups execute in ~658 nanoseconds with 8 allocations.*

---

## 8. Troubleshooting & Student Developer FAQ

### Q1: Why does `/api/v1/status` say `"database": "in_memory"`?
**Answer**: The backend was started before PostgreSQL was ready or port `5433` was blocked. StreamView gracefully continued running in-memory. Verify Docker is running and restart `server.exe`.

### Q2: Why did `grpcurl` fail with `Symbol not found`?
**Answer**: Server reflection is disabled for security and binary size. Always pass `-proto backend/api/proto/v1/streamview.proto` when calling `grpcurl`.

### Q3: Why did my `JOIN` query fail with a syntax error?
**Answer**: StreamView is a streaming materialized view engine, not an OLAP database like Snowflake. It does not support joins or subqueries. Denormalize your JSON payloads before ingesting them.

---

## 9. Summary Checklist for Interviews & Demos

When demonstrating StreamView to an instructor or interviewer:
1. **Show the Problem**: Explain how scanning 10 million rows in PostgreSQL for a dashboard refresh is slow and expensive.
2. **Show Ingestion**: Send a `ride.completed` JSON event via the Streams page.
3. **Show the Materialized View**: Open the Materialized Views page to see the accumulator update instantly.
4. **Show Sub-Millisecond SQL**: Run a query in the Query Explorer and show the execution plan (`PushdownFilter` + `PlanCache: HIT` in <1ms).
5. **Show Observability**: Open Grafana on `:3001` to show live QPS and consumer lag.
6. **Show Fault Tolerance**: Stop and restart the server to demonstrate state recovery from PostgreSQL.

---

*StreamView demonstrates that modern streaming materialized views can be fast, lightweight, and completely self-hosted.*
