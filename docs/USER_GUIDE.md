# 🖥️ StreamView — Dashboard User Guide & Walkthrough

Welcome to the **StreamView Web Dashboard User Guide**. This guide walks through each page of the StreamView user interface, explaining what each screen displays, where the underlying data comes from, how to perform supported operations, and how to diagnose unexpected states.

The StreamView dashboard is built with **React 19 + TypeScript + Vite** and uses **Apache ECharts** for real-time visualization. It connects to the Go backend on port `8080` via standard HTTP REST calls.

---

## 📑 Table of Contents

1. [Dashboard Navigation & Global Layout](#1-dashboard-navigation--global-layout)
2. [Page 1: Overview](#2-page-1-overview)
3. [Page 2: Streams Management](#3-page-2-streams-management)
4. [Page 3: Materialized Views](#4-page-3-materialized-views)
5. [Page 4: Query Explorer](#5-page-4-query-explorer)
6. [Page 5: Monitoring & Telemetry](#6-page-5-monitoring--telemetry)
7. [Page 6: System Settings & Diagnostics](#7-page-6-system-settings--diagnostics)
8. [Summary of Supported vs. Unsupported UI Actions](#8-summary-of-supported-vs-unsupported-ui-actions)

---

## 1. Dashboard Navigation & Global Layout

When you open `http://localhost:5173`, the dashboard renders a responsive sidebar on the left and a content viewport on the right:

- **Header Bar**:
  - Displays the current system status pill (e.g., `Connected` in emerald, `Degraded` in amber, or `Disconnected` in rose).
  - Shows current API round-trip latency (e.g., `5ms`).
  - Includes a **Theme Toggle** button to switch smoothly between Light and Dark modes.
  - Includes a global **Refresh** button to poll backend status immediately.
- **Sidebar Links**:
  - 📊 **Overview**: High-level health cards, aggregate totals, and distribution charts.
  - 🌊 **Streams**: Catalog of registered event streams, schema viewer, and manual event ingestion.
  - 👁️ **Materialized Views**: In-memory and persisted continuous views, row inspection, and live charts.
  - ⚡ **Query Explorer**: Continuous SQL terminal to compile DDL and execute filtered queries.
  - 📈 **Monitoring**: Deep telemetry on event rates, lag, latency, and database pool health.
  - ⚙️ **Settings**: API endpoint configuration, node diagnostics, and printable system reports.

---

## 2. Page 1: Overview

The **Overview** page acts as the executive control room for your streaming cluster. It aggregates data from multiple backend endpoints (`/api/v1/status`, `/api/v1/streams`, and `/api/v1/views`) into an intuitive operational dashboard.

```
+---------------------------------------------------------------------------------------+
|  [ Active Streams: 2 ]   [ Active Views: 3 ]   [ Events Processed: 45,210 ]  [ Lag: 0 ]|
+---------------------------------------------------------------------------------------+
|  Event Distribution by Materialized View (ECharts Bar Chart)                          |
|  [========================================                ]                           |
+---------------------------------------------------------------------------------------+
|  Recent Streams (Name, Source, Fields)   |  Top Materialized Views (Name, Total Rows) |
+---------------------------------------------------------------------------------------+
```

### What Each Metric Means

| Metric Card | Meaning | Supplying Backend Component |
| :--- | :--- | :--- |
| **Active Streams** | Total number of registered event definitions. | `streamRepo.Count()` via `GET /api/v1/streams` |
| **Active Views** | Total continuous materialized views actively computing aggregations. | `viewSvc.CountViews()` via `GET /api/v1/views` |
| **Events Processed** | Cumulative count of events successfully committed across all views. | Sum of `events_processed` from all view models |
| **Cluster Mode** | Running mode of the backend node (`combined`, `api`, or `worker`). | `GET /api/v1/status` (`mode` field) |
| **Engine Uptime** | Duration the Go server process has been running continuously. | `time.Since(startTime)` via `GET /api/v1/status` |
| **Backend Latency** | HTTP ping round-trip time between browser and Go API server. | Client-side `performance.now()` measurement |

### Interpreting Visualizations
- **Processed Events per View (Bar Chart)**: Compares event throughput across all registered views. If one view has vastly higher numbers than others, it indicates that view's source stream receives the bulk of traffic.
- **Quick-Access Lists**: Shows the 5 most recently created streams and the top 5 views with the highest event volumes. Clicking on any row navigates directly to its detailed inspector.

### Interpreting Abnormal States
- **Empty State ("No streams registered")**: The backend is running cleanly, but no data schemas have been created yet. Click **Create Stream** to get started.
- **Red Disconnected Badge ("Cannot reach StreamView backend")**: The React app cannot reach `http://localhost:8080`.
  - *Diagnosis*: Check if `server.exe` was started. Verify port `8080` is listening using `netstat -ano | findstr 8080`.
- **Zero Events Processed Despite Ingestion**: If you published events but the count remains zero:
  - Check whether a materialized view was created for that stream. If events are ingested into a stream that has no associated materialized view, the events are stored or logged, but no view accumulators are incremented.

---

## 3. Page 2: Streams Management

The **Streams** page is where you inspect data contracts (schemas), register new event channels, and test event ingestion.

```
+---------------------------------------------------------------------------------------+
|  Streams Directory   [ Search streams... ]  [ Filter: All / Active ]  [ + Create Stream]|
+---------------------------------------------------------------------------------------+
|  Name               Source          Fields                   Status      Actions      |
|  completed_rides    ride-dispatch   ride_id, city, fare...   Active      [Send] [View]|
|  payment_events     billing-svc     payment_id, amount...    Active      [Send] [View]|
+---------------------------------------------------------------------------------------+
```

### 1. How to Create a Stream
1. Click the **+ Create Stream** button in the top-right header.
2. In the modal dialog, fill in:
   - **Stream Name**: A unique identifier (e.g., `completed_rides`). Must be alphanumeric without spaces.
   - **Description**: Human-readable notes explaining the stream's purpose.
   - **Source**: Identifies the producing system (e.g., `mobile-gateway`, `webhook`, `kafka`).
   - **Schema Fields**: Define the expected JSON payload fields:
     - Field Name (e.g., `fare_amount`)
     - Data Type: Choose between `string`, `int`, `float`, `bool`, or `timestamp`.
     - Required: Check if the ingestion pipeline must reject payloads missing this field.
3. Click **Create Stream**. The backend validates the schema and persists it to PostgreSQL (or in-memory repository).

### 2. How to Ingest a Test Event
1. On any stream card or table row, click the **Send Event** icon (paper airplane).
2. The **Ingest Event Modal** will open pre-populated with a sample JSON payload matching your stream's field types.
3. Edit the JSON values (e.g., `{"ride_id": "ride_901", "city": "Seattle", "fare_amount": 42.50}`).
4. Click **Publish Event**:
   - The UI validates that the JSON syntax is valid.
   - The payload is dispatched to `POST /api/v1/streams/{id}/events`.
   - The modal displays the returned **Event ID**, **Ingested At** timestamp, and HTTP `202 Accepted` confirmation.

### 3. How to Inspect a Stream's Event Log
1. Click the **Inspect (Eye)** icon next to any stream.
2. The modal displays:
   - Complete field schema and constraints.
   - Recent ingested events retrieved from the server buffer (`GET /api/v1/streams/{id}/events`).
   - Event IDs, exact payload JSON, and UTC event timestamps.

### Diagnosing Ingestion Failures
- **HTTP 400 Bad Request ("missing required field 'city'")**: The event payload sent to the backend omitted a field that was flagged as `required: true` during stream creation.
- **HTTP 404 Stream Not Found**: The stream ID provided does not exist in the catalog (e.g., if the backend was restarted without PostgreSQL persistence enabled).
- **Poison / Malformed JSON**: If raw non-JSON text is sent, the API immediately rejects the request with HTTP 400 without publishing to the broker.

### Supported vs. Unsupported Stream Operations in UI

| Action | Supported in UI? | Notes / Alternative |
| :--- | :---: | :--- |
| **Create Stream** | **Yes** | Uses `POST /api/v1/streams` |
| **Inspect Schema** | **Yes** | Shows field names, data types, and required flags |
| **Publish Event** | **Yes** | Uses `POST /api/v1/streams/{id}/events` |
| **View Recent Events** | **Yes** | Displays up to 100 recent events |
| **Delete Stream** | **Yes** | Cascades and deletes associated views |
| **Edit Stream Schema** | *No* | Streams are immutable event contracts. Create a new version if fields change. |
| **Pause / Resume Stream** | *No* | Streams are continuously active. |
| **Replay from Offset** | *No* | Consumer group offsets are managed via Redpanda / Kafka CLI (`rpk group seek`). |

---

## 4. Page 3: Materialized Views

A **Materialized View** in StreamView represents precomputed real-time aggregations calculated over a stream. Unlike standard database views that re-run SQL queries from scratch when requested, StreamView materialized views maintain live accumulators in memory that update in $O(1)$ time upon each event arrival.

```
+---------------------------------------------------------------------------------------+
|  Materialized Views   [ Search views... ]                          [ + Create View ]   |
+---------------------------------------------------------------------------------------+
|  View Name            Stream          Group By   Aggregates           Rows   Actions  |
|  city_ride_revenue    completed_rides city       count(*), sum(fare)  4      [Inspect]|
|  driver_stats_5m      completed_rides driver_id  avg(rating), count   120    [Inspect]|
+---------------------------------------------------------------------------------------+
```

### 1. Creating a Materialized View (Two Approaches)

You can create a view using either the **Visual Form** or **Continuous SQL DDL**:

#### Approach A: Visual Form
1. Click **+ Create View**. Ensure the **Form Builder** tab is active.
2. Enter **View Name** (e.g., `city_ride_revenue`).
3. Select the **Source Stream** from the dropdown.
4. Select the **Group By Field** (e.g., `city`). If left empty, global single-row aggregation is computed.
5. Define one or more **Aggregates**:
   - Function: `count`, `sum`, `avg`, `min`, or `max`.
   - Target Field: The payload attribute to aggregate (e.g., `fare_amount`). For `count`, this can be empty.
   - Output Column Alias: Name of the resulting column (e.g., `total_revenue`).
6. *(Optional)* Configure **Windowing**:
   - None (Lifetime cumulative view).
   - Tumbling (e.g., Duration `1m`).
   - Sliding (e.g., Duration `5m`, Slide `1m`).
7. Click **Create Materialized View**.

#### Approach B: Continuous SQL DDL
1. In the modal, switch to the **SQL Mode** tab.
2. Enter standard StreamView continuous SQL:
   ```sql
   CREATE MATERIALIZED VIEW city_ride_revenue
   WITH (description = 'Real-time city trip revenues')
   AS SELECT
     city,
     COUNT(*) AS total_trips,
     SUM(fare_amount) AS total_revenue,
     AVG(fare_amount) AS avg_fare
   FROM completed_rides
   GROUP BY city;
   ```
3. Click **Execute DDL**. The SQL parser parses the statement, validates the stream and fields, and registers the view.

### 2. Inspecting Materialized View Results
1. Click the **View Data / Inspect** icon (table icon) next to any view.
2. The modal displays:
   - **Summary Bar**: View ID, associated stream, updated timestamp, and total group rows.
   - **Interactive EChart**: Bar or line distribution of aggregated values across group keys.
   - **Live Table**: Each row represents a unique group key (e.g., `SanFrancisco`, `NewYork`), followed by its calculated values (`total_trips`, `total_revenue`, `avg_fare`).
   - **Export Options**: Export the current snapshot as a `.csv` or `.json` file.

### How Updates and State Recovery Work
- **Live Incremental Updates**: As new events reach the engine, the engine looks up the group key in memory. The accumulator updates atomically without requiring a database query.
- **PostgreSQL Persistence**: Accumulator states are persisted to `view_aggregate_states` in PostgreSQL.
- **Node Restart Recovery**: If the backend process crashes or restarts, it automatically loads all view definitions from `views` and restores accumulator states from `view_aggregate_states`.

### Diagnosing Views That Return Empty or Zero Rows
1. **Verify Stream Match**: Ensure the view's source stream ID matches the stream receiving events.
2. **Verify Field Names**: Ensure the payload fields match the view's `field` definition exactly (case-sensitive). If your view sums `fare_amount`, but your event payload sends `fare`, the aggregator receives `0.0`.
3. **Check Watermark and Window Expiration**: For windowed views, events older than the current watermark minus allowed lateness are rejected as late events and do not mutate the window.

---

## 5. Page 4: Query Explorer

The **Query Explorer** provides an interactive SQL terminal to run ad-hoc queries, test continuous view DDL, and inspect execution plans.

```
+---------------------------------------------------------------------------------------+
|  Continuous SQL Terminal                             [ Format ] [ Compile ] [ ▶ Run ]  |
+---------------------------------------------------------------------------------------+
|  SELECT city, total_trips, total_revenue                                              |
|  FROM city_ride_revenue                                                               |
|  WHERE city = 'SanFrancisco'                                                          |
|  LIMIT 10;                                                                            |
+---------------------------------------------------------------------------------------+
|  Query Execution Plan:                                                                |
|  SelectPlan: ScanView('city_ride_revenue') -> PushdownFilter(city=SanFrancisco) ->    |
|              Projection([city, total_trips, total_revenue]) -> Limit(10)              |
|  Execution Time: 0.8ms | Plan Cache: HIT                                              |
+---------------------------------------------------------------------------------------+
|  Results Table (1 row returned)                                                       |
|  city           total_trips     total_revenue                                         |
|  SanFrancisco   142             $4,892.50                                             |
+---------------------------------------------------------------------------------------+
```

### Supported SQL Constructs

StreamView supports a tailored continuous streaming SQL dialect:

1. **`CREATE MATERIALIZED VIEW`**:
   ```sql
   CREATE MATERIALIZED VIEW <name>
   [WITH (description = '...')]
   AS SELECT [<col>,] <agg_fn>(<field>) [AS <alias>], ...
   FROM <stream_name>
   [GROUP BY <col>]
   [TUMBLING WINDOW <duration> | SLIDING WINDOW <duration> SLIDE <duration>];
   ```
2. **`SELECT`**:
   ```sql
   SELECT * FROM <view_name>;
   SELECT <col1>, <col2> FROM <view_name> WHERE <group_col> = '<value>' LIMIT <n>;
   ```

### Understanding Execution Plans and Plan Caching
When you execute a `SELECT` query:
- **First Run (Cache Miss)**:
  1. The SQL lexer tokenizes the string.
  2. The parser builds an Abstract Syntax Tree (AST).
  3. The compiler validates column names against the view schema and generates an optimized `SelectPlan`.
  4. The plan is stored in the thread-safe **Plan Cache** with a 60-second TTL.
- **Subsequent Runs (Cache Hit)**:
  1. The compiler finds the normalized query in the plan cache in ~44 nanoseconds.
  2. It validates that the underlying view schema has not changed.
  3. It performs a direct memory map lookup and returns results in **under 1 millisecond**.

### Common Parser and Execution Errors
- **`syntax error: expected token SELECT, got 'INSERT'`**: Only `CREATE MATERIALIZED VIEW` and `SELECT` are supported statements. `INSERT`, `UPDATE`, and `DELETE` cannot be executed in the query explorer.
- **`view '<name>' not found`**: The table name in the `FROM` clause does not match any registered materialized view or stream.
- **`unsupported SQL statement: JOIN`**: StreamView precomputes aggregations on single streams; relational cross-stream joins are not supported.

---

## 6. Page 5: Monitoring & Telemetry

The **Monitoring** page provides deep operational visibility into the streaming engine, tracking event ingestion, consumer lag, worker instances, and database connection pools.

```
+---------------------------------------------------------------------------------------+
|  [ Ingestion Rate: 1,250 ev/s ]  [ Processing: 1,250 ev/s ]  [ Lag: 0 ]  [ Workers: 2]|
+---------------------------------------------------------------------------------------+
|  Throughput & Lag (Live EChart Line Chart)                                            |
|  ------------------ Ingestion (Accepted)    ................ Processing (Committed)   |
+---------------------------------------------------------------------------------------+
|  PostgreSQL Pool Status (In-Use, Idle)   |  Subsystem Latency Percentiles (p50, p95)  |
+---------------------------------------------------------------------------------------+
```

### Metric Definitions and Diagnostic Runbook

| Metric | What It Indicates | Healthy Value | Concerning Value | Next Diagnostic Action |
| :--- | :--- | :--- | :--- | :--- |
| **Ingestion Rate** | Events accepted per second by the API. | Stable or matching producer traffic | `0` when producers are active | Verify producer network connectivity and API port `8080`. |
| **Processing Rate** | Events committed per second by workers. | Equals Ingestion Rate | Drops below Ingestion Rate | Indicates downstream worker bottleneck or database backpressure. |
| **Broker Lag** | Unread messages queued in Redpanda/Kafka. | `0` to low tens | Continuously rising | Add additional worker instances or check for slow database commits. |
| **Duplicate Events** | Events with duplicate idempotency keys. | Near zero | High spike | Normal if upstream producer retried; indicates network timeouts. |
| **Failed Events** | Events rejected due to schema or poison data. | `0` | Any non-zero | Inspect application logs for schema validation or poison message errors. |
| **Active Workers** | Active consumer group instances. | $\ge 1$ | `0` | Restart worker process (`.\server.exe` with mode `worker`). |
| **Assigned Partitions** | Partitions owned by this worker node. | Balanced across cluster | `0` while workers exist | Check for consumer group rebalance stalls in logs. |
| **DB Connections In-Use**| Active connections executing transactions. | $< 70\%$ of max pool | Stuck at max (25) | Check PostgreSQL for long-running locks or slow disk I/O. |
| **Plan Cache Hit Ratio**| Queries served from precompiled plan cache. | $> 90\%$ | $< 50\%$ | Normal if query patterns are highly dynamic; otherwise check TTL. |

---

## 7. Page 6: System Settings & Diagnostics

The **Settings** page displays runtime configuration, enables API endpoint customization, and generates printable diagnostic reports.

```
+---------------------------------------------------------------------------------------+
|  System Settings & Diagnostics Report                                                 |
+---------------------------------------------------------------------------------------+
|  API Configuration:                                                                   |
|  StreamView Core Endpoint: [ http://localhost:8080                 ] [Save] [Test]    |
|                                                                                       |
|  Engine Diagnostics (Display-Only):                                                   |
|  Service Name:    streamview           Cluster Mode:    combined                      |
|  Version:         0.1.0                Worker ID:       worker-node-17684             |
|  Database:        connected (Postgres) Redis:           connected                     |
|  Uptime:          4h 12m 30s           Server Host:     0.0.0.0                       |
+---------------------------------------------------------------------------------------+
```

### 1. Configurable Settings (Editable in UI)
- **API Base URL**: Allows you to point the React dashboard at an alternate StreamView backend (e.g., `http://192.168.1.50:8080`). Saved in browser `localStorage`.
- **Theme Preference**: Switches between Dark Mode (default high-contrast dark theme) and Light Mode. Saved in browser `localStorage`.

### 2. Display-Only Settings (Require Environment Variables / Restart to Change)
- **Service Name & Version**: Hardcoded metadata emitted by backend binary.
- **Cluster Mode (`STREAMVIEW_MODE`)**: Set via environment variable (`combined`, `api`, or `worker`).
- **Worker ID (`WORKER_ID`)**: Unique identifier assigned to the consumer instance.
- **Database Status**: Shows whether PostgreSQL connection pool is connected or fell back to in-memory mode.
- **Redis Status**: Shows whether Redis caching client is connected or disabled.

### 3. Connection Test
Clicking **Test Connection** measures live HTTP ping latency to the configured API URL and confirms whether the server returns HTTP 200 OK.

---

## 8. Summary of Supported vs. Unsupported UI Actions

| Feature Area | Supported Directly in Dashboard | Requires API / CLI / External Tool |
| :--- | :--- | :--- |
| **Streams** | • Create Stream with schema<br>• Ingest test event<br>• View recent events<br>• Delete stream | • Edit stream schema in-place (Not supported)<br>• Pause / resume event ingestion<br>• Reset partition offsets (Use `rpk group seek`) |
| **Materialized Views** | • Create view via Form or SQL<br>• Inspect aggregated row table<br>• Live EChart visualization<br>• Export data to CSV/JSON<br>• Delete view | • Alter existing view definition (Delete and recreate)<br>• Manual cache purge (Automatic via version tracking) |
| **Continuous SQL** | • `CREATE MATERIALIZED VIEW`<br>• `SELECT * FROM <view>`<br>• `WHERE <key> = <val>`<br>• `LIMIT <n>`<br>• View execution plan & cache status | • `JOIN` across streams (Not supported)<br>• `ORDER BY`, `HAVING`, `GROUP BY` multiple columns<br>• `INSERT`, `UPDATE`, `DELETE` DML |
| **Distributed Workers** | • Monitor active worker count<br>• View assigned partition count<br>• Track rebalance events | • Start / stop worker nodes (Use `scripts/run-cluster.ps1`)<br>• Change worker concurrency (Set `WORKER_CONCURRENCY`) |
| **Observability** | • View summary metrics and charts<br>• Track throughput and latency | • Advanced PromQL queries (Use Prometheus UI `:9090`)<br>• Custom panel editing (Use Grafana `:3001`) |

---

*For operations, cluster scaling, and startup instructions, see the [Operations Guide](OPERATIONS_GUIDE.md).*
