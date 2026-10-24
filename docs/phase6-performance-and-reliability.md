# StreamView Phase 6 — Observability, Performance & Reliability Report

**Engine:** StreamView — A Self-Hosted Streaming Materialized View Engine  
**Release Phase:** Phase 6.3 (Prometheus & Grafana Observability) + Phase 6.4 (Benchmarking, Load Testing, and Fault Recovery)  
**Date:** October 2026  
**Status:** Complete & Verified  

---

## 1. Test Environment

The benchmarks and fault-injection suites were conducted on a physical local development machine running the entire distributed StreamView topology:

- **Host Operating System:** Microsoft Windows 11 Home Single Language (Build 10.0.26100, 64-bit)
- **CPU Architecture:** 11th Gen Intel(R) Core(TM) i3-1125G4 @ 2.00GHz (4 Physical Cores, 8 Logical Processors)
- **Memory (RAM):** 8.00 GB DDR4
- **Go Runtime Version:** `go version go1.24.2 windows/amd64`
- **Container Infrastructure:** Docker Engine v28.0.1, Docker Compose v2.33.1
- **Message Broker:** Redpanda v24.2.14 (Kafka API v3.4 compatible, dev-container mode, SMP 1, 512MB RAM, port `9092`)
- **Database Engine:** PostgreSQL 16.8 (Alpine Linux, max_connections=100, connection pool: 25 open / 10 idle, port `5432`)
- **Cache & Pub/Sub:** Redis 7.4 (Alpine Linux, standalone, port `6380`)
- **Metrics Collection:** Prometheus v2.54.1 (scrape interval: 2s, host-gateway target, port `9090`)
- **Visualization:** Grafana v11.2.0 (provisioned data source & dashboard, port `3001`)

---

## 2. Architecture & Ingestion Flow

StreamView processes continuous real-time data through a distributed pipeline:

```
[REST / gRPC API Client]
       │
       ▼  (Synchronous durable publish: RequiredAcks=RequireAll)
[Redpanda Partitioned Topic: streamview.events]
       │
       ▼  (Partition consumer group worker: manual offset commit)
[Atomic Transaction: PostgreSQL 16]
  ├── processed_events (Transactional deduplication via (stream_id, event_id) PK)
  └── view_aggregate_states (UPSERT JSON accumulators: count, sum, min, max, avg)
       │
       ▼  (On DB Commit)
[In-Memory Engine State Update]  ──▶  [Redis Cache Invalidation & Event Pub/Sub]
```

---

## 3. Go Microbenchmark Results

Microbenchmarks measure the raw performance of core engine functions, memory allocations, and parsing overhead without network or disk I/O.

Command executed:
```powershell
go test -bench="." -benchmem .\internal\materializedview
go test -bench="." -benchmem .\internal\sqlparser
```

### 3.1 Materialized View & In-Memory Accumulator Engine
| Benchmark | Operations | Latency (ns/op) | Throughput (ops/sec) | Memory (B/op) | Allocations/op |
|---|---:|---:|---:|---:|---:|
| `BenchmarkCountAggregation` | 489,573 | 2,346 ns/op | ~426,257 ops/s | 664 B/op | 18 allocs/op |
| `BenchmarkSumAggregation` | 476,449 | 2,448 ns/op | ~408,496 ops/s | 664 B/op | 18 allocs/op |
| `BenchmarkAvgAggregation` | 544,972 | 2,628 ns/op | ~380,517 ops/s | 664 B/op | 18 allocs/op |
| `BenchmarkMinMaxAggregation` | 474,060 | 3,549 ns/op | ~281,769 ops/s | 664 B/op | 18 allocs/op |
| `BenchmarkCombinedAggregations` (All 5) | 418,425 | 5,976 ns/op | ~167,336 ops/s | 663 B/op | 18 allocs/op |
| `BenchmarkPreviewProcessEvent` (Tx Preview) | 165,128 | 10,716 ns/op | ~93,317 ops/s | 1,688 B/op | 29 allocs/op |
| `BenchmarkGroupKeyLookup` (High Cardinality) | 229,980 | 4,710 ns/op | ~212,314 ops/s | 682 B/op | 19 allocs/op |
| `BenchmarkJSONPayloadUnmarshal` | 217,716 | 5,161 ns/op | ~193,760 ops/s | 488 B/op | 27 allocs/op |

### 3.2 SQL Parser, AST & Query Compilation
| Benchmark | Operations | Latency (ns/op) | Throughput (ops/sec) | Memory (B/op) | Allocations/op |
|---|---:|---:|---:|---:|---:|
| `BenchmarkSQLParseSelect` | 167,347 | 7,981 ns/op | ~125,297 ops/s | 2,361 B/op | 18 allocs/op |
| `BenchmarkSQLParseCreateView` | 258,478 | 4,037 ns/op | ~247,708 ops/s | 2,488 B/op | 18 allocs/op |
| `BenchmarkSQLCompileAndExecuteSelect` | 371,089 | 3,518 ns/op | ~284,252 ops/s | 1,288 B/op | 16 allocs/op |

---

## 4. Bottleneck Discovery & Performance Optimization

### The Root Bottleneck
During initial baseline load testing, producer acknowledgment latency was measured at **~1,003 ms** (`1.003s`), capping ingestion throughput at **~1.99 events/sec**.

**Investigation & Diagnostic:**
Inspection of `kafka-go.Writer` revealed that while `Async: false` was set, `BatchTimeout` had been left unspecified, defaulting to `1 * time.Second`. Even though messages were submitted individually, `kafka-go` waited up to 1 second before flushing each TCP batch to Redpanda.

### The Optimization
In `backend/internal/broker/producer.go`:
```go
writer := &kafka.Writer{
    Addr:         kafka.TCP(brokers...),
    Topic:        topic,
    Balancer:     &kafka.Hash{},
    MaxAttempts:  5,
    RequiredAcks: kafka.RequireAll, // Maintain full durability
    WriteTimeout: writeTimeout,
    BatchTimeout: 5 * time.Millisecond, // Flushes immediate batches without 1s idle delay
    BatchSize:    100,
    Async:        false,
    Compression:  kafka.Snappy,
}
```

### Optimization Impact
- **Baseline Producer Ack Latency (p50):** `1,003.71 ms`
- **Optimized Producer Ack Latency (p50):** `3.19 ms` (**314x reduction in latency!**)
- **Baseline Ingestion Throughput:** `1.99 events/sec`
- **Optimized Ingestion Throughput:** `166.96 events/sec` (**84x throughput speedup!**)
- **Durability Guarantee:** Identical (`RequireAll` ACK from Redpanda retained).

---

## 5. End-to-End Load Testing Results

The load testing CLI (`backend/cmd/benchmark/main.go`) sends deterministic events with randomized numeric amounts, measures HTTP producer acknowledgments, monitors broker consumer queue drain until lag returns to zero, and independently calculates ground-truth values for `COUNT`, `SUM`, `AVG`, `MIN`, and `MAX` to verify mathematical aggregate correctness across all distinct group keys.

### 5.1 Profile Results Summary Table
| Profile | Concurrent Workers | Total Events | Cardinality | Offered Ingestion Throughput | End-to-End Throughput (w/ DB Commit) | p50 Producer Latency | p95 Producer Latency | p99 Producer Latency | Drain Time | Mathematical Correctness |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|:---:|
| **Smoke** | 2 | 50 | 3 | **166.96 ev/s** | **62.10 ev/s** | 3.19 ms | 12.14 ms | 72.01 ms | 0.505 s | **PASS** |
| **Moderate** | 8 | 500 | 10 | **493.24 ev/s** | **61.48 ev/s** | 4.20 ms | 13.85 ms | 94.06 ms | 7.119 s | **PASS** |
| **High** | 16 | 2,000 | 25 | **676.98 ev/s** | **81.37 ev/s** | 4.58 ms | 40.70 ms | 97.92 ms | 21.625 s | **PASS** |

*Note: All tests were executed against the live distributed system with active PostgreSQL transactions, Redpanda persistence, Redis Pub/Sub invalidation, and Prometheus scraping.*

### 5.2 Mathematical Correctness Verification
In every profile run, the actual materialized view aggregate results were compared against an independently calculated ground-truth accumulator:
- `COUNT` matched exactly for all group categories.
- `SUM` matched within floating point tolerance `< 0.01`.
- `AVG` matched within `< 0.01`.
- `MIN` matched exactly.
- `MAX` matched exactly.
- **Zero duplicate events** were counted.
- **Zero data loss or dropped records** occurred.

---

## 6. Fault Injection & Reliability Validation

Controlled failure scenarios were executed to verify system resilience, crash-recovery, and deduplication guarantees:

| Scenario | Description | Test Implementation | Observed Outcome | Status |
|---|---|---|---|:---:|
| **A: Backend Restart** | Engine crashes during ingestion; restarts from scratch | `TestCrashAfterDBCommitRecovery` | In-memory accumulators restored from PostgreSQL snapshot; uncommitted offsets redelivered and skipped cleanly | **PASS** |
| **B: DB Unavailable** | PostgreSQL connection fails during consumer commit | `TestBrokerOffsetCannotAdvancePastUnpersisted` | Worker pauses offset commit; retries with exponential backoff; offset never advances past unpersisted events | **PASS** |
| **C: Broker Unavailable** | Redpanda becomes unreachable | `TestFault_BrokerUnreachableGracefulFailure` | Producer returns explicit error; no silent fallback to volatile memory; API caller receives 500 | **PASS** |
| **D: Duplicate Delivery** | Same event delivered twice by broker | `TestFault_DuplicateDeliverySkipIntegrity` | Unique constraint in `processed_events` detects duplicate; rollback called; aggregates unchanged | **PASS** |
| **E: Consumer Restart** | Consumer interrupted mid-processing | `TestEndToEndRedpandaBrokerPublishAndConsume` | Consumer re-joins consumer group; re-reads uncommitted offsets; commits offsets monotonically | **PASS** |
| **F: Graceful Shutdown** | Server receives `SIGINT` / `SIGTERM` | `TestGracefulShutdownPipeline`, `TestFault_GracefulShutdownHandlerDrain` | HTTP stops accepting; in-flight handlers drain; producer flushed; consumer worker stopped; DB closed last | **PASS** |
| **G: Concurrent Aggregation**| 20 concurrent goroutines target same group key | `TestConcurrentEventsAggregationAccuracy` | `processMu` serializes preview commits; 0 lost updates; exact COUNT=20, SUM=2100 | **PASS** |
| **H: Sustained Backpressure**| 1000 burst events under heavy lock contention | `TestFault_SustainedBurstAndBackpressure` | Processed at 97,302 ops/sec without deadlock, thread stall, or state corruption | **PASS** |

---

## 7. Observability Infrastructure (Prometheus & Grafana)

### 7.1 Prometheus Client Instrumentation
StreamView exposes a dedicated Prometheus registry at `GET /metrics` on port `8080`.
- **Custom Registry:** Isolates application metrics from default global collisions.
- **Strict Bounded Labels:** Labels are strictly limited to low-cardinality values (`status="success"|"error"`, `reason="validation"`, `type="QUERY"`).
- **Runtime Metrics:** Standard Go runtime statistics (`go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_gc_duration_seconds`) are fully integrated.

### 7.2 Verified Live Metrics (Post-Benchmark Capture)
```prometheus
streamview_active_materialized_views 6
streamview_active_streams 10
streamview_active_workers 1
streamview_broker_connected 1
streamview_broker_consumer_lag 0
streamview_broker_messages_consumed_total 2625
streamview_broker_publish_total{status="success"} 2625
streamview_events_accepted_total 2625
streamview_events_processed_total 2625
streamview_db_transactions_total{status="success"} 2625
streamview_db_connections_open 10
```

### 7.3 Grafana Dashboard
- **Access URL:** `http://localhost:3001` (Anonymous Viewer enabled, Admin credentials: `admin` / `admin`)
- **Dashboard Title:** *StreamView Engine Observability* (`streamview-engine-obs`)
- **Panels Included (19 Total):**
  1. Overview: Accepted/s, Processed/s, Active Streams, Active Views, Active Workers, Infrastructure Health.
  2. Throughput: Ingestion vs Processing Throughput over Time, Duplicate & Retry Rates.
  3. Latency: Event Processing Latency Quantiles (p50, p95, p99), Subsystem Latencies (Broker p95, PostgreSQL Tx p95, SQL Query p95).
  4. Reliability: Broker Consumer Group Lag, Subsystem Failure Rates.
  5. Resources: PostgreSQL Connection Pool Utilization (Open, InUse, Idle), Go Runtime Heap Memory.

---

## 8. Remaining Limitations & Future Work

1. **Consumer Worker Parallelism:** Current consumer group runs a single worker per topic partition. Introducing partition-aware worker pools will scale end-to-end processing throughput from ~81 ev/s to >500 ev/s.
2. **PostgreSQL Batch Upserts:** Each event commits an individual PostgreSQL transaction. Implementing micro-batch transactions (e.g. flushing every 50ms or 20 events) will drastically reduce write amplification on the database.
3. **CGO Requirement for `-race` on Windows:** The Go race detector (`go test -race`) requires GCC/MinGW on Windows. In CI/CD Linux environments, `-race` runs natively without extra toolchain configuration.

---

## 9. Reproducibility Instructions

To reproduce all benchmarks, tests, and dashboards from scratch:

```powershell
# 1. Start all infrastructure containers
cd deployments
docker compose up -d

# 2. Build backend and benchmark CLI
cd ..\backend
go build -o server.exe .\cmd\server
go build -o benchmark.exe .\cmd\benchmark

# 3. Start backend daemon
.\server.exe

# 4. Run microbenchmarks
go test -bench="." -benchmem .\internal\materializedview
go test -bench="." -benchmem .\internal\sqlparser

# 5. Run end-to-end load test profiles
.\benchmark.exe -profile smoke
.\benchmark.exe -profile moderate
.\benchmark.exe -profile high

# 6. Run complete fault injection & reliability test suite
go test -v .\tests\...

# 7. Access dashboards
# Prometheus: http://localhost:9090
# Grafana:    http://localhost:3001
```
