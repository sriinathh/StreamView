param([string]$ApiBaseUrl = 'http://localhost:8080')

$ErrorActionPreference = 'Stop'
$api = "$($ApiBaseUrl.TrimEnd('/'))/api/v1"

function Call-Api {
    param([string]$Method, [string]$Path, [object]$Body)
    $request = @{ Method = $Method; Uri = "$api$Path"; ContentType = 'application/json' }
    if ($null -ne $Body) { $request.Body = ConvertTo-Json -InputObject $Body -Depth 30 }
    Invoke-RestMethod @request
}

$status = Call-Api -Method Get -Path '/status' -Body $null
if ($status.broker -eq 'disconnected') {
    throw 'Redpanda is configured but disconnected. Start it or run the backend with BROKER_ENABLED=false for a local in-memory demo.'
}
if ($status.database -ne 'connected') {
    Write-Warning "Database status is '$($status.database)'; demo records will not survive a backend restart."
}

$schemaName = 'zomato_order_event'
$schema = @(Call-Api -Method Get -Path '/schemas' -Body $null | Where-Object { $_.name -eq $schemaName } | Sort-Object version -Descending | Select-Object -First 1)
if ($schema.Count -eq 0) {
    $schema = Call-Api -Method Post -Path '/schemas' -Body @{
        name = $schemaName
        definition = @{
            type = 'object'
            required = @('order_id', 'restaurant', 'city', 'total_amount', 'status', 'ordered_at', 'delivery_minutes')
            properties = @{
                order_id = @{ type = 'string' }
                restaurant = @{ type = 'string' }
                city = @{ type = 'string' }
                total_amount = @{ type = 'number'; minimum = 0 }
                status = @{ type = 'string' }
                ordered_at = @{ type = 'string' }
                delivery_minutes = @{ type = 'integer'; minimum = 1 }
            }
        }
    }
} else { $schema = $schema[0] }

$streamName = 'zomato_order_events'
$stream = @(Call-Api -Method Get -Path '/streams' -Body $null | Where-Object { $_.name -eq $streamName } | Select-Object -First 1)
if ($stream.Count -eq 0) {
    $stream = Call-Api -Method Post -Path '/streams' -Body @{
        name = $streamName
        description = 'Demo Zomato order, delivery, and restaurant revenue events'
        source = 'zomato-demo-seed'
        fields = @(
            @{ name = 'order_id'; type = 'string'; required = $true },
            @{ name = 'restaurant'; type = 'string'; required = $true },
            @{ name = 'city'; type = 'string'; required = $true },
            @{ name = 'total_amount'; type = 'float'; required = $true },
            @{ name = 'status'; type = 'string'; required = $true },
            @{ name = 'ordered_at'; type = 'timestamp'; required = $true },
            @{ name = 'delivery_minutes'; type = 'int'; required = $true }
        )
        metadata = @{ schema_name = $schemaName }
    }
} else { $stream = $stream[0] }

$viewSpecs = @(
    @{ name = 'zomato_city_orders'; description = 'Order count and gross order value by city'; group_by = 'city'; aggregates = @(
        @{ function = 'count'; as = 'order_count' },
        @{ function = 'sum'; field = 'total_amount'; as = 'gross_order_value' },
        @{ function = 'avg'; field = 'delivery_minutes'; as = 'average_delivery_minutes' }
    ) },
    @{ name = 'zomato_restaurant_performance'; description = 'Order count and revenue by restaurant'; group_by = 'restaurant'; aggregates = @(
        @{ function = 'count'; as = 'order_count' },
        @{ function = 'sum'; field = 'total_amount'; as = 'gross_order_value' },
        @{ function = 'avg'; field = 'delivery_minutes'; as = 'average_delivery_minutes' }
    ) }
)
$views = @(Call-Api -Method Get -Path '/views' -Body $null)
$createdViews = @()
foreach ($spec in $viewSpecs) {
    $view = @($views | Where-Object { $_.name -eq $spec.name } | Select-Object -First 1)
    if ($view.Count -eq 0) {
        $view = Call-Api -Method Post -Path '/views' -Body @{
            name = $spec.name
            description = $spec.description
            stream_id = $stream.id
            group_by = $spec.group_by
            aggregates = $spec.aggregates
        }
    } else { $view = $view[0] }
    $createdViews += $view
}

$orders = @(
    @{ id = 'zomato-demo-001'; restaurant = 'Spice Route'; city = 'Bengaluru'; total = 540; minutes = 32 },
    @{ id = 'zomato-demo-002'; restaurant = 'Spice Route'; city = 'Bengaluru'; total = 320; minutes = 28 },
    @{ id = 'zomato-demo-003'; restaurant = 'Bombay Bites'; city = 'Mumbai'; total = 760; minutes = 41 },
    @{ id = 'zomato-demo-004'; restaurant = 'Bombay Bites'; city = 'Mumbai'; total = 450; minutes = 36 },
    @{ id = 'zomato-demo-005'; restaurant = 'Delhi Diner'; city = 'Delhi'; total = 290; minutes = 25 },
    @{ id = 'zomato-demo-006'; restaurant = 'Spice Route'; city = 'Bengaluru'; total = 610; minutes = 35 }
)
foreach ($order in $orders) {
    $payload = @{
        order_id = $order.id
        restaurant = $order.restaurant
        city = $order.city
        total_amount = $order.total
        status = 'delivered'
        ordered_at = [DateTime]::UtcNow.ToString('o')
        delivery_minutes = $order.minutes
    }
    Call-Api -Method Post -Path "/streams/$($stream.id)/events" -Body @{ payload = $payload; idempotency_key = $order.id } | Out-Null
}

# Intentionally submit one invalid order so the DLQ page has a real schema-rejection example.
$badOrder = @{
    order_id = 'zomato-demo-invalid-001'
    restaurant = 'Missing Fare Example'
    city = 'Bengaluru'
    status = 'delivered'
    ordered_at = [DateTime]::UtcNow.ToString('o')
    delivery_minutes = 29
}
try {
    Call-Api -Method Post -Path "/streams/$($stream.id)/events" -Body @{ payload = $badOrder; idempotency_key = 'zomato-demo-invalid-001' } | Out-Null
} catch {
    if ($_.ErrorDetails.Message -notmatch 'event does not match the stream schema') { throw }
}

$viewRows = @{}
foreach ($view in $createdViews) {
    $viewRows[$view.name] = (Call-Api -Method Get -Path "/views/$($view.id)/data" -Body $null).rows
}
$dlq = Call-Api -Method Get -Path '/dlq?limit=1000' -Body $null
[pscustomobject]@{
    database = $status.database
    broker = $status.broker
    schema = $schema.name
    stream_name = $stream.name
    stream_id = $stream.id
    views = $viewRows
    seeded_orders = $orders.Count
    zomato_dlq_records = @($dlq | Where-Object { $_.stream_id -eq $stream.id }).Count
    pages = @(
        'http://localhost:5173/',
        'http://localhost:5173/streams',
        'http://localhost:5173/views',
        'http://localhost:5173/events',
        'http://localhost:5173/event-replay',
        'http://localhost:5173/dlq',
        'http://localhost:5173/schema-registry'
    )
} | ConvertTo-Json -Depth 14
