# StreamView Phase 8: Distributed Worker Scaling, Partition Coordination, and Fault Tolerance

## 1. Executive Summary

StreamView Phase 8 transforms the single-instance streaming materialized view engine into a horizontally scalable, partition-coordinated distributed cluster. Workloads are distributed across independent worker processes consuming from Redpanda partition-assigned consumer groups (`streamview-engine-group`), while stateless API nodes handle client ingestion and query routing.

State consistency across independent operating system processes is guaranteed by PostgreSQL row-level locking (`SELECT ... FOR UPDATE`) coupled with an exact accumulator delta merge protocol. This ensures zero lost updates for `COUNT`, `SUM`, `AVG`, `MIN`, `MAX`, tumbling windows, and sliding windows under high concurrency, node failovers, and consumer group rebalances.

---

## 2. Cluster Architecture & Execution Modes

StreamView supports three execution modes controlled by the `STREAMVIEW_MODE` environment variable:

| Mode | Process Role | Network Ports Bound | Consumer Group Worker | Broker Producer |
| :--- | :--- | :--- | :--- | :--- |
| `combined` | Monolithic (default) | HTTP: 8080, gRPC: 50051 | Active (in-process) | Active |
| `api` | Stateless Ingest & Query | HTTP: 8080, gRPC: 50051 | Disabled | Active |
| `worker` | Partition Aggregator | Isolated Health/Metrics: 8081+ | Active (partition-assigned) | Disabled |

```
                       [Clients / Ingest Workload]
                                   │
                                   ▼
                   [StreamView API Node (Port 8080)]
                        STREAMVIEW_MODE=api
                                   │
              ┌────────────────────┴────────────────────┐
              │ Murmur2 Hash by stream_id               │
              ▼                                         ▼
   ┌─────────────────────────────────────────────────────────────┐
   │             Redpanda Message Broker (Port 9092)             │
   │               Topic: streamview.events                      │
   │      [Partition 0]       [Partition 1]       [Partition 2]  │
   └──────────┬─────────────────────┬───────────────────┬────────┘
              │                     │                   │
   ┌──────────┴──────────┐ ┌────────┴──────────┐ ┌──────┴──────────┐
   │  Worker Instance 1  │ │  Worker Instance 2 │ │ Standby Worker │
   │ (Health Port: 8081) │ │(Health Port: 8082)│ │ (Health: 8083)  │
   │ Assigned: P0, P1    │ │ Assigned: P2      │ │ Idle (Standby)  │
   └──────────┬──────────┘ └────────┬──────────┘ └─────────────────┘
              │                     │
              └──────────┬──────────┘
                         ▼
        [PostgreSQL Persistence (Port 5432)]
          SELECT ... FOR UPDATE + Delta Merge
          - processed_events (Deduplication)
          - view_aggregate_states
          - view_window_aggregate_states
                         ▲
                         │ Cache Miss Authoritative Sync
                         │
             [StreamView API Query Read]
```

---

## 3. Partition Coordination & Rebalancing Semantics

### 3.1. Consumer Group Coordination
- **Consumer Group ID:** `streamview-engine-group`
- **Rebalance Strategy:** Dynamic cooperative partition assignment managed by Redpanda Kafka-compatible group coordinator.
- **Heartbeat & Liveness:**
  - `HeartbeatInterval`: 3s
  - `SessionTimeout`: 10s
  - `RebalanceTimeout`: 30s
- **Commit Semantics:** Strict manual offset commits executed **only after** PostgreSQL transaction commit succeeds.

### 3.2. Worker Allocation Rules (3 Topic Partitions)
1. **1 Worker:** Assigned all 3 partitions (P0, P1, P2).
2. **2 Workers:** Worker 1 assigned 2 partitions; Worker 2 assigned 1 partition.
3. **3 Workers:** Each worker receives exactly 1 partition (P0, P1, P2) for linear horizontal throughput.
4. **4+ Workers:** Excess workers remain active in standby mode with 0 assigned partitions, ready for zero-downtime failover.

---

## 4. Cross-Process Concurrency & Database Merge Protocol

### 4.1. The Blind Upsert Problem
In single-instance architectures, in-memory accumulators hold the complete running state. In a multi-worker cluster, if Worker 1 and Worker 2 receive events for the same group key across different partitions, a blind upsert:
```sql
-- DANGEROUS: Causes lost updates in multi-worker environments
INSERT INTO view_aggregate_states (view_id, group_key, accumulators)
VALUES ($1, $2, $3)
ON CONFLICT (view_id, group_key)
DO UPDATE SET accumulators = EXCLUDED.accumulators;
```
overwrites the other worker's computed updates, causing data corruption.

### 4.2. StreamView Concurrency Merge Protocol
StreamView solves this through atomic PostgreSQL row-level locks and delta arithmetic:

1. **Insert Stub:**
   ```sql
   INSERT INTO view_aggregate_states (view_id, group_key, group_val, accumulators, updated_at)
   VALUES ($1, $2, $3, $4, NOW())
   ON CONFLICT (view_id, group_key) DO NOTHING;
   ```
2. **Lock Existing Row:**
   ```sql
   SELECT accumulators FROM view_aggregate_states
   WHERE view_id = $1 AND group_key = $2
   FOR UPDATE;
   ```
3. **Merge Deltas:**
   The worker calculates the delta $\Delta$ for the processed batch:
   - **COUNT:** $\text{Count}_{\text{new}} = \text{Count}_{\text{db}} + \Delta_{\text{count}}$
   - **SUM:** $\text{Sum}_{\text{new}} = \text{Sum}_{\text{db}} + \Delta_{\text{sum}}$
   - **AVG:** $\text{Sum}_{\text{new}} / \text{Count}_{\text{new}}$
   - **MIN:** $\min(\text{Min}_{\text{db}}, \text{Batch}_{\text{min}})$
   - **MAX:** $\max(\text{Max}_{\text{db}}, \text{Batch}_{\text{max}})$
4. **Update Row:**
   ```sql
   UPDATE view_aggregate_states
   SET accumulators = $1, updated_at = NOW()
   WHERE view_id = $2 AND group_key = $3;
   ```
5. **Atomic Counter Increment:**
   ```sql
   UPDATE views SET events_processed = events_processed + $1, updated_at = NOW() WHERE id = $2;
   ```

---

## 5. In-Memory State Synchronization

In `api` mode, the process handles queries without running an in-process Kafka consumer. When a client requests view data (`GET /api/v1/views/{id}/data`):
1. The API node inspects its local in-memory view state.
2. If the local state is empty (cache miss or restart), it queries `viewRepo.GetAggregateStates(ctx, viewID)` from PostgreSQL.
3. The authoritative state is deserialized and populated into memory via `RestoreAccumulatorStates`.
4. Subsequent requests are served with sub-millisecond latencies from the synchronized state.

---

## 6. Cluster Deployment Guides

### 6.1. Running via Windows PowerShell Scripts
Two scripts are provided in `scripts/`:

#### Start the Multi-Worker Cluster:
```powershell
.\scripts\run-cluster.ps1
```
This starts:
- `streamview-api`: Mode `api` on Port 8080 (gRPC: 50051)
- `streamview-worker-1`: Mode `worker` on Health/Metrics Port 8081
- `streamview-worker-2`: Mode `worker` on Health/Metrics Port 8082

#### Stop the Cluster:
```powershell
.\scripts\stop-cluster.ps1
```

### 6.2. Running via Docker Compose
```bash
# Start infrastructure and multi-worker cluster
docker compose --profile cluster up -d
```

### 6.3. Environment Variables Reference
| Variable | Description | Default | Example |
| :--- | :--- | :--- | :--- |
| `STREAMVIEW_MODE` | Process execution mode (`combined`, `api`, `worker`) | `combined` | `worker` |
| `STREAMVIEW_WORKER_ID` | Unique worker instance identifier | `streamview-standalone` | `streamview-worker-1` |
| `STREAMVIEW_WORKER_HEALTH_PORT` | Health and metrics HTTP port for worker | `8081` | `8082` |
| `STREAMVIEW_WORKER_CONCURRENCY` | Worker partition processing goroutines | `1` | `4` |
| `STREAMVIEW_WORKER_SHUTDOWN_TIMEOUT`| Graceful shutdown drain timeout | `15s` | `30s` |

---

## 7. Prometheus Metrics & Grafana Dashboards

StreamView exports low-cardinality Prometheus metrics scraped by Prometheus and displayed on Grafana:

| Metric Name | Type | Labels | Description |
| :--- | :--- | :--- | :--- |
| `streamview_active_worker_instances` | Gauge | `worker_id`, `mode` | Active worker instance heartbeat status (1=up, 0=down) |
| `streamview_worker_assigned_partitions` | Gauge | `worker_id` | Number of Kafka/Redpanda topic partitions assigned |
| `streamview_consumer_rebalances_total` | Counter | `group_id`, `status` | Total rebalance events observed by the consumer group |
| `streamview_consumer_rebalance_duration_seconds` | Histogram | | Latency of partition rebalancing operations |
| `streamview_consumer_restarts_total` | Counter | `worker_id` | Worker consumer loop failure restart counter |
| `streamview_worker_recovery_duration_seconds` | Histogram | | Latency of restoring state from PostgreSQL |
| `streamview_worker_shutdown_duration_seconds` | Histogram | | Latency of graceful worker shutdown and partition release |

### Grafana Dashboard Panel Layout
Grafana dashboard (`deployments/grafana/dashboards/streamview_dashboard.json`) includes **Row 200: Distributed Workers & Partition Coordination (Phase 8)**:
- **Panel 201:** Active Worker Instances (Stat gauge)
- **Panel 202:** Redpanda Broker Consumer Lag (Time series)
- **Panel 203:** Assigned Partitions per Worker (Bar gauge)
- **Panel 204:** Consumer Group Rebalances (Counter stat)
- **Panel 205:** Rebalance Latency Distribution (Histogram)

---

## 8. Verification & Benchmarks

### 8.1. Test Suite Verification
Run all Phase 8 distributed tests:
```powershell
go test -v -run TestPhase8 ./tests
```
Verified test scenarios:
1. `TestPhase8_ConsumerGroupPartitionCoordination`: Worker ID tracking, partition mapping, and metric recording.
2. `TestPhase8_ConcurrentMultiWorkerAggregationNoLostUpdates`: 3 concurrent workers merging into PostgreSQL with `SELECT ... FOR UPDATE`; verifies zero lost updates for COUNT, SUM, AVG, MIN, MAX.
3. `TestPhase8_WorkerFailoverAndPartitionRebalance`: Clean handover of partition offsets and state continuity during simulated worker crash.
4. `TestPhase8_CrashAfterDBCommitBeforeOffsetCommit`: Duplicate redelivery detection via `processed_events` deduplication table.
5. `TestPhase8_StandbyIdleWorkerBeyondPartitionCount`: Standby worker handles 0 assigned partitions without errors or deadlocks.
6. `TestPhase8_ApiOnlyModeStateRetrievalAndSyncOnCacheMiss`: Stateless API node correctly syncs state from PostgreSQL on cache miss.
7. `TestPhase8_ConfigValidationAllModes`: Configuration validation across `combined`, `api`, and `worker` modes.

### 8.2. Scaling Load Benchmark
Execute load benchmarks against the cluster:
```powershell
# Smoke benchmark against multi-worker cluster
.\backend\benchmark.exe -url http://localhost:8080 -profile smoke -mode cluster -cluster-workers 2

# High-throughput load test
.\backend\benchmark.exe -url http://localhost:8080 -profile high -workers 16 -events 2000 -cardinality 25 -mode cluster -cluster-workers 2
```
All emitted events are validated with 100% mathematical precision against computed ground truth.
