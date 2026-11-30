# 🩺 StreamView — Comprehensive Troubleshooting & Diagnostic Runbook

This runbook provides non-destructive diagnostic steps, log interpretation, and verified fixes for operational issues encountered while running **StreamView**.

> [!IMPORTANT]
> **Safety Rule**: Never delete Docker volumes (`docker compose down -v`) or drop PostgreSQL tables as routine troubleshooting. Always diagnose root causes using the non-destructive procedures documented below.

---

## 📑 Quick Reference Table

| Symptom | Primary Diagnostic Command | Section |
| :--- | :--- | :---: |
| Backend won't start / exits immediately | `.\server.exe` (inspect stderr output) | [§ 1](#1-backend-wont-start--exits-immediately) |
| Frontend won't start / dev server fails | `npm run build` | [§ 2](#2-frontend-wont-start--build-errors) |
| Port already in use (`8080`, `50051`, `5173`) | `netstat -ano \| findstr <port>` | [§ 3](#3-port-already-in-use) |
| Redpanda unavailable (`dial tcp :9092`) | `docker logs --tail 20 streamview-redpanda` | [§ 4](#4-redpanda--kafka-broker-unavailable) |
| PostgreSQL connection failure / degraded | `docker exec streamview-postgres pg_isready` | [§ 5](#5-postgresql-connection-failure--fallback) |
| Redis connection failure / disconnected | `docker exec streamview-redis redis-cli ping` | [§ 6](#6-redis-connection-failure) |
| Consumer lag increasing continuously | Check `streamview_broker_consumer_lag` in Prometheus | [§ 7](#7-consumer-lag-increasing) |
| Events accepted but view aggregates not updating | `GET /api/v1/views/{id}` (check `events_processed`)| [§ 8](#8-events-accepted-but-aggregates-not-updating) |
| Duplicate events processed unexpectedly | `SELECT count(*) FROM processed_events` | [§ 9](#9-duplicate-events--idempotency-issues) |
| Materialized view returns empty / zero rows | Compare event payload keys with view field definition | [§ 10](#10-materialized-view-returns-empty-or-zero-rows) |
| Continuous SQL parser syntax errors | Check SQL against supported grammar | [§ 11](#11-sql-parser-and-compiler-errors) |
| Stale query plan / cache out of sync | Check `streamview_plan_cache_lookups_total` | [§ 12](#12-stale-query-plans--plan-cache-issues) |
| API node cannot restore persisted state | Inspect `views` and `view_aggregate_states` tables | [§ 13](#13-api-node-cannot-restore-persisted-state) |
| Consumer group rebalance stalls | Check `streamview_consumer_rebalances_total` | [§ 14](#14-worker-rebalancing-problems) |
| Prometheus target down (`host.docker.internal:8080`) | `http://localhost:9090/api/v1/targets` | [§ 15](#15-prometheus-target-down) |
| Grafana panels display "No Data" | Check Prometheus datasource connectivity | [§ 16](#16-grafana-panels-empty) |
| gRPC connection failure / RPC error | Test with `grpcurl` using `-proto` flag | [§ 17](#17-grpc-connection-failures) |
| TypeScript build or type mismatch errors | `npm run build` in `frontend/` | [§ 18](#18-frontend-typescript-errors) |

---

## 1. Backend Won't Start / Exits Immediately

### Likely Causes
1. Invalid configuration (e.g., negative port or invalid `STREAMVIEW_MODE`).
2. Conflicting process already bound to HTTP port `8080` or gRPC port `50051`.
3. Database migration failure on boot.

### Safe Diagnostic Commands
```powershell
# Run the binary directly in terminal to observe immediate stderr:
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\backend
.\server.exe
```

### How to Interpret Output
- `level=ERROR msg="invalid configuration" error="invalid execution mode 'foo'"`: `STREAMVIEW_MODE` has an invalid value. Allowed: `combined`, `api`, `worker`.
- `bind: address already in use`: Another process is holding port `8080` or `50051`. (See [§ 3](#3-port-already-in-use)).
- `level=ERROR msg="database migration failure"`: PostgreSQL is unreachable or table permissions are missing.

### Non-Destructive Fix
1. Verify `.env` parameters.
2. If in development and PostgreSQL is temporarily offline, the server automatically falls back to in-memory mode without crashing.
3. Re-run: `.\server.exe`.

### Verification Step
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status" -Method GET
```
*Expected: HTTP 200 with `"status": "ok"`.*

---

## 2. Frontend Won't Start / Build Errors

### Likely Causes
1. Missing `node_modules` dependencies.
2. Port `5173` occupied by a previous Vite dev server.
3. Syntax or TypeScript typing mismatch.

### Safe Diagnostic Commands
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend
npm run build
```

### How to Interpret Output
- `Cannot find module ...`: Run `npm install` to install missing packages.
- `Port 5173 is in use`: Vite will automatically offer or pick port `5174`.

### Non-Destructive Fix
```powershell
npm install
npm run dev
```

### Verification Step
Open `http://localhost:5173` in your browser. Verify the dashboard loads and displays a green or amber status pill in the top header.

---

## 3. Port Already in Use

### Likely Causes
An orphaned `server.exe` instance from a previous run or another background daemon is holding port `8080`, `50051`, or `9090`.

### Safe Diagnostic Commands
```powershell
# Identify which PID owns port 8080:
netstat -ano | findstr ":8080"
```

Sample output:
```
TCP    0.0.0.0:8080           0.0.0.0:0              LISTENING       17684
```

### Non-Destructive Fix
Inspect the PID before terminating it to ensure you don't kill an unrelated system process:

```powershell
# Inspect process name
Get-Process -Id 17684

# If it is an old server.exe, terminate it safely:
Stop-Process -Id 17684 -Force
```

### Verification Step
```powershell
netstat -ano | findstr ":8080"
# Expected: No output (port is now free)
```

---

## 4. Redpanda / Kafka Broker Unavailable

### Likely Causes
1. Docker Desktop daemon is not running.
2. Redpanda container stopped or failed initial health check.
3. Container port `9092` is not mapped to Windows host `127.0.0.1`.

### Safe Diagnostic Commands
```powershell
# Check container status
docker ps -a --filter "name=streamview-redpanda"

# Inspect Redpanda internal cluster health
docker exec streamview-redpanda rpk cluster health
```

### How to Interpret Output
- `failed to connect to the docker API`: Docker Desktop service is stopped. Start Docker Desktop.
- `HEALTHY`: Redpanda broker is fully online and ready for traffic.

### Non-Destructive Fix
```powershell
docker compose -f deployments/docker-compose.yml restart redpanda
```

### Verification Step
```powershell
docker exec streamview-redpanda rpk topic list
```
*Expected: Displays `streamview.events` topic.*

---

## 5. PostgreSQL Connection Failure / Fallback

### Likely Causes
1. Container `streamview-postgres` is restarting or stopped.
2. Port mismatch (`POSTGRES_PORT` set to 5432 instead of 5433 host port).
3. Incorrect password or username in `.env`.

### Safe Diagnostic Commands
```powershell
# Test PostgreSQL readiness inside Docker container
docker exec streamview-postgres pg_isready -U streamview_user -d streamview_dev

# Inspect backend status endpoint
(Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status").database
```

### How to Interpret Output
- `accepting connections`: PostgreSQL is healthy.
- If status shows `"database": "in_memory"`, the backend could not connect at startup and safely fell back to thread-safe in-memory maps.

### Non-Destructive Fix
1. Verify port in `.env`: `POSTGRES_PORT=5433` (since host port maps `5433 -> 5432`).
2. Restart backend: `.\server.exe`.

### Verification Step
```powershell
(Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status").database
# Expected: "connected"
```

---

## 6. Redis Connection Failure

### Likely Causes
1. `streamview-redis` container stopped.
2. `REDIS_PORT` configured to container port `6379` instead of host port `6380`.

### Safe Diagnostic Commands
```powershell
docker exec streamview-redis redis-cli ping
```

### Non-Destructive Fix
Ensure `.env` contains:
```ini
REDIS_PORT=6380
REDIS_URL=redis://localhost:6380/0
```
Restart backend server process.

---

## 7. Consumer Lag Increasing

### Likely Causes
1. High ingestion volume exceeding single-worker commit capacity.
2. Worker process crashed or stopped.
3. Slow database disk I/O slowing down PostgreSQL commits.

### Safe Diagnostic Commands
```powershell
# Query current consumer group lag via Prometheus:
(Invoke-RestMethod -Uri "http://localhost:9090/api/v1/query?query=streamview_broker_consumer_lag").data.result
```

### Non-Destructive Fix
Scale consumer processing horizontally by launching an additional worker:
```powershell
# Start Worker 2 in a new terminal:
cd backend
$env:STREAMVIEW_MODE="worker"
$env:WORKER_ID="worker-2"
$env:WORKER_HEALTH_PORT="8082"
.\server.exe
```
*Redpanda will automatically rebalance partitions across both workers.*

### Verification Step
Observe `streamview_broker_consumer_lag` in Grafana; lag will trend downward to `0`.

---

## 8. Events Accepted but Aggregates Not Updating

### Likely Causes
1. No materialized view is linked to the stream receiving events.
2. Event field names do not match the view's aggregate field names.
3. For windowed views, event timestamps are older than the watermark and dropped by the late-event policy.

### Safe Diagnostic Commands
```powershell
# 1. Check if the view is counting events:
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/views" -Method GET | Select-Object id, name, stream_id, events_processed

# 2. Inspect late event audits:
docker exec -it streamview-postgres psql -U streamview_user -d streamview_dev -c "SELECT * FROM late_event_audits ORDER BY created_at DESC LIMIT 5;"
```

### Non-Destructive Fix
1. Inspect the stream's schema fields vs your event payload. Ensure casing matches (`fare_amount` vs `fareAmount`).
2. Ingest a test event with a current UTC timestamp.

---

## 9. Duplicate Events / Idempotency Issues

### Likely Causes
Producer submits events without `Idempotency-Key` or `X-Idempotency-Key` headers, causing the backend to generate random event IDs.

### Safe Diagnostic Commands
```powershell
docker exec -it streamview-postgres psql -U streamview_user -d streamview_dev -c "SELECT count(*), stream_id FROM processed_events GROUP BY stream_id;"
```

### Non-Destructive Fix
Configure your producing application to supply a deterministic `Idempotency-Key` header (e.g., `ride_id` or `payment_id`).

---

## 10. Materialized View Returns Empty or Zero Rows

### Likely Causes
1. No events have been ingested into the associated stream since the view was created.
2. View is grouped by a field that is absent or null in all event payloads.

### Safe Diagnostic Commands
```powershell
# Inspect raw view data:
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/views/<view_id>/data" -Method GET
```

### Non-Destructive Fix
Publish an event containing non-null values for the group-by field and aggregate target fields.

---

## 11. SQL Parser and Compiler Errors

### Common Error Messages
- `syntax error: statement must begin with CREATE MATERIALIZED VIEW or SELECT`: Statements like `INSERT`, `UPDATE`, `ALTER`, or `DELETE` are unsupported.
- `invalid syntax: expected column name after GROUP BY`: Multiple group columns are unsupported. Use a single column.
- `unsupported SQL statement: JOIN`: Relational joins are unsupported. Denormalize your stream payload prior to ingestion.

---

## 12. Stale Query Plans / Plan Cache Issues

### Likely Causes
A peer node deleted and recreated a materialized view with different columns while this node was temporarily disconnected.

### Resolution (Built-in Phase 9 Self-Healing)
StreamView's `SelectPlan.Execute` validates:
`currentView.ID != p.TargetViewID || !currentView.UpdatedAt.Equal(p.TargetViewUpdatedAt)`
If a mismatch is detected, it returns `ErrStalePlan`, invalidates the cached entry, and automatically recompiles against the new generation on the fly.

---

## 13. API Node Cannot Restore Persisted State

### Likely Causes
Backend was booted with in-memory fallback because PostgreSQL was unreachable, so previously persisted views could not be loaded into memory.

### Safe Diagnostic Commands
```powershell
(Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status").database
```

### Non-Destructive Fix
1. Ensure `streamview-postgres` is healthy: `docker compose ps`.
2. Restart backend: `.\server.exe`. Look for log line:
   `materialized views state restored from PostgreSQL restored_views=N`.

---

## 14. Worker Rebalancing Problems

### Likely Causes
A worker process crashed abruptly without completing its shutdown hook, leaving its consumer group partition lock active until broker session timeout.

### Safe Diagnostic Commands
```powershell
docker exec streamview-redpanda rpk group describe streamview-engine-group
```

### Non-Destructive Fix
Redpanda will automatically detect the dead consumer after `SessionTimeout` (typically 10 to 30 seconds) and trigger an automatic rebalance, assigning unowned partitions to remaining live workers.

---

## 15. Prometheus Target Down

### Likely Causes
Prometheus container cannot resolve `host.docker.internal:8080`.

### Safe Diagnostic Commands
Open `http://localhost:9090/targets` in your browser.

### How to Interpret Output
- `State: UP`: Healthy.
- `State: DOWN` (`dial tcp ... connection refused`): Backend is not listening on host port `8080`. Verify `.\server.exe` is running.

---

## 16. Grafana Panels Empty

### Likely Causes
1. Prometheus datasource proxy timeout.
2. No traffic has been sent to the backend yet (rates over `[30s]` evaluate to 0).

### Non-Destructive Fix
1. Open Grafana: `http://localhost:3001` (login: `admin` / `admin`).
2. Go to **Connections > Data Sources > Prometheus > Save & Test**. Verify green checkmark.
3. Ingest a batch of test events to generate non-zero rate metrics.

---

## 17. gRPC Connection Failures

### Likely Causes
1. Client trying to use Server Reflection, which is disabled.
2. Missing `-proto` flag in `grpcurl`.

### Non-Destructive Fix
Always pass the `.proto` path when using `grpcurl`:
```powershell
grpcurl -plaintext -proto backend/api/proto/v1/streamview.proto localhost:50051 streamview.v1.StreamViewService/GetStatus
```

---

## 18. Frontend TypeScript Errors

### Safe Diagnostic Commands
```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend
npm run build
```

Verify that all model interfaces in `frontend/src/types/api.ts` match backend JSON contracts.

---

*For detailed API request and response formats, see the [API & gRPC Guide](API_AND_GRPC_GUIDE.md).*
