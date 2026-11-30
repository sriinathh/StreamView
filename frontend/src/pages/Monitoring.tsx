import React, { useEffect, useState, useCallback } from 'react';
import {
  Activity,
  Clock,
  RefreshCw,
  AlertCircle,
  ExternalLink,
  Server,
  Zap,
  Network,
  GitBranch,
  Radio,
  AlertTriangle,
} from 'lucide-react';
import { getApiBaseUrl, StreamViewAPI, parseApiError } from '../services/api';
import type { View, Stream } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { useTheme } from '../context/ThemeContext';
import { EChartContainer } from '../components/common/EChartContainer';
import { MetricCard } from '../components/common/MetricCard';
import { ExportActions } from '../components/common/ExportActions';
import type { EChartsOption } from 'echarts';

export const Monitoring: React.FC = () => {
  const { state: engineState, refreshStatus, observability } = useEngine();
  const { theme } = useTheme();
  const isDark = theme === 'dark';
  const chartTextColor = isDark ? '#f8fafc' : '#1e293b';
  const chartMutedColor = isDark ? '#94a3b8' : '#64748b';
  const chartBorderColor = isDark ? '#1e293b' : '#e2e8f0';
  const chartSplitColor = isDark ? '#1e293b' : '#f1f5f9';
  const chartSurfaceColor = isDark ? '#121927' : '#ffffff';

  const [views, setViews] = useState<View[]>([]);
  const [streams, setStreams] = useState<Stream[]>([]);
  const [eventsLastMinute, setEventsLastMinute] = useState<Record<string, number>>({});
  const [deadLetterCount, setDeadLetterCount] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vData, sData, dlqData] = await Promise.all([
        StreamViewAPI.getViews(),
        StreamViewAPI.getStreams(),
        StreamViewAPI.getDeadLetters(1000),
      ]);
      const statsResults = await Promise.allSettled(
        sData.map(async (stream) => [stream.id, await StreamViewAPI.getStreamEventStats(stream.id)] as const)
      );
      const lastMinute: Record<string, number> = {};
      const errors: string[] = [];
      statsResults.forEach((result, index) => {
        if (result.status === 'fulfilled') {
          lastMinute[result.value[0]] = result.value[1].events_last_minute;
        } else {
          errors.push(`${sData[index].name}: ${parseApiError(result.reason)}`);
        }
      });
      setViews(vData);
      setStreams(sData);
      setEventsLastMinute(lastMinute);
      setDeadLetterCount(dlqData.filter((event) => event.status !== 'succeeded').length);
      setLastUpdated(new Date());
      if (errors.length > 0) setError(`Some stream metrics could not be loaded: ${errors.join('; ')}`);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
    const timer = window.setInterval(loadData, 5000);
    return () => window.clearInterval(timer);
  }, [loadData]);

  const reportedProcessed = observability?.metrics.streamview_events_processed_total?.value;
  const totalEvents = reportedProcessed ?? views.reduce((acc, v) => acc + (v.events_processed || 0), 0);
  const topView = views.reduce<View | null>((top, curr) => {
    if (!top || (curr.events_processed || 0) > (top.events_processed || 0)) {
      return curr;
    }
    return top;
  }, null);
  const avgEventsPerView = views.length > 0 ? Math.round(totalEvents / views.length) : 0;
  const topViewPct = totalEvents > 0 && topView ? Math.round(((topView.events_processed || 0) / totalEvents) * 100) : 0;
  const acceptedRate = observability?.metrics.streamview_events_accepted_total?.rate_per_second;
  const eventsPerSecond = acceptedRate ?? (
    Object.keys(eventsLastMinute).length === streams.length
      ? Object.values(eventsLastMinute).reduce((sum, count) => sum + count, 0) / 60
      : null
  );
  const metricValue = (name: string) => {
    const value = observability?.metrics[name]?.value;
    return value === undefined ? 'Not reported' : Math.round(value).toLocaleString();
  };

  const SLICE_COLORS = ['#2563eb', '#10b981', '#8b5cf6', '#f59e0b', '#06b6d4', '#ec4899', '#6366f1'];

  // Chart 1: Real Processed Events by View
  const buildViewsEventChartOption = (): EChartsOption => {
    if (views.length === 0) {
      return {
        title: {
          text: 'No materialized views registered',
          left: 'center',
          top: 'center',
          textStyle: { color: 'var(--text-dim)', fontSize: 13, fontWeight: 'normal' },
        },
      };
    }

    const categories = views.map((v) => v.name);
    const eventCounts = views.map((v) => v.events_processed || 0);

    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: {
          type: 'shadow',
          shadowStyle: { color: 'rgba(37, 99, 235, 0.08)' },
        },
        backgroundColor: '#0f172a',
        borderColor: '#1e293b',
        borderWidth: 1,
        padding: [10, 14],
        textStyle: { color: '#f8fafc', fontSize: 12, fontFamily: 'var(--font-sans)' },
        extraCssText: 'border-radius: 8px; box-shadow: 0 10px 25px -5px rgba(0, 0, 0, 0.3); z-index: 100;',
        formatter: (params: any) => {
          const item = params[0];
          return `<div style="font-weight:600;font-size:13px;margin-bottom:6px;color:#f8fafc;">${item.name}</div>
                  <div style="display:flex;align-items:center;justify-content:space-between;gap:16px;">
                    <span style="display:flex;align-items:center;gap:6px;color:#94a3b8;font-size:12px;">
                      <span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:#3b82f6;"></span>
                      Events Processed
                    </span>
                    <span style="font-weight:700;color:#60a5fa;font-family:var(--font-mono);">${Number(item.value).toLocaleString()}</span>
                  </div>`;
        },
      },
      grid: {
        top: 35,
        left: 55,
        right: 25,
        bottom: 65,
      },
      xAxis: {
        type: 'category',
        data: categories,
        axisLine: { lineStyle: { color: chartBorderColor } },
        axisLabel: {
          color: chartMutedColor,
          interval: 0,
          rotate: categories.length > 3 ? 32 : 0,
          fontSize: 11,
          width: 90,
          overflow: 'truncate',
          formatter: (val: string) => {
            if (val.length > 13) {
              return val.substring(0, 11) + '…';
            }
            return val;
          },
        },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: chartSplitColor, type: 'dashed' } },
        axisLabel: { color: chartMutedColor, fontSize: 11 },
      },
      series: [
        {
          name: 'Events Processed',
          type: 'bar',
          data: eventCounts,
          showBackground: true,
          backgroundStyle: {
            color: 'rgba(37, 99, 235, 0.04)',
            borderRadius: [6, 6, 0, 0],
          },
          label: {
            show: true,
            position: 'top',
            color: chartTextColor,
            fontSize: 11,
            fontWeight: 600,
            formatter: (p: any) => (Number(p.value) > 0 ? Number(p.value).toLocaleString() : ''),
          },
          itemStyle: {
            color: {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: '#2563eb' },
                { offset: 1, color: '#4f46e5' },
              ],
            },
            borderRadius: [6, 6, 0, 0],
          },
          barMaxWidth: 36,
        },
      ],
    };
  };

  // Chart 2: Cumulative Distribution Proportion
  const buildViewProportionChart = (): EChartsOption => {
    if (views.length === 0 || totalEvents === 0) {
      return {
        title: {
          text: 'No processed events recorded',
          left: 'center',
          top: 'center',
          textStyle: { color: 'var(--text-dim)', fontSize: 13, fontWeight: 'normal' },
        },
      };
    }

    const pieData = views.map((v, i) => ({
      name: v.name,
      value: v.events_processed || 0,
      itemStyle: {
        color: SLICE_COLORS[i % SLICE_COLORS.length],
      },
    }));

    return {
      tooltip: {
        trigger: 'item',
        backgroundColor: '#0f172a',
        borderColor: '#1e293b',
        borderWidth: 1,
        padding: [10, 14],
        textStyle: { color: '#f8fafc', fontSize: 12, fontFamily: 'var(--font-sans)' },
        extraCssText: 'border-radius: 8px; box-shadow: 0 10px 25px -5px rgba(0, 0, 0, 0.3); z-index: 100;',
        formatter: (params: any) => {
          return `<div style="font-weight:600;font-size:13px;margin-bottom:6px;color:#f8fafc;">${params.name}</div>
                  <div style="display:flex;align-items:center;justify-content:space-between;gap:16px;">
                    <span style="display:flex;align-items:center;gap:6px;color:#94a3b8;font-size:12px;">
                      <span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${params.color};"></span>
                      Share
                    </span>
                    <span style="font-weight:700;color:#60a5fa;font-family:var(--font-mono);">${params.percent}% (${Number(params.value).toLocaleString()})</span>
                  </div>`;
        },
      },
      title: {
        text: totalEvents.toLocaleString(),
        subtext: 'Total Events',
        left: 'center',
        top: '36%',
        textStyle: {
          fontSize: 22,
          fontWeight: 'bold',
          color: chartTextColor,
          fontFamily: 'var(--font-mono)',
        },
        subtextStyle: {
          fontSize: 11,
          color: chartMutedColor,
          fontWeight: 500,
        },
      },
      series: [
        {
          type: 'pie',
          radius: ['52%', '72%'],
          center: ['50%', '45%'],
          avoidLabelOverlap: false,
          itemStyle: {
            borderRadius: 6,
            borderColor: chartSurfaceColor,
            borderWidth: 3,
          },
          label: { show: false },
          emphasis: {
            scale: true,
            scaleSize: 6,
          },
          data: pieData,
        },
      ],
    };
  };

  const [reportDate] = useState(() => new Date().toLocaleString());
  const [dateSlug] = useState(() => new Date().toISOString().slice(0, 10));

  return (
    <div>
      {/* Printable Report Header */}
      <div className="print-header">
        <h1 style={{ fontSize: '1.5rem', fontWeight: 700 }}>StreamView — Engine Observability Report</h1>
        <p style={{ color: '#4b5563', fontSize: '0.85rem' }}>
          Generated: {reportDate} &bull; Total Events Processed: {totalEvents.toLocaleString()}
        </p>
      </div>

      <div className="page-header">
        <div className="page-header-info">
          <h1>Observability &amp; Telemetry</h1>
          <p>Live counters and runtime state from backend observability, stream, view, and DLQ APIs.</p>
        </div>
        <div className="page-actions no-print">
          <ExportActions
            filename={`streamview-telemetry-${dateSlug}`}
            data={{
              events_processed: totalEvents,
              views_count: views.length,
              streams_count: streams.length,
              api_latency_ms: engineState.latencyMs,
              uptime: engineState.statusData?.uptime,
            }}
          />
          <button
            type="button"
            className="btn btn-secondary"
            onClick={() => {
              void loadData();
              void refreshStatus();
            }}
            disabled={loading || engineState.isChecking}
          >
            <RefreshCw size={15} style={{ animation: loading ? 'spin 1s linear infinite' : 'none' }} />
            <span>Refresh Telemetry</span>
          </button>
        </div>
      </div>

        <div className="observability-hero monitoring-hero">
          <div className="observability-hero-icon"><Activity size={22} /></div>
          <div>
            <div className="observability-eyebrow">OBSERVABILITY · LIVE TELEMETRY</div>
            <h2>See processing health from live backend data.</h2>
            <p>Track reported processing counters, stream statistics, and dependency health.</p>
          </div>
          <div className="observability-live-state">
            <span className={`observability-live-dot ${engineState.isConnected ? '' : 'offline'}`} />
            <div><strong>{engineState.isConnected ? 'Backend connected' : 'Backend unavailable'}</strong><small>{lastUpdated ? `Updated ${lastUpdated.toLocaleTimeString()}` : 'Waiting for first refresh'}</small></div>
          </div>
        </div>

      {error && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>{error}</div>
        </div>
      )}

      {/* 5 KPI Cards Row */}
      <div className="kpi-row no-print" style={{ marginBottom: '1.25rem' }}>
        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Accepted Events / Sec</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: 'var(--primary-light)', color: 'var(--primary)' }}>
              <Activity size={16} />
            </div>
          </div>
          <div className="kpi-value">{eventsPerSecond === null ? '—' : eventsPerSecond.toFixed(2)}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Backend</span>
            <span>{acceptedRate === undefined ? 'Estimated from last-minute stream counts' : 'Backend counter rate'}</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Status API Latency</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#DCFCE7', color: 'var(--success)' }}>
              <Clock size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {engineState.latencyMs !== null ? `${engineState.latencyMs} ms` : '—'}
          </div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">HTTP</span>
            <span>Latest observability API request</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Active Streams</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#E0E7FF', color: 'var(--secondary)' }}>
              <Radio size={16} />
            </div>
          </div>
          <div className="kpi-value">{streams.length}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Topics</span>
            <span>From backend stream catalog</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Total Processed</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#FEF3C7', color: 'var(--warning)' }}>
              <Zap size={16} />
            </div>
          </div>
          <div className="kpi-value">{totalEvents.toLocaleString()}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Total</span>
            <span>Backend counter or view totals</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Unrecovered DLQ Events</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#FEE2E2', color: 'var(--danger)' }}>
              <AlertTriangle size={16} />
            </div>
          </div>
          <div className="kpi-value">{deadLetterCount === null ? '—' : deadLetterCount.toLocaleString()}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">DLQ</span>
            <span>Current backend DLQ response</span>
          </div>
        </div>
      </div>

      {/* Backend-reported worker and broker metrics */}
      <div className="card" style={{ marginBottom: '1.75rem' }}>
        <div className="card-header" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: '0.75rem' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
            <Network size={20} color="var(--primary)" />
            <div>
              <h3 style={{ margin: 0, fontSize: '1.05rem', fontWeight: 600 }}>Backend Runtime Telemetry</h3>
              <p style={{ margin: '0.2rem 0 0', fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                Only runtime information reported by the backend is displayed below.
              </p>
            </div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
            <span
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '0.35rem',
                padding: '0.25rem 0.65rem',
                borderRadius: '9999px',
                fontSize: '0.72rem',
                fontWeight: 600,
                textTransform: 'uppercase',
                letterSpacing: '0.05em',
                backgroundColor: engineState.isConnected ? 'rgba(16, 185, 129, 0.12)' : 'rgba(239, 68, 68, 0.12)',
                color: engineState.isConnected ? 'var(--success)' : 'var(--danger)',
                border: `1px solid ${engineState.isConnected ? 'rgba(16, 185, 129, 0.3)' : 'rgba(239, 68, 68, 0.3)'}`,
              }}
            >
              <span style={{ width: 6, height: 6, borderRadius: '50%', backgroundColor: engineState.isConnected ? 'var(--success)' : 'var(--danger)' }} />
              {engineState.isConnected ? 'Backend connected' : 'Backend unavailable'}
            </span>
          </div>
        </div>

        <div className="card-body">
          {/* Node & Coordination Grid */}
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '1rem', marginBottom: '1.25rem' }}>
            <div style={{ padding: '0.85rem 1rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border-color)' }}>
              <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.04em', fontWeight: 600 }}>
                Execution Mode
              </span>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginTop: '0.35rem' }}>
                <span
                  style={{
                    padding: '0.15rem 0.5rem',
                    borderRadius: 'var(--radius-sm)',
                    fontSize: '0.8rem',
                    fontWeight: 700,
                    fontFamily: 'var(--font-mono)',
                    backgroundColor: engineState.statusData?.mode === 'worker' ? 'rgba(139, 92, 246, 0.15)' : engineState.statusData?.mode === 'api' ? 'rgba(59, 130, 246, 0.15)' : 'rgba(16, 185, 129, 0.15)',
                    color: engineState.statusData?.mode === 'worker' ? '#8b5cf6' : engineState.statusData?.mode === 'api' ? '#3b82f6' : 'var(--success)',
                  }}
                >
                  {(engineState.statusData?.mode || 'Not reported').toUpperCase()}
                </span>
                <span style={{ fontSize: '0.75rem', color: 'var(--text-secondary)' }}>
                  {engineState.statusData?.mode === 'api' ? 'API process' : engineState.statusData?.mode === 'worker' ? 'Worker process' : engineState.statusData?.mode === 'combined' ? 'API and worker process' : 'Runtime mode unavailable'}
                </span>
              </div>
            </div>

            <div style={{ padding: '0.85rem 1rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border-color)' }}>
              <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.04em', fontWeight: 600 }}>
                Worker Identifier
              </span>
              <p style={{ fontWeight: 600, fontSize: '0.88rem', marginTop: '0.35rem', fontFamily: 'var(--font-mono)', color: 'var(--text-main)' }}>
                {engineState.statusData?.worker_id || 'Not reported'}
              </p>
            </div>

            <div style={{ padding: '0.85rem 1rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border-color)' }}>
              <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.04em', fontWeight: 600 }}>
                Active Worker Instances
              </span>
              <p style={{ fontWeight: 600, fontSize: '0.88rem', marginTop: '0.35rem', fontFamily: 'var(--font-mono)', color: 'var(--text-main)' }}>
                {metricValue('streamview_active_worker_instances')}
              </p>
            </div>

            <div style={{ padding: '0.85rem 1rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border-color)' }}>
              <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.04em', fontWeight: 600 }}>
                Open Database Connections
              </span>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', marginTop: '0.35rem' }}>
                <span style={{ fontSize: '0.85rem', fontWeight: 600, color: 'var(--text-main)', fontFamily: 'var(--font-mono)' }}>
                {engineState.statusData?.database === 'connected' ? metricValue('streamview_db_connections_open') : 'Database not connected'}
                </span>
              </div>
            </div>
          </div>

          <div className="advanced-metrics-row">
            <MetricCard label="Assigned Partitions" value={metricValue('streamview_worker_assigned_partitions')} subtext="Backend worker gauge" icon={<GitBranch size={18} />} color="purple" />
            <MetricCard
              label="Consumer Lag"
              value={engineState.statusData?.broker === 'connected' ? metricValue('streamview_broker_consumer_lag') : 'Unavailable'}
              subtext={`Broker status: ${engineState.statusData?.broker || 'not reported'}`}
              icon={<Network size={18} />}
              color="amber"
            />
            <MetricCard label="Consumer Rebalances" value={metricValue('streamview_consumer_rebalances_total')} subtext="Aggregated backend counter" icon={<RefreshCw size={18} />} color="blue" />
            <MetricCard label="Worker Instances" value={metricValue('streamview_active_worker_instances')} subtext="Backend worker gauge" icon={<Activity size={18} />} color="green" />
          </div>
          <div className="advanced-note">
            <AlertTriangle size={14} />
            Partition IDs and consumer-group names are not exposed by the current status API; this panel reports only available aggregate metrics.
          </div>
        </div>
      </div>

      {/* Backend metrics endpoint */}
      <div className="card" style={{ marginBottom: '1.75rem', background: 'linear-gradient(135deg, rgba(37,99,235,0.04), rgba(139,92,246,0.04))' }}>
        <div className="card-header">
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
            <Server size={18} color="var(--primary)" />
            <h3>Backend Metrics Endpoint</h3>
          </div>
        </div>
        <div className="card-body">
          <p style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', marginTop: 0 }}>
            The running backend exposes its Prometheus-format metrics at <code>{getApiBaseUrl()}/metrics</code>.
          </p>
          <a href={`${getApiBaseUrl()}/metrics`} target="_blank" rel="noreferrer" className="btn btn-sm btn-secondary no-print">
            <span>Open backend metrics</span>
            <ExternalLink size={12} />
          </a>
        </div>
      </div>

      {/* Main Charts Grid */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(380px, 1fr))', gap: '1.5rem', marginBottom: '1.75rem' }}>
        {/* Events per View Bar Chart */}
        <div className="card">
          <div className="card-header">
            <div>
              <h3>Events Processed per Materialized View</h3>
              <p>Accumulated record throughput by projection target</p>
            </div>
          </div>
          {views.length > 0 && (
            <div className="chart-stats-ribbon">
              <div className="chart-stat-item">
                <span className="chart-stat-label">Throughput:</span>
                <span className="chart-stat-value">{totalEvents.toLocaleString()}</span>
              </div>
              <div className="chart-stat-item">
                <span className="chart-stat-label">Active Targets:</span>
                <span className="chart-stat-value">{views.length}</span>
              </div>
              {topView && (
                <div className="chart-stat-item">
                  <span className="chart-stat-label">Peak:</span>
                  <span className="chart-stat-value" title={topView.name}>
                    {topView.name} ({(topView.events_processed || 0).toLocaleString()})
                  </span>
                </div>
              )}
              <div className="chart-stat-item">
                <span className="chart-stat-label">Target Mean:</span>
                <span className="chart-stat-value">{avgEventsPerView.toLocaleString()} / view</span>
              </div>
            </div>
          )}
          <div className="card-body">
            <EChartContainer
              option={buildViewsEventChartOption()}
              height="290px"
              loading={loading}
            />
          </div>
        </div>

        {/* View Volume Proportion Doughnut Chart */}
        <div className="card">
          <div className="card-header">
            <div>
              <h3>Workload Volume Distribution</h3>
              <p>Proportion of total processed events per active view</p>
            </div>
          </div>
          {views.length > 0 && (
            <div className="chart-stats-ribbon">
              <div className="chart-stat-item">
                <span className="chart-stat-label">Target Count:</span>
                <span className="chart-stat-value">{views.length}</span>
              </div>
              <div className="chart-stat-item">
                <span className="chart-stat-label">Dominant Share:</span>
                <span className="chart-stat-value">{topViewPct}%</span>
              </div>
              <div className="chart-stat-item">
                <span className="chart-stat-label">Aggregate:</span>
                <span className="chart-stat-value">Incremental</span>
              </div>
            </div>
          )}
          <div className="card-body">
            <EChartContainer
              option={buildViewProportionChart()}
              height="290px"
              loading={loading}
            />
          </div>
          {views.length > 0 && (
            <div className="chart-breakdown-list">
              {views.map((v, idx) => {
                const count = v.events_processed || 0;
                const pct = totalEvents > 0 ? Math.round((count / totalEvents) * 100) : 0;
                const color = SLICE_COLORS[idx % SLICE_COLORS.length];
                return (
                  <div key={v.id} style={{ display: 'flex', flexDirection: 'column', gap: '0.25rem' }}>
                    <div className="chart-breakdown-item">
                      <div className="chart-breakdown-info">
                        <span className="chart-breakdown-dot" style={{ backgroundColor: color }} />
                        <span className="chart-breakdown-name" title={v.name}>{v.name}</span>
                      </div>
                      <div className="chart-breakdown-metrics">
                        <span className="chart-breakdown-count">{count.toLocaleString()}</span>
                        <span className="chart-breakdown-pct">{pct}%</span>
                      </div>
                    </div>
                    <div style={{ height: '4px', width: '100%', backgroundColor: chartSplitColor, borderRadius: '2px', overflow: 'hidden' }}>
                      <div style={{ height: '100%', width: `${pct}%`, backgroundColor: color, borderRadius: '2px', transition: 'width 0.3s ease' }} />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Telemetry Roadmap Banner */}
      <div className="callout callout-info">
        <Activity size={18} style={{ flexShrink: 0, marginTop: '2px' }} />
        <div>
          <strong style={{ display: 'block', marginBottom: '0.2rem' }}>
            Telemetry Availability Notice
          </strong>
          <span>
            Runtime snapshots and aggregate counters are shown when the backend reports them. The current API does not provide historical time series or latency percentiles, so those are not estimated here.
          </span>
        </div>
      </div>
    </div>
  );
};
