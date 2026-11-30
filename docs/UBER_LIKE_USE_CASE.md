# 🚕 StreamView — Real-Time Ride-Hailing Use Case: RideFlow

This guide demonstrates how **RideFlow**, a fictional fast-growing on-demand ride-hailing startup (similar to Uber or Lyft), integrates its operational microservices with **StreamView** to calculate real-time business metrics, revenue aggregates, driver earnings, and trip volumes across cities.

---

## 📑 Table of Contents

1. [Startup Background: The RideFlow Scenario](#1-startup-background-the-rideflow-scenario)
2. [What StreamView Does vs. What It Does NOT Do](#2-what-streamview-does-vs-what-it-does-not-do)
3. [Event Taxonomy & Schema Design](#3-event-taxonomy--schema-design)
4. [End-to-End Architectural Integration](#4-end-to-end-architectural-integration)
5. [Step-by-Step Reproducible Local Tutorial](#5-step-by-step-reproducible-local-tutorial)
   - [Step 1: Register the `completed_rides` Stream](#step-1-register-the-completed_rides-stream)
   - [Step 2: Create Materialized Views (Lifetime & Windowed)](#step-2-create-materialized-views-lifetime--windowed)
   - [Step 3: Ingest Simulated Trip Events](#step-3-ingest-simulated-trip-events)
   - [Step 4: Query Real-Time Aggregates via SQL](#step-4-query-real-time-aggregates-via-sql)
   - [Step 5: Verify Idempotency & Deduplication](#step-5-verify-idempotency--deduplication)
6. [SQL Capability Verification & Realistic Workarounds](#6-sql-capability-verification--realistic-workarounds)
7. [Operational Monitoring & Telemetry for RideFlow](#7-operational-monitoring--telemetry-for-rideflow)

---

## 1. Startup Background: The RideFlow Scenario

**RideFlow** operates across multiple metropolitan areas (e.g., San Francisco, New York, Seattle, Austin). The company's engineering team needs real-time visibility into:
- Total trip counts and gross bookings per city.
- Average fare amounts to monitor dynamic surge pricing.
- 5-minute rolling revenue to detect payment processing anomalies.
- Driver trip counts for incentive qualification.

In the past, RideFlow's analytics team ran periodic SQL queries against their primary PostgreSQL database:
```sql
-- The Pain Point: Expensive aggregate query run every 10 seconds by dashboards
SELECT city, COUNT(*), SUM(fare_amount), AVG(fare_amount)
FROM rides
WHERE status = 'completed'
GROUP BY city;
```

As RideFlow grew to thousands of concurrent rides, this query caused lock contention, connection starvation, and database CPU spikes exceeding 90%.

By introducing **StreamView**, RideFlow offloads aggregate computation from their transactional database to a self-hosted streaming materialized view engine that maintains precomputed results in memory with sub-millisecond query response times.

---

## 2. What StreamView Does vs. What It Does NOT Do

To design an effective architecture, it is essential to establish clear system boundaries:

```
+---------------------------------------------------------------------------------------+
|  RideFlow Core OLTP Systems (Transactional & Geospatial)                             |
|  - Driver location tracking (H3 geospatial index, Redis Geo / PostGIS)                |
|  - Ride dispatch & matching engine (State machine: REQUESTED -> ACCEPTED -> STARTED)  |
|  - Payment gateway authorization (Stripe / Adyen payment capture)                    |
+---------------------------------------------------------------------------------------+
                                    |
                                    | Emits Event JSON
                                    v
+---------------------------------------------------------------------------------------+
|  StreamView Streaming Engine (Real-Time Analytics & Materialized Views)               |
|  - Ingests immutable completed ride and payment events                                |
|  - Precomputes continuous aggregates: COUNT, SUM, AVG, MIN, MAX                       |
|  - Serves sub-millisecond operational dashboards and executive metrics                |
|  - Guarantees idempotent deduplication and durable snapshotting                       |
+---------------------------------------------------------------------------------------+
```

### What StreamView IS:
- A **continuous stream processing engine** that increments counters, sums, averages, minimums, and maximums in memory as events stream past.
- A **materialized view store** that returns precomputed group aggregations in sub-millisecond point lookups.
- A **durable buffer** backed by Redpanda (Kafka wire protocol) and PostgreSQL snapshotting.

### What StreamView IS NOT:
- **It does NOT replace the ride dispatch state machine**: Ride matching, driver cancellation handling, and route generation belong in your operational microservices.
- **It does NOT replace geospatial indexing**: Do not use StreamView to find the nearest 5 drivers to a latitude/longitude coordinate; use PostGIS or Redis Geo for spatial queries.
- **It does NOT replace the payment ledger**: StreamView aggregates revenue totals; it does not process credit card refunds or reconcile bank accounts.

---

## 3. Event Taxonomy & Schema Design

RideFlow models its lifecycle as a series of immutable domain events:

1. `ride.requested`: Passenger requests a ride.
2. `ride.accepted`: Driver accepts the dispatch.
3. `ride.started`: Passenger enters vehicle; trip begins.
4. `ride.completed`: Vehicle arrives at destination; trip duration and distance are finalized.
5. `payment.completed`: Payment gateway captures the fare.

For aggregate revenue and city performance metrics, the most critical event is **`ride.completed`**.

### The `completed_rides` Stream Schema

| Field Name | Type | Required | Description | Example |
| :--- | :--- | :---: | :--- | :--- |
| `ride_id` | `string` | **Yes** | Unique trip identifier | `"ride_sf_1001"` |
| `city` | `string` | **Yes** | Operating metropolitan area | `"SanFrancisco"` |
| `fare_amount` | `float` | **Yes** | Total trip fare in USD | `34.50` |
| `distance_miles`| `float` | No | Trip distance traveled | `5.2` |
| `duration_mins` | `float` | No | Total trip duration in minutes | `18.4` |
| `driver_id` | `string` | No | Driver identifier | `"drv_450"` |
| `passenger_id` | `string` | No | Rider account ID | `"usr_982"` |

---

## 4. End-to-End Architectural Integration

```
  [RideFlow Dispatch Microservice]
                 │
                 │ 1. HTTP POST /api/v1/streams/:id/events (Payload JSON)
                 ▼
     [StreamView API Node (Port 8080)]
                 │
                 │ 2. Validate Schema & Write Snappy-Compressed Batch
                 ▼
    [Redpanda Broker (Topic: streamview.events)]
                 │
                 │ 3. Partition Balanced Consumer Group
                 ▼
 [StreamView Consumer Worker (worker-1)]
                 │
                 ├─► 4. Calculate proposed delta updates in memory
                 │
                 ├─► 5. Atomic PostgreSQL TX:
                 │      - INSERT into processed_events (deduplication)
                 │      - UPSERT into view_aggregate_states
                 │      - COMMIT
                 │
                 ├─► 6. Advance In-Memory Accumulators & Update Redis Cache
                 │
                 └─► 7. Commit Kafka broker offset
```

---

## 5. Step-by-Step Reproducible Local Tutorial

You can execute this entire tutorial on your local machine using PowerShell or `curl`.

### Prerequisites
Ensure StreamView services are running:
- PostgreSQL, Redis, Redpanda active via `docker compose -f deployments/docker-compose.yml up -d`
- Go backend running on `http://localhost:8080`

---

### Step 1: Register the `completed_rides` Stream

Register the schema contract with StreamView:

```powershell
$createStreamBody = @{
    name = "completed_rides"
    description = "Stream of completed RideFlow passenger trips"
    source = "dispatch-service"
    fields = @(
        @{ name = "ride_id"; type = "string"; required = $true },
        @{ name = "city"; type = "string"; required = $true },
        @{ name = "fare_amount"; type = "float"; required = $true },
        @{ name = "distance_miles"; type = "float"; required = $false },
        @{ name = "driver_id"; type = "string"; required = $false }
    )
} | ConvertTo-Json -Depth 5

$stream = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams" `
    -Method POST `
    -ContentType "application/json" `
    -Body $createStreamBody

$streamId = $stream.id
Write-Host "Created Stream ID: $streamId" -ForegroundColor Green
```

---

### Step 2: Create Materialized Views (Lifetime & Windowed)

Now create two materialized views using StreamView's continuous SQL compiler:

#### View 1: Lifetime City Revenue & Trip Volume
Calculates continuous all-time trip counts, total revenue, average fare, and maximum single fare per city:

```powershell
$viewDDL = @"
CREATE MATERIALIZED VIEW city_ride_revenue
WITH (description = 'Real-time city trip revenues and volumes')
AS SELECT
  city,
  COUNT(*) AS trip_count,
  SUM(fare_amount) AS total_revenue,
  AVG(fare_amount) AS avg_fare,
  MAX(fare_amount) AS highest_fare
FROM completed_rides
GROUP BY city;
"@

Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" `
    -Method POST `
    -ContentType "application/json" `
    -Body (@{ sql = $viewDDL } | ConvertTo-Json)
```

#### View 2: Tumbling 1-Minute Revenue View (Windowed)
Calculates trip totals bucketed into discrete 1-minute time windows:

```powershell
$windowDDL = @"
CREATE MATERIALIZED VIEW city_hourly_pulse
WITH (description = '1-minute tumbling window city metrics')
AS SELECT
  city,
  COUNT(*) AS trips_1m,
  SUM(fare_amount) AS revenue_1m
FROM completed_rides
GROUP BY city
TUMBLING WINDOW 1 MINUTE;
"@

Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" `
    -Method POST `
    -ContentType "application/json" `
    -Body (@{ sql = $windowDDL } | ConvertTo-Json)
```

---

### Step 3: Ingest Simulated Trip Events

Simulate real-time events published as drivers finish trips across San Francisco and New York:

```powershell
$events = @(
    # San Francisco Trips
    @{ ride_id = "sf_101"; city = "SanFrancisco"; fare_amount = 32.50; driver_id = "drv_1" },
    @{ ride_id = "sf_102"; city = "SanFrancisco"; fare_amount = 18.00; driver_id = "drv_2" },
    @{ ride_id = "sf_103"; city = "SanFrancisco"; fare_amount = 45.00; driver_id = "drv_1" },
    @{ ride_id = "sf_104"; city = "SanFrancisco"; fare_amount = 24.50; driver_id = "drv_3" },

    # New York Trips
    @{ ride_id = "ny_201"; city = "NewYork"; fare_amount = 55.00; driver_id = "drv_9" },
    @{ ride_id = "ny_202"; city = "NewYork"; fare_amount = 62.50; driver_id = "drv_8" },
    @{ ride_id = "ny_203"; city = "NewYork"; fare_amount = 28.00; driver_id = "drv_9" }
)

foreach ($evt in $events) {
    $payload = @{ payload = $evt } | ConvertTo-Json
    Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" `
        -Method POST `
        -ContentType "application/json" `
        -Headers @{ "Idempotency-Key" = $evt.ride_id } `
        -Body $payload | Out-Null
    Write-Host "Ingested trip $($evt.ride_id) ($($evt.city) - `$($evt.fare_amount))" -ForegroundColor Cyan
}
```

---

### Step 4: Query Real-Time Aggregates via SQL

Now query the precomputed materialized view using the Query Explorer endpoint:

#### Query All Cities
```powershell
$queryAll = "SELECT * FROM city_ride_revenue;"
$res = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" `
    -Method POST `
    -ContentType "application/json" `
    -Body (@{ sql = $queryAll } | ConvertTo-Json)

$res.data.rows | Format-Table -Property city, trip_count, total_revenue, avg_fare, highest_fare
```

Expected Output:
```
city          trip_count total_revenue avg_fare highest_fare
----          ---------- ------------- -------- ------------
SanFrancisco           4           120       30           45
NewYork                3         145.5     48.5         62.5
```

#### Query Specific City with Pushdown Filtering
```powershell
$querySF = "SELECT city, total_revenue, avg_fare FROM city_ride_revenue WHERE city = 'SanFrancisco';"
$resSF = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" `
    -Method POST `
    -ContentType "application/json" `
    -Body (@{ sql = $querySF } | ConvertTo-Json)

Write-Host "Plan: $($resSF.execution_plan)" -ForegroundColor Yellow
Write-Host "Plan Cached: $($resSF.plan_cached)" -ForegroundColor Yellow
$resSF.data.rows | Format-Table
```

Expected Output:
```
Plan: SelectPlan: ScanView('city_ride_revenue') -> PushdownFilter(city=SanFrancisco) -> Projection([city, total_revenue, avg_fare]) -> Limit(100)
Plan Cached: True

city         total_revenue avg_fare
----         ------------- --------
SanFrancisco           120       30
```

---

### Step 5: Verify Idempotency & Deduplication

In distributed mobile networks, client retries frequently cause duplicate event submission. StreamView guarantees exactly-once processing using transactional deduplication.

Re-send trip `sf_101` with the same `Idempotency-Key`:

```powershell
$dupPayload = @{
    payload = @{ ride_id = "sf_101"; city = "SanFrancisco"; fare_amount = 32.50; driver_id = "drv_1" }
} | ConvertTo-Json

Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" `
    -Method POST `
    -ContentType "application/json" `
    -Headers @{ "Idempotency-Key" = "sf_101" } `
    -Body $dupPayload | Out-Null
```

Re-query the view:
```powershell
$res = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/query/execute" `
    -Method POST `
    -ContentType "application/json" `
    -Body (@{ sql = "SELECT * FROM city_ride_revenue WHERE city = 'SanFrancisco';" } | ConvertTo-Json)

$res.data.rows | Format-Table -Property city, trip_count, total_revenue
```

**Result**: `trip_count` remains exactly `4` and `total_revenue` remains `$120.00`. The duplicate event was safely detected and skipped in PostgreSQL (`processed_events`).

---

## 6. SQL Capability Verification & Realistic Workarounds

When designing streaming views for RideFlow, keep the following language constraints in mind:

| Desired Analysis | Can StreamView SQL Do It Directly? | Realistic Architecture / Workaround |
| :--- | :---: | :--- |
| **City Revenue (`COUNT`, `SUM`, `AVG`)** | **YES** | Standard `CREATE MATERIALIZED VIEW ... GROUP BY city` |
| **Driver Earnings (`SUM` by driver)** | **YES** | Separate view `GROUP BY driver_id` |
| **1-Minute / 1-Hour Rolling Surge** | **YES** | `TUMBLING WINDOW 1 HOUR` or `SLIDING WINDOW 5m SLIDE 1m` |
| **Multi-Column (`GROUP BY city, driver_id`)** | *No (Single column)* | Concatenate keys in producer payload: `city_driver: "SF_drv_1"` |
| **Join Rides with Driver Profiles** | *No (`JOIN` unsupported)* | Denormalize driver attributes onto the ride event before emitting |
| **Sort Highest Revenue Cities (`ORDER BY`)**| *No (`ORDER BY` unsupported)*| Sort the returned JSON rows in frontend application code or query cache |

---

## 7. Operational Monitoring & Telemetry for RideFlow

During peak rush hours, RideFlow's DevOps engineers monitor the ingestion pipeline using Prometheus and Grafana:

1. **Consumer Lag**: Check `streamview_broker_consumer_lag`. If lag is trending upward, trip events are entering Redpanda faster than workers are writing state to PostgreSQL.
   - *Action*: Spin up an additional worker using `scripts/run-cluster.ps1`.
2. **Duplicate Rate**: Check `streamview_events_duplicate_total`. If this spikes, an upstream network gateway is likely timing out and aggressively retrying submissions.
3. **Plan Cache Hit Ratio**: In Grafana, verify `Query Plan Cache Hit Ratio` is above 90%, proving that executive dashboards are enjoying sub-millisecond precompiled reads.

---

*For detailed troubleshooting instructions, see the [Troubleshooting Guide](TROUBLESHOOTING.md).*
