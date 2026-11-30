# stop-cluster.ps1 — Stops all processes started by run-cluster.ps1

$pidFile = Join-Path $PSScriptRoot "cluster-pids.json"

if (Test-Path $pidFile) {
    $pids = Get-Content $pidFile | ConvertFrom-Json
    foreach ($prop in $pids.PSObject.Properties) {
        $name = $prop.Name
        $procId = $prop.Value
        try {
            $p = Get-Process -Id $procId -ErrorAction SilentlyContinue
            if ($p) {
                Write-Host "Stopping $name (PID $procId)..." -ForegroundColor Yellow
                Stop-Process -Id $procId -Force -ErrorAction SilentlyContinue
            } else {
                Write-Host "$name (PID $procId) already stopped." -ForegroundColor DarkGray
            }
        } catch {
            Write-Host "Error stopping $name: $_" -ForegroundColor Red
        }
    }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
    Write-Host "StreamView cluster stopped." -ForegroundColor Green
} else {
    Write-Host "No cluster-pids.json file found. Searching for running server.exe processes..." -ForegroundColor Yellow
    Get-Process -Name "server" -ErrorAction SilentlyContinue | ForEach-Object {
        Write-Host "Stopping server process PID $($_.Id)..."
        Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
    }
}
