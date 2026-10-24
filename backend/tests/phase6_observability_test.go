package tests

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sriinathh/streamview/internal/metrics"
)

func TestMetrics_SingletonAndNoPanic(t *testing.T) {
	// 1. Verify multiple Get() calls return the exact same instance without panic
	m1 := metrics.Get()
	m2 := metrics.Get()
	require.NotNil(t, m1)
	require.NotNil(t, m2)
	assert.Same(t, m1, m2, "Metrics should follow singleton pattern")
	assert.NotNil(t, m1.Registry, "Prometheus Registry must be initialized")
}

func TestMetrics_CounterAndGaugeUpdates(t *testing.T) {
	m := metrics.Get()

	// Capture initial values
	initialAccepted := testutil.ToFloat64(m.EventsAccepted)
	initialProcessed := testutil.ToFloat64(m.EventsProcessed)
	initialDuplicate := testutil.ToFloat64(m.EventsDuplicate)
	initialRetries := testutil.ToFloat64(m.EventsRetries)
	initialMalformed := testutil.ToFloat64(m.EventsMalformed)

	// Ingest & Processing life-cycle increments
	m.EventsAccepted.Inc()
	m.EventsProcessed.Inc()
	m.EventsDuplicate.Inc()
	m.EventsRetries.Inc()
	m.EventsMalformed.Inc()

	assert.Equal(t, initialAccepted+1, testutil.ToFloat64(m.EventsAccepted))
	assert.Equal(t, initialProcessed+1, testutil.ToFloat64(m.EventsProcessed))
	assert.Equal(t, initialDuplicate+1, testutil.ToFloat64(m.EventsDuplicate))
	assert.Equal(t, initialRetries+1, testutil.ToFloat64(m.EventsRetries))
	assert.Equal(t, initialMalformed+1, testutil.ToFloat64(m.EventsMalformed))

	// Gauge updates
	m.ActiveWorkers.Set(5)
	assert.Equal(t, float64(5), testutil.ToFloat64(m.ActiveWorkers))
	m.ActiveWorkers.Dec()
	assert.Equal(t, float64(4), testutil.ToFloat64(m.ActiveWorkers))

	m.BrokerConsumerLag.Set(42)
	assert.Equal(t, float64(42), testutil.ToFloat64(m.BrokerConsumerLag))

	m.SetBrokerConnected(true)
	assert.Equal(t, float64(1), testutil.ToFloat64(m.BrokerConnected))
	m.SetBrokerConnected(false)
	assert.Equal(t, float64(0), testutil.ToFloat64(m.BrokerConnected))
}

func TestMetrics_HistogramObservations(t *testing.T) {
	m := metrics.Get()

	// Observe durations
	m.ObserveBrokerPublish(15*time.Millisecond, true)
	m.ObserveEventProcessing(25*time.Millisecond, "success")
	m.ObserveEventProcessing(10*time.Millisecond, "duplicate")

	m.DBTransactionDuration.Observe(0.005)
	m.SQLQueryDuration.Observe(0.002)

	// Validate histogram observations by checking metrics handler output
	handler := m.HTTPHandler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "streamview_broker_publish_duration_seconds_bucket")
	assert.Contains(t, bodyStr, "streamview_event_processing_duration_seconds_bucket")
	assert.Contains(t, bodyStr, "streamview_db_transaction_duration_seconds_bucket")
	assert.Contains(t, bodyStr, "streamview_sql_query_duration_seconds_bucket")
}

func TestMetrics_EndpointExpositionFormat(t *testing.T) {
	m := metrics.Get()
	handler := m.HTTPHandler()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	res := rec.Result()
	defer res.Body.Close()
	assert.Equal(t, http.StatusOK, res.StatusCode)

	bodyBytes, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	body := string(bodyBytes)

	// Check required metric family names per Section 5.1
	expectedMetrics := []string{
		"streamview_events_accepted_total",
		"streamview_events_processed_total",
		"streamview_events_failed_total",
		"streamview_events_duplicate_total",
		"streamview_events_retries_total",
		"streamview_events_malformed_total",
		"streamview_event_processing_duration_seconds",
		"streamview_broker_publish_duration_seconds",
		"streamview_broker_publish_failures_total",
		"streamview_broker_consumer_lag",
		"streamview_broker_messages_consumed_total",
		"streamview_broker_offset_commit_failures_total",
		"streamview_db_connections_open",
		"streamview_db_connections_in_use",
		"streamview_db_connections_idle",
		"streamview_db_transactions_total",
		"streamview_db_transaction_duration_seconds",
		"streamview_active_workers",
		"streamview_active_streams",
		"streamview_active_materialized_views",
		"streamview_sql_queries_total",
		"streamview_sql_query_duration_seconds",
		"streamview_broker_connected",
		"streamview_db_connected",
		"streamview_redis_connected",
		"go_goroutines",
		"go_memstats_heap_alloc_bytes",
	}

	for _, metricName := range expectedMetrics {
		assert.Contains(t, body, metricName, "Expected metrics output to contain %s", metricName)
	}
}

func TestMetrics_LabelBoundednessAndSecurity(t *testing.T) {
	// Ensure labels on vector metrics only accept strict bounded values
	m := metrics.Get()

	// Safe bounded labels
	m.EventsRejected.WithLabelValues("validation").Inc()
	m.EventsRejected.WithLabelValues("schema").Inc()
	m.BrokerPublishTotal.WithLabelValues("success").Inc()
	m.BrokerPublishTotal.WithLabelValues("error").Inc()
	m.DBTransactionsTotal.WithLabelValues("success").Inc()
	m.DBTransactionsTotal.WithLabelValues("error").Inc()
	m.SQLQueriesTotal.WithLabelValues("QUERY", "success").Inc()

	handler := m.HTTPHandler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	bodyStr := string(body)

	// Ensure no raw SQL text or sensitive payload leaked into metrics
	assert.NotContains(t, bodyStr, "SELECT * FROM")
	assert.NotContains(t, bodyStr, "password")
	assert.NotContains(t, bodyStr, "secret")
}
