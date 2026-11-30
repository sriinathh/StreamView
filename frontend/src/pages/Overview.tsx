import React, { useEffect, useState, useCallback, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Zap,
  Activity,
  Radio,
  Layers,
  Clock,
  AlertTriangle,
  Sparkles,
  Server,
  Play,
  Code,
  RotateCcw,
  Maximize2,
  Minimize2,
  ExternalLink,
  Table,
  AlertOctagon,
  TrendingUp,
  Terminal,
  Plus,
  ArrowRight,
} from 'lucide-react';
import { getApiBaseUrl, StreamViewAPI, parseApiError } from '../services/api';
import type { DeadLetterEvent, Stream, StreamEventStats, View, ViewDataResponse, SQLQueryResult, SQLCompileResult, StreamInsight } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { useTheme } from '../context/ThemeContext';
import { EChartContainer } from '../components/common/EChartContainer';
import { Modal } from '../components/common/Modal';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';
import type { EChartsOption } from 'echarts';

const parseGoDurationSeconds = (value: string): number | null => {
  const parts = [...value.matchAll(/(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g)];
  if (parts.length === 0) return null;
  const unitSeconds: Record<string, number> = { ns: 1e-9, us: 1e-6, 'µs': 1e-6, ms: 1e-3, s: 1, m: 60, h: 3600 };
  return parts.reduce((sum, part) => sum + Number(part[1]) * unitSeconds[part[2]], 0);
};

const formatRuntime = (totalSeconds: number): string => {
  const days = Math.floor(totalSeconds / 86400);
  const hours = Math.floor((totalSeconds % 86400) / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  return days > 0 ? `${days}d ${hours}h ${minutes}m` : `${hours}h ${minutes}m ${seconds}s`;
};

export const Overview: React.FC = () => {
  const navigate = useNavigate();
  const { state: engineState, observability, refreshStatus } = useEngine();
  const { theme } = useTheme();
  const isDark = theme === 'dark';
  const apiBaseUrl = getApiBaseUrl();
  const grafanaUrl = import.meta.env.VITE_GRAFANA_URL || 'http://localhost:3001';
  const prometheusUrl = import.meta.env.VITE_PROMETHEUS_URL || 'http://localhost:9090';
  const redpandaAdminUrl = import.meta.env.VITE_REDPANDA_ADMIN_URL || 'http://localhost:9644';

  const [streams, setStreams] = useState<Stream[]>([]);
  const [views, setViews] = useState<View[]>([]);
  const [deadLetters, setDeadLetters] = useState<DeadLetterEvent[]>([]);
  const [insights, setInsights] = useState<StreamInsight[]>([]);
  const [retryingDLQ, setRetryingDLQ] = useState<string | null>(null);
  const [viewDataMap, setViewDataMap] = useState<Record<string, ViewDataResponse>>({});
  const [viewDataErrors, setViewDataErrors] = useState<Record<string, string>>({});
  const [streamMetrics, setStreamMetrics] = useState<Record<string, StreamEventStats | null>>({});
  const [streamMetricErrors, setStreamMetricErrors] = useState<Record<string, string>>({});
  const [inspectView, setInspectView] = useState<View | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [dataLoaded, setDataLoaded] = useState(false);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [throughputSamples, setThroughputSamples] = useState<Array<{ collectedAt: number; ratePerSecond: number }>>([]);
  const [dashboardNow, setDashboardNow] = useState(() => new Date());
  const [engineStartedAt, setEngineStartedAt] = useState<Date | null>(null);

  // Time range selector for Throughput
  const [timeRange, setTimeRange] = useState<'5m' | '15m' | '30m'>('15m');

  // SQL Workbench Tabs & State
  const [sqlTab, setSqlTab] = useState<'editor' | 'examples' | 'functions'>('editor');
  const [isEditorExpanded, setIsEditorExpanded] = useState<boolean>(false);
  const [dashboardSql, setDashboardSql] = useState<string>(
    `-- Live Uber-style ride revenue by city\nSELECT *\nFROM uber_city_revenue\nLIMIT 25;\n`
  );
  const [compilingSql, setCompilingSql] = useState(false);
  const [executingSql, setExecutingSql] = useState(false);
  const [compileResult, setCompileResult] = useState<SQLCompileResult | null>(null);
  const [queryResult, setQueryResult] = useState<SQLQueryResult | null>(null);
  const [sqlError, setSqlError] = useState<string | null>(null);

  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    setToasts((prev) => [...prev, { id: `toast-${Date.now()}-${Math.random()}`, type, title, message }]);
  };

  const loadData = useCallback(async () => {
    setLoading(true);
    setFetchError(null);
    try {
      const [streamsRes, viewsRes, deadLettersRes, insightsRes] = await Promise.all([
        StreamViewAPI.getStreams(),
        StreamViewAPI.getViews(),
        StreamViewAPI.getDeadLetters(),
        StreamViewAPI.getInsights(),
      ]);
      setStreams(streamsRes);
      setViews(viewsRes);
      setDeadLetters(deadLettersRes);
      setInsights(insightsRes);

      const [metricEntries, dataEntries] = await Promise.all([
        Promise.all(streamsRes.map(async (stream) => {
          try {
            return { id: stream.id, stats: await StreamViewAPI.getStreamEventStats(stream.id), error: null };
          } catch (err) {
            return { id: stream.id, stats: null, error: parseApiError(err) };
          }
        })),
        Promise.all(viewsRes.map(async (v) => {
          try {
            return { id: v.id, data: await StreamViewAPI.getViewData(v.id), error: null };
          } catch (err) {
            return { id: v.id, data: null, error: parseApiError(err) };
          }
        })),
      ]);

      const metricsMap: Record<string, StreamEventStats | null> = {};
      const metricErrors: Record<string, string> = {};
      for (const entry of metricEntries) {
        metricsMap[entry.id] = entry.stats;
        if (entry.error) metricErrors[entry.id] = entry.error;
      }
      setStreamMetrics(metricsMap);
      setStreamMetricErrors(metricErrors);

      const vMap: Record<string, ViewDataResponse> = {};
      const dataErrors: Record<string, string> = {};
      for (const entry of dataEntries) {
        if (entry.data) vMap[entry.id] = entry.data;
        if (entry.error) dataErrors[entry.id] = entry.error;
      }
      setViewDataMap(vMap);
      setViewDataErrors(dataErrors);
      setDataLoaded(true);
    } catch (err) {
      setFetchError(parseApiError(err));
      setDataLoaded(false);
      setStreams([]);
      setViews([]);
      setDeadLetters([]);
      setInsights([]);
      setStreamMetrics({});
      setStreamMetricErrors({});
      setViewDataMap({});
      setViewDataErrors({});
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const metric = observability?.metrics.streamview_events_accepted_total;
    const ratePerSecond = metric?.rate_per_second;
    const collectedAt = observability ? Date.parse(observability.collected_at) : NaN;
    if (typeof ratePerSecond !== 'number' || !Number.isFinite(ratePerSecond) || !Number.isFinite(collectedAt)) return;

    setThroughputSamples((previous) => {
      if (previous.some((sample) => sample.collectedAt === collectedAt)) return previous;
      return [...previous, { collectedAt, ratePerSecond }].slice(-120);
    });
  }, [observability]);

  useEffect(() => {
    loadData();
    const refreshTimer = window.setInterval(loadData, 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadData]);

  useEffect(() => {
    const timer = window.setInterval(() => setDashboardNow(new Date()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    const backendTimestamp = engineState.statusData?.timestamp;
    const uptime = engineState.statusData?.uptime;
    if (!backendTimestamp || !uptime) return;
    const parsed = Date.parse(backendTimestamp);
    const uptimeSeconds = parseGoDurationSeconds(uptime);
    if (Number.isFinite(parsed) && uptimeSeconds !== null) setEngineStartedAt(new Date(parsed - uptimeSeconds * 1000));
  }, [engineState.statusData?.timestamp, engineState.statusData?.uptime]);

  const engineUptime = engineStartedAt
    ? formatRuntime(Math.max(0, Math.floor((dashboardNow.getTime() - engineStartedAt.getTime()) / 1000)))
    : 'Waiting for backend';

  const totalEventsProcessed = useMemo(() => {
    const backendTotal = observability?.metrics.streamview_events_processed_total?.value;
    if (typeof backendTotal === 'number') return Math.round(backendTotal);
    return null;
  }, [observability]);

  // SQL Compile Action
  const handleCompileSql = async () => {
    if (!dashboardSql.trim()) return;
    setCompilingSql(true);
    setSqlError(null);
    try {
      const res = await StreamViewAPI.compileQuery(dashboardSql);
      setCompileResult(res);
      addToast('success', 'AST Validated', `Valid ${res.statement_type} statement.`);
    } catch (err) {
      const msg = parseApiError(err);
      setSqlError(msg);
      addToast('error', 'Compiler Error', msg);
    } finally {
      setCompilingSql(false);
    }
  };

  // SQL Execute Action
  const handleExecuteSql = async () => {
    if (!dashboardSql.trim()) return;
    setExecutingSql(true);
    setSqlError(null);
    try {
      const res = await StreamViewAPI.executeQuery(dashboardSql);
      setQueryResult(res);
      addToast('success', 'Query Executed', `Executed ${res.statement_type} statement.`);
    } catch (err) {
      const msg = parseApiError(err);
      setSqlError(msg);
      addToast('error', 'Execution Error', msg);
    } finally {
      setExecutingSql(false);
    }
  };

  // Line numbers generation
  const lineCount = dashboardSql.split('\n').length;
  const lineNumbers = Array.from({ length: Math.max(lineCount, 6) }, (_, i) => i + 1);

  // ECharts Option for Real-Time Throughput
  const throughputOption: EChartsOption = useMemo(() => {
    const rangeMinutes = timeRange === '5m' ? 5 : timeRange === '15m' ? 15 : 30;
    const rangeStart = Date.now() - rangeMinutes * 60_000;
    const samples = throughputSamples.filter((sample) => sample.collectedAt >= rangeStart);
    const timeLabels = samples.map((sample) => new Date(sample.collectedAt).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }));
    const values = samples.map((sample) => sample.ratePerSecond);

    const gridColor = isDark ? '#231E3D' : '#EDEAF5';
    const textColor = isDark ? '#A09DB8' : '#77758F';

    return {
      title: samples.length === 0 ? {
        show: true,
        text: 'Waiting for backend rate samples',
        left: 'center',
        top: 'middle',
        textStyle: { color: textColor, fontSize: 12, fontWeight: 'normal' },
      } : { show: false },
      tooltip: {
        trigger: 'axis',
        axisPointer: {
          type: 'line',
          lineStyle: { color: '#713CEB', width: 1.5, type: 'dashed' },
        },
        backgroundColor: '#191432',
        borderColor: '#2D2650',
        padding: [6, 10],
        textStyle: { color: '#FFFFFF', fontSize: 11 },
        formatter: (params: any) => {
          if (!Array.isArray(params) || params.length === 0) return '';
          return `<div style="font-size:11px;font-weight:700;color:#A882FC;">${params[0].axisValue}</div>
                  <div style="font-size:12px;font-weight:800;color:#FFFFFF;margin-top:2px;">
                    ${params[0].value.toLocaleString()} events/sec
                  </div>`;
        },
      },
      grid: {
        top: 20,
        left: 45,
        right: 15,
        bottom: 25,
      },
      xAxis: {
        type: 'category',
        data: timeLabels,
        boundaryGap: false,
        axisLine: { lineStyle: { color: gridColor } },
        splitLine: { show: true, lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: { color: textColor, fontSize: 10, interval: Math.max(0, Math.floor(samples.length / 6)) },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: { color: textColor, fontSize: 10 },
      },
      series: [
        {
          name: 'Throughput',
          type: 'line',
          smooth: true,
          showSymbol: false,
          data: values,
          lineStyle: { width: 2.5, color: '#713CEB' },
          areaStyle: {
            color: {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(113, 60, 235, 0.35)' },
                { offset: 0.8, color: 'rgba(113, 60, 235, 0.03)' },
                { offset: 1, color: 'rgba(113, 60, 235, 0)' },
              ],
            },
          },
        },
      ],
    };
  }, [timeRange, throughputSamples, isDark]);

  const currentEps = useMemo(() => {
    const rate = observability?.metrics.streamview_events_accepted_total?.rate_per_second;
    return typeof rate === 'number' && Number.isFinite(rate)
      ? rate.toLocaleString(undefined, { maximumFractionDigits: 2 })
      : '—';
  }, [observability]);

  const throughputAnalysis = useMemo(() => {
    const latest = throughputSamples.at(-1);
    const previous = throughputSamples.at(-2);
    const rates = throughputSamples.map((sample) => sample.ratePerSecond);
    const delta = latest && previous ? latest.ratePerSecond - previous.ratePerSecond : null;
    const direction = delta === null || Math.abs(delta) < 0.01 ? 'steady' : delta > 0 ? 'up' : 'down';
    return {
      direction,
      deltaPercent: delta !== null && previous && previous.ratePerSecond !== 0
        ? Math.abs((delta / previous.ratePerSecond) * 100)
        : null,
      peak: rates.length ? Math.max(...rates) : null,
      sampleCount: rates.length,
      lastUpdated: latest?.collectedAt ?? null,
    };
  }, [throughputSamples]);

  const backendOnline = engineState.isConnected;
  const dependencyState = (status: string | undefined) => {
    if (!backendOnline) return { label: 'Unavailable', className: 'health-status-badge health-status-disconnected' };
    if (status === 'connected') return { label: 'Connected', className: 'health-status-badge health-status-connected' };
    if (status === 'disabled') return { label: 'Disabled', className: 'health-status-badge' };
    if (status === 'in_memory') return { label: 'In-memory', className: 'health-status-badge health-status-disconnected' };
    return { label: status === 'disconnected' ? 'Disconnected' : 'Unknown', className: 'health-status-badge health-status-disconnected' };
  };
  const apiState = backendOnline
    ? { label: 'Running', className: 'health-status-badge health-status-connected' }
    : { label: 'Offline', className: 'health-status-badge health-status-disconnected' };
  const databaseState = dependencyState(engineState.statusData?.database);
  const redisState = dependencyState(engineState.statusData?.redis);
  const brokerState = dependencyState(engineState.statusData?.broker);
  const activeStreamCount = streams.filter((stream) => stream.status.toLowerCase() === 'active').length;
  const activeViewCount = views.filter((view) => view.status.toLowerCase() === 'active').length;
  const healthIsGood = backendOnline
    && engineState.statusData?.database === 'connected'
    && engineState.statusData?.redis !== 'disconnected'
    && engineState.statusData?.broker !== 'disconnected';
  const dlqPending = deadLetters.filter((event) => event.status !== 'succeeded');
  const dlqDisplayCount = backendOnline && dataLoaded ? String(dlqPending.length) : '—';

  const retryDeadLetter = async (id: string) => {
    setRetryingDLQ(id);
    try {
      await StreamViewAPI.retryDeadLetter(id);
      addToast('success', 'DLQ Retry Complete', 'The event was accepted for reprocessing.');
    } catch (err) {
      addToast('error', 'DLQ Retry Failed', parseApiError(err));
    } finally {
      setRetryingDLQ(null);
      try {
        setDeadLetters(await StreamViewAPI.getDeadLetters());
      } catch (err) {
        addToast('error', 'DLQ Refresh Failed', parseApiError(err));
      }
    }
  };

  const retryAllDeadLetters = async () => {
    for (const event of dlqPending) {
      await retryDeadLetter(event.id);
    }
  };

  return (
    <div className="dashboard-container">
      <ToastContainer toasts={toasts} onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))} />

      {/* Backend Offline Notice */}
      {!engineState.isConnected && (
        <div
          style={{
            padding: '0.65rem 1rem',
            backgroundColor: 'var(--warning-light)',
            border: '1px solid var(--warning)',
            borderRadius: 'var(--radius-sm)',
            display: 'flex',
            alignItems: 'center',
            gap: '0.65rem',
            fontSize: '0.8rem',
            color: 'var(--warning-text)',
          }}
        >
          <AlertTriangle size={16} />
          <span>
            <strong>Engine Standby:</strong> Go server is unreachable at port 8080. Metrics and live queries will resume once the service starts.
          </span>
        </div>
      )}

      <div className={`live-telemetry-bar ${backendOnline ? 'is-live' : 'is-offline'}`}>
        <div className="live-telemetry-status">
          <span className="live-pulse" />
          <strong>{backendOnline ? 'Live telemetry active' : 'Telemetry paused'}</strong>
          <span>{backendOnline ? 'Dashboard data is synced with the engine.' : 'Start the backend to resume live metrics.'}</span>
        </div>
        <div className="live-telemetry-meta">
          <span title="Local dashboard clock, refreshed every second">Checked {dashboardNow.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}</span>
          <button
            type="button"
            className="telemetry-refresh"
            onClick={() => {
              if (!engineState.isChecking) {
                void Promise.all([refreshStatus(), loadData()]);
              }
            }}
            disabled={engineState.isChecking}
          >
            {engineState.isChecking ? 'Syncing…' : 'Sync now'}
          </button>
        </div>
      </div>

      {fetchError && (
        <div style={{ padding: '0.6rem 1rem', background: '#FEE2E2', border: '1px solid #FCA5A5', borderRadius: '6px', fontSize: '0.78rem', color: '#991B1B' }}>
          {fetchError}
        </div>
      )}
      {(Object.keys(streamMetricErrors).length > 0 || Object.keys(viewDataErrors).length > 0) && (
        <div className="callout callout-warning">
          <AlertTriangle size={16} />
          <div>
            {Object.keys(streamMetricErrors).length > 0 && (
              <div>
                Stream metrics unavailable for {Object.entries(streamMetricErrors)
                  .map(([id, message]) => `${id} (${message})`).join('; ')}
              </div>
            )}
            {Object.keys(viewDataErrors).length > 0 && (
              <div>
                View data unavailable for {Object.entries(viewDataErrors)
                  .map(([id, message]) => `${id} (${message})`).join('; ')}
              </div>
            )}
          </div>
        </div>
      )}

      {/* ====================================================================
          ROW 1 – SIX KPI CARDS (Single row on target 1648px desktop)
          ==================================================================== */}
      <div className="kpi-row">
        {/* 1. Events Processed */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/events')} role="button" tabIndex={0} title="Open Event Explorer">
          <div className="kpi-header">
            <span className="kpi-title">Events Processed</span>
            <div className="kpi-icon-wrap" style={{ background: '#EEE7FF', color: '#713CEB' }}>
              <Zap size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value">
              {totalEventsProcessed === null ? '—' : totalEventsProcessed.toLocaleString()}
            </span>
            <span className={`kpi-badge ${totalEventsProcessed === null ? 'kpi-badge-neutral' : 'kpi-badge-positive'}`}>
              {totalEventsProcessed === null ? 'Unavailable' : 'Backend counter'}
            </span>
          </div>
          <div className="kpi-desc">
            <span>Cumulative processed events</span>
            <span style={{ color: 'var(--primary)', fontWeight: 600 }}>
              {totalEventsProcessed === null ? 'Not reported' : 'Reported'}
            </span>
          </div>
        </div>

        {/* 2. Active Streams */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/streams')} role="button" tabIndex={0} title="Open Streams">
          <div className="kpi-header">
            <span className="kpi-title">Active Streams</span>
            <div className="kpi-icon-wrap" style={{ background: '#E0E7FF', color: '#4669F5' }}>
              <Radio size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value">{activeStreamCount}</span>
            <span className="kpi-badge kpi-badge-neutral">{streams.length} registered</span>
          </div>
          <div className="kpi-desc">
            <span>Active status from backend</span>
            <span style={{ color: 'var(--text-muted)', fontWeight: 600 }}>
              {streams.length - activeStreamCount} inactive
            </span>
          </div>
        </div>

        {/* 3. Materialized Views */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/views')} role="button" tabIndex={0} title="Open Materialized Views">
          <div className="kpi-header">
            <span className="kpi-title">Materialized Views</span>
            <div className="kpi-icon-wrap" style={{ background: '#EFF6FF', color: '#2563EB' }}>
              <Layers size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value">{views.length}</span>
            <span className="kpi-badge kpi-badge-neutral">{views.filter(v => v.status.toLowerCase() === 'active').length} active</span>
          </div>
          <div className="kpi-desc">
            <span>Registered materialized views</span>
            <span style={{ color: '#2563EB', fontWeight: 600 }}>{activeViewCount} active</span>
          </div>
        </div>

        {/* 4. Processing Latency */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/monitoring')} role="button" tabIndex={0} title="Open Monitoring">
          <div className="kpi-header">
            <span className="kpi-title">Processing Latency</span>
            <div className="kpi-icon-wrap" style={{ background: '#DCFCE7', color: '#16A34A' }}>
              <Clock size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value">
              {engineState.latencyMs !== null ? `${engineState.latencyMs} ms` : '—'}
            </span>
            <span className={`kpi-badge ${engineState.latencyMs !== null ? 'kpi-badge-positive' : 'kpi-badge-neutral'}`}>
              {engineState.latencyMs !== null ? 'Measured' : 'Unavailable'}
            </span>
          </div>
          <div className="kpi-desc">
            <span>REST check latency</span>
            <span style={{ color: engineState.latencyMs !== null ? '#16A34A' : 'var(--text-muted)', fontWeight: 600 }}>
              {engineState.latencyMs !== null ? 'Measured' : 'Unavailable'}
            </span>
          </div>
        </div>

        {/* 5. DLQ Events */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/dlq')} role="button" tabIndex={0} title="Open Dead Letter Queue">
          <div className="kpi-header">
            <span className="kpi-title">DLQ Events</span>
            <div className="kpi-icon-wrap" style={{ background: '#FEF3C7', color: '#F59E0B' }}>
              <AlertTriangle size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value">{dlqDisplayCount}</span>
            <span className={`kpi-badge ${dlqDisplayCount === '—' ? 'kpi-badge-neutral' : dlqPending.length > 0 ? 'kpi-badge-warning' : 'kpi-badge-positive'}`}>
              {dlqDisplayCount === '—' ? 'Unavailable' : `${dlqPending.length} pending`}
            </span>
          </div>
          <div className="kpi-desc">
            <span>Unrecovered dead letters</span>
            <span style={{ color: backendOnline ? '#16A34A' : '#E5484D', fontWeight: 600 }}>
              {dlqDisplayCount === '—' ? 'Unavailable' : dlqPending.length > 0 ? 'Needs attention' : 'Clear'}
            </span>
          </div>
        </div>

        {/* 6. Engine runtime */}
        <div className="kpi-card clickable-kpi" onClick={() => navigate('/monitoring')} role="button" tabIndex={0} title="Open engine monitoring">
          <div className="kpi-header">
            <span className="kpi-title">Engine Uptime</span>
            <div className="kpi-icon-wrap" style={{ background: '#E0F2FE', color: '#0284C7' }}>
              <Clock size={15} />
            </div>
          </div>
          <div className="kpi-value-row">
            <span className="kpi-value" style={{ fontSize: '1.05rem' }}>{engineUptime}</span>
            <span className={`kpi-badge ${engineState.isConnected ? 'kpi-badge-positive' : 'kpi-badge-neutral'}`}>{engineState.isConnected ? 'Running' : 'Offline'}</span>
          </div>
          <div className="kpi-desc">
            <span>{engineStartedAt ? `Started ${engineStartedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}` : 'Server start time'}</span>
            <span style={{ color: engineState.isConnected ? 'var(--primary)' : 'var(--text-muted)', fontWeight: 600 }}>Live runtime</span>
          </div>
        </div>
      </div>

      {/* ====================================================================
          ROW 2 – THREE DASHBOARD PANELS
          Left: Real-Time Throughput (~54%)
          Centre: System Health (~23%)
          Right: AI-Powered Stream Insights (~23%)
          ==================================================================== */}
      <div className="row-three-panels">
        {/* LEFT: Real-Time Throughput */}
        <div className="dash-card throughput-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <TrendingUp size={15} color="var(--primary)" />
                <span>Real-Time Throughput</span>
              </h3>
              <p className="dash-card-subtitle">Latest observed ingestion rate from backend telemetry</p>
            </div>
            <div className="throughput-controls">
              <span className="current-throughput-pill">
                {currentEps === '—' ? (backendOnline ? 'Waiting for sample' : 'Unavailable') : `${currentEps} msg/s`}
              </span>
              <select
                className="time-range-select"
                value={timeRange}
                onChange={(e) => setTimeRange(e.target.value as '5m' | '15m' | '30m')}
              >
                <option value="5m">Last 5 Minutes</option>
                <option value="15m">Last 15 Minutes</option>
                <option value="30m">Last 30 Minutes</option>
              </select>
            </div>
          </div>
            <div className="throughput-analysis" aria-live="polite">
              <div className="throughput-live-label"><span className="throughput-live-dot" /> LIVE BACKEND TELEMETRY</div>
              <div className={`throughput-trend throughput-trend-${throughputAnalysis.direction}`}>
                {throughputAnalysis.direction === 'up' ? '↗' : throughputAnalysis.direction === 'down' ? '↘' : '→'}
                {throughputAnalysis.deltaPercent === null ? 'Collecting trend' : `${throughputAnalysis.deltaPercent.toFixed(1)}% vs previous sample`}
              </div>
              <div className="throughput-analysis-stats">
                <span>Peak <strong>{throughputAnalysis.peak === null ? '—' : `${throughputAnalysis.peak.toLocaleString(undefined, { maximumFractionDigits: 1 })} msg/s`}</strong></span>
                <span>Samples <strong>{throughputAnalysis.sampleCount}</strong></span>
                <span>Updated <strong>{throughputAnalysis.lastUpdated ? new Date(throughputAnalysis.lastUpdated).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' }) : 'Waiting'}</strong></span>
              </div>
            </div>
          <div className="dash-card-body" style={{ padding: '0.45rem 0.65rem 0.25rem' }}>
            <EChartContainer option={throughputOption} height="205px" loading={loading} />
          </div>
        </div>

        {/* CENTRE: System Health */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <Server size={15} color="var(--primary)" />
                <span>System Health</span>
              </h3>
              <p className="dash-card-subtitle">Engine subsystems &amp; connectivity</p>
            </div>
            <span className={`status-pill ${healthIsGood ? 'status-pill-active' : 'status-pill-offline'}`}>
              <span className="status-dot-pulse" />
              <span>{healthIsGood ? 'Operational' : backendOnline ? 'Degraded' : 'Offline'}</span>
            </span>
          </div>
          <div className="dash-card-body" style={{ padding: '0.65rem' }}>
            <div className="system-health-list">
              <button type="button" className="system-health-row system-health-button" onClick={() => navigate('/monitoring')} title="Open StreamView monitoring">
                <div className="system-health-service">
                  <Server size={13} color="var(--primary)" />
                  <span>Stream Processor</span>
                </div>
                <span className={apiState.className}>{apiState.label}</span>
              </button>

              <a className="system-health-row system-health-anchor" href={`${redpandaAdminUrl.replace(/\/$/, '')}/v1/cluster/health`} target="_blank" rel="noreferrer" title="Open the Redpanda Admin API cluster health endpoint">
                <div className="system-health-service">
                  <Radio size={13} color="#4669F5" />
                  <span>Message Broker (Redpanda)</span>
                </div>
                <span className="system-health-link-state"><span className={brokerState.className}>{brokerState.label}</span><ExternalLink size={12} /></span>
              </a>

              <button type="button" className="system-health-row system-health-button" onClick={() => navigate('/settings?tab=infrastructure')} title="Open database and infrastructure settings">
                <div className="system-health-service">
                  <Table size={13} color="#16A34A" />
                  <span>PostgreSQL</span>
                </div>
                <span className={databaseState.className}>{databaseState.label}</span>
              </button>

              <button type="button" className="system-health-row system-health-button" onClick={() => navigate('/settings?tab=infrastructure')} title="Open database and infrastructure settings">
                <div className="system-health-service">
                  <Zap size={13} color="#E5484D" />
                  <span>Redis Cache</span>
                </div>
                <span className={redisState.className}>{redisState.label}</span>
              </button>

              <button type="button" className="system-health-row system-health-button" onClick={() => navigate('/monitoring')} title="Open service monitoring">
                <div className="system-health-service">
                  <Terminal size={13} color="#713CEB" />
                  <span>gRPC Server</span>
                </div>
                <span className="health-status-badge">Not reported</span>
              </button>

              <a className="system-health-row system-health-anchor" href={`${apiBaseUrl}/api/v1/status`} target="_blank" rel="noreferrer" title="Open the live StreamView status API">
                <div className="system-health-service">
                  <Code size={13} color="#2563EB" />
                  <span>REST API</span>
                </div>
                <span className="system-health-link-state"><span className={apiState.className}>{backendOnline ? 'Port 8080' : 'Offline'}</span><ExternalLink size={12} /></span>
              </a>
            </div>
            <div className="system-health-links" aria-label="Operations links">
              <a href={`${grafanaUrl.replace(/\/$/, '')}/d/streamview-engine-obs/streamview-engine-observability`} target="_blank" rel="noreferrer"><Activity size={13} /> Grafana dashboard <ExternalLink size={11} /></a>
              <a href={`${prometheusUrl.replace(/\/$/, '')}/targets`} target="_blank" rel="noreferrer"><Activity size={13} /> Prometheus <ExternalLink size={11} /></a>
              <a href={`${apiBaseUrl}/metrics`} target="_blank" rel="noreferrer"><Code size={13} /> API metrics <ExternalLink size={11} /></a>
              <button type="button" onClick={() => navigate('/settings?tab=api_info')}><Terminal size={13} /> API routes <ArrowRight size={11} /></button>
              <button type="button" onClick={() => navigate('/views')}><Layers size={13} /> Manage views <ArrowRight size={11} /></button>
            </div>
          </div>
        </div>

        {/* RIGHT: Backend Stream Insights */}
        <div className="dash-card ai-insights-panel">
          <div className="dash-card-header">
            <div>
              <h3>
                <Sparkles size={15} color="var(--primary)" />
                <span>Live Stream Insights</span>
              </h3>
              <p className="dash-card-subtitle">Diagnostics generated from current backend stream and view state</p>
            </div>
            <span style={{ fontSize: '0.62rem', fontWeight: 700, color: insights.length ? 'var(--warning-text)' : 'var(--success-text)', background: insights.length ? 'var(--warning-bg)' : 'var(--success-bg)', padding: '0.15rem 0.4rem', borderRadius: '4px' }}>
              {insights.length ? `${insights.length} signals` : 'Healthy'}
            </span>
          </div>
          <div className="dash-card-body" style={{ padding: '0.65rem' }}>
            <div className="ai-insight-cards">
              {insights.length ? insights.slice(0, 3).map((insight) => <button type="button" key={insight.id} className="ai-insight-mini-card" onClick={() => navigate(insight.actionRoute)} style={{ textAlign: 'left', cursor: 'pointer', width: '100%' }}>
                <div className="ai-insight-mini-icon"><AlertTriangle size={13} color={insight.severity === 'high' ? 'var(--danger)' : 'var(--primary)'} /></div>
                <div className="ai-insight-mini-content"><h4>{insight.title}</h4><p>{insight.description}</p></div>
              </button>) : <div className="ai-insight-mini-card"><div className="ai-insight-mini-icon"><Sparkles size={13} color="var(--success)" /></div><div className="ai-insight-mini-content"><h4>No active recommendations</h4><p>The backend found no current stream or view diagnostics.</p></div></div>}
            </div>
            {insights.length > 3 && <button className="btn btn-sm btn-secondary" onClick={() => navigate('/stream-insights')}>View all {insights.length} insights</button>}
          </div>
        </div>
      </div>

      {/* ====================================================================
          ROW 3 – SQL WORKBENCH AND DLQ
          Left: Advanced Continuous SQL Workbench (~62%)
          Right: Dead Letter Queue & Recovery (~38%)
          ==================================================================== */}
      <div className="row-two-panels">
        {/* LEFT: Advanced Continuous SQL Workbench */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <Code size={15} color="var(--primary)" />
                <span>Advanced Continuous SQL Workbench</span>
              </h3>
              <p className="dash-card-subtitle">Real-time incremental AST execution &amp; streaming syntax</p>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => setIsEditorExpanded(!isEditorExpanded)}
                title={isEditorExpanded ? 'Minimize' : 'Expand Editor'}
              >
                {isEditorExpanded ? <Minimize2 size={12} /> : <Maximize2 size={12} />}
              </button>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => navigate('/sql-workbench')}
                title="Full Screen Workbench"
              >
                <ExternalLink size={12} />
              </button>
            </div>
          </div>

          <div className="sql-workbench-card-body">
            {/* Editor Left Column */}
            <div className="sql-workbench-editor-section">
              <div className="sql-workbench-tabs">
                <button
                  type="button"
                  className={`sql-tab-btn ${sqlTab === 'editor' ? 'active' : ''}`}
                  onClick={() => setSqlTab('editor')}
                >
                  Editor
                </button>
                <button
                  type="button"
                  className={`sql-tab-btn ${sqlTab === 'examples' ? 'active' : ''}`}
                  onClick={() => setSqlTab('examples')}
                >
                  Examples
                </button>
                <button
                  type="button"
                  className={`sql-tab-btn ${sqlTab === 'functions' ? 'active' : ''}`}
                  onClick={() => setSqlTab('functions')}
                >
                  Functions
                </button>
              </div>

              {sqlTab === 'editor' && (
                <div className="sql-editor-wrapper">
                  <div className="sql-line-numbers">
                    {lineNumbers.map((num) => (
                      <div key={num}>{num}</div>
                    ))}
                  </div>
                  <textarea
                    className="sql-code-textarea"
                    value={dashboardSql}
                    onChange={(e) => setDashboardSql(e.target.value)}
                    style={{ minHeight: isEditorExpanded ? '320px' : '150px' }}
                    spellCheck={false}
                  />
                </div>
              )}

              {sqlTab === 'examples' && (
                <div style={{ padding: '0.75rem', display: 'flex', flexDirection: 'column', gap: '0.45rem', overflowY: 'auto', maxHeight: '180px' }}>
                  <div
                    style={{ padding: '0.45rem', background: 'var(--background)', borderRadius: '4px', cursor: 'pointer', fontSize: '0.75rem' }}
                    onClick={() => {
                      setDashboardSql(`SELECT *\nFROM uber_city_revenue\nLIMIT 25;`);
                      setSqlTab('editor');
                    }}
                  >
                    <strong>Global City Revenue:</strong> <code>SELECT city, COUNT(*), SUM(fare_amount) ...</code>
                  </div>
                  <div
                    style={{ padding: '0.45rem', background: 'var(--background)', borderRadius: '4px', cursor: 'pointer', fontSize: '0.75rem' }}
                    onClick={() => {
                      setDashboardSql(`SELECT *\nFROM uber_city_revenue\nWHERE city = 'San Francisco'\nLIMIT 10;`);
                      setSqlTab('editor');
                    }}
                  >
                    <strong>Pushdown Filter:</strong> <code>SELECT * FROM uber_city_revenue WHERE ...</code>
                  </div>
                </div>
              )}

              {sqlTab === 'functions' && (
                <div style={{ padding: '0.75rem', fontSize: '0.74rem', color: 'var(--text-secondary)', lineHeight: 1.6 }}>
                  <div><strong>COUNT(*)</strong> — Running event counter</div>
                  <div><strong>SUM(col)</strong> — Cumulative accumulator sum</div>
                  <div><strong>AVG(col)</strong> — Dynamic running arithmetic mean</div>
                  <div><strong>WINDOW TUMBLING (SIZE 5 MINUTES)</strong> — Disjoint epoch windows</div>
                </div>
              )}

              <div className="sql-workbench-footer">
                <span style={{ fontSize: '0.68rem', color: 'var(--text-secondary)' }}>
                  POST /api/v1/query/compile &amp; execute
                </span>
                <div style={{ display: 'flex', gap: '0.45rem' }}>
                  <button
                    type="button"
                    className="btn btn-sm btn-secondary"
                    onClick={handleCompileSql}
                    disabled={compilingSql || executingSql}
                  >
                    <span>{compilingSql ? 'Validating...' : 'Compile'}</span>
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm btn-primary"
                    onClick={handleExecuteSql}
                    disabled={compilingSql || executingSql}
                  >
                    <Play size={11} />
                    <span>{executingSql ? 'Running...' : 'Execute'}</span>
                  </button>
                </div>
              </div>

              {/* Status / Output strip */}
              {sqlError && (
                <div style={{ padding: '0.45rem 0.75rem', background: '#FEE2E2', borderTop: '1px solid #FECACA', fontSize: '0.72rem', color: '#B91C1C' }}>
                  <strong>Diagnostic:</strong> {sqlError}
                </div>
              )}
              {compileResult && !sqlError && (
                <div style={{ padding: '0.45rem 0.75rem', background: '#DCFCE7', borderTop: '1px solid #BBF7D0', fontSize: '0.72rem', color: '#15803D' }}>
                  ✓ AST compiled: <strong>{compileResult.statement_type}</strong>
                </div>
              )}
              {queryResult?.data?.rows && queryResult.data.rows.length > 0 && (
                <div style={{ maxHeight: '100px', overflowY: 'auto', borderTop: '1px solid var(--border)' }}>
                  <table className="compact-dlq-table">
                    <thead>
                      <tr>
                        {Object.keys(queryResult.data.rows[0]).map((col) => (
                          <th key={col}>{col}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {queryResult.data.rows.slice(0, 3).map((r, i) => (
                        <tr key={i}>
                          {Object.values(r).map((v, ci) => (
                            <td key={ci}>{typeof v === 'object' ? JSON.stringify(v) : String(v)}</td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>

            {/* Right Sub-Panel: Continuous SQL Features */}
            <div className="sql-workbench-features-section">
              <div>
                <span className="features-title">Continuous SQL Features</span>
                <div className="features-list">
                  <div className="feature-pill-item">
                    <span>Window Functions</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Tumbling Windows</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Sliding Windows</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Event-Time Processing</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Watermarks</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Stream Joins</span>
                    <span className="feature-exp-tag">Experimental</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Aggregations</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                  <div className="feature-pill-item">
                    <span>Incremental Views</span>
                    <span className="feature-supported-tag">Supported</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* RIGHT: Dead Letter Queue & Recovery */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <AlertOctagon size={15} color="#E5484D" />
                <span>Dead Letter Queue &amp; Recovery</span>
              </h3>
              <p className="dash-card-subtitle">Poison message isolation &amp; failure triage</p>
            </div>
            <span style={{
              fontSize: '0.68rem',
              fontWeight: 700,
              background: dlqDisplayCount === '—' ? 'var(--background)' : dlqPending.length > 0 ? '#FEE2E2' : '#DCFCE7',
              color: dlqDisplayCount === '—' ? 'var(--text-muted)' : dlqPending.length > 0 ? '#991B1B' : '#15803D',
              padding: '0.15rem 0.45rem',
              borderRadius: '4px',
            }}>
              {dlqDisplayCount === '—' ? 'Unavailable' : `${dlqDisplayCount} pending`}
            </span>
          </div>
          <div className="dash-card-body" style={{ padding: 0 }}>
            <div className="dlq-table-wrap">
              <table className="compact-dlq-table">
                <thead>
                  <tr>
                    <th>Error Type</th>
                    <th>Count</th>
                    <th>Last Occurrence</th>
                    <th style={{ textAlign: 'right' }}>Action</th>
                  </tr>
                </thead>
                <tbody>
                  {deadLetters.length === 0 ? (
                    <tr><td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-secondary)' }}>
                      {backendOnline && dataLoaded ? 'No failed events recorded' : 'Unavailable'}
                    </td></tr>
                  ) : deadLetters.slice(0, 4).map((event) => (
                    <tr key={event.id}>
                      <td><div style={{ display: 'flex', alignItems: 'center', gap: '4px' }}><span style={{ width: 6, height: 6, borderRadius: '50%', backgroundColor: event.status === 'succeeded' ? '#16A34A' : '#E5484D' }} /><span style={{ fontWeight: 600 }}>{event.category}</span></div></td>
                      <td>{event.attempts}</td>
                      <td style={{ color: 'var(--text-secondary)' }}>{new Date(event.created_at).toLocaleString()}</td>
                      <td style={{ textAlign: 'right' }}><button type="button" className="btn btn-sm btn-secondary" onClick={() => void retryDeadLetter(event.id)} disabled={event.status === 'succeeded' || retryingDLQ !== null}>{retryingDLQ === event.id ? 'Retrying...' : event.status === 'succeeded' ? 'Recovered' : 'Retry'}</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div style={{ padding: '0.65rem 0.85rem', background: '#FAF9FD', borderTop: '1px solid var(--border)', display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <span style={{ fontSize: '0.68rem', color: 'var(--text-secondary)' }}>
                {backendOnline ? 'Rejected payloads persisted in the backend DLQ' : 'Connect the engine to inspect failed events'}
              </span>
              <div style={{ display: 'flex', gap: '0.4rem' }}>
                <button
                  type="button"
                  className="btn btn-sm btn-secondary"
                  onClick={() => navigate('/dlq')}
                >
                  View All Failed Events
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-primary"
                  onClick={() => void retryAllDeadLetters()}
                  disabled={dlqPending.length === 0 || retryingDLQ !== null}
                >
                  <RotateCcw size={11} />
                  <span>Bulk Recovery</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* ====================================================================
          ROW 4 – THREE BOTTOM PANELS
          Left: Streams (~35%)
          Centre: Materialized Views (~35%)
          Right: Quick Actions (~30%)
          ==================================================================== */}
      <div className="row-bottom-panels">
        {/* LEFT: Streams Card */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <Radio size={15} color="var(--primary)" />
                <span>Streams</span>
              </h3>
              <p className="dash-card-subtitle">Backend stream registry ({streams.length})</p>
            </div>
            <button
              type="button"
              className="clickable-link"
              style={{ fontSize: '0.72rem', background: 'none', border: 'none' }}
              onClick={() => navigate('/streams')}
            >
              View All &rarr;
            </button>
          </div>
          <div className="dash-card-body" style={{ padding: 0 }}>
            <table className="bottom-table">
              <thead>
                <tr>
                  <th>Stream Name</th>
                  <th>Status</th>
                  <th>Events (60s)</th>
                </tr>
              </thead>
              <tbody>
                {streams.length === 0 ? (
                  <tr>
                    <td colSpan={3} style={{ textAlign: 'center', padding: '1.25rem', color: 'var(--text-secondary)' }}>
                      No streams registered.
                    </td>
                  </tr>
                ) : (
                  streams.slice(0, 4).map((s) => {
                    const stats = streamMetrics[s.id];
                    return (
                    <tr key={s.id}>
                      <td>
                        <span
                          className="clickable-link"
                          onClick={() => navigate('/streams')}
                          title="Click to view stream details"
                        >
                          {s.name}
                        </span>
                      </td>
                      <td>
                        <span className={`status-pill ${s.status.toLowerCase() === 'active' ? 'status-pill-active' : 'status-pill-offline'}`}>
                          {s.status.toLowerCase() === 'active' && <span className="status-dot-pulse" />}
                          <span>{s.status}</span>
                        </span>
                      </td>
                      <td style={{ fontFamily: 'var(--font-mono)', fontSize: '0.74rem' }}>
                        {stats ? `${stats.events_last_minute.toLocaleString()} / min` : '—'}
                      </td>
                    </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* CENTRE: Materialized Views Card */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <Layers size={15} color="var(--primary)" />
                <span>Materialized Views</span>
              </h3>
              <p className="dash-card-subtitle">Incremental projections ({views.length})</p>
            </div>
            <button
              type="button"
              className="clickable-link"
              style={{ fontSize: '0.72rem', background: 'none', border: 'none' }}
              onClick={() => navigate('/views')}
            >
              View All &rarr;
            </button>
          </div>
          <div className="dash-card-body" style={{ padding: 0 }}>
            <table className="bottom-table">
              <thead>
                <tr>
                  <th>View Name</th>
                  <th>Status</th>
                  <th>Last Updated</th>
                  <th>Records</th>
                </tr>
              </thead>
              <tbody>
                {views.length === 0 ? (
                  <tr>
                    <td colSpan={4} style={{ textAlign: 'center', padding: '1.25rem', color: 'var(--text-secondary)' }}>
                      No views configured.
                    </td>
                  </tr>
                ) : (
                  views.slice(0, 4).map((v) => {
                    const rowCount = viewDataMap[v.id]?.total_rows;
                    return (
                      <tr key={v.id}>
                        <td>
                          <span
                            className="clickable-link"
                            onClick={() => setInspectView(v)}
                            title="Click to inspect computed rows"
                          >
                            {v.name}
                          </span>
                        </td>
                        <td>
                          <span className={`status-pill ${v.status.toLowerCase() === 'active' ? 'status-pill-active' : 'status-pill-offline'}`}>
                            {v.status.toLowerCase() === 'active' && <span className="status-dot-pulse" />}
                            <span>{v.status}</span>
                          </span>
                        </td>
                        <td style={{ color: 'var(--text-secondary)', fontSize: '0.72rem' }}>
                          {new Date(v.updated_at).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}
                        </td>
                        <td style={{ fontFamily: 'var(--font-mono)', fontWeight: 700, color: 'var(--primary)', fontSize: '0.76rem' }}>
                          {viewDataErrors[v.id] ? 'Unavailable' : rowCount === undefined ? '—' : rowCount.toLocaleString()}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* RIGHT: Quick Actions (Four-Button Grid) */}
        <div className="dash-card">
          <div className="dash-card-header">
            <div>
              <h3>
                <Zap size={15} color="var(--primary)" />
                <span>Quick Actions</span>
              </h3>
              <p className="dash-card-subtitle">Common streaming operations</p>
            </div>
          </div>
          <div className="dash-card-body" style={{ padding: '0.65rem' }}>
            <div className="quick-action-four-grid">
              {/* 1. New Continuous SQL */}
              <div
                className="quick-action-tile"
                onClick={() => navigate('/sql-workbench')}
              >
                <div className="quick-action-tile-icon">
                  <Terminal size={14} />
                </div>
                <span className="quick-action-tile-label">New Continuous SQL</span>
              </div>

              {/* 2. Create Stream */}
              <div
                className="quick-action-tile"
                onClick={() => navigate('/streams')}
              >
                <div className="quick-action-tile-icon">
                  <Plus size={14} />
                </div>
                <span className="quick-action-tile-label">Create Stream</span>
              </div>

              {/* 3. Create Materialized View */}
              <div
                className="quick-action-tile"
                onClick={() => navigate('/views')}
              >
                <div className="quick-action-tile-icon">
                  <Layers size={14} />
                </div>
                <span className="quick-action-tile-label">Create Materialized View</span>
              </div>

              {/* 4. Recover from DLQ */}
              <div
                className="quick-action-tile"
                onClick={() => navigate('/dlq')}
              >
                <div className="quick-action-tile-icon" style={{ color: '#F59E0B' }}>
                  <RotateCcw size={14} />
                </div>
                <span className="quick-action-tile-label">Recover from DLQ</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Inspect View Modal */}
      {inspectView && (
        <Modal
          isOpen={true}
          onClose={() => setInspectView(null)}
          title={`Materialized View State — ${inspectView.name}`}
          maxWidth="700px"
          footer={
            <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%', alignItems: 'center' }}>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => {
                  navigate('/sql-workbench');
                  setInspectView(null);
                }}
              >
                Query in SQL Workbench &rarr;
              </button>
              <button
                type="button"
                className="btn btn-sm btn-primary"
                onClick={() => setInspectView(null)}
              >
                Done
              </button>
            </div>
          }
        >
          {(() => {
            const viewData = viewDataMap[inspectView.id];
            const dataError = viewDataErrors[inspectView.id];
            const rows = viewData?.rows || [];
            return (
              <div>
                {dataError && (
                  <div className="callout callout-warning">
                    <AlertTriangle size={16} />
                    <div>{dataError}</div>
                  </div>
                )}
                <div style={{ display: 'flex', gap: '1rem', padding: '0.65rem 0.85rem', background: 'var(--background)', borderRadius: '6px', marginBottom: '0.85rem', fontSize: '0.78rem' }}>
                  <div>Group Key: <strong style={{ color: 'var(--primary)' }}>{inspectView.group_by || '(global)'}</strong></div>
                  <div>Accumulated Rows: <strong>{viewData ? viewData.total_rows : '—'}</strong></div>
                  <div>Events Processed: <strong style={{ color: '#16A34A' }}>{(inspectView.events_processed || 0).toLocaleString()}</strong></div>
                </div>

                {!dataError && !viewData ? (
                  <p style={{ textAlign: 'center', padding: '1.5rem', color: 'var(--text-secondary)', fontSize: '0.8rem' }}>
                    View data is not available yet.
                  </p>
                ) : !dataError && rows.length === 0 ? (
                  <p style={{ textAlign: 'center', padding: '1.5rem', color: 'var(--text-secondary)', fontSize: '0.8rem' }}>
                    No calculated rows available yet. Ingest events into the stream to accumulate live metrics.
                  </p>
                ) : (
                  <div style={{ maxHeight: '250px', overflowY: 'auto' }}>
                    <table className="compact-dlq-table">
                      <thead>
                        <tr>
                          {Object.keys(rows[0]).map((col) => (
                            <th key={col}>{col}</th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((r, ri) => (
                          <tr key={ri}>
                            {Object.values(r).map((val, ci) => (
                              <td key={ci}>
                                {typeof val === 'number' ? <strong>{val.toLocaleString()}</strong> : String(val ?? '')}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            );
          })()}
        </Modal>
      )}
    </div>
  );
};
