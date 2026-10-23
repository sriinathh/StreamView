# StreamView Local Development Infrastructure

This directory contains the Docker Compose configuration for running local backing services (**PostgreSQL** and **Redis**) during StreamView development.

> [!NOTE]
> **Backend Integration Status:** The current StreamView Go backend utilizes an in-memory stream repository (`internal/repository/memory.go`). Neither PostgreSQL nor Redis is connected to the backend codebase yet; these containers provide local developer sandboxes for upcoming persistence and caching driver integration.

---

## 📋 Architecture & Included Services

- **PostgreSQL 16 (`postgres:16-alpine`)**:
  - Purpose: Relational metadata, stream catalog definitions, and materialized view persistence target.
  - Storage: Persistent named volume `streamview_postgres_data`.
  - Host Binding: `127.0.0.1:5432` (restricted to localhost).
  - Healthcheck: `pg_isready -U $POSTGRES_USER -d $POSTGRES_DB` every 5 seconds.

- **Redis 7 (`redis:7-alpine`)**:
  - Purpose: In-memory cache and pub/sub message broker candidate.
  - Host Binding: `127.0.0.1:6379` (restricted to localhost).
  - Healthcheck: `redis-cli ping` every 5 seconds.

- **Network (`streamview-network`)**:
  - Isolated bridge network for internal communication between backing containers.

---

## 🚀 Quick Start Instructions

### 1. Initialize Environment Variables
Copy `.env.example` to create your local `.env` file:

```bash
# In Linux / macOS / Git Bash:
cp deployments/.env.example deployments/.env

# In Windows PowerShell:
Copy-Item deployments\.env.example deployments\.env
```

Open `deployments/.env` and update `POSTGRES_PASSWORD` with a local development password.

> [!IMPORTANT]
> The `.env` file contains sensitive local credentials and is excluded from Git via `.gitignore`. Never commit `.env` to version control.

### 2. Start Services
From the `deployments/` directory (or using `-f deployments/docker-compose.yml`):

```bash
# Start containers in detached mode
docker compose -f deployments/docker-compose.yml --env-file deployments/.env up -d
```

### 3. Verify Health & Running Status
Check if containers are running and healthy:

```bash
docker compose -f deployments/docker-compose.yml ps
```

Expected output:
```text
NAME                  IMAGE                COMMAND                  SERVICE    CREATED          STATUS                    PORTS
streamview-postgres   postgres:16-alpine   "docker-entrypoint.s…"   postgres   10 seconds ago   Up 9 seconds (healthy)    127.0.0.1:5432->5432/tcp
streamview-redis      redis:7-alpine       "docker-entrypoint.s…"   redis      10 seconds ago   Up 9 seconds (healthy)    127.0.0.1:6379->6379/tcp
```

---

## 🔍 Inspecting Logs & Health

### View Consolidated Logs
```bash
docker compose -f deployments/docker-compose.yml logs -f
```

### View Service-Specific Logs
```bash
# PostgreSQL logs:
docker compose -f deployments/docker-compose.yml logs -f postgres

# Redis logs:
docker compose -f deployments/docker-compose.yml logs -f redis
```

### Inspect Container Health Details
```bash
# Check PostgreSQL health inspection JSON
docker inspect --format='{{json .State.Health}}' streamview-postgres

# Check Redis health inspection JSON
docker inspect --format='{{json .State.Health}}' streamview-redis
```

### Test Direct Container Connectivity
```bash
# Ping Redis
docker exec -it streamview-redis redis-cli ping
# Output: PONG

# Connect to PostgreSQL via psql
docker exec -it streamview-postgres psql -U streamview_user -d streamview_dev
```

---

## 🛑 Stopping & Teardown

### Stop Containers (Preserving Data Volume)
```bash
docker compose -f deployments/docker-compose.yml down
```

### Stop and Wipe Persistent Volumes
If you need a complete clean slate (wipes `streamview_postgres_data`):
```bash
docker compose -f deployments/docker-compose.yml down -v
```

---

## ⚙️ Environment Variables Reference

| Variable | Default Value | Description |
| :--- | :--- | :--- |
| `POSTGRES_DB` | `streamview_dev` | Initial database name created on startup. |
| `POSTGRES_USER` | `streamview_user` | Superuser username for database authentication. |
| `POSTGRES_PASSWORD` | *(Required)* | Superuser password for database authentication. |
| `POSTGRES_PORT` | `5432` | Local host port bound to PostgreSQL container (bound to `127.0.0.1`). |
| `REDIS_PORT` | `6379` | Local host port bound to Redis container (bound to `127.0.0.1`). |
