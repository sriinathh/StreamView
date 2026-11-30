# run-cluster.ps1 — Launches a local StreamView distributed cluster (1 API + 2 Workers)
# Runs natively on Windows PowerShell using the compiled backend\server.exe

$backendDir = Join-Path $PSScriptRoot "..\backend"
$exePath = Join-Path $backendDir "server.exe"

if (-not (Test-Path $exePath)) {
    Write-Host "Compiling server.exe..." -ForegroundColor Cyan
    Push-Location $backendDir
    go build -o server.exe ./cmd/server
    Pop-Location
}

Write-Host "==========================================================" -ForegroundColor Green
Write-Host " Starting StreamView Distributed Worker Cluster" -ForegroundColor Green
Write-Host "==========================================================" -ForegroundColor Green

# 1. Start StreamView API Node (Port 8080, gRPC 50051)
Write-Host "[1/3] Starting StreamView API Node (MODE=api, Port=8080)..." -ForegroundColor Yellow
$apiProcess = Start-Process -FilePath $exePath `
    -ArgumentList "" `
    -Environment @{
        "STREAMVIEW_MODE" = "api"
        "SERVER_PORT"     = "8080"
        "GRPC_PORT"       = "50051"
        "LOG_LEVEL"       = "info"
    } `
    -PassThru

# 2. Start Worker 1 (Port 8081)
Write-Host "[2/3] Starting Worker 1 (MODE=worker, ID=worker-1, HealthPort=8081)..." -ForegroundColor Yellow
$worker1Process = Start-Process -FilePath $exePath `
    -ArgumentList "" `
    -Environment @{
        "STREAMVIEW_MODE"    = "worker"
        "WORKER_ID"          = "worker-1"
        "WORKER_HEALTH_PORT" = "8081"
        "LOG_LEVEL"          = "info"
    } `
    -PassThru

# 3. Start Worker 2 (Port 8082)
Write-Host "[3/3] Starting Worker 2 (MODE=worker, ID=worker-2, HealthPort=8082)..." -ForegroundColor Yellow
$worker2Process = Start-Process -FilePath $exePath `
    -ArgumentList "" `
    -Environment @{
        "STREAMVIEW_MODE"    = "worker"
        "WORKER_ID"          = "worker-2"
        "WORKER_HEALTH_PORT" = "8082"
        "LOG_LEVEL"          = "info"
    } `
    -PassThru

# Save PIDs for stop-cluster.ps1
$pids = @{
    "api"      = $apiProcess.Id
    "worker-1" = $worker1Process.Id
    "worker-2" = $worker2Process.Id
}
$pidFile = Join-Path $PSScriptRoot "cluster-pids.json"
$pids | ConvertTo-Json | Set-Content $pidFile

Write-Host "`nDistributed Cluster Online!" -ForegroundColor Green
Write-Host "  API Node:      http://localhost:8080/healthz (PID $($apiProcess.Id))"
Write-Host "  Worker 1:      http://localhost:8081/healthz (PID $($worker1Process.Id))"
Write-Host "  Worker 2:      http://localhost:8082/healthz (PID $($worker2Process.Id))"
Write-Host "  Prometheus:    http://localhost:9090"
Write-Host "`nTo stop the cluster, run: .\scripts\stop-cluster.ps1" -ForegroundColor Cyan
