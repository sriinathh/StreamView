package metrics

import (
	"database/sql"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	once     sync.Once
	instance *Metrics
)

// Metrics encapsulates all Prometheus metrics for StreamView.
type Metrics struct {
	Registry *prometheus.Registry

	// Ingestion
	EventsAccepted        prometheus.Counter
	EventsRejected        *prometheus.CounterVec
	BrokerPublishTotal    *prometheus.CounterVec
	BrokerPublishFailures prometheus.Counter
	BrokerPublishDuration prometheus.Histogram

	// Processing
	EventsProcessed       prometheus.Counter
	EventsFailed          prometheus.Counter
	EventsRetries         prometheus.Counter
	EventsDuplicate       prometheus.Counter
	EventsMalformed       prometheus.Counter
	EventProcessDuration  prometheus.Histogram
	ActiveWorkers         prometheus.Gauge

	// Broker
	BrokerConsumerLag           prometheus.Gauge
	BrokerOffsetCommitFailures  prometheus.Counter
	BrokerMessagesConsumedTotal prometheus.Counter

	// Persistence
	DBConnectionsOpen    prometheus.Gauge
	DBConnectionsInUse   prometheus.Gauge
	DBConnectionsIdle    prometheus.Gauge
	DBWaitCount          prometheus.Counter
	DBTransactionsTotal  *prometheus.CounterVec
	DBTransactionDuration prometheus.Histogram

	// Engine & Queries
	ActiveStreams      prometheus.Gauge
	ActiveViews        prometheus.Gauge
	SQLQueriesTotal    *prometheus.CounterVec
	SQLQueryDuration   prometheus.Histogram

	// Health
	BrokerConnected prometheus.Gauge
	DBConnected     prometheus.Gauge
	RedisConnected  prometheus.Gauge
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
	)

	// Initialize default label combinations for vector metrics so they are exported immediately
	m.EventsRejected.WithLabelValues("validation").Add(0)
	m.BrokerPublishTotal.WithLabelValues("success").Add(0)
	m.BrokerPublishTotal.WithLabelValues("error").Add(0)
	m.DBTransactionsTotal.WithLabelValues("success").Add(0)
	m.DBTransactionsTotal.WithLabelValues("error").Add(0)
	m.SQLQueriesTotal.WithLabelValues("QUERY", "success").Add(0)

	return m
}

// HTTPHandler returns an http.Handler serving the registered metrics in Prometheus exposition format.
func (m *Metrics) HTTPHandler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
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
