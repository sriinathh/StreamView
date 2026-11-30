# Uber Ride Analytics Demo

This demo creates a registered ride-event schema, an `uber_ride_events` stream, an `uber_city_revenue` materialized view, and six sample rides. The aggregation groups trip count, total fare, and average fare by city.

## Start the website and API

Run the frontend from `frontend`:

```powershell
npm run dev
```

Open <http://localhost:5173>.

For a local demo without Redpanda, stop the current Go API process and run this in a separate terminal from `backend`:

```powershell
$env:BROKER_ENABLED = 'false'
$env:REDIS_ENABLED = 'false'
go run ./cmd/server
```

This mode is useful for a quick demonstration, but data is held in memory if PostgreSQL is unavailable. For durable data, start PostgreSQL and configure the backend to connect to it; the dashboard's Settings page should report **Database: Connected**. For the clustered PostgreSQL and Redpanda setup, configure `deployments/.env` from `.env.example`, then start the Compose `cluster` profile using the commands in the Operations Guide.

## Seed the demo

From the repository root, run:

```powershell
./scripts/seed-uber-demo.ps1
```

The script is safe to rerun: it reuses the named schema, stream, and view, and submits stable event idempotency keys. To target another API URL:

```powershell
./scripts/seed-uber-demo.ps1 -ApiBaseUrl 'http://localhost:8080'
```

## View the data

- Dashboard: <http://localhost:5173/> — ride event counts, engine state, and backend-generated insights.
- Streams: <http://localhost:5173/streams> — inspect `uber_ride_events` and ingest additional rides.
- Materialized views: <http://localhost:5173/views> — inspect `uber_city_revenue` and its live aggregate rows.
- Events: <http://localhost:5173/events> — inspect retained ride payloads.
- Stream insights: <http://localhost:5173/stream-insights> — view backend diagnostics.
- Schema Registry: <http://localhost:5173/schema-registry> — inspect `uber_ride_event` and validate sample payloads.

The SQL Workbench can query the Uber view with:

```sql
SELECT * FROM uber_city_revenue LIMIT 25;
```

## Add another ride

```powershell
$body = @{
  payload = @{
    ride_id = 'ride-demo-007'
    city = 'Seattle'
    fare_amount = 27.50
    status = 'completed'
    event_time = [DateTime]::UtcNow.ToString('o')
    driver_id = 'driver-401'
  }
  idempotency_key = 'ride-demo-007'
} | ConvertTo-Json -Depth 6

Invoke-RestMethod -Method Post `
  -Uri 'http://localhost:8080/api/v1/streams/<STREAM_ID>/events' `
  -ContentType 'application/json' `
  -Body $body
```

Replace `<STREAM_ID>` with the `stream_id` printed by the seed script. The `city` aggregate should update after ingestion; pages refresh backend data every five seconds.

## Add the Zomato demo

Seed a second business stream with two live aggregates and one deliberately rejected order for the DLQ page:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\seed-zomato-demo.ps1
```

This creates `zomato_order_events`, `zomato_city_orders`, and `zomato_restaurant_performance`. The accepted events show city and restaurant order counts, gross order value, and average delivery time. The intentionally invalid event is recorded as a schema-validation DLQ item. Retrying it demonstrates the required-field rejection; submit a corrected new event with `total_amount` to process the fixed order.

The Event Replay page loads retained events when you select a stream. Start replay sends selected retained events through the backend ingestion path with a unique replay idempotency key; Stop cancels the active job.
