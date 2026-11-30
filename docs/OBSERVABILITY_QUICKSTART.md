# Start the local observability stack

Grafana and Prometheus run as Docker Compose services; they are not part of the Go API process. Docker Desktop must be running before these URLs are available.

## Start services

1. Start Docker Desktop and wait until it reports that the engine is running.
2. Copy `deployments/.env.example` to `deployments/.env` and set a local PostgreSQL password instead of the sample placeholder.
3. Stop any separately running API that already owns port 8080.
4. From the repository root, run:

```powershell
docker compose --env-file deployments/.env -f deployments/docker-compose.yml --profile cluster up -d --build
```

Check startup with:

```powershell
docker compose --env-file deployments/.env -f deployments/docker-compose.yml --profile cluster ps
```

Prometheus scrapes the API, workers, and Redpanda through their Compose service names. Grafana's provisioned Prometheus datasource UID is `Prometheus`, matching the dashboard panels.

## Open services

- Grafana dashboard: <http://localhost:3001/d/streamview-engine-obs/streamview-engine-observability>
- Grafana home: <http://localhost:3001>
- Prometheus targets: <http://localhost:9090/targets>
- Prometheus health: <http://localhost:9090/-/healthy>
- StreamView API status: <http://localhost:8080/api/v1/status>
- StreamView API metrics: <http://localhost:8080/metrics>
- Redpanda Admin API health: <http://localhost:9644/v1/cluster/health>

The dashboard System Health card links to these endpoints and to the Settings API route inventory. If Grafana loads but panels report a missing datasource, restart Grafana after provisioning changes:

```powershell
docker compose --env-file deployments/.env -f deployments/docker-compose.yml restart grafana
```
