package metrics

import (
	"database/sql"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	dto "github.com/prometheus/client_model/go"
)

type SnapshotValue struct {
	Value         float64 `json:"value"`
	Count         uint64  `json:"count,omitempty"`
	Sum           float64 `json:"sum,omitempty"`
	// Always expose the rate, including 0. A quiet stream is still a valid
	// telemetry sample and lets dashboards distinguish idle from unavailable.
	RatePerSecond float64 `json:"rate_per_second"`
}

var (
	once     sync.Once
	instance *Metrics
)

// Metrics encapsulates all Prometheus metrics for StreamView.
type Metrics struct {
	Registry         *prometheus.Registry
	snapshotMu       sync.Mutex
	lastAccepted     float64
	lastSnapshotTime time.Time

	// Ingestion
	EventsAccepted        prometheus.Counter
	EventsRejected        *prometheus.CounterVec
	BrokerPublishTotal    *prometheus.CounterVec
	BrokerPublishFailures prometheus.Counter
	BrokerPublishDuration prometheus.Histogram

	// Processing
	EventsProcessed      prometheus.Counter
	EventsFailed         prometheus.Counter
	EventsRetries        prometheus.Counter
	EventsDuplicate      prometheus.Counter
	EventsMalformed      prometheus.Counter
	EventProcessDuration prometheus.Histogram
	ActiveWorkers        prometheus.Gauge

	// Broker
	BrokerConsumerLag           prometheus.Gauge
	BrokerOffsetCommitFailures  prometheus.Counter
	BrokerMessagesConsumedTotal prometheus.Counter

	// Persistence
	DBConnectionsOpen     prometheus.Gauge
	DBConnectionsInUse    prometheus.Gauge
	DBConnectionsIdle     prometheus.Gauge
	DBWaitCount           prometheus.Counter
	DBTransactionsTotal   *prometheus.CounterVec
	DBTransactionDuration prometheus.Histogram

	// Engine & Queries
	ActiveStreams    prometheus.Gauge
	ActiveViews      prometheus.Gauge
	SQLQueriesTotal  *prometheus.CounterVec
	SQLQueryDuration prometheus.Histogram

	// Health
	BrokerConnected prometheus.Gauge
	DBConnected     prometheus.Gauge
	RedisConnected  prometheus.Gauge

	// Window & Watermark (Phase 7)
	WatermarkSeconds      *prometheus.GaugeVec
	LateEventsAccepted    *prometheus.CounterVec
	LateEventsRejected    *prometheus.CounterVec
	WindowsOpen           prometheus.Gauge
	WindowsFinalized      prometheus.Counter
	WindowsExpired        prometheus.Counter
	WindowProcessDuration prometheus.Histogram

	// Distributed Worker & Consumer Group (Phase 8)
	ActiveWorkerInstances     *prometheus.GaugeVec
	WorkerAssignedPartitions  *prometheus.GaugeVec
	ConsumerRebalancesTotal   *prometheus.CounterVec
	ConsumerRebalanceDuration prometheus.Histogram
	ConsumerRestartsTotal     *prometheus.CounterVec
	WorkerRecoveryDuration    prometheus.Histogram
	WorkerShutdownDuration    prometheus.Histogram

	// Query Engine Optimization & Planning (Phase 9)
	SQLParseDuration      prometheus.Histogram
	SQLCompileDuration    prometheus.Histogram
	SQLExecutionDuration  prometheus.Histogram
	PlanCacheLookupsTotal *prometheus.CounterVec
	CacheLookupsTotal     *prometheus.CounterVec
	CacheLookupDuration   prometheus.Histogram
	QueryRowsReturned     prometheus.Histogram
	QueryTimeoutsTotal    prometheus.Counter
}

// Get returns the singleton Metrics instance, initializing it exactly once.
func Get() *Metrics {
	once.Do(func() {
		instance = newMetrics()
	})
	return instance
}

func newMetrics() *Metrics {
	reg := prometheus.NewRegistry()

	// Standard Go runtime & process collectors
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	m := &Metrics{
		Registry: reg,

		// Ingestion
		EventsAccepted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_accepted_total",
			Help: "Total count of events accepted by the ingestion API",
		}),
		EventsRejected: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_events_rejected_total",
			Help: "Total count of events rejected by validation or schema checks",
		}, []string{"reason"}),
		BrokerPublishTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_broker_publish_total",
			Help: "Total broker publish attempts labeled by outcome status",
		}, []string{"status"}),
		BrokerPublishFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_broker_publish_failures_total",
			Help: "Total broker publish failures",
		}),
		BrokerPublishDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_broker_publish_duration_seconds",
			Help:    "Latency of publishing events to the message broker in seconds",
			Buckets: []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}),

		// Processing
		EventsProcessed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_processed_total",
			Help: "Total count of events successfully processed and committed to views",
		}),
		EventsFailed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_failed_total",
			Help: "Total count of events that failed during stream processing",
		}),
		EventsRetries: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_retries_total",
			Help: "Total processing retry attempts against PostgreSQL",
		}),
		EventsDuplicate: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_duplicate_total",
			Help: "Total duplicate events detected by transactional deduplication and skipped",
		}),
		EventsMalformed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_events_malformed_total",
			Help: "Total malformed or poison messages encountered and quarantined",
		}),
		EventProcessDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_event_processing_duration_seconds",
			Help:    "Latency of consumer event processing (preview, DB tx, commit) in seconds",
			Buckets: []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}),
		ActiveWorkers: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_active_workers",
			Help: "Current count of active consumer workers",
		}),

		// Broker
		BrokerConsumerLag: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_broker_consumer_lag",
			Help: "Estimated unread messages / consumer group lag across topic partitions",
		}),
		BrokerOffsetCommitFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_broker_offset_commit_failures_total",
			Help: "Total failed broker offset commit attempts",
		}),
		BrokerMessagesConsumedTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_broker_messages_consumed_total",
			Help: "Total messages fetched from the broker",
		}),

		// Persistence
		DBConnectionsOpen: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_db_connections_open",
			Help: "Current open connections in PostgreSQL connection pool",
		}),
		DBConnectionsInUse: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_db_connections_in_use",
			Help: "Current in-use connections in PostgreSQL connection pool",
		}),
		DBConnectionsIdle: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_db_connections_idle",
			Help: "Current idle connections in PostgreSQL connection pool",
		}),
		DBWaitCount: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_db_connections_wait_count_total",
			Help: "Total number of connections waited for due to pool exhaustion",
		}),
		DBTransactionsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_db_transactions_total",
			Help: "Total database transactions executed by outcome",
		}, []string{"status"}),
		DBTransactionDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_db_transaction_duration_seconds",
			Help:    "Latency of database transactions in seconds",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2},
		}),

		// Engine & Queries
		ActiveStreams: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_active_streams",
			Help: "Current count of registered active streams",
		}),
		ActiveViews: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_active_materialized_views",
			Help: "Current count of active materialized views",
		}),
		SQLQueriesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_sql_queries_total",
			Help: "Total SQL statements executed by statement type and outcome status",
		}, []string{"type", "status"}),
		SQLQueryDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_sql_query_duration_seconds",
			Help:    "Latency of SQL query compilation and execution in seconds",
			Buckets: []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		}),

		// Health
		BrokerConnected: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_broker_connected",
			Help: "1 if the broker connection is currently available and healthy, 0 otherwise",
		}),
		DBConnected: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_db_connected",
			Help: "1 if the PostgreSQL database connection is currently available, 0 otherwise",
		}),
		RedisConnected: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_redis_connected",
			Help: "1 if the Redis cache connection is currently available, 0 otherwise",
		}),

		// Window & Watermark (Phase 7)
		WatermarkSeconds: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "streamview_watermark_seconds",
			Help: "Current event-time watermark timestamp in Unix epoch seconds per stream",
		}, []string{"stream_id"}),
		LateEventsAccepted: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_late_events_accepted_total",
			Help: "Total count of late events accepted within allowed lateness",
		}, []string{"stream_id", "policy"}),
		LateEventsRejected: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_late_events_rejected_total",
			Help: "Total count of late events rejected due to window finalization or expiration",
		}, []string{"stream_id", "reason"}),
		WindowsOpen: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "streamview_windows_open_total",
			Help: "Total count of currently active open windows across all views",
		}),
		WindowsFinalized: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_windows_finalized_total",
			Help: "Total count of windows transitioned to finalized state",
		}),
		WindowsExpired: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_windows_expired_total",
			Help: "Total count of expired windows pruned by retention cleanup",
		}),
		WindowProcessDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_window_process_duration_seconds",
			Help:    "Latency of window aggregation processing in seconds",
			Buckets: []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.5},
		}),

		// Distributed Worker & Consumer Group (Phase 8)
		ActiveWorkerInstances: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "streamview_active_worker_instances",
			Help: "1 if the worker instance is currently running, 0 when shut down",
		}, []string{"worker_id", "mode"}),
		WorkerAssignedPartitions: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "streamview_worker_assigned_partitions",
			Help: "Number of Kafka/Redpanda partitions actively assigned to this worker",
		}, []string{"worker_id"}),
		ConsumerRebalancesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_consumer_rebalances_total",
			Help: "Total consumer group rebalance events observed",
		}, []string{"group_id", "status"}),
		ConsumerRebalanceDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_consumer_rebalance_duration_seconds",
			Help:    "Duration of consumer group rebalance in seconds",
			Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		}),
		ConsumerRestartsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_consumer_restarts_total",
			Help: "Total number of times a consumer loop restarted after failure",
		}, []string{"worker_id"}),
		WorkerRecoveryDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_worker_recovery_duration_seconds",
			Help:    "Time taken for a worker to recover state from PostgreSQL after startup or rebalance",
			Buckets: []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}),
		WorkerShutdownDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_worker_shutdown_duration_seconds",
			Help:    "Time taken for a worker to cleanly flush and shut down",
			Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10},
		}),

		// Query Engine Optimization & Planning (Phase 9)
		SQLParseDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_sql_parse_duration_seconds",
			Help:    "Latency of SQL parsing in seconds",
			Buckets: []float64{0.000001, 0.000005, 0.00001, 0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01},
		}),
		SQLCompileDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_sql_compile_duration_seconds",
			Help:    "Latency of SQL query compilation and planning in seconds",
			Buckets: []float64{0.000005, 0.00001, 0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05},
		}),
		SQLExecutionDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_sql_execution_duration_seconds",
			Help:    "Latency of compiled plan execution in seconds",
			Buckets: []float64{0.00001, 0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05, 0.1, 0.5},
		}),
		PlanCacheLookupsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_plan_cache_lookups_total",
			Help: "Total plan cache lookups labeled by result (hit or miss)",
		}, []string{"result"}),
		CacheLookupsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "streamview_view_cache_lookups_total",
			Help: "Total materialized view cache lookups labeled by result (hit or miss)",
		}, []string{"result"}),
		CacheLookupDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_view_cache_lookup_duration_seconds",
			Help:    "Latency of materialized view cache retrieval in seconds",
			Buckets: []float64{0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05},
		}),
		QueryRowsReturned: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "streamview_query_rows_returned",
			Help:    "Distribution of rows returned per query execution",
			Buckets: []float64{0, 1, 5, 10, 50, 100, 500, 1000, 5000, 10000},
		}),
		QueryTimeoutsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "streamview_query_timeouts_total",
			Help: "Total queries cancelled due to timeout context expiration",
		}),
	}

	// Register all StreamView custom metrics exactly once
	reg.MustRegister(
		m.EventsAccepted,
		m.EventsRejected,
		m.BrokerPublishTotal,
		m.BrokerPublishFailures,
		m.BrokerPublishDuration,
		m.EventsProcessed,
		m.EventsFailed,
		m.EventsRetries,
		m.EventsDuplicate,
		m.EventsMalformed,
		m.EventProcessDuration,
		m.ActiveWorkers,
		m.BrokerConsumerLag,
		m.BrokerOffsetCommitFailures,
		m.BrokerMessagesConsumedTotal,
		m.DBConnectionsOpen,
		m.DBConnectionsInUse,
		m.DBConnectionsIdle,
		m.DBWaitCount,
		m.DBTransactionsTotal,
		m.DBTransactionDuration,
		m.ActiveStreams,
		m.ActiveViews,
		m.SQLQueriesTotal,
		m.SQLQueryDuration,
		m.BrokerConnected,
		m.DBConnected,
		m.RedisConnected,
		m.WatermarkSeconds,
		m.LateEventsAccepted,
		m.LateEventsRejected,
		m.WindowsOpen,
		m.WindowsFinalized,
		m.WindowsExpired,
		m.WindowProcessDuration,
		m.ActiveWorkerInstances,
		m.WorkerAssignedPartitions,
		m.ConsumerRebalancesTotal,
		m.ConsumerRebalanceDuration,
		m.ConsumerRestartsTotal,
		m.WorkerRecoveryDuration,
		m.WorkerShutdownDuration,
		m.SQLParseDuration,
		m.SQLCompileDuration,
		m.SQLExecutionDuration,
		m.PlanCacheLookupsTotal,
		m.CacheLookupsTotal,
		m.CacheLookupDuration,
		m.QueryRowsReturned,
		m.QueryTimeoutsTotal,
	)

	// Initialize default label combinations for vector metrics so they are exported immediately
	m.EventsRejected.WithLabelValues("validation").Add(0)
	m.BrokerPublishTotal.WithLabelValues("success").Add(0)
	m.BrokerPublishTotal.WithLabelValues("error").Add(0)
	m.DBTransactionsTotal.WithLabelValues("success").Add(0)
	m.DBTransactionsTotal.WithLabelValues("error").Add(0)
	m.SQLQueriesTotal.WithLabelValues("QUERY", "success").Add(0)
	m.LateEventsAccepted.WithLabelValues("default", "update").Add(0)
	m.LateEventsRejected.WithLabelValues("default", "finalized").Add(0)
	m.PlanCacheLookupsTotal.WithLabelValues("hit").Add(0)
	m.PlanCacheLookupsTotal.WithLabelValues("miss").Add(0)
	m.CacheLookupsTotal.WithLabelValues("hit").Add(0)
	m.CacheLookupsTotal.WithLabelValues("miss").Add(0)

	return m
}

// HTTPHandler returns an http.Handler serving the registered metrics in Prometheus exposition format.
func (m *Metrics) HTTPHandler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
}

// Snapshot gathers the current values from the same registry exposed at /metrics.
// Histogram values include their observation count and sum; labelled samples with
// the same metric name are aggregated for API consumers.
func (m *Metrics) Snapshot() (map[string]SnapshotValue, error) {
	families, err := m.Registry.Gather()
	if err != nil {
		return nil, fmt.Errorf("gather metrics: %w", err)
	}

	snapshot := make(map[string]SnapshotValue, len(families))
	for _, family := range families {
		value := snapshot[family.GetName()]
		for _, metric := range family.GetMetric() {
			switch family.GetType() {
			case dto.MetricType_COUNTER, dto.MetricType_GAUGE, dto.MetricType_UNTYPED:
				if metric.Gauge != nil {
					value.Value += metric.Gauge.GetValue()
				} else if metric.Counter != nil {
					value.Value += metric.Counter.GetValue()
				} else if metric.Untyped != nil {
					value.Value += metric.Untyped.GetValue()
				}
			case dto.MetricType_HISTOGRAM:
				if metric.Histogram != nil {
					value.Count += metric.Histogram.GetSampleCount()
					value.Sum += metric.Histogram.GetSampleSum()
				}
			}
		}
		snapshot[family.GetName()] = value
	}
	now := time.Now()
	m.snapshotMu.Lock()
	if accepted, ok := snapshot["streamview_events_accepted_total"]; ok && !m.lastSnapshotTime.IsZero() {
		elapsed := now.Sub(m.lastSnapshotTime).Seconds()
		if elapsed > 0 {
			accepted.RatePerSecond = (accepted.Value - m.lastAccepted) / elapsed
			if accepted.RatePerSecond < 0 {
				accepted.RatePerSecond = 0
			}
			snapshot["streamview_events_accepted_total"] = accepted
		}
	}
	if accepted, ok := snapshot["streamview_events_accepted_total"]; ok {
		m.lastAccepted = accepted.Value
	}
	m.lastSnapshotTime = now
	m.snapshotMu.Unlock()
	return snapshot, nil
}

// SetBrokerConnected sets broker connection health status (1 for connected, 0 for disconnected).
func (m *Metrics) SetBrokerConnected(connected bool) {
	if connected {
		m.BrokerConnected.Set(1)
	} else {
		m.BrokerConnected.Set(0)
	}
}

// SetDBConnected sets database connection health status (1 for connected, 0 for disconnected).
func (m *Metrics) SetDBConnected(connected bool) {
	if connected {
		m.DBConnected.Set(1)
	} else {
		m.DBConnected.Set(0)
	}
}

// SetRedisConnected sets Redis connection health status (1 for connected, 0 for disconnected).
func (m *Metrics) SetRedisConnected(connected bool) {
	if connected {
		m.RedisConnected.Set(1)
	} else {
		m.RedisConnected.Set(0)
	}
}

// UpdateDBPoolStats updates database connection pool gauges from sql.DBStats.
func (m *Metrics) UpdateDBPoolStats(stats sql.DBStats) {
	m.DBConnectionsOpen.Set(float64(stats.OpenConnections))
	m.DBConnectionsInUse.Set(float64(stats.InUse))
	m.DBConnectionsIdle.Set(float64(stats.Idle))
}

// ObserveBrokerPublish records broker publish latency and outcome.
func (m *Metrics) ObserveBrokerPublish(duration time.Duration, success bool) {
	m.BrokerPublishDuration.Observe(duration.Seconds())
	if success {
		m.BrokerPublishTotal.WithLabelValues("success").Inc()
	} else {
		m.BrokerPublishTotal.WithLabelValues("error").Inc()
		m.BrokerPublishFailures.Inc()
	}
}

// ObserveEventProcessing records consumer event processing duration and outcome.
func (m *Metrics) ObserveEventProcessing(duration time.Duration, status string) {
	m.EventProcessDuration.Observe(duration.Seconds())
	switch status {
	case "success":
		m.EventsProcessed.Inc()
	case "duplicate":
		m.EventsDuplicate.Inc()
	case "malformed":
		m.EventsMalformed.Inc()
	default:
		m.EventsFailed.Inc()
	}
}

// SetWorkerInstance sets the active status gauge for a worker instance.
func (m *Metrics) SetWorkerInstance(workerID, mode string, active bool) {
	val := 0.0
	if active {
		val = 1.0
	}
	m.ActiveWorkerInstances.WithLabelValues(workerID, mode).Set(val)
}

// SetWorkerAssignedPartitions sets the number of partitions assigned to a worker instance.
func (m *Metrics) SetWorkerAssignedPartitions(workerID string, count int) {
	m.WorkerAssignedPartitions.WithLabelValues(workerID).Set(float64(count))
}

// ObserveRebalance records a rebalance event and its duration.
func (m *Metrics) ObserveRebalance(groupID, status string, duration time.Duration) {
	m.ConsumerRebalancesTotal.WithLabelValues(groupID, status).Inc()
	m.ConsumerRebalanceDuration.Observe(duration.Seconds())
}

// ObserveWorkerRecovery records the duration of a worker state recovery.
func (m *Metrics) ObserveWorkerRecovery(duration time.Duration) {
	m.WorkerRecoveryDuration.Observe(duration.Seconds())
}

// ObserveWorkerShutdown records the duration of a worker graceful shutdown.
func (m *Metrics) ObserveWorkerShutdown(duration time.Duration) {
	m.WorkerShutdownDuration.Observe(duration.Seconds())
}

// ObserveSQLParse records SQL parsing duration.
func (m *Metrics) ObserveSQLParse(duration time.Duration) {
	m.SQLParseDuration.Observe(duration.Seconds())
}

// ObserveSQLCompile records SQL compilation duration.
func (m *Metrics) ObserveSQLCompile(duration time.Duration) {
	m.SQLCompileDuration.Observe(duration.Seconds())
}

// ObserveSQLExecution records SQL plan execution duration.
func (m *Metrics) ObserveSQLExecution(duration time.Duration) {
	m.SQLExecutionDuration.Observe(duration.Seconds())
}

// ObservePlanCache records plan cache hit or miss.
func (m *Metrics) ObservePlanCache(hit bool) {
	if hit {
		m.PlanCacheLookupsTotal.WithLabelValues("hit").Inc()
	} else {
		m.PlanCacheLookupsTotal.WithLabelValues("miss").Inc()
	}
}

// ObserveCacheLookup records cache lookup duration and hit/miss result.
func (m *Metrics) ObserveCacheLookup(duration time.Duration, hit bool) {
	m.CacheLookupDuration.Observe(duration.Seconds())
	if hit {
		m.CacheLookupsTotal.WithLabelValues("hit").Inc()
	} else {
		m.CacheLookupsTotal.WithLabelValues("miss").Inc()
	}
}

// ObserveQueryRows records the count of rows returned by a query.
func (m *Metrics) ObserveQueryRows(count int) {
	m.QueryRowsReturned.Observe(float64(count))
}

// IncQueryTimeout increments the query timeout counter.
func (m *Metrics) IncQueryTimeout() {
	m.QueryTimeoutsTotal.Inc()
}
