# 🌊 StreamView — Complete System Documentation & PowerShell Operations Guide

> **StreamView** is a high-performance, self-hosted streaming materialized view engine written in **Go (1.26)** with an interactive **React 19 + TypeScript** dashboard. It continuously ingests high-velocity JSON events over REST or Kafka/Redpanda, executes incremental aggregations (`COUNT`, `SUM`, `AVG`, `MIN`, `MAX`) across user-defined group keys in memory, durably commits state snapshots to **PostgreSQL 16**, invalidates caches in **Redis 7**, and exposes full operational telemetry via **Prometheus** and **Grafana**.

---

## 📑 Table of Contents

1. [Architecture & System Flow](#1-architecture--system-flow)
2. [Complete Technology Stack & Tools](#2-complete-technology-stack--tools)
3. [Repository Directory & Folder Structure](#3-repository-directory--folder-structure)
4. [API Reference (REST & gRPC)](#4-api-reference-rest--grpc)
5. [Prerequisites & Verification for Windows PowerShell](#5-prerequisites--verification-for-windows-powershell)
6. [Step-by-Step PowerShell Setup & Run Guide](#6-step-by-step-powershell-setup--run-guide)
   - [Step 1: Docker Desktop & Infrastructure Setup](#step-1-docker-desktop--infrastructure-setup)
   - [Step 2: Environment Variables Setup](#step-2-environment-variables-setup)
   - [Step 3: Start Backing Services (Postgres, Redis, Kafka, Prometheus, Grafana)](#step-3-start-backing-services-postgres-redis-kafka-prometheus-grafana)
   - [Step 4: Verify Container Health & Connectivity](#step-4-verify-container-health--connectivity)
   - [Step 5: Build & Run Go Backend](#step-5-build--run-go-backend)
   - [Step 6: Build & Run React Frontend](#step-6-build--run-react-frontend)
   - [Step 7: Run Benchmarks & Ingest Test Events](#step-7-run-benchmarks--ingest-test-events)
7. [Service Verification Cheat Sheet (PowerShell Test Commands)](#7-service-verification-cheat-sheet-powershell-test-commands)
8. [Troubleshooting & Common Windows Gotchas](#8-troubleshooting--common-windows-gotchas)

---

## 1. Architecture & System Flow

StreamView separates event ingestion, durable log persistence, continuous incremental computation, and query serving into decoupled stages:

```
                                  ┌─────────────────────────────┐
                                  │   React 19 Frontend UI      │
                                  │   (Vite @ http://localhost:5173)│
                                  └──────────────┬──────────────┘
                                                 │ HTTP / REST
                                                 ▼
┌───────────────────────────┐      ┌─────────────────────────────┐      ┌───────────────────────────┐
│ External Producers / Apps ├─────▶│  StreamView Go Backend      │◀─────┤ gRPC Clients (Port 50051) │
│ (HTTP REST / Ingestion)   │      │  (Port 8080 / Port 50051)   │      └───────────────────────────┘
└───────────────────────────┘      └──────────────┬──────────────┘
                                                  │
                 ┌────────────────────────────────┼────────────────────────────────┐
                 ▼                                ▼                                ▼
  ┌───────────────────────────────┐ ┌───────────────────────────┐ ┌────────────────────────────────┐
  │ Redpanda / Kafka (Port 9092)  │ │ Stream Engine (In-Memory) │ │ Metrics & Observability        │
  │ Topic: streamview.events      │ │ Incremental Aggregations  │ │ /metrics -> Prometheus (9090)  │
  │ Consumer Group Worker (Commit)│ │ Count, Sum, Avg, Min, Max │ │ Dashboards -> Grafana (3001)   │
  └──────────────┬────────────────┘ └─────────────┬─────────────┘ └────────────────────────────────┘
                 │                                │
                 ▼                                ▼
  ┌───────────────────────────────┐ ┌───────────────────────────┐
  │ PostgreSQL 16 (Port 5432)     │ │ Redis 7 (Port 6380)       │
  │ - streams & views catalogs    │ │ - View state caching      │
  │ - view_aggregate_states       │ │ - Real-time pub/sub       │
  │ - processed_events (dedup PK) │ │ - Fast invalidation       │
  └───────────────────────────────┘ └───────────────────────────┘
```

### Ingestion & Computation Pipeline:
1. **Producer Publish**: Events sent via `POST /api/v1/streams/{id}/events` are validated against registered stream schema fields and pushed to **Redpanda (Kafka)** topic `streamview.events` using batch flushing (`BatchTimeout: 5ms`).
2. **Durable Partition Consumer**: Background consumer worker reads partition records and performs transactional deduplication in **PostgreSQL** (`processed_events` table).
3. **Continuous Aggregate Accumulation**: Aggregations are calculated in memory with zero locks across independent group keys, updating numeric accumulators (`count`, `sum`, `min`, `max`, `avg`).
4. **State Persistence & Cache Update**: Accumulator states are persisted to `view_aggregate_states` in PostgreSQL and written to **Redis** for sub-millisecond query retrieval.

---

## 2. Complete Technology Stack & Tools

### Backend Stack
- **Language**: Go `1.26` (`windows/amd64`)
- **Web & Router**: Standard Library `net/http` (`Go 1.22+` enhanced pattern routing)
- **gRPC & Protobuf**: `google.golang.org/grpc v1.84.0`, `google.golang.org/protobuf v1.36.12`
- **Database Driver**: `github.com/jackc/pgx/v5 v5.11.0` (standard `database/sql` driver with connection pooling)
- **Caching**: `github.com/redis/go-redis/v9 v9.23.0`
- **Distributed Event Broker**: `github.com/segmentio/kafka-go v0.4.51`
- **Metrics Telemetry**: `github.com/prometheus/client_golang v1.21.0`
- **Testing & Assertions**: `github.com/stretchr/testify v1.12.1`

### Frontend Stack
- **Framework**: React `19.3.1` + TypeScript `~6.0.3`
- **Bundler & Dev Server**: Vite `8.3.4` (Rolldown engine support)
- **Routing**: React Router DOM `v7.18.4`
- **Charts & Visualization**: Apache ECharts `6.1.0` via `echarts-for-react 3.0.6`
- **Icons**: Lucide React `v1.61.0`
- **HTTP Client**: Axios `v1.20.0`
- **Styling**: Vanilla CSS (CSS Custom Property Design Tokens supporting clean Light/Dark modes)
- **Linter**: Oxlint `1.88.0`

### Infrastructure & Deployments
- **Docker Engine**: Docker Desktop for Windows (Docker `v28.0+` / `v29.0+`)
- **PostgreSQL**: `postgres:16-alpine` (Port `5432`)
- **Redis**: `redis:7-alpine` (Port `6380` on host, mapped to `6379` container)
- **Redpanda (Kafka-compatible)**: `docker.redpanda.com/redpandadata/redpanda:v24.2.14` (Kafka Wire API on `9092`, Admin API on `9644`)
- **Prometheus**: `prom/prometheus:v2.54.1` (Scrape port `9090`)
- **Grafana**: `grafana/grafana:11.2.0` (UI port `3001` with pre-provisioned data sources & dashboards)

---

## 3. Repository Directory & Folder Structure

```
StreamView/
├── backend/                              # Go 1.26 Core Engine & Services
│   ├── api/proto/                        # gRPC Protocol Buffer Definitions
│   │   ├── streamview.proto              # Service RPCs (StreamService, ViewService, QueryService)
│   │   └── v1/                           # Compiled Go Protobuf Stubs (*.pb.go)
│   ├── cmd/                              # Application Entry Points
│   │   ├── server/main.go                # HTTP + gRPC Server bootstrapper & lifecycle
│   │   └── benchmark/main.go             # High-throughput load generator & verification CLI
│   ├── internal/                         # Private Core Modules
│   │   ├── api/                          # REST Handlers, HTTP Router & Middlewares (CORS, Recover, Logging)
│   │   ├── broker/                       # Redpanda/Kafka Producer & Consumer Group Worker
│   │   ├── cache/                        # Redis client wrapper & key invalidation
│   │   ├── config/                       # Configuration loader (.env, environment variables)
│   │   ├── engine/                       # Core in-memory streaming execution engine
│   │   ├── grpc/                         # gRPC Server implementation & Protobuf mapping
│   │   ├── ingest/                       # Event schema validation & ingestion pipeline
│   │   ├── logger/                       # Structured JSON/Text slog logger
│   │   ├── materializedview/             # Aggregator accumulators (Count, Sum, Avg, Min, Max)
│   │   ├── metrics/                      # Prometheus collectors (throughput, latency, DB stats)
│   │   ├── models/                       # Domain data structures (Stream, View, Event)
│   │   ├── repository/                   # Storage interfaces & PostgreSQL/In-Memory implementations
│   │   ├── services/                     # Business logic (StreamService, ViewService)
│   │   ├── sqlparser/                    # ANSI SQL Parser, Lexer & Query AST Compiler
│   │   └── storage/                      # PostgreSQL connection pool & Schema Migrations
│   ├── tests/                            # Integration, Broker, Observability & Fault-Recovery tests
│   ├── go.mod                            # Go module dependencies
│   ├── go.sum                            # Checksums for dependencies
│   ├── server.exe                        # Pre-compiled backend server executable (Windows)
│   └── benchmark.exe                     # Pre-compiled benchmark load testing tool (Windows)
│
├── frontend/                             # React 19 + TypeScript SPA
│   ├── public/                           # Static public assets
│   ├── src/
│   │   ├── assets/                       # Images and static media
│   │   ├── components/                   # UI Components (Navbar, Sidebar, Modals, StatCards)
│   │   ├── context/                      # Global State & Theme Context (Dark / Light)
│   │   ├── pages/                        # Page Views
│   │   │   ├── Overview.tsx              # Executive stats, engine health & stream counters
│   │   │   ├── Streams.tsx               # Stream registration, schema editor & event emitter
│   │   │   ├── MaterializedViews.tsx     # View creation, continuous group-by data & charts
│   │   │   ├── QueryExplorer.tsx         # SQL query editor with AST compiler & syntax preview
│   │   │   ├── Monitoring.tsx            # Real-time event charts & metrics dashboard
│   │   │   └── Settings.tsx              # Backend connection tester & runtime diagnostics
│   │   ├── services/                     # Axios API clients & WebSocket endpoints
│   │   ├── types/                        # TypeScript interfaces (Stream, View, Event, Schema)
│   │   ├── App.tsx                       # Main application shell with routing
│   │   ├── index.css                     # Custom design tokens & global responsive styling
│   │   └── main.tsx                      # Vite React entry point
│   ├── .env                              # Frontend runtime environment (VITE_API_BASE_URL)
│   ├── package.json                      # NPM dependencies & build scripts
│   └── vite.config.ts                    # Vite build configuration
│
├── deployments/                          # Local Infrastructure Orchestration
│   ├── .env                              # Docker Compose environment variables
│   ├── .env.example                      # Template for infrastructure variables
│   ├── docker-compose.yml                # Multi-service stack (Postgres, Redis, Redpanda, Prometheus, Grafana)
│   ├── prometheus/
│   │   └── prometheus.yml                # Scrape target config pointing to host.docker.internal:8080
│   ├── grafana/
│   │   ├── provisioning/                 # Auto-provisioned Datasources & Dashboards
│   │   └── dashboards/
│   │       └── streamview_dashboard.json # Pre-built StreamView telemetry dashboard
│   └── README.md                         # Infrastructure setup guide
│
├── docs/                                 # Engineering Reports & Architecture Docs
│   └── phase6-performance-and-reliability.md # Detailed benchmarking & fault recovery report
│
├── scripts/                              # Helper Automation Scripts
└── STREAM.md                             # Root Comprehensive Documentation (This file)
```

---

## 4. API Reference (REST & gRPC)

### Base URL: `http://localhost:8080`

### 4.1 System & Observability
| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/healthz` or `/health` | Liveness & readiness probe (DB & Redis health) |
| `GET` | `/api/v1/status` | Engine runtime status, version, uptime, and component states |
| `GET` | `/metrics` | Prometheus metrics scrape endpoint (Standard Prometheus format) |

### 4.2 Stream Management
| Method | Endpoint | Description | Sample Request Body |
|---|---|---|---|
| `GET` | `/api/v1/streams` | List all registered data streams | — |
| `POST` | `/api/v1/streams` | Register a new stream with schema validation | `{"name":"orders","description":"Orders stream","fields":[{"name":"order_id","type":"string"},{"name":"amount","type":"float"},{"name":"region","type":"string"}]}` |
| `GET` | `/api/v1/streams/{id}` | Get stream details by ID | — |
| `DELETE`| `/api/v1/streams/{id}` | Delete a stream and its materialized views | — |

### 4.3 Event Ingestion
| Method | Endpoint | Description | Sample Request Body |
|---|---|---|---|
| `POST` | `/api/v1/streams/{id}/events` | Ingest single event (Durable publish to Redpanda) | `{"data":{"order_id":"ord_101","amount":89.50,"region":"US-East"}}` |
| `GET` | `/api/v1/streams/{id}/events` | Read recent events ingested for this stream | Query params: `?limit=50` |

### 4.4 Materialized Views
| Method | Endpoint | Description | Sample Request Body |
|---|---|---|---|
| `GET` | `/api/v1/views` | List all active materialized views | — |
| `POST` | `/api/v1/views` | Create continuous streaming view | `{"name":"revenue_by_region","stream_id":"<ID>","group_by":"region","aggregates":[{"field":"amount","func":"SUM","alias":"total_revenue"},{"field":"order_id","func":"COUNT","alias":"order_count"}]}` |
| `GET` | `/api/v1/views/{id}` | Get view specification & processing stats | — |
| `GET` | `/api/v1/views/{id}/data` | Fetch current computed aggregated state rows | — |
| `DELETE`| `/api/v1/views/{id}` | Drop materialized view | — |

### 4.5 SQL Compiler
| Method | Endpoint | Description | Sample Request Body |
|---|---|---|---|
| `POST` | `/api/v1/query/compile` | Parse ANSI SQL & compile to execution AST | `{"sql":"SELECT region, SUM(amount) AS total FROM orders GROUP BY region"}` |
| `POST` | `/api/v1/query/execute` | Execute query against active materialized views | `{"sql":"SELECT * FROM revenue_by_region"}` |

### 4.6 gRPC Services (Port `50051`)
- **Package**: `streamview.v1`
- **Services**:
  - `StreamService`: `CreateStream`, `GetStream`, `ListStreams`, `IngestEvent`
  - `ViewService`: `CreateView`, `GetView`, `GetViewData`, `ListViews`
  - `HealthService`: `Check` (Health status ping)

---

## 5. Prerequisites & Verification for Windows PowerShell

Open a **Windows PowerShell** terminal (Administrator or regular user) and check that required runtimes are available:

```powershell
# 1. Verify Go version (requires Go 1.22+)
go version

# 2. Verify Node.js & npm (requires Node 18+)
node -v
npm -v

# 3. Verify Docker version
docker --version
docker compose version
```

> [!IMPORTANT]
> **Docker Desktop for Windows must be running**:
> If you get `open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified`, launch **Docker Desktop** from your Windows Start Menu, or execute in PowerShell:
> ```powershell
> Start-Process "C:\Program Files\Docker\Docker\Docker Desktop.exe"
> ```
> Wait until Docker Desktop reports that Docker Engine is running before starting the containers.

---

## 6. Step-by-Step PowerShell Setup & Run Guide

### Step 1: Docker Desktop & Infrastructure Setup
Navigate to the root of the StreamView repository:

```powershell
# Set workspace directory
Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView"
```

### Step 2: Environment Variables Setup
Copy the sample environment file to `.env` in `deployments/`:

```powershell
# Copy deployments .env.example to .env
Copy-Item .\deployments\.env.example .\deployments\.env
```

Ensure `deployments\.env` contains these verified ports and credentials:
```ini
POSTGRES_DB=streamview_dev
POSTGRES_USER=streamview_user
POSTGRES_PASSWORD=StreamView@2026
POSTGRES_PORT=5432

REDIS_HOST=localhost
REDIS_PORT=6380
REDIS_URL=redis://localhost:6380/0

KAFKA_BROKERS=localhost:9092
KAFKA_PORT=9092
REDPANDA_ADMIN_PORT=9644
KAFKA_TOPIC=streamview.events
KAFKA_GROUP_ID=streamview-engine-group
BROKER_ENABLED=true
```

### Step 3: Start Backing Services (Postgres, Redis, Kafka, Prometheus, Grafana)
Start the complete 5-container infrastructure stack in detached mode:

```powershell
docker compose -f deployments/docker-compose.yml --env-file deployments/.env up -d
```

### Step 4: Verify Container Health & Connectivity
Check that all 5 services are active and healthy:

```powershell
# View running container status
docker compose -f deployments/docker-compose.yml ps
```

You should see:
- `streamview-postgres` (Port `127.0.0.1:5432`) — `healthy`
- `streamview-redis` (Port `127.0.0.1:6380`) — `healthy`
- `streamview-redpanda` (Port `127.0.0.1:9092`, `9644`) — `healthy`
- `streamview-prometheus` (Port `127.0.0.1:9090`) — `healthy`
- `streamview-grafana` (Port `127.0.0.1:3001`) — `healthy`

Test service responsiveness directly from PowerShell:

```powershell
# Test Redis PING
docker exec -it streamview-redis redis-cli ping
# Expected: PONG

# Test PostgreSQL Database connection
docker exec -it streamview-postgres pg_isready -U streamview_user -d streamview_dev
# Expected: accepting connections

# Test Redpanda Cluster Health
docker exec -it streamview-redpanda rpk cluster health
# Expected: HEALTHY
```

### Step 5: Build & Run Go Backend

Open a dedicated PowerShell terminal for the backend:

```powershell
# Navigate to backend directory
Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\backend"

# Run tests to verify code integrity
go test ./internal/... -count=1

# Option A: Build standalone Windows binary
go build -o server.exe ./cmd/server
.\server.exe

# Option B: Run directly with go run
go run cmd/server/main.go
```

The backend starts listening on:
- **HTTP REST & Metrics**: `http://localhost:8080`
- **gRPC API**: `0.0.0.0:50051`

Verify backend status from another PowerShell prompt:
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/healthz"
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status"
```

### Step 6: Build & Run React Frontend

Open a dedicated PowerShell terminal for the frontend:

```powershell
# Navigate to frontend directory
Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\frontend"

# Install NPM dependencies
npm install

# Option A: Run Vite local development server
npm run dev

# Option B: Build optimized production bundle
npm run build
npm run preview
```

Open your browser to:
- **Dashboard UI**: `http://localhost:5173`
- **Grafana Dashboards**: `http://localhost:3001` (Anonymous Viewer enabled, or Admin user `admin` / pass `admin`)
- **Prometheus Targets**: `http://localhost:9090/targets`

### Step 7: Run Benchmarks & Ingest Test Events

To simulate realistic high-throughput stream ingestion:

```powershell
# Navigate to backend directory
Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\backend"

# Run benchmark smoke test (50 events, 2 workers)
go run cmd/benchmark/main.go -profile smoke -url http://localhost:8080

# Run moderate benchmark (500 events, 8 workers)
go run cmd/benchmark/main.go -profile moderate -url http://localhost:8080
```

---

## 7. Service Verification Cheat Sheet (PowerShell Test Commands)

All commands below are ready to copy and paste directly into PowerShell:

### 1. Test Ingestion REST API (Create Stream, View, and Ingest Event)

```powershell
# 1. Create a stream named 'telemetry'
$stream = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams" -Method POST -ContentType "application/json" -Body '{
  "name": "telemetry",
  "description": "IoT Sensor telemetry stream",
  "fields": [
    {"name": "sensor_id", "type": "string"},
    {"name": "temperature", "type": "float"},
    {"name": "humidity", "type": "float"}
  ]
}'
$streamId = $stream.stream.id
Write-Host "Created Stream ID: $streamId"

# 2. Create a Materialized View calculating Average Temperature & Count per Sensor
$view = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/views" -Method POST -ContentType "application/json" -Body @"
{
  "name": "avg_temp_by_sensor",
  "stream_id": "$streamId",
  "group_by": "sensor_id",
  "aggregates": [
    {"field": "temperature", "func": "AVG", "alias": "avg_temperature"},
    {"field": "temperature", "func": "MAX", "alias": "max_temperature"},
    {"field": "sensor_id", "func": "COUNT", "alias": "readings_count"}
  ]
}
"@
$viewId = $view.view.id
Write-Host "Created View ID: $viewId"

# 3. Ingest sample sensor events
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" -Method POST -ContentType "application/json" -Body '{"data": {"sensor_id": "sensor_A", "temperature": 24.5, "humidity": 60}}'
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" -Method POST -ContentType "application/json" -Body '{"data": {"sensor_id": "sensor_A", "temperature": 26.5, "humidity": 58}}'
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/streams/$streamId/events" -Method POST -ContentType "application/json" -Body '{"data": {"sensor_id": "sensor_B", "temperature": 19.2, "humidity": 72}}'

# 4. Query Materialized View aggregated data
Start-Sleep -Seconds 1
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/views/$viewId/data" | ConvertTo-Json -Depth 5
```

### 2. Check Prometheus Metrics in PowerShell

```powershell
# Scrape raw Prometheus metrics
(Invoke-WebRequest -Uri "http://localhost:8080/metrics").Content -split "`n" | Select-String "streamview"
```

### 3. Check Docker Infrastructure Logs

```powershell
# Tail logs across all services
docker compose -f deployments/docker-compose.yml logs -f --tail=30

# Tail PostgreSQL logs only
docker compose -f deployments/docker-compose.yml logs -f postgres

# Tail Redpanda Kafka broker logs
docker compose -f deployments/docker-compose.yml logs -f redpanda
```

### 4. Teardown / Stop Containers

```powershell
# Stop all containers (retaining persistent database data)
docker compose -f deployments/docker-compose.yml down

# Stop and wipe database/kafka volumes (Fresh clean slate)
docker compose -f deployments/docker-compose.yml down -v
```

---

## 8. Troubleshooting & Common Windows Gotchas

| Issue | Cause | PowerShell Solution |
|---|---|---|
| `open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified` | Docker Desktop service is stopped or not running. | Launch Docker Desktop from Windows Start Menu or execute `Start-Process "C:\Program Files\Docker\Docker\Docker Desktop.exe"`. Wait for icon to show green. |
| `bind: address already in use` on port 5432 | A local native PostgreSQL instance is already installed on Windows. | Change `POSTGRES_PORT=5433` in `deployments\.env` or stop native service via `Stop-Service postgresql*`. |
| `bind: address already in use` on port 6379 | A native Redis service is running locally. | StreamView maps Redis host port to `6380` by default. Verify `REDIS_PORT=6380` in `deployments\.env`. |
| Backend reports `could not connect to PostgreSQL (falling back to in-memory)` | PostgreSQL container is still starting or password mismatch. | Verify `docker compose ps` shows `healthy`. Check `POSTGRES_PASSWORD` in `deployments/.env`. |
| Ingestion latency > 1 sec | Unconfigured Kafka batch timeout. | Already resolved in `internal/broker/producer.go` (`BatchTimeout: 5ms`). Recompile backend if modifying broker files. |
| Frontend Axios `Network Error` | Backend server is not running on port 8080. | Verify `server.exe` is running and test `Invoke-RestMethod http://localhost:8080/healthz`. |

---

## 🚀 Port & Access URL Summary

| Component | Protocol | Host / Local URL | Default Credentials |
|---|---|---|---|
| **Frontend UI** | HTTP | [http://localhost:5173](http://localhost:5173) | None |
| **Backend API** | HTTP | [http://localhost:8080](http://localhost:8080) | None |
| **gRPC Server** | gRPC | `localhost:50051` | None |
| **Prometheus** | HTTP | [http://localhost:9090](http://localhost:9090) | None |
| **Grafana** | HTTP | [http://localhost:3001](http://localhost:3001) | `admin` / `admin` (or Anonymous Viewer) |
| **PostgreSQL** | TCP | `127.0.0.1:5432` | `streamview_user` / `StreamView@2026` |
| **Redis** | TCP | `127.0.0.1:6380` | None |
| **Redpanda Kafka** | TCP | `127.0.0.1:9092` | None |
| **Redpanda Admin**| HTTP | `127.0.0.1:9644` | None |


backend 

Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\backend"

# Run with Go
go run cmd/server/main.go
# (Or run the pre-built binary: .\server.exe)


Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\backend"

go run cmd/benchmark/main.go -profile smoke -url http://localhost:8080




frontend 

Set-Location "c:\Users\srinath\Downloads\Kali-Project\StreamView\frontend"

npm install
npm run dev


5. Access Links
Frontend Dashboard: http://localhost:5173
Backend API & Health: http://localhost:8080/healthz
Prometheus Metrics: http://localhost:8080/metrics & http://localhost:9090
Grafana Dashboards: http://localhost:3001 (admin / admin or Anonymous Viewer)


🟢 Currently LIVE & Accessible Right Now
You can now click and open:

Service	URL	Status	Details
Frontend Dashboard	http://localhost:5173	ONLINE	Vite dev server running in background.
Backend API & Health	http://localhost:8080/healthz	ONLINE	Responding with {"status":"ok","service":"streamview"}.
Prometheus Metrics (Backend)	http://localhost:8080/metrics	ONLINE	Live Prometheus metrics scraped directly from the Go engine.
API Runtime Status	http://localhost:8080/api/v1/status	ONLINE	Connected to your local PostgreSQL instance on port 5432.
 


streamview-prometheus (Port 9090)
streamview-grafana (Port 3001 with pre-provisioned StreamView dashboards)
streamview-redpanda (Kafka on Port 9092)
streamview-redis (Port 6380)
streamview-postgres (Port 5433)





 All Live Service Access Links
Service	Direct Link	Status	Credentials / Notes
Prometheus Dashboard	http://localhost:9090	ONLINE (HTTP 200)	Scraping Go engine metrics every 2s
Grafana Dashboard	http://localhost:3001	ONLINE (HTTP 200)	User: admin / Password: admin (or Anonymous Viewer)
Frontend UI	http://localhost:5173	ONLINE (HTTP 200)	React 19 + Vite Dashboard
Backend API & Health	http://localhost:8080/healthz	ONLINE (HTTP 200)	Core Streaming View Engine
Prometheus Raw Metrics	http://localhost:8080/metrics	ONLINE (HTTP 200)	Direct /metrics scrape endpoint
🔍 Verification Proof from PowerShell
text
Frontend_5173   : 200 OK
Backend_8080    : 200 OK
Metrics_8080    : 200 OK
Prometheus_9090 : 200 OK
Grafana_3001    : 200 OK






1. Check what metrics Prometheus actually has

In Prometheus, run:

PromQL
up

This works for you already ✅.

Now run:

PromQL
scrape_samples_scraped

If that returns data, Prometheus is scraping metrics.

2. See all metric names

Go to:

Status → TSDB Status

or type:

PromQL
{__name__=~".+"}

If that shows metrics, look for names like:

Plain Text
jvm_memory_used_bytes
process_cpu_usage
http_server_requests_seconds_count
3. Check the Metrics Endpoint

Open in the browser:

Plain Text
http://localhost:8080/actuator/prometheus

What do you see?

Lots of lines beginning with # HELP, # TYPE, jvm_... → metrics are exposed correctly ✅
404 / error page → Actuator Prometheus endpoint is not configured ❌
Empty page → application not exposing metrics ❌
4. Check Prometheus Targets

Open:

Plain Text
http://localhost:9090/targets

Look for:

Plain Text
streamview-backend UP

and check the scrape URL.

5. Try filtering by your job

Since your target is:

Plain Text
job="streamview-backend"

run:

PromQL
up{job="streamview-backend"}

Then try:

PromQL
count({job="streamview-backend"})

If this returns a number greater than 0, metrics exist.

Most likely, Prometheus can see your app (up = 1), but your Spring Boot app is not exposing Micrometer/Actuator metrics yet. That's why queries like:

PromQL
jvm_memory_used_bytes

return empty.

Please open:

Plain Text
http://localhost:8080/actuator/prometheus



🔴 1. Redis Commands (Docker & WSL)
A. Open Interactive Redis Shell (Live Terminal)
Run this in PowerShell or WSL to enter the interactive redis-cli prompt:

powershell
docker exec -it streamview-redis redis-cli
(Inside the shell, type exit or press Ctrl + C to quit).

B. Run One-Liner Commands from Windows PowerShell
You can query Redis directly without entering the shell:

powershell
# 1. Ping Redis (Should return PONG)
docker exec streamview-redis redis-cli ping
# 2. List all cached keys in the database
docker exec streamview-redis redis-cli keys "*"
# 3. Read a specific key's value
docker exec streamview-redis redis-cli get "view:view_a2ff1d85a2db:data"
# 4. Set a key manually for testing
docker exec streamview-redis redis-cli set "test:streamview" "engine_active"
# 5. Inspect Redis memory and performance stats
docker exec streamview-redis redis-cli info memory
docker exec streamview-redis redis-cli info stats
# 6. Live Stream Monitor (Watch queries & writes as they happen)
docker exec -it streamview-redis redis-cli monitor
# 7. Clear/Flush Redis Cache (When resetting)
docker exec streamview-redis redis-cli flushdb
C. Run Redis Commands through WSL
If you are inside an Ubuntu / WSL terminal:

bash
# Interactive CLI from WSL
docker exec -it streamview-redis redis-cli
# Direct query from WSL
docker exec streamview-redis redis-cli keys "*"
docker exec streamview-redis redis-cli info server
Or trigger WSL directly from Windows PowerShell:

powershell
wsl -e docker exec streamview-redis redis-cli ping
🐘 2. PostgreSQL (psql) Commands to Query & Retrieve Database
Your live StreamView backend stores metadata and state snapshots in PostgreSQL database streamview_dev.

A. Connect via Docker Container
powershell
# Open interactive psql terminal inside the container
docker exec -it streamview-postgres psql -U streamview_user -d streamview_dev
B. Connect via Windows Native psql.exe
The live backend is connected to your Windows PostgreSQL instance on port 5432:

powershell
# Set session password so it does not prompt
$env:PGPASSWORD = "StreamView@2026"
# Open interactive psql shell
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432
C. Useful SQL Queries to Retrieve StreamView Data
You can run these directly from PowerShell with -c "<SQL>":

1. List All Database Tables
powershell
$env:PGPASSWORD = "StreamView@2026"
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432 -c "\dt"
Expected Tables:

streams (Registered streaming sources & schemas)
views (Defined materialized views & aggregation rules)
view_aggregate_states (Continuous calculated aggregates)
processed_events (Deduplicated ingested event IDs)
schema_migrations (Applied database schema versions)
2. Retrieve Registered Streams (Catalog & Schema)
powershell
$env:PGPASSWORD = "StreamView@2026"
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432 -c "
SELECT id, name, description, status, jsonb_pretty(fields) AS schema_fields, created_at 
FROM streams;
"
3. Retrieve All Materialized Views
powershell
$env:PGPASSWORD = "StreamView@2026"
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432 -c "
SELECT id, name, stream_id, group_by, events_processed, jsonb_pretty(aggregates) AS aggregation_rules 
FROM views;
"
4. Retrieve Computed Aggregates (Real-Time Accumulated View State)
This retrieves the continuous mathematical calculations (COUNT, SUM, AVG, MIN, MAX) grouped by your keys:

powershell
$env:PGPASSWORD = "StreamView@2026"
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432 -c "
SELECT view_id, group_key, jsonb_pretty(accumulators) AS state_accumulators, updated_at 
FROM view_aggregate_states;
"
5. Retrieve Ingested & Deduplicated Events
powershell
$env:PGPASSWORD = "StreamView@2026"
& "C:\Program Files\PostgreSQL\18\bin\psql.exe" -U streamview_user -d streamview_dev -p 5432 -c "
SELECT stream_id, event_id, partition, offset_num, status, processed_at 
FROM processed_events 
ORDER BY processed_at DESC 
LIMIT 10;
"
🐧 3. WSL Shell Commands into Containers
If you need a bash shell inside the container filesystems for inspection:

powershell
# Open a shell inside the Redis container
docker exec -it streamview-redis /bin/sh
# Open a shell inside the PostgreSQL container
docker exec -it streamview-postgres /bin/sh
# Open a shell inside the Redpanda (Kafka) container
docker exec -it streamview-redpanda /bin/bash
Inside the Redpanda container, you can check Kafka cluster status and topics:

bash
rpk cluster health
rpk topic list





 StreamView — Complete Project Audit, Documentation Suite & Operations Guide
We have completed an exhaustive, source-code-grounded repository audit of StreamView and created a complete suite of professional, beginner-friendly documentation files inside your existing repository.

📑 Deliverables Summary
The following 7 documentation files have been created in the repository:

File	Location	Purpose & Highlights
README.md	

/README.md
Primary GitHub README: Project problem statement, full Mermaid architecture diagram, data flow walkthrough, verified technology stack, quick-start guide, local endpoints table, SQL examples, benchmark highlights, and safety rules.
explain.md	

/explain.md
Student Developer Master Guide: Complete beginner mental model, layer-by-layer architectural tour (Layers 1–10), continuous aggregation math ($O(1)$), RideFlow startup walkthrough, hands-on operations, and interview checklist.
USER_GUIDE.md	

/docs/USER_GUIDE.md
Dashboard Walkthrough: In-depth guide to all 6 React 19 pages (Overview, Streams, Materialized Views, Query Explorer, Monitoring, Settings), metric definitions, healthy vs. concerning values, and supported vs. unsupported UI operations.
OPERATIONS_GUIDE.md	

/docs/OPERATIONS_GUIDE.md
Operations & Cluster Runbook: Safe environment variable management, starting backing services via Docker Compose, running backend modes (combined, api, worker), multi-worker cluster scripts (run-cluster.ps1 / stop-cluster.ps1), port verification, log inspection, and non-destructive restart procedures.
UBER_LIKE_USE_CASE.md	

/docs/UBER_LIKE_USE_CASE.md
RideFlow Startup Scenario: Realistic ride-hailing architecture (ride.completed), stream schema, lifetime and tumbling window DDL, simulated multi-city event ingestion, sub-millisecond point lookups, and transactional deduplication verification.
TROUBLESHOOTING.md	

/docs/TROUBLESHOOTING.md
Diagnostic Runbook: Safe diagnostic commands, log interpretation, and non-destructive fixes for 18 failure scenarios (ports in use, broker disconnected, PostgreSQL fallback, consumer lag, stale query plans, Grafana empty states, etc.).
API_AND_GRPC_GUIDE.md	

/docs/API_AND_GRPC_GUIDE.md
Developer API Reference: Complete REST endpoint documentation (payloads, status codes, idempotency headers), authoritative gRPC Protobuf definitions, grpcurl commands with -proto flags, and multi-language client examples (Python, Go, TypeScript).
🔍 Key Findings from the Repository Source Code Audit
1. Backend & Execution Modes
Single Source Entry Point: 

backend/cmd/server/main.go
 supports three distinct operational modes via STREAMVIEW_MODE:
combined (Default): Runs the REST API (:8080), gRPC server (:50051), in-memory engine, and consumer worker in one process.
api: Ingestion and query serving only. Produces to Redpanda; does not update views directly.
worker: Dedicated stream processor. Binds a separate health & metrics port (:8081, :8082), participates in consumer group partition balancing, and executes state snapshots.
In-Memory Graceful Fallback: If PostgreSQL or Redis is offline or starting up, the backend logs a warning and automatically falls back to thread-safe in-memory maps, allowing development without external dependencies.
State Recovery: On boot with PostgreSQL enabled, the backend automatically reads all view definitions from the views table and restores accumulators from view_aggregate_states.
2. Event Ingestion, Redpanda & Transactional Deduplication
Broker Integration: Ingestion pushes events to Redpanda (Kafka wire protocol on :9092) topic streamview.events partitioned by hashing stream_id with RequiredAcks = RequireAll (-1).
Manual Offset Commits: Consumer workers disable auto-commits (CommitInterval: 0). The worker only advances its Kafka partition offset after the PostgreSQL transaction successfully commits.
Exactly-Once Deduplication: Enforced via an atomic PostgreSQL transaction inserting into processed_events using composite primary key (stream_id, event_id). If an event is re-delivered, the collision is recognized and accumulator updates are skipped.
3. Continuous SQL Dialect & Query Optimization (Phase 9)
Supported DDL:
sql
CREATE MATERIALIZED VIEW <view_name>
[WITH (description = '...')]
AS SELECT [<col>,] COUNT(*), SUM(<field>), AVG(<field>), MIN(<field>), MAX(<field>)
FROM <stream_name>
[GROUP BY <col>]
[TUMBLING WINDOW <dur> | SLIDING WINDOW <dur> SLIDE <dur>];
Supported Queries:
sql
SELECT * FROM <view_name>;
SELECT <cols> FROM <view_name> WHERE <group_col> = '<val>' LIMIT <n>;
Execution Optimization:
Point lookups execute in ~658 nanoseconds with 8 memory allocations (a 751x speedup over full scans).
Plan cache lookups execute in ~44 nanoseconds (0 B/op, 0 allocs/op).
Self-Healing Stale-Plan Recovery: If a view is recreated or altered while an API node is disconnected, the cached plan detects the version mismatch (ErrStalePlan), purges the stale plan, and automatically recompiles against the new generation on the fly.
Unsupported SQL Constructs: JOIN, multi-column GROUP BY, ORDER BY, HAVING, and nested subqueries are intentionally not supported.
4. gRPC Service & Protobuf Reflection
Protobuf Definition: Located at 

backend/api/proto/v1/streamview.proto
, implementing StreamViewService.
Reflection Status: Server reflection is disabled. Clients using CLI tools like grpcurl must supply the -proto backend/api/proto/v1/streamview.proto flag.
5. Frontend & UI Capabilities
Tech Stack: React 19.3.1 + TypeScript ~6.0.3 + Vite 8.3.4 + Apache ECharts 6.1.0.
Supported Actions in UI:
Full CRUD lifecycle for Streams and Materialized Views.
Interactive event publication with client-side and server-side JSON validation.
View inspector modal with live EChart visualizations and CSV/JSON export.
Continuous SQL terminal with AST syntax viewer and execution plan explainer.
Dedicated Monitoring and Settings pages with Dark/Light theme toggling.
Unsupported Actions in UI: In-place schema editing (streams are immutable event contracts), stream pausing, and partition offset resetting (managed via Kafka/Redpanda CLI).
🚀 Quick-Start Operational Verification
1. Active Services Status Check
Your background services are already online:

Backend: Active on PID 17684 (http://localhost:8080/api/v1/status returns HTTP 200 ok).
Prometheus: Active on http://localhost:9090 (Scraping backend at host.docker.internal:8080/metrics in state UP).
Grafana: Active on http://localhost:3001 (Dashboard: StreamView Engine Observability).
PostgreSQL: Active on 127.0.0.1:5433.
Redis: Active on 127.0.0.1:6380.
Redpanda: Active on 127.0.0.1:9092.
2. Launch the Frontend
In your frontend terminal:

powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend
npm run dev
Open http://localhost:5173 in your browser.

3. Run the Automated Tests & Benchmarks
powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\backend
go test -v ./...
go test -run '^$' -bench . -benchmem ./internal/sqlparser
📖 Recommended Next Reading
For a complete student-friendly walkthrough of the system architecture and RideFlow example, start with 

explain.md
.
To demonstrate or test the web dashboard page by page, open 

docs/USER_GUIDE.md
.
For local cluster startup and shutdown procedures, consult 

docs/OPERATIONS_GUIDE.md
.
For complete endpoint contracts and Protobuf definitions, refer to 

docs/API_AND_GRPC_GUIDE.md
.




CREATE MATERIALIZED VIEW <view_name>
[WITH (description = '...')]
AS SELECT [<col>,] COUNT(*), SUM(<field>), AVG(<field>), MIN(<field>), MAX(<field>)
FROM <stream_name>
[GROUP BY <col>]
[TUMBLING WINDOW <dur> | SLIDING WINDOW <dur> SLIDE <dur>];
