import React, { useEffect, useState, useCallback } from 'react';
import {
  Activity,
  Layers,
  Clock,
  TrendingDown,
  RefreshCw,
  AlertCircle,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { View, Stream } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { EChartContainer } from '../components/common/EChartContainer';
import type { EChartsOption } from 'echarts';

export const Monitoring: React.FC = () => {
  const { state: engineState, refreshStatus } = useEngine();
  const [views, setViews] = useState<View[]>([]);
  const [streams, setStreams] = useState<Stream[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vData, sData] = await Promise.all([
        StreamViewAPI.getViews(),
        StreamViewAPI.getStreams(),
      ]);
      setViews(vData);
      setStreams(sData);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  // Real data chart: Events Processed by Materialized View
  const buildViewsEventChartOption = (): EChartsOption => {
    if (views.length === 0) {
      return {
        title: {
          text: 'No materialized views registered',
          left: 'center',
          top: 'center',
          textStyle: { color: '#94a3b8', fontSize: 13, fontWeight: 'normal' },
        },
      };
    }

    const categories = views.map((v) => v.name);
    const eventCounts = views.map((v) => v.events_processed);

    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
      },
      grid: {
        top: 25,
        left: 50,
        right: 25,
        bottom: 35,
      },
      xAxis: {
        type: 'category',
        data: categories,
        axisLine: { lineStyle: { color: 'var(--border-color)' } },
        axisLabel: { color: 'var(--text-muted)', interval: 0 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'var(--border-subtle)' } },
        axisLabel: { color: 'var(--text-muted)' },
      },
      series: [
        {
          name: 'Events Processed',
          type: 'bar',
          data: eventCounts,
          itemStyle: {
            color: '#2563eb',
            borderRadius: [4, 4, 0, 0],
          },
        },
      ],
    };
  };

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Engine Monitoring &amp; Telemetry</h1>
          <p>Real-time metrics, pipeline throughput, latency diagnostics, and stream consumer health</p>
        </div>
        <div className="page-actions">
          <button
            type="button"
            className="btn btn-secondary"
            onClick={() => {
              refreshStatus();
              loadData();
            }}
            disabled={loading}
          >
            <RefreshCw size={15} style={{ animation: loading ? 'spin 1s linear infinite' : 'none' }} />
            <span>Refresh Metrics</span>
          </button>
        </div>
      </div>

      {error && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>{error}</div>
        </div>
      )}

      {/* Charts Grid */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(460px, 1fr))', gap: '1.5rem', marginBottom: '1.5rem' }}>
        
        {/* Real Chart: Events Processed per View */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Layers size={16} color="var(--primary)" />
              <h3>Cumulative Events Processed per View (Real Backend Data)</h3>
            </div>
            <span
              style={{
                fontSize: '0.72rem',
                color: 'var(--success)',
                backgroundColor: 'var(--success-bg)',
                padding: '0.15rem 0.5rem',
                borderRadius: 'var(--radius-sm)',
                fontWeight: 600,
              }}
            >
              LIVE
            </span>
          </div>
          <div className="card-body">
            <EChartContainer option={buildViewsEventChartOption()} height={260} loading={loading} />
          </div>
        </div>

        {/* Throughput Chart (Prepared placeholder with explicit pending badge) */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Activity size={16} color="var(--text-muted)" />
              <h3>Processing Throughput (eps)</h3>
            </div>
            <span className="metric-badge-unavailable">Metric Pending</span>
          </div>
          <div className="card-body" style={{ minHeight: '260px', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', textAlign: 'center', padding: '2rem' }}>
            <Activity size={32} color="var(--text-dim)" style={{ marginBottom: '0.75rem' }} />
            <h4 style={{ fontSize: '0.92rem', color: 'var(--text-main)', marginBottom: '0.25rem' }}>
              Throughput Counter Telemetry Pending
            </h4>
            <p style={{ fontSize: '0.8rem', color: 'var(--text-muted)', maxWidth: '360px', lineHeight: 1.5 }}>
              The backend streaming pipeline processes events in real time. Sliding-window rate instrumentation (`events/sec`) is planned for release in v0.2.0.
            </p>
          </div>
        </div>

        {/* Latency Chart (Prepared placeholder with explicit pending badge) */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Clock size={16} color="var(--text-muted)" />
              <h3>Pipeline Latency Distribution (P50 / P99)</h3>
            </div>
            <span className="metric-badge-unavailable">Metric Pending</span>
          </div>
          <div className="card-body" style={{ minHeight: '260px', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', textAlign: 'center', padding: '2rem' }}>
            <Clock size={32} color="var(--text-dim)" style={{ marginBottom: '0.75rem' }} />
            <h4 style={{ fontSize: '0.92rem', color: 'var(--text-main)', marginBottom: '0.25rem' }}>
              End-to-End Latency Tracking Pending
            </h4>
            <p style={{ fontSize: '0.8rem', color: 'var(--text-muted)', maxWidth: '360px', lineHeight: 1.5 }}>
              Precision nanosecond event ingestion-to-view calculation timestamps are being added to the internal engine tracer.
            </p>
          </div>
        </div>

        {/* Consumer Lag Chart (Prepared placeholder with explicit pending badge) */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <TrendingDown size={16} color="var(--text-muted)" />
              <h3>Stream Consumer Lag</h3>
            </div>
            <span className="metric-badge-unavailable">Metric Pending</span>
          </div>
          <div className="card-body" style={{ minHeight: '260px', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', textAlign: 'center', padding: '2rem' }}>
            <TrendingDown size={32} color="var(--text-dim)" style={{ marginBottom: '0.75rem' }} />
            <h4 style={{ fontSize: '0.92rem', color: 'var(--text-main)', marginBottom: '0.25rem' }}>
              Partition Offset Tracking Pending
            </h4>
            <p style={{ fontSize: '0.8rem', color: 'var(--text-muted)', maxWidth: '360px', lineHeight: 1.5 }}>
              In-memory channel queues currently consume synchronously. Offset lag telemetry will be published once Kafka &amp; Redpanda connectors are enabled.
            </p>
          </div>
        </div>

      </div>

      {/* Telemetry Matrix Table: Real vs Pending breakdown */}
      <div className="card">
        <div className="card-header">
          <h3>Telemetry Matrix: Verified Backend Signals</h3>
        </div>
        <div className="table-container">
          <table className="data-table">
            <thead>
              <tr>
                <th>Telemetry Metric</th>
                <th>Signal Category</th>
                <th>Current Value</th>
                <th>Signal Status</th>
                <th>Source Endpoint</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td style={{ fontWeight: 600 }}>Active Registered Streams</td>
                <td>System Capacity</td>
                <td style={{ fontFamily: 'var(--font-mono)' }}>{streams.length}</td>
                <td>
                  <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Live Verified</span>
                </td>
                <td><code>GET /api/v1/streams</code></td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>Materialized Views Count</td>
                <td>Engine Projections</td>
                <td style={{ fontFamily: 'var(--font-mono)' }}>{views.length}</td>
                <td>
                  <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Live Verified</span>
                </td>
                <td><code>GET /api/v1/views</code></td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>Total Materialized Events</td>
                <td>Throughput Volume</td>
                <td style={{ fontFamily: 'var(--font-mono)' }}>
                  {views.reduce((a, v) => a + (v.events_processed || 0), 0).toLocaleString()}
                </td>
                <td>
                  <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Live Verified</span>
                </td>
                <td><code>GET /api/v1/views (events_processed)</code></td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>Engine Uptime</td>
                <td>Process Health</td>
                <td style={{ fontFamily: 'var(--font-mono)' }}>
                  {engineState.statusData?.uptime || 'N/A'}
                </td>
                <td>
                  <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Live Verified</span>
                </td>
                <td><code>GET /api/v1/status</code></td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>HTTP Ping Latency</td>
                <td>Network Telemetry</td>
                <td style={{ fontFamily: 'var(--font-mono)' }}>
                  {engineState.latencyMs !== null ? `${engineState.latencyMs} ms` : 'N/A'}
                </td>
                <td>
                  <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Live Verified</span>
                </td>
                <td>Frontend Client Ping</td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>Events/Sec Ingestion Rate</td>
                <td>Flow Rate</td>
                <td style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>--</td>
                <td>
                  <span style={{ color: 'var(--warning)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Pending Exporter</span>
                </td>
                <td><code>/api/v1/metrics (Roadmap)</code></td>
              </tr>
              <tr>
                <td style={{ fontWeight: 600 }}>Pipeline Latency (P99)</td>
                <td>Performance</td>
                <td style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>--</td>
                <td>
                  <span style={{ color: 'var(--warning)', fontWeight: 600, fontSize: '0.78rem' }}>&bull; Pending Exporter</span>
                </td>
                <td><code>/api/v1/metrics (Roadmap)</code></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
