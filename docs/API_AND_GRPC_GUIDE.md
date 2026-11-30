# 📡 StreamView — Complete REST & gRPC API Developer Reference

This document provides a comprehensive technical reference for integrating external applications with **StreamView** via HTTP REST and gRPC protocols.

Every endpoint, payload structure, header, status code, and protobuf definition in this guide has been verified against the actual Go source code (`backend/internal/api/` and `backend/api/proto/v1/streamview.proto`).

---

## 📑 Table of Contents

1. [Protocol Overview & Ports](#1-protocol-overview--ports)
2. [Authentication & Security Considerations](#2-authentication--security-considerations)
3. [Idempotency & Deduplication Headers](#3-idempotency--deduplication-headers)
4. [Complete REST API Reference](#4-complete-rest-api-reference)
   - [Health & Diagnostics](#health--diagnostics)
   - [Streams Catalog](#streams-catalog)
   - [Event Ingestion](#event-ingestion)
   - [Materialized Views](#materialized-views)
   - [Continuous SQL Engine](#continuous-sql-engine)
5. [Complete gRPC Service Reference](#5-complete-grpc-service-reference)
   - [Protobuf Contract Definition](#protobuf-contract-definition)
   - [Server Reflection Status & grpcurl Usage](#server-reflection-status--grpcurl-usage)
   - [Unary RPC Methods](#unary-rpc-methods)
   - [Client-Streaming Ingestion (`StreamEvents`)](#client-streaming-ingestion-streamevents)
6. [Multi-Language Client Integration Examples](#6-multi-language-client-integration-examples)
   - [Python Client](#python-client)
   - [Go Client](#go-client)
   - [Node.js / TypeScript Client](#nodejs--typescript-client)
7. [Error Handling & HTTP Status Codes](#7-error-handling--http-status-codes)

---

## 1. Protocol Overview & Ports

StreamView exposes two separate interfaces on the network:

| Interface | Protocol | Default Port | Default Host | Description |
| :--- | :--- | :---: | :---: | :--- |
| **REST API** | HTTP/1.1 & HTTP/2 (Cleartext) | `8080` | `0.0.0.0` | Management endpoints, event ingestion, SQL compiler |
| **gRPC API** | HTTP/2 (Protobuf, gRPC) | `50051` | `0.0.0.0` | High-throughput unary and streaming ingestion |
| **Metrics** | HTTP/1.1 | `8080` / `8081` | `0.0.0.0` | Prometheus scrape endpoint (`/metrics`) |

---

## 2. Authentication & Security Considerations

- **Current Status**: In the current version, the core Go engine does not enforce API tokens, sessions, or HTTP Basic Auth directly.
- **Production Best Practice**: Place StreamView behind a reverse proxy or API gateway (e.g., **Envoy**, **Traefik**, **Nginx**, or **Kong**):
  - Enforce mTLS or JWT bearer token validation at the gateway edge.
  - Terminate TLS (HTTPS `:443` and gRPC with TLS) before forwarding plain traffic to StreamView on the internal network.

---

## 3. Idempotency & Deduplication Headers

To protect against duplicate processing caused by mobile network retries or distributed broker redeliveries, StreamView supports deterministic idempotency keys:

- **Supported Headers**:
  - `Idempotency-Key: <unique-string>`
  - `X-Idempotency-Key: <unique-string>`
- **Behavior**:
  - When provided, the backend records `(stream_id, idempotency_key)` in PostgreSQL (`processed_events`).
  - If a second request arrives with the exact same key, the database transaction recognizes the collision (`ON CONFLICT DO NOTHING`) and **skips updating the view accumulators**, while returning HTTP 202 Accepted.

---

## 4. Complete REST API Reference

### Health & Diagnostics

#### 1. System Health Check
- **Method**: `GET /healthz` or `GET /health` or `GET /api/v1/health`
- **Response**: HTTP 200 OK
```json
{
  "status": "ok",
  "service": "streamview"
}
```

#### 3. Runtime Observability Snapshot
- **Method**: `GET /api/v1/observability`
- **Response**: HTTP 200 OK

Returns the current `/metrics` registry values together with the detailed
cluster status and Go runtime telemetry. Histogram metrics expose their
observation count and sum. The accepted-event counter includes a measured
rate based on consecutive snapshot requests; it is unavailable until a
second snapshot has been collected.

```json
{
  "status": {
    "service": "streamview",
    "status": "ok",
    "active_streams": 3,
    "active_views": 4,
    "database": "connected",
    "redis": "connected"
  },
  "metrics": {
    "streamview_events_processed_total": { "value": 12840 },
    "streamview_event_processing_duration_seconds": {
      "count": 12840,
      "sum": 4.82
    },
    "streamview_events_accepted_total": {
      "value": 12840,
      "rate_per_second": 42.6
    }
  },
  "memory_bytes": 18432000,
  "goroutines": 18,
  "cpu_seconds": 12.4,
  "collected_at": "2026-11-09T17:35:00.000Z"
}
```
*Note: Returns `"status": "degraded"` if PostgreSQL ping fails.*

#### 2. Detailed Cluster Status
- **Method**: `GET /api/v1/status`
- **Response**: HTTP 200 OK
```json
{
  "service": "streamview",
  "version": "0.1.0",
  "status": "ok",
  "uptime": "2h 45m 12s",
  "timestamp": "2026-10-24T12:00:00.000Z",
  "active_streams": 3,
  "active_views": 4,
  "database": "connected",
  "redis": "connected",
  "mode": "combined",
  "worker_id": "worker-srinxtx-17684"
}
```

---

### Streams Catalog

#### 3. List Streams
- **Method**: `GET /api/v1/streams`
- **Response**: HTTP 200 OK (Array of Stream objects)

#### 4. Create Stream
- **Method**: `POST /api/v1/streams`
- **Request Body**:
```json
{
  "name": "completed_rides",
  "description": "Passenger completed trip events",
  "source": "ride-dispatch-service",
  "fields": [
    { "name": "ride_id", "type": "string", "required": true },
    { "name": "city", "type": "string", "required": true },
    { "name": "fare_amount", "type": "float", "required": true },
    { "name": "driver_id", "type": "string", "required": false }
  ]
}
```
- **Response**: HTTP 201 Created

#### 5. Get Stream by ID
- **Method**: `GET /api/v1/streams/{id}`
- **Response**: HTTP 200 OK or HTTP 404 Not Found

#### 6. Delete Stream
- **Method**: `DELETE /api/v1/streams/{id}`
- **Response**: HTTP 200 OK
```json
{ "message": "stream deleted successfully" }
```
Deleting a stream also removes its materialized views and persisted event history.

---

### Event Ingestion

#### 7. Publish Event to Stream
- **Method**: `POST /api/v1/streams/{id}/events`
- **Headers**:
  - `Content-Type: application/json`
  - *(Optional)* `Idempotency-Key: ride_sf_9001`
- **Request Body**:
```json
{
  "payload": {
    "ride_id": "ride_sf_9001",
    "city": "SanFrancisco",
    "fare_amount": 38.50,
    "driver_id": "drv_44"
  }
}
```
- **Response**: HTTP 202 Accepted
```json
{
  "event_id": "evt_p0_o124",
  "stream_id": "str_84920481",
  "event_time": "2026-10-24T12:05:00.000Z",
  "ingested_at": "2026-10-24T12:05:00.012Z",
  "status": "accepted"
}
```

#### 8. Get Recent Stream Events (Inspection Buffer)
- **Method**: `GET /api/v1/streams/{id}/events?limit=50`
- **Response**: HTTP 200 OK (Array of recent Event objects)

#### 9. Get Stream Event Metrics
- **Method**: `GET /api/v1/streams/{id}/metrics`
- **Response**: HTTP 200 OK
```json
{
  "stream_id": "str_84920481",
  "event_count": 1250,
  "events_last_minute": 16,
  "last_event_at": "2026-10-24T12:05:00.012Z"
}
```
`event_count` is the total number of persisted events for the stream. `events_last_minute` is a rolling 60-second count and is not constrained by the event-history response limit.

#### 10. Get Stream Watermark
- **Method**: `GET /api/v1/streams/{id}/watermark`
- **Response**: HTTP 200 OK
```json
{
  "stream_id": "str_84920481",
  "watermark": "2026-10-24T12:04:55.000Z",
  "max_event_time": "2026-10-24T12:05:00.000Z",
  "watermark_seconds": 1792843495
}
```

---

### Materialized Views

#### 10. List Materialized Views
- **Method**: `GET /api/v1/views`
- **Response**: HTTP 200 OK

#### 11. Create Materialized View (REST Form)
- **Method**: `POST /api/v1/views`
- **Request Body**:
```json
{
  "name": "city_revenue_view",
  "description": "Continuous city-level revenue aggregates",
  "stream_id": "str_84920481",
  "group_by": "city",
  "aggregates": [
    { "function": "count", "as": "trip_count" },
    { "function": "sum", "field": "fare_amount", "as": "total_revenue" },
    { "function": "avg", "field": "fare_amount", "as": "avg_fare" }
  ]
}
```
- **Response**: HTTP 201 Created

#### 12. Query View Table Data
- **Method**: `GET /api/v1/views/{id}/data`
- **Query Parameters**:
  - `group_key`: *(Optional)* Filter for specific group key (e.g. `?group_key=SanFrancisco`)
  - `limit`: *(Optional)* Limit number of returned rows (e.g. `?limit=25`)
  - `window_start` / `window_end`: *(Optional)* Window filtering
- **Response**: HTTP 200 OK
```json
{
  "view_id": "view_91024",
  "view_name": "city_revenue_view",
  "updated_at": "2026-10-24T12:05:01.000Z",
  "total_rows": 2,
  "rows": [
    {
      "city": "SanFrancisco",
      "trip_count": 142,
      "total_revenue": 4892.5,
      "avg_fare": 34.45
    },
    {
      "city": "NewYork",
      "trip_count": 210,
      "total_revenue": 9240.0,
      "avg_fare": 44.0
    }
  ]
}
```

---

### Continuous SQL Engine

#### 13. Execute Continuous SQL
- **Method**: `POST /api/v1/query/execute`
- **Request Body**:
```json
{
  "sql": "SELECT city, total_revenue FROM city_revenue_view WHERE city = 'SanFrancisco' LIMIT 10;"
}
```
- **Response**: HTTP 200 OK
```json
{
  "statement_type": "SELECT",
  "data": {
    "view_name": "city_revenue_view",
    "total_rows": 1,
    "rows": [
      {
        "city": "SanFrancisco",
        "total_revenue": 4892.5
      }
    ]
  },
  "execution_plan": "SelectPlan: ScanView('city_revenue_view') -> PushdownFilter(city=SanFrancisco) -> Projection([city, total_revenue]) -> Limit(10)",
  "plan_cached": true
}
```

#### 14. Compile / Validate SQL (AST Check)
- **Method**: `POST /api/v1/query/compile`
- **Request Body**: `{ "sql": "SELECT * FROM my_view;" }`
- **Response**: HTTP 200 OK
```json
{
  "valid": true,
  "statement_type": "SELECT",
  "ast": { ... }
}
```

### Advanced Frontend Modules

The browser UI's schema registry, pipeline design, dead-letter recovery, and event replay screens use these REST endpoints:

| Method | Route | Purpose |
|---|---|---|
| `GET` / `POST` | `/api/v1/schemas` | List immutable schema versions / register the next version by name |
| `POST` | `/api/v1/schemas/{name}/validate` | Validate a JSON payload against the latest named schema |
| `GET` / `POST` | `/api/v1/pipelines` | List / persist a pipeline design |
| `POST` | `/api/v1/pipelines/validate` | Validate an ordered pipeline design (source, unique node IDs, output) |
| `GET` | `/api/v1/dlq?limit=100` | List rejected event payloads and retry state |
| `POST` | `/api/v1/dlq/retry` | Retry one rejected event using `{"id":"<dead-letter-id>"}` |
| `POST` | `/api/v1/replay` | Start a cancellable, non-mutating replay preview |
| `GET` / `POST` | `/api/v1/replay/{id}` and `/api/v1/replay/{id}/stop` | Read or stop a preview job |

Schema registration accepts `{"name":"ride","definition":{"type":"object",...}}`. Validation currently implements the JSON Schema subset needed by the UI: common primitive/object/array types, `required`, `properties`, `items`, `enum`, `minimum`, and `maximum`. It does not claim full JSON Schema draft compatibility. Pipeline endpoints save and validate designs; they do not execute pipelines.

The DLQ currently captures malformed JSON and required-field validation failures received through REST event ingestion. Retry re-submits the preserved raw payload and reports failed attempts rather than silently discarding them. Replay is intentionally a dry run: offsets are zero-based within the retained recent-event set, the job reports progress, and no events are republished or applied to materialized views.

When PostgreSQL is available, accepted stream events, schema versions, pipeline definitions, and DLQ records are persisted. In standalone mode they use in-memory stores. Historical view backfill is enabled in standalone/direct mode; when the broker is enabled, new views begin processing events after creation to avoid double-counting records still being consumed.

---

## 5. Complete gRPC Service Reference

### Protobuf Contract Definition
The authoritative service contract is located at `backend/api/proto/v1/streamview.proto`:

```protobuf
syntax = "proto3";
package streamview.v1;
option go_package = "github.com/sriinathh/streamview/api/proto/v1;streamviewv1";

service StreamViewService {
  rpc HealthCheck (HealthCheckRequest) returns (HealthCheckResponse);
  rpc GetStatus (GetStatusRequest) returns (GetStatusResponse);
  rpc CreateStream (CreateStreamRequest) returns (StreamResponse);
  rpc GetStream (GetStreamRequest) returns (StreamResponse);
  rpc ListStreams (ListStreamsRequest) returns (ListStreamsResponse);
  rpc DeleteStream (DeleteStreamRequest) returns (DeleteStreamResponse);
  rpc IngestEvent (IngestEventRequest) returns (IngestEventResponse);
  rpc StreamEvents (stream StreamEventsRequest) returns (StreamEventsSummary);
  rpc CreateView (CreateViewRequest) returns (ViewResponse);
  rpc GetView (GetViewRequest) returns (ViewResponse);
  rpc ListViews (ListViewsRequest) returns (ListViewsResponse);
  rpc GetViewData (GetViewDataRequest) returns (ViewDataResponse);
}
```

### Server Reflection Status & `grpcurl` Usage
> [!IMPORTANT]
> **Server Reflection is DISABLED**. When calling gRPC methods via `grpcurl`, you **must provide the `-proto` flag pointing to `streamview.proto`**.

#### 1. Test Health via `grpcurl`
```powershell
grpcurl -plaintext `
  -proto backend/api/proto/v1/streamview.proto `
  localhost:50051 `
  streamview.v1.StreamViewService/HealthCheck
```

#### 2. Get Cluster Status via `grpcurl`
```powershell
grpcurl -plaintext `
  -proto backend/api/proto/v1/streamview.proto `
  localhost:50051 `
  streamview.v1.StreamViewService/GetStatus
```

#### 3. Ingest Single Event via `grpcurl`
```powershell
grpcurl -plaintext `
  -proto backend/api/proto/v1/streamview.proto `
  -d '{"stream_id": "str_123", "payload_json": "{\"ride_id\":\"sf_1\",\"city\":\"SanFrancisco\",\"fare_amount\":30.0}"}' `
  localhost:50051 `
  streamview.v1.StreamViewService/IngestEvent
```

---

## 6. Multi-Language Client Integration Examples

### Python Client

```python
import requests
import json

BASE_URL = "http://localhost:8080"

# Ingest an event with idempotency protection
def publish_ride(stream_id: str, ride_id: str, city: str, fare: float):
    payload = {
        "payload": {
            "ride_id": ride_id,
            "city": city,
            "fare_amount": fare
        }
    }
    headers = {
        "Content-Type": "application/json",
        "Idempotency-Key": ride_id
    }
    resp = requests.post(f"{BASE_URL}/api/v1/streams/{stream_id}/events", json=payload, headers=headers)
    resp.raise_for_status()
    return resp.json()

# Query real-time view
def query_city_revenue(city: str):
    sql = f"SELECT city, total_revenue, avg_fare FROM city_ride_revenue WHERE city = '{city}';"
    resp = requests.post(f"{BASE_URL}/api/v1/query/execute", json={"sql": sql})
    resp.raise_for_status()
    return resp.json()["data"]["rows"]
```

---

### Go Client

```go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type EventWrapper struct {
	Payload map[string]any `json:"payload"`
}

func PublishEvent(ctx context.Context, streamID, rideID, city string, fare float64) error {
	body, _ := json.Marshal(EventWrapper{
		Payload: map[string]any{
			"ride_id":     rideID,
			"city":        city,
			"fare_amount": fare,
		},
	})

	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("http://localhost:8080/api/v1/streams/%s/events", streamID), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", rideID)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	return nil
}
```

---

### Node.js / TypeScript Client

```typescript
import axios from 'axios';

const api = axios.create({ baseURL: 'http://localhost:8080' });

interface RidePayload {
  ride_id: string;
  city: string;
  fare_amount: number;
}

export async function submitRide(streamId: string, ride: RidePayload) {
  const response = await api.post(`/api/v1/streams/${streamId}/events`, {
    payload: ride
  }, {
    headers: {
      'Idempotency-Key': ride.ride_id
    }
  });
  return response.data;
}

export async function queryView(sql: string) {
  const response = await api.post('/api/v1/query/execute', { sql });
  return response.data.data.rows;
}
```

---

## 7. Error Handling & HTTP Status Codes

| Status Code | Meaning | Example Scenario |
| :---: | :--- | :--- |
| `200 OK` | Request succeeded | Status check, query executed, data returned |
| `201 Created` | Entity registered | Stream or Materialized View created |
| `202 Accepted` | Asynchronously enqueued | Event accepted and pushed to Redpanda |
| `400 Bad Request` | Validation failure | Missing required field, malformed JSON, SQL syntax error |
| `404 Not Found` | Entity missing | Stream ID or View ID not found |
| `409 Conflict` | Entity name collision | Stream or View name already exists |
| `500 Server Error`| Internal failure | Database commit failure or unhandled panic |
| `503 Unavailable` | Subsystem offline | SQL compiler not configured |

---

*For operations, cluster scaling, and startup instructions, see the [Operations Guide](OPERATIONS_GUIDE.md).*
