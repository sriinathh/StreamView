import React, { useState, useEffect, useCallback } from 'react';
import {
  Sparkles,
  AlertTriangle,
  Zap,
  CheckCircle2,
  Lightbulb,
  ArrowRight,
  RefreshCw,
  Sliders,
  Terminal,
  Activity,
  Database,
  Radio,
  Gauge,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { Stream, View, StreamInsight } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { MetricCard } from '../components/common/MetricCard';

export const StreamInsights: React.FC = () => {
  const { state: engineState } = useEngine();
  const [streams, setStreams] = useState<Stream[]>([]);
  const [views, setViews] = useState<View[]>([]);
  const [activeFilter, setActiveFilter] = useState<'all' | 'anomaly' | 'optimization' | 'sql'>('all');
  const [refreshing, setRefreshing] = useState(false);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);
  const [insights, setInsights] = useState<StreamInsight[]>([]);
  const [error, setError] = useState('');

  const loadData = useCallback(async () => {
    setRefreshing(true);
    try {
      const [streamsRes, viewsRes, insightRes] = await Promise.all([
        StreamViewAPI.getStreams(),
        StreamViewAPI.getViews(),
        StreamViewAPI.getInsights(),
      ]);
      setStreams(streamsRes);
      setViews(viewsRes);
      setInsights(insightRes);
      setError('');
      setLastUpdated(new Date());
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
    const refreshTimer = window.setInterval(() => void loadData(), 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadData]);

  const filteredInsights = insights.filter((i) => {
    if (activeFilter === 'all') return true;
    return i.category === activeFilter;
  });

  const severityStyles = {
    high: { bg: 'var(--danger-bg)', text: 'var(--danger)', border: 'var(--danger-border)' },
    medium: { bg: 'var(--warning-bg)', text: 'var(--warning)', border: 'var(--warning-border)' },
    low: { bg: 'var(--info-bg)', text: 'var(--info)', border: 'var(--info-border)' },
    info: { bg: 'var(--primary-subtle)', text: 'var(--primary)', border: 'var(--primary-border)' },
  };
  const anomalyCount = insights.filter((i) => i.category === 'anomaly').length;
  const optimizationCount = insights.filter((i) => i.category === 'optimization').length;
  const sqlCount = insights.filter((i) => i.category === 'sql').length;
  const posture = engineState.isConnected
    ? anomalyCount === 0 ? 'Connected' : 'Review'
    : 'Offline';

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Stream Insights</h1>
          <p>
            Backend-generated diagnostics based on live stream schemas, materialized views, and processing state.
          </p>
        </div>
        <div className="page-actions">
          <button type="button" className="btn btn-primary" onClick={loadData} disabled={refreshing}>
            <RefreshCw size={14} className={refreshing ? 'icon-spin' : undefined} />
            <span>{refreshing ? 'Refreshing...' : 'Refresh Diagnostics'}</span>
          </button>
        </div>
      </div>
      {error && <div className="advanced-error" role="alert">{error}</div>}

      <section className="insights-hero">
        <div className="insights-hero-main">
          <div className="insights-orb"><Sparkles size={25} /></div>
          <div>
            <div className="insights-eyebrow">BACKEND DIAGNOSTICS</div>
            <h2>{engineState.isConnected ? 'Your streaming estate is under active watch.' : 'Connect the engine to unlock live analysis.'}</h2>
            <p>
              {insights.length > 0
                ? `${insights.length} advisory signal${insights.length === 1 ? '' : 's'} computed from ${streams.length} stream${streams.length === 1 ? '' : 's'} and ${views.length} materialized view${views.length === 1 ? '' : 's'}.`
                : 'No advisory signals are available yet. Start the engine or register streams and views to begin.'}
            </p>
          </div>
        </div>
        <div className={`insights-engine-state ${engineState.isConnected ? 'online' : 'offline'}`}>
          <span className="insights-state-dot" />
          <div>
            <strong>{engineState.isConnected ? 'Live analysis' : 'Analysis paused'}</strong>
            <span>{lastUpdated ? `Checked ${lastUpdated.toLocaleTimeString()}` : 'Waiting for first check'}</span>
          </div>
        </div>
      </section>

      <div className="insights-telemetry-strip">
        <div className="insights-telemetry-item"><Radio size={16} /><span><b>{streams.length}</b> streams observed</span></div>
        <div className="insights-telemetry-item"><Database size={16} /><span><b>{views.length}</b> views evaluated</span></div>
        <div className="insights-telemetry-item"><Activity size={16} /><span><b>{anomalyCount}</b> anomalies detected</span></div>
        <div className="insights-telemetry-item"><Gauge size={16} /><span><b>{posture}</b> backend posture</span></div>
      </div>

      {/* Advisory Disclaimer Notice */}
      <div
        className="card"
        style={{
          marginBottom: '1.5rem',
          borderLeft: '4px solid var(--primary)',
          background: 'linear-gradient(135deg, rgba(124, 58, 237, 0.04) 0%, rgba(99, 102, 241, 0.04) 100%)',
        }}
      >
        <div className="card-body" style={{ padding: '1.15rem 1.4rem' }}>
          <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.85rem' }}>
            <div
              style={{
                width: '34px',
                height: '34px',
                borderRadius: 'var(--radius-sm)',
                background: 'var(--primary-gradient)',
                color: '#ffffff',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                flexShrink: 0,
              }}
            >
              <Sparkles size={18} />
            </div>
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
                <strong style={{ fontSize: '0.9rem', color: 'var(--text-main)' }}>
                  Backend Rule-Based Diagnostics
                </strong>
                <span className="ai-advisory-pill">{engineState.isConnected ? 'Live backend data' : 'Waiting for backend'}</span>
              </div>
              <p style={{ fontSize: '0.82rem', color: 'var(--text-muted)', marginTop: '0.25rem', lineHeight: 1.5 }}>
                These diagnostics are derived by the backend from registered stream schemas and materialized-view state; they are not generated by an AI provider.
              </p>
            </div>
          </div>
        </div>
      </div>

      {/* KPI Cards */}
      <div className="metrics-grid">
        <MetricCard
          label="Active Insights"
          value={insights.length}
          subtext="Returned by the backend insights API"
          icon={<Lightbulb size={20} />}
          color="purple"
        />
        <MetricCard
          label="Anomaly Alerts"
          value={anomalyCount}
          subtext="Stream and view-state checks"
          icon={<AlertTriangle size={20} />}
          color="amber"
        />
        <MetricCard
          label="SQL Optimizations"
          value={sqlCount}
          subtext="Backend SQL diagnostics"
          icon={<Terminal size={20} />}
          color="blue"
        />
        <MetricCard
          label="Backend Posture"
          value={posture}
          subtext={engineState.isConnected ? `${optimizationCount} optimization suggestions` : 'Backend connection required'}
          icon={<Zap size={20} />}
          color="green"
        />
      </div>

      {/* Filter Pills */}
      <div className="search-filter-bar">
        <div className="filter-pills">
          <button
            type="button"
            className={`filter-pill ${activeFilter === 'all' ? 'active' : ''}`}
            onClick={() => setActiveFilter('all')}
          >
            All Insights ({insights.length})
          </button>
          <button
            type="button"
            className={`filter-pill ${activeFilter === 'anomaly' ? 'active' : ''}`}
            onClick={() => setActiveFilter('anomaly')}
          >
            Anomalies ({insights.filter((i) => i.category === 'anomaly').length})
          </button>
          <button
            type="button"
            className={`filter-pill ${activeFilter === 'optimization' ? 'active' : ''}`}
            onClick={() => setActiveFilter('optimization')}
          >
            State Optimizations ({insights.filter((i) => i.category === 'optimization').length})
          </button>
          <button
            type="button"
            className={`filter-pill ${activeFilter === 'sql' ? 'active' : ''}`}
            onClick={() => setActiveFilter('sql')}
          >
            SQL Suggestions ({insights.filter((i) => i.category === 'sql').length})
          </button>
        </div>
      </div>

      {/* Insights List */}
      <div className="ai-insights-container">
        {filteredInsights.length === 0 ? (
          <div className="insight-empty-state">
            <div className="insight-empty-icon"><CheckCircle2 size={22} /></div>
            <div>
              <strong>{engineState.isConnected ? 'No signals in this view' : 'No live signals yet'}</strong>
              <p>{engineState.isConnected ? 'This filter is clear. StreamView will continue monitoring on the next refresh.' : 'Start the backend and refresh diagnostics to populate actionable insights.'}</p>
            </div>
          </div>
        ) : filteredInsights.map((insight) => {
          const style = severityStyles[insight.severity];
          return (
            <div key={insight.id} className="card" style={{ padding: '1.25rem' }}>
              <div style={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: '1rem', flexWrap: 'wrap' }}>
                <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.85rem' }}>
                  <div
                    style={{
                      width: '36px',
                      height: '36px',
                      borderRadius: 'var(--radius-sm)',
                      background: style.bg,
                      color: style.text,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      flexShrink: 0,
                    }}
                  >
                    {insight.category === 'anomaly' && <AlertTriangle size={18} />}
                    {insight.category === 'optimization' && <Sliders size={18} />}
                    {insight.category === 'sql' && <Terminal size={18} />}
                    {insight.category === 'health' && <CheckCircle2 size={18} />}
                  </div>

                  <div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                      <strong style={{ fontSize: '0.95rem', color: 'var(--text-main)' }}>
                        {insight.title}
                      </strong>
                      <span
                        style={{
                          fontSize: '0.65rem',
                          fontWeight: 700,
                          textTransform: 'uppercase',
                          padding: '0.15rem 0.45rem',
                          borderRadius: 'var(--radius-full)',
                          background: style.bg,
                          color: style.text,
                          border: `1px solid ${style.border}`,
                        }}
                      >
                        {insight.severity} priority
                      </span>
                      <span
                        style={{
                          fontSize: '0.68rem',
                          color: 'var(--text-muted)',
                          fontFamily: 'var(--font-mono)',
                          background: 'var(--bg-subtle)',
                          padding: '0.1rem 0.45rem',
                          borderRadius: 'var(--radius-xs)',
                          border: '1px solid var(--border-color)',
                        }}
                      >
                        {insight.metricTarget}
                      </span>
                    </div>

                    <p style={{ fontSize: '0.84rem', color: 'var(--text-secondary)', marginTop: '0.35rem', lineHeight: 1.5 }}>
                      {insight.description}
                    </p>
                  </div>
                </div>

                <Link to={insight.actionRoute} className="btn btn-sm btn-primary" style={{ alignSelf: 'flex-start' }}>
                  <span>{insight.suggestedAction}</span>
                  <ArrowRight size={13} />
                </Link>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};
