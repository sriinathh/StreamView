# StreamView Phase 9: Query Engine Optimization — Architectural Audit

## 1. Executive Summary

This document establishes the verified architectural audit of the StreamView query engine as implemented across Phases 1–8. Every statement in this document reflects verified code paths in the repository (`C:\Users\srinath\Downloads\Kali-Project\StreamView`), distinguishing empirical facts from optimization hypotheses.

---

## 2. Detailed Audit of the Existing Query Engine

### 2.1. Query Lifecycle: From Parsing to Execution
1. **Entry Points:**
   - **HTTP REST API:** `POST /api/v1/query/execute` (handled by `APIHandler.ExecuteQuery` in `backend/internal/api/handler.go`).
   - **Direct Service Call:** `Compiler.CompileAndExecute(ctx, sqlStr)` in `backend/internal/sqlparser/compiler.go`.
2. **Lexing and Parsing:**
   - `sqlparser.ParseSQL(sqlStr)` initializes a `Lexer` in `backend/internal/sqlparser/lexer.go`, scanning tokens (`TokenCreate`, `TokenMaterialized`, `TokenView`, `TokenSelect`, `TokenFrom`, `TokenWhere`, `TokenLimit`, `TokenIdentifier`, etc.).
   - `Parser.Parse()` builds a `ParsedQuery` containing either a `*CreateMaterializedViewStmt` or `*SelectStmt`.
3. **Execution Routing:**
   - If `StatementTypeCreateView`: Resolves target stream by name via `streamRepo.GetByName(ctx, stmt.StreamName)`, validates field types against stream schema, converts AST to `models.CreateViewRequest`, and calls `viewService.CreateView`.
   - If `StatementTypeSelect`: Passes `*SelectStmt` to `compiler.executeSelect(ctx, stmt)`.
4. **Select Execution Steps:**
   - **Step 1 (View Resolution):** Calls `c.viewService.ListViews(ctx)`, which returns all views, and performs a sequential scan over the slice comparing `v.Name` or `v.ID` with `stmt.From`.
   - **Step 2 (Data Retrieval):** Calls `c.viewService.GetViewData(ctx, targetView.ID)` to retrieve all rows for the view.
   - **Step 3 (In-Memory Filtering):** If `stmt.WhereCol` and `stmt.WhereVal` are present, sequentially iterates over all rows and evaluates `fmt.Sprintf("%v", val) == stmt.WhereVal`.
   - **Step 4 (Projection):** If specific columns are requested (`stmt.Columns[0] != "*"`), iterates through the filtered rows and allocates a new `map[string]any` per row containing only the projected columns.
   - **Step 5 (Limit):** Slices the result slice if `stmt.Limit > 0 && len(filteredRows) > stmt.Limit`.
   - **Step 6 (Result Construction):** Wraps results into `models.ViewDataResponse` inside `SQLQueryResult`.

---

### 2.2. Materialized View Resolution
- **Current Mechanism:**
  - In `compiler.go` (`executeSelect`), the engine calls `c.viewService.ListViews(ctx)`.
  - `viewService.ListViews` checks Redis cache key `streamview:views:list` (TTL 60s); on cache miss, queries `engine.ListViews()`.
  - The compiler then iterates through the returned slice comparing `strings.EqualFold(v.Name, stmt.From) || v.ID == stmt.From`.
- **Verified Inefficiency:** Calling `ListViews` retrieves every registered view definition across the entire engine just to resolve one view. For systems with many materialized views, this creates redundant serialization and allocation overhead.
- **Available Alternative:** `viewRepo.GetByName(ctx, name)` and `engine.GetViewState(id)` already exist and provide direct $O(1)$ lookups.

---

### 2.3. Aggregate Data Storage and Retrieval
- **In-Memory Storage (`materializedview.ViewState`):**
  - **Lifetime Views:** Stored in `vs.rows map[string]*rowState` protected by `vs.mu sync.RWMutex`.
  - **Windowed Views:** Stored in `vs.windowRows map[string]map[string]*rowState` (windowKey -> groupKey -> rowState) and `vs.windows map[string]models.Window`.
  - Each `rowState` contains `groupVal any` and `accumulators map[string]*accumulator` (mapping alias -> `*accumulator` containing `count`, `sum`, `min`, `max`, `hasVal`).
- **Persistent Storage (PostgreSQL):**
  - Lifetime views: `view_aggregate_states` table (`view_id`, `group_key`, `group_val`, `accumulators`, `updated_at`). Primary Key: `(view_id, group_key)`.
  - Windowed views: `view_window_aggregate_states` table (`view_id`, `window_start`, `window_end`, `window_key`, `group_key`, `group_val`, `accumulators`, `status`, `updated_at`). Primary Key: `(view_id, window_start, window_end, group_key)`.
- **Retrieval Path:**
  - `GetViewData` in `view_service.go` retrieves data from Redis if cached.
  - On cache miss, retrieves state from in-memory engine `vs.GetRows()`.
  - If in multi-worker mode or if view state is not in memory (e.g. API-only node), synchronizes authoritative state from PostgreSQL via `viewRepo.GetAggregateStates(ctx, viewID)`.

---

### 2.4. PostgreSQL Database Queries
PostgreSQL is used for durable persistence and cross-worker consistency:
1. `views`: Table storing view definitions and metadata.
   - `SELECT ... FROM views WHERE id = $1` (`GetByID`)
   - `SELECT ... FROM views WHERE name = $1` (`GetByName`)
   - `SELECT ... FROM views ORDER BY created_at DESC` (`List`)
   - `UPDATE views SET events_processed = events_processed + $1, updated_at = NOW() WHERE id = $2`
2. `view_aggregate_states` (Lifetime view accumulators):
   - `SELECT group_key, group_val, accumulators FROM view_aggregate_states WHERE view_id = $1 ORDER BY group_key ASC`
   - `SELECT accumulators FROM view_aggregate_states WHERE view_id = $1 AND group_key = $2 FOR UPDATE` (Phase 8 lock & merge)
   - `INSERT INTO view_aggregate_states ... ON CONFLICT (view_id, group_key) DO UPDATE`
3. `view_window_aggregate_states` (Windowed view accumulators):
   - `SELECT window_start, window_end, window_key, group_key, group_val, accumulators FROM view_window_aggregate_states WHERE view_id = $1 ORDER BY window_start ASC, group_key ASC`
   - `SELECT accumulators FROM view_window_aggregate_states WHERE view_id = $1 AND window_start = $2 AND window_end = $3 AND group_key = $4 FOR UPDATE`
4. `processed_events`: Deduplication table queried during transactional event commits:
   - `INSERT INTO processed_events (stream_id, event_id, partition, offset_num, status) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`

---

### 2.5. Redis Cache Usage
Redis (`internal/cache/redis.go`) provides caching and invalidation:
1. `streamview:views:list` (TTL: 60s): Cached list of all materialized views.
2. `streamview:streams:list` (TTL: 60s): Cached list of all streams.
3. `streamview:stream:{id}` (TTL: 60s): Cached stream definition.
4. `streamview:view:{id}:data` (TTL: 15s): Cached JSON response of all computed projection rows for a materialized view (`models.ViewDataResponse`).

---

### 2.6. Cache Invalidation Mechanics
- Invalidation is currently triggered on write events:
  - When an event is processed and updates a view in `ConsumerGroupWorker` (`consumer.go` line 395):
    `c.cache.Del(ctx, cache.KeyViewData(u.ViewID))`
  - When an event is ingested directly in monolithic/combined mode (`stream_service.go` line 189):
    `s.cache.Del(ctx, cache.KeyViewData(u.ViewID))`
  - When a view is created or deleted (`view_service.go` lines 142, 188):
    `s.cache.Del(ctx, cache.KeyViewsList, cache.KeyViewData(id))`

---

### 2.7. Concurrent API Reads vs. Worker Updates
- **Authoritative State Source:** PostgreSQL contains the authoritative aggregate state.
- **In-Memory Engine Concurrency:**
  - `ViewState.mu` is a `sync.RWMutex`.
  - `GetRows()` acquires `vs.mu.RLock()` to render rows into a newly allocated slice.
  - Event processing acquires `vs.processMu.Lock()` to serialize local preview-commit steps, and `vs.mu.Lock()` to apply in-memory updates after PostgreSQL transaction commit succeeds.
- **Cross-Process Coordination:**
  - Workers update PostgreSQL using row-level locks (`SELECT ... FOR UPDATE`), ensuring serializability.
  - When an API node reads view data, it checks Redis. If Redis key is invalidated, it queries PostgreSQL, deserializes accumulators, updates in-memory engine state, and populates Redis.
  - Multiple concurrent API readers do not block each other; they acquire read locks or hit Redis.

---

### 2.8. Redundant and Repeated Work Identified
1. **No Query Plan or AST Caching:** Every invocation of `CompileAndExecute` runs lexical analysis (`NewLexer`), tokenization, and parsing (`NewParser`). Identical queries executed repeatedly (e.g., polling dashboards, repeated reporting) are repeatedly re-tokenized and re-parsed.
2. **View Resolution via Full Scan:** In `compiler.executeSelect`, the view is resolved by calling `ListViews` and scanning the slice in memory rather than performing direct map or indexed DB lookup.
3. **Double Database Query on Cache Miss:** `GetAggregateStates(ctx, viewID)` always runs **two** SQL queries: one on `view_aggregate_states` and one on `view_window_aggregate_states`, even when `view.Window == nil` (non-windowed view).
4. **In-Memory Row Conversion on Every Read:** `vs.GetRows()` constructs new `map[string]any` objects for every row, every time it is called on an in-memory hit, formatting strings and numbers repeatedly.
5. **String Formatting Filter Evaluation:** In `executeSelect`, `fmt.Sprintf("%v", val) == stmt.WhereVal` allocates a new string per row during WHERE clause evaluation.

---

### 2.9. High-Memory Allocation Points
1. **AST Token Allocation:** `Lexer.Tokenize()` allocates a slice of `Token` structs, copying string slices for every identifier and keyword.
2. **JSON Serialization in Redis Cache:** Every cache read (`cache.Get`) and cache write (`cache.Set`) marshals and unmarshals the entire slice of row maps via `json.Marshal`/`json.Unmarshal`.
3. **Map Projections:** Column projection in `executeSelect` creates a new `map[string]any` for each row in `filteredRows`.
4. **PostgreSQL Result Decoding:** `GetAggregateStates` unmarshals `group_val` and `accumulators` JSON blobs for every row individually inside `rows.Next()`.

---

### 2.10. Existing Performance Metrics
The following metrics currently exist in `internal/metrics/metrics.go`:
- `SQLQueriesTotal`: Counter vector labeled by `[statement_type, status]`
- `SQLQueryDuration`: Histogram recording total execution latency of `CompileAndExecute`
- `ActiveWorkerInstances`, `WorkerAssignedPartitions`, `ConsumerRebalancesTotal`, `ConsumerRebalanceDuration`
- `EventsAccepted`, `EventsRejected`, `EventsProcessed`, `EventsFailed`, `EventsDuplicate`

**Gaps in Existing Metrics:**
- No granular metrics for SQL parse duration vs. SQL compilation duration vs. execution duration.
- No metrics for query plan cache hits/misses.
- No metrics for Redis cache lookup duration, cache hits, or cache misses.
- No metrics for rows returned by queries.

---

### 2.11. Currently Supported SQL Constructs
1. **Materialized View Creation:**
   ```sql
   CREATE MATERIALIZED VIEW <view_name> [WITH (description = '<desc>')] AS
   SELECT <col>, <agg>(<field>) AS <alias> [, ...]
   FROM <stream_name>
   [GROUP BY <col>]
   [TUMBLING WINDOW <val> <SECOND|MINUTE|HOUR> | SLIDING WINDOW <val> <unit> SLIDE <val> <unit>];
   ```
2. **Materialized View Querying:**
   ```sql
   SELECT <col1, col2, ... | *>
   FROM <view_name>
   [WHERE <col> = <val>]
   [LIMIT <n>];
   ```
3. **Supported Aggregate Functions in Views:**
   `COUNT(*)`, `COUNT(col)`, `SUM(col)`, `AVG(col)`, `MIN(col)`, `MAX(col)`.

---

### 2.12. Intentional Limitations
1. **Single Stream Sources:** Views aggregate from a single continuous stream; SQL `JOIN` across streams is intentionally out of scope for Phase 9.
2. **Equality-Based Point Filters:** `SELECT ... WHERE col = val` currently supports equality comparison on single columns. Multi-column boolean trees (`AND`/`OR`) are not implemented.
3. **Pre-Computed Incremental Aggregations:** Ad-hoc ad-hoc aggregation on raw events in real time is performed via materialized views, not on-the-fly table scans of raw history.

---

## 3. Verified Audit Conclusions & Priority Roadmap

| Bottleneck | Component | Evidence | Priority |
| :--- | :--- | :--- | :--- |
| **No Query Plan Cache** | `sqlparser` | Every query parses AST from scratch, allocating tokens & AST nodes | **High (Phase 9.3)** |
| **O(N) View Resolution** | `compiler.go` | Calls `ListViews()` for every query instead of direct lookup | **High (Phase 9.4)** |
| **Redundant Window Query** | `view_repository.go` | Non-windowed views query `view_window_aggregate_states` unnecessarily | **High (Phase 9.5)** |
| **Type Coercion Allocs** | `compiler.go` | `fmt.Sprintf("%v", val)` in WHERE clause allocates on every row | **Medium (Phase 9.7)** |
| **Missing Query Telemetry**| `metrics.go` | No granular parse/exec/cache/plan-cache latency metrics | **High (Phase 9.8)** |
| **Cache Serialization** | `view_service.go` | Repeated marshaling of large row arrays | **Medium (Phase 9.6)** |
