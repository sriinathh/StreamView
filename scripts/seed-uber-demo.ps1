param(
    [string]$ApiBaseUrl = 'http://localhost:8080'
)

$ErrorActionPreference = 'Stop'
$api = "$($ApiBaseUrl.TrimEnd('/'))/api/v1"

function Invoke-JsonApi {
    param(
        [string]$Method,
        [string]$Path,
        [object]$Body
    )

    $params = @{
        Method      = $Method
        Uri         = "$api$Path"
        ContentType = 'application/json'
    }
    if ($null -ne $Body) {
        $params.Body = ConvertTo-Json -InputObject $Body -Depth 30
    }
    Invoke-RestMethod @params
}

$status = Invoke-JsonApi -Method Get -Path '/status' -Body $null
if ($status.broker -eq 'disconnected') {
    throw 'The API has a configured but disconnected Redpanda broker. Start Redpanda or restart the backend with BROKER_ENABLED=false for a local in-memory demo, then run this script again.'
}
if ($status.database -ne 'connected') {
    Write-Warning "Database status is '$($status.database)'. The demo will work, but this backend is not using persistent PostgreSQL storage."
}

$schemaName = 'uber_ride_event'
$schemas = Invoke-JsonApi -Method Get -Path '/schemas' -Body $null
$schema = @($schemas | Where-Object { $_.name -eq $schemaName } | Sort-Object version -Descending | Select-Object -First 1)
if ($schema.Count -eq 0) {
    $schema = Invoke-JsonApi -Method Post -Path '/schemas' -Body @{
        name = $schemaName
        definition = @{
            type = 'object'
            required = @('ride_id', 'city', 'fare_amount', 'status', 'event_time')
            properties = @{
                ride_id = @{ type = 'string' }
                city = @{ type = 'string' }
                fare_amount = @{ type = 'number'; minimum = 0 }
                status = @{ type = 'string' }
                event_time = @{ type = 'string' }
                driver_id = @{ type = 'string' }
            }
        }
    }
} else {
    $schema = $schema[0]
}

$streamName = 'uber_ride_events'
$streams = Invoke-JsonApi -Method Get -Path '/streams' -Body $null
$stream = @($streams | Where-Object { $_.name -eq $streamName } | Select-Object -First 1)
if ($stream.Count -eq 0) {
    $stream = Invoke-JsonApi -Method Post -Path '/streams' -Body @{
        name = $streamName
        description = 'Demo ride lifecycle and fare events for the StreamView dashboard'
        source = 'demo-seed'
        fields = @(
            @{ name = 'ride_id'; type = 'string'; required = $true },
            @{ name = 'city'; type = 'string'; required = $true },
            @{ name = 'fare_amount'; type = 'float'; required = $true },
            @{ name = 'status'; type = 'string'; required = $true },
            @{ name = 'event_time'; type = 'timestamp'; required = $true },
            @{ name = 'driver_id'; type = 'string'; required = $false }
        )
        metadata = @{ schema_name = $schemaName }
    }
} else {
    $stream = $stream[0]
}

$viewName = 'uber_city_revenue'
$views = Invoke-JsonApi -Method Get -Path '/views' -Body $null
$view = @($views | Where-Object { $_.name -eq $viewName } | Select-Object -First 1)
if ($view.Count -eq 0) {
    $view = Invoke-JsonApi -Method Post -Path '/views' -Body @{
        name = $viewName
        description = 'Ride count, total fare, and average fare grouped by city'
        stream_id = $stream.id
        group_by = 'city'
        aggregates = @(
            @{ function = 'count'; as = 'trip_count' },
            @{ function = 'sum'; field = 'fare_amount'; as = 'total_revenue' },
            @{ function = 'avg'; field = 'fare_amount'; as = 'average_fare' }
        )
    }
} else {
    $view = $view[0]
}

$rides = @(
    @{ id = 'ride-demo-001'; city = 'San Francisco'; fare = 24.50; driver = 'driver-101' },
    @{ id = 'ride-demo-002'; city = 'San Francisco'; fare = 18.75; driver = 'driver-102' },
    @{ id = 'ride-demo-003'; city = 'New York'; fare = 31.20; driver = 'driver-201' },
    @{ id = 'ride-demo-004'; city = 'New York'; fare = 15.00; driver = 'driver-202' },
    @{ id = 'ride-demo-005'; city = 'San Francisco'; fare = 42.10; driver = 'driver-103' },
    @{ id = 'ride-demo-006'; city = 'Chicago'; fare = 21.00; driver = 'driver-301' }
)

foreach ($ride in $rides) {
    $payload = @{
        ride_id = $ride.id
        city = $ride.city
        fare_amount = $ride.fare
        status = 'completed'
        event_time = [DateTime]::UtcNow.ToString('o')
        driver_id = $ride.driver
    }
    Invoke-JsonApi -Method Post -Path "/streams/$($stream.id)/events" -Body @{
        payload = $payload
        idempotency_key = $ride.id
    } | Out-Null
}

$viewData = Invoke-JsonApi -Method Get -Path "/views/$($view.id)/data" -Body $null
[pscustomobject]@{
    api_base_url = $ApiBaseUrl
    database = $status.database
    broker = $status.broker
    schema = $schema.name
    stream_name = $stream.name
    stream_id = $stream.id
    view_name = $view.name
    view_id = $view.id
    seeded_events = $rides.Count
    dashboard_rows = $viewData.rows
    pages = @(
        'http://localhost:5173/',
        'http://localhost:5173/streams',
        'http://localhost:5173/views',
        'http://localhost:5173/events',
        'http://localhost:5173/stream-insights'
    )
} | ConvertTo-Json -Depth 12
