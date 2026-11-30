# 🛠️ StreamView — Local Operations, Cluster Scaling, and Runbook

This operations guide provides authoritative, step-by-step instructions for running, operating, scaling, and gracefully shutting down **StreamView** in a local Windows development environment.

Every command in this document has been verified against the actual repository source code and directory layout.

---

## 📑 Table of Contents

1. [Terminal Setup & Working Directories](#1-terminal-setup--working-directories)
2. [Prerequisites Verification](#2-prerequisites-verification)
3. [Configuration & Safe Environment Variables](#3-configuration--safe-environment-variables)
4. [Step 1: Starting Backing Infrastructure (Docker Compose)](#4-step-1-starting-backing-infrastructure-docker-compose)
5. [Step 2: Starting the StreamView Backend](#5-step-2-starting-the-streamview-backend)
   - [Mode A: Combined Mode (Default Single Binary)](#mode-a-combined-mode-default-single-binary)
   - [Mode B: Dedicated API Node](#mode-b-dedicated-api-node)
   - [Mode C: Dedicated Worker Node](#mode-c-dedicated-worker-node)
6. [Step 3: Launching the Distributed Multi-Worker Cluster](#6-step-3-launching-the-distributed-multi-worker-cluster)
7. [Step 4: Starting the Frontend Dashboard](#7-step-4-starting-the-frontend-dashboard)
8. [Step 5: Verifying Ports and Endpoints](#8-step-5-verifying-ports-and-endpoints)
9. [Step 6: Inspecting Logs & Diagnosing Subsystems](#9-step-6-inspecting-logs--diagnosing-subsystems)
10. [Step 7: Safe Shutdown & Safe Restart Procedures](#10-step-7-safe-shutdown--safe-restart-procedures)
11. [Operational Checklist for Demonstrations](#11-operational-checklist-for-demonstrations)

---

## 1. Terminal Setup & Working Directories

StreamView consists of three execution environments:
1. **Root Directory**: `C:\Users\srinath\Downloads\Kali-Project\StreamView` (Docker Compose, cluster scripts)
2. **Backend Directory**: `C:\Users\srinath\Downloads\Kali-Project\StreamView\backend` (Go build, test, server execution)
3. **Frontend Directory**: `C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend` (Vite, React, npm scripts)

When running StreamView locally, it is best practice to keep **three separate PowerShell terminal tabs open**:
- **Terminal 1 (Infrastructure & Backend)**: Root or `backend/`
- **Terminal 2 (Frontend UI)**: `frontend/`
- **Terminal 3 (Diagnostics & Testing)**: Root or `backend/`

---

## 2. Prerequisites Verification

Before starting services, run the following verification checks in PowerShell:

```powershell
# 1. Verify Go version (requires Go 1.22+)
go version

# 2. Verify Node.js and npm (requires Node 18+)
node -v
npm -v

# 3. Verify Docker Engine is active
docker ps
```

> [!NOTE]
> If `docker ps` outputs an error stating `open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified`, ensure Docker Desktop is started from your Start Menu or by running:
> ```powershell
> Start-Process "C:\Program Files\Docker\Docker\Docker Desktop.exe"
> ```

---

## 3. Configuration & Safe Environment Variables

StreamView is configured via environment variables. Create or inspect the `.env` file in the root or `deployments/` directory:

```ini
# --- Application Environment ---
APP_ENV=development
LOG_LEVEL=info
STREAMVIEW_MODE=combined

# --- Server Ports ---
SERVER_HOST=0.0.0.0
SERVER_PORT=8080
GRPC_PORT=50051

# --- PostgreSQL Persistence ---
POSTGRES_HOST=localhost
POSTGRES_PORT=5433
POSTGRES_USER=streamview_user
POSTGRES_PASSWORD=YOUR_SECURE_PASSWORD_HERE
POSTGRES_DB=streamview_dev
POSTGRES_SSLMODE=disable

# --- Redis Caching ---
REDIS_HOST=localhost
REDIS_PORT=6380
REDIS_URL=redis://localhost:6380/0
REDIS_ENABLED=true

# --- Redpanda / Kafka Distributed Log ---
KAFKA_BROKERS=localhost:9092
KAFKA_TOPIC=streamview.events
KAFKA_GROUP_ID=streamview-engine-group
BROKER_ENABLED=true

# --- Worker Coordination (Phase 8) ---
WORKER_ID=worker-1
WORKER_HEALTH_PORT=8081
WORKER_CONCURRENCY=2
WORKER_SHUTDOWN_TIMEOUT=10s
```

> [!IMPORTANT]
> **Security Rule**: Never commit passwords, tokens, or secret credentials to Git. Use environment variables or local `.env` files that are excluded via `.gitignore`.

---

## 4. Step 1: Starting Backing Infrastructure (Docker Compose)

StreamView relies on Docker Compose to provision PostgreSQL 16, Redis 7, Redpanda (Kafka), Prometheus, and Grafana:

```powershell
# Working Directory: Root of StreamView
cd C:\Users\srinath\Downloads\Kali-Project\StreamView

# Start all backing services in detached mode
docker compose -f deployments/docker-compose.yml up -d
```

### Verifying Container Health
```powershell
docker compose -f deployments/docker-compose.yml ps
```

Expected healthy output:
```
NAME                    IMAGE                         STATUS                    PORTS
streamview-grafana      grafana/grafana:11.2.0        Up (healthy)              127.0.0.1:3001->3000/tcp
streamview-postgres     postgres:16-alpine            Up (healthy)              127.0.0.1:5433->5432/tcp
streamview-prometheus   prom/prometheus:v2.54.1       Up (healthy)              127.0.0.1:9090->9090/tcp
streamview-redis        redis:7-alpine                Up (healthy)              127.0.0.1:6380->6379/tcp
streamview-redpanda     redpanda:v24.2.14             Up (healthy)              127.0.0.1:9092->9092/tcp, 127.0.0.1:9644->9644/tcp
```

---

## 5. Step 2: Starting the StreamView Backend

You can run the backend in one of three modes depending on your operational architecture:

### Mode A: Combined Mode (Default Single Binary)
In `combined` mode, a single server process runs the HTTP REST API (`:8080`), gRPC server (`:50051`), in-memory streaming engine, and background consumer worker.

```powershell
# Working Directory: backend/
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\backend

# Compile server binary
go build -o server.exe ./cmd/server

# Run server in combined mode
.\server.exe
```

Expected boot log output:
```
level=INFO msg="initializing StreamView backend" service=streamview version=0.1.0 mode=combined port=8080
level=INFO msg="PostgreSQL stream and view repositories initialized"
level=INFO msg="materialized views state restored from PostgreSQL" restored_views=0
level=INFO msg="Redpanda durable distributed ingestion and consumer worker active"
level=INFO msg="HTTP server listening" address=0.0.0.0:8080 mode=combined
level=INFO msg="gRPC server listening" address=0.0.0.0:50051 mode=combined
```

### Mode B: Dedicated API Node
In `api` mode, the server handles HTTP and gRPC traffic and produces messages to Redpanda, but **does not consume** or update view states directly. This allows you to scale ingestion independently from state computation.

```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\backend
$env:STREAMVIEW_MODE="api"
$env:SERVER_PORT="8080"
$env:GRPC_PORT="50051"
.\server.exe
```

### Mode C: Dedicated Worker Node
In `worker` mode, the server acts exclusively as a stream processor. It connects to the consumer group, fetches partition records, dedupes them in PostgreSQL, and updates in-memory states. It binds a dedicated health and metrics port without HTTP API collisions.

```powershell
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\backend
$env:STREAMVIEW_MODE="worker"
$env:WORKER_ID="worker-1"
$env:WORKER_HEALTH_PORT="8081"
.\server.exe
```

---

## 6. Step 3: Launching the Distributed Multi-Worker Cluster

StreamView includes pre-built PowerShell scripts in `scripts/` to launch a full distributed topology (1 API Node + 2 Independent Workers) with a single command:

```powershell
# Working Directory: Root
cd C:\Users\srinath\Downloads\Kali-Project\StreamView

# Launch the cluster
.\scripts\run-cluster.ps1
```

### What `run-cluster.ps1` Does:
1. Automatically compiles `backend\server.exe` if not already present.
2. Spawns the **API Node** (`STREAMVIEW_MODE=api`, Port `8080`, gRPC `50051`).
3. Spawns **Worker 1** (`STREAMVIEW_MODE=worker`, ID `worker-1`, HealthPort `8081`).
4. Spawns **Worker 2** (`STREAMVIEW_MODE=worker`, ID `worker-2`, HealthPort `8082`).
5. Saves all active Process IDs (PIDs) to `scripts/cluster-pids.json`.

```
==========================================================
 Starting StreamView Distributed Worker Cluster
==========================================================
[1/3] Starting StreamView API Node (MODE=api, Port=8080)...
[2/3] Starting Worker 1 (MODE=worker, ID=worker-1, HealthPort=8081)...
[3/3] Starting Worker 2 (MODE=worker, ID=worker-2, HealthPort=8082)...

Distributed Cluster Online!
  API Node:      http://localhost:8080/healthz (PID 21404)
  Worker 1:      http://localhost:8081/healthz (PID 21852)
  Worker 2:      http://localhost:8082/healthz (PID 22108)
  Prometheus:    http://localhost:9090
```

---

## 7. Step 4: Starting the Frontend Dashboard

In a separate terminal tab:

```powershell
# Working Directory: frontend/
cd C:\Users\srinath\Downloads\Kali-Project\StreamView\frontend

# Install dependencies (only needed once)
npm install

# Start Vite development server
npm run dev
```

Open your browser to: **`http://localhost:5173`**

---

## 8. Step 5: Verifying Ports and Endpoints

Run this quick verification script in PowerShell to verify that all ports are active and responding:

```powershell
# Check listening TCP ports
netstat -ano | findstr "8080 50051 9090 3001 5433 6380 9092 5173"
```

### Probing HTTP Endpoints

```powershell
# 1. Probe Backend API Status
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/status" -Method GET

# 2. Probe Prometheus Metrics Scrape
Invoke-RestMethod -Uri "http://localhost:8080/metrics" -Method GET | Select-Object -First 10

# 3. Probe Prometheus Server Health
Invoke-RestMethod -Uri "http://localhost:9090/-/healthy" -Method GET

# 4. Probe Grafana Server Health
Invoke-RestMethod -Uri "http://localhost:3001/api/health" -Method GET
```

---

## 9. Step 6: Inspecting Logs & Diagnosing Subsystems

### Backend Application Logs
The backend uses Go's structured `log/slog` library emitting human-readable text logs in development and JSON in production:

```powershell
# Search for errors or warnings in recent logs
Get-Content -Path "C:\Users\srinath\Downloads\Kali-Project\StreamView\backend\server.log" -Tail 50 -Wait
```

### Docker Backing Service Logs
```powershell
# View PostgreSQL logs
docker logs --tail 50 streamview-postgres

# View Redpanda (Kafka) logs
docker logs --tail 50 streamview-redpanda

# View Prometheus logs
docker logs --tail 50 streamview-prometheus

# View Grafana logs
docker logs --tail 50 streamview-grafana
```

---

## 10. Step 7: Safe Shutdown & Safe Restart Procedures

### Graceful Cluster Shutdown
Always stop the running workers and API nodes before stopping Docker containers:

```powershell
# If using the multi-worker cluster script:
cd C:\Users\srinath\Downloads\Kali-Project\StreamView
.\scripts\stop-cluster.ps1
```

If running the backend manually in a terminal, press `Ctrl + C`. The server intercepts `SIGINT` / `SIGTERM` and performs an orderly 4-stage shutdown:
1. Stops accepting new HTTP & gRPC traffic.
2. Flushes the Redpanda producer writer batch.
3. Stops the consumer group loop and finishes in-flight message processing.
4. Closes PostgreSQL connection pools and Redis clients.

### Stopping Backing Containers Without Data Loss
```powershell
# Stop containers while safely preserving database and volume data
docker compose -f deployments/docker-compose.yml stop
```

> [!CAUTION]
> **Never Run `docker compose down -v`!**
> The `-v` flag deletes all Docker named volumes (`postgres_data`, `redpanda_data`, `grafana_data`), completely wiping your stored streams, view states, deduplication tables, and dashboard configs.
> Use `docker compose stop` or `docker compose down` (without `-v`).

### Safe Restart Sequence
To resume work after restarting your computer:
```powershell
# 1. Start Docker containers (preserves existing volumes)
docker compose -f deployments/docker-compose.yml up -d

# 2. Start Backend
cd backend
.\server.exe

# 3. Start Frontend
cd ..\frontend
npm run dev
```

---

## 11. Operational Checklist for Demonstrations

Follow this 5-minute checklist before presenting or demonstrating StreamView:

- [ ] Docker Desktop is running and healthy.
- [ ] `docker compose ps` shows all 5 containers in `Up (healthy)` state.
- [ ] Backend is running on port `8080` (`Invoke-RestMethod http://localhost:8080/api/v1/status` returns status `ok`).
- [ ] Database indicator shows `"database": "connected"` (not `"in_memory"`).
- [ ] Prometheus shows `http://host.docker.internal:8080/metrics` target as `UP` on `http://localhost:9090/targets`.
- [ ] Grafana dashboard `StreamView Engine Observability` is open on `http://localhost:3001`.
- [ ] Frontend dashboard is open on `http://localhost:5173` with a green `Connected` pill.

---

*For API schemas and client code examples, see the [API & gRPC Guide](API_AND_GRPC_GUIDE.md).*
