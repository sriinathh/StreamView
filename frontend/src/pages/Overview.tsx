import React, { useEffect, useState, useCallback } from 'react';
import { Link } from 'react-router-dom';
import {
  Server,
  Radio,
  Layers,
  Activity,
  Zap,
  Clock,
  ArrowRight,
  Plus,
  AlertTriangle,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { Stream, View } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { MetricCard } from '../components/common/MetricCard';
import { StatusBadge } from '../components/common/StatusBadge';
import { EmptyState } from '../components/common/EmptyState';

export const Overview: React.FC = () => {
  const { state: engineState, refreshStatus } = useEngine();
  const [streams, setStreams] = useState<Stream[]>([]);
  const [views, setViews] = useState<View[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [fetchError, setFetchError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setFetchError(null);
    try {
      const [streamsRes, viewsRes] = await Promise.all([
        StreamViewAPI.getStreams(),
        StreamViewAPI.getViews(),
      ]);
      setStreams(streamsRes);
      setViews(viewsRes);
    } catch (err) {
      setFetchError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const totalEventsProcessed = views.reduce((acc, v) => acc + (v.events_processed || 0), 0);

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>System Overview</h1>
          <p>Real-time event processing engine state, active pipelines, and materialized projections</p>
        </div>
        <div className="page-actions">
          <Link to="/streams" className="btn btn-primary">
            <Plus size={16} />
            <span>New Stream</span>
          </Link>
          <Link to="/views" className="btn btn-secondary">
            <Layers size={16} />
            <span>New View</span>
          </Link>
        </div>
      </div>

      {!engineState.isConnected && (
        <div className="callout callout-warning">
          <AlertTriangle size={18} />
          <div>
            <strong>Backend Connection Offline:</strong> {engineState.error || 'Unable to connect to the StreamView Go server.'}{' '}
            Make sure your backend is running on port 8080 or configure the URL in{' '}
            <Link to="/settings" style={{ textDecoration: 'underline', fontWeight: 600 }}>
              Settings
            </Link>.
          </div>
        </div>
      )}

      {fetchError && engineState.isConnected && (
        <div className="callout callout-warning">
          <AlertTriangle size={18} />
          <div>{fetchError}</div>
        </div>
      )}

      {/* Metrics Row */}
      <div className="metrics-grid">
        <MetricCard
          label="Engine Status"
          value={
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <StatusBadge
                status={engineState.isConnected ? 'ok' : 'offline'}
                label={engineState.isConnected ? 'Operational' : 'Offline'}
              />
            </div>
          }
          subtext={
            engineState.statusData?.uptime
              ? `Uptime: ${engineState.statusData.uptime}`
              : 'Service status check'
          }
          icon={<Server size={18} />}
        />

        <MetricCard
          label="Registered Streams"
          value={loading ? '...' : streams.length}
          subtext="Active ingestion targets"
          icon={<Radio size={18} />}
        />

        <MetricCard
          label="Materialized Views"
          value={loading ? '...' : views.length}
          subtext="Real-time aggregations"
          icon={<Layers size={18} />}
        />

        <MetricCard
          label="Events Processed"
          value={loading ? '...' : totalEventsProcessed.toLocaleString()}
          subtext="Total materialized events"
          icon={<Zap size={18} />}
        />

        <MetricCard
          label="Throughput (eps)"
          value="Pending"
          subtext="Real-time event rate"
          icon={<Activity size={18} />}
          badgeNotice="Engine metric pending"
        />

        <MetricCard
          label="Processing Latency"
          value="Pending"
          subtext="Pipeline ingestion delay"
          icon={<Clock size={18} />}
          badgeNotice="Telemetry exporter pending"
        />
      </div>

      {/* Overview Content Grid */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(420px, 1fr))', gap: '1.5rem', marginBottom: '1.5rem' }}>
        
        {/* Active Streams Table */}
        <div className="card">
          <div className="card-header">
            <h3>Registered Streams</h3>
            <Link to="/streams" style={{ fontSize: '0.8rem', color: 'var(--primary)', display: 'flex', alignItems: 'center', gap: '0.25rem' }}>
              <span>View All</span>
              <ArrowRight size={14} />
            </Link>
          </div>
          <div className="table-container">
            {streams.length === 0 ? (
              <EmptyState
                icon={<Radio size={24} />}
                title="No Streams Created"
                description="Create your first event stream to begin ingesting structured data."
                action={
                  <Link to="/streams" className="btn btn-secondary" style={{ fontSize: '0.78rem' }}>
                    <Plus size={14} />
                    <span>Create Stream</span>
                  </Link>
                }
              />
            ) : (
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Stream Name</th>
                    <th>Source</th>
                    <th>Fields</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {streams.slice(0, 5).map((stream) => (
                    <tr key={stream.id}>
                      <td style={{ fontWeight: 600 }}>{stream.name}</td>
                      <td>
                        <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                          {stream.source || 'default-webhook'}
                        </span>
                      </td>
                      <td>{stream.fields?.length || 0} fields</td>
                      <td>
                        <StatusBadge status={stream.status} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>

        {/* Active Views Table */}
        <div className="card">
          <div className="card-header">
            <h3>Materialized Views</h3>
            <Link to="/views" style={{ fontSize: '0.8rem', color: 'var(--primary)', display: 'flex', alignItems: 'center', gap: '0.25rem' }}>
              <span>View All</span>
              <ArrowRight size={14} />
            </Link>
          </div>
          <div className="table-container">
            {views.length === 0 ? (
              <EmptyState
                icon={<Layers size={24} />}
                title="No Materialized Views"
                description="Define streaming continuous views that automatically aggregate incoming stream events."
                action={
                  <Link to="/views" className="btn btn-secondary" style={{ fontSize: '0.78rem' }}>
                    <Plus size={14} />
                    <span>Create View</span>
                  </Link>
                }
              />
            ) : (
              <table className="data-table">
                <thead>
                  <tr>
                    <th>View Name</th>
                    <th>Group By</th>
                    <th>Aggregates</th>
                    <th>Events</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {views.slice(0, 5).map((view) => (
                    <tr key={view.id}>
                      <td style={{ fontWeight: 600 }}>{view.name}</td>
                      <td>
                        <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.78rem' }}>
                          {view.group_by || '(Global)'}
                        </span>
                      </td>
                      <td>{view.aggregates?.length || 0} calculated</td>
                      <td style={{ fontFamily: 'var(--font-mono)' }}>{view.events_processed}</td>
                      <td>
                        <StatusBadge status={view.status} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>

      </div>

      {/* Backend Engine Diagnostics Card */}
      <div className="card">
        <div className="card-header">
          <h3>Engine Diagnostics &amp; Telemetry Status</h3>
          <button
            type="button"
            className="btn btn-secondary"
            style={{ fontSize: '0.75rem', padding: '0.25rem 0.6rem' }}
            onClick={() => {
              refreshStatus();
              loadData();
            }}
          >
            Run Diagnostic Refresh
          </button>
        </div>
        <div className="card-body">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: '1rem' }}>
            <div style={{ padding: '0.75rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
              <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>SERVICE NAME</div>
              <div style={{ fontWeight: 600, marginTop: '0.2rem' }}>
                {engineState.statusData?.service || 'streamview'}
              </div>
            </div>
            <div style={{ padding: '0.75rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
              <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>ENGINE VERSION</div>
              <div style={{ fontWeight: 600, marginTop: '0.2rem' }}>
                {engineState.statusData?.version || '0.1.0'}
              </div>
            </div>
            <div style={{ padding: '0.75rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
              <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>UPTIME</div>
              <div style={{ fontWeight: 600, marginTop: '0.2rem', fontFamily: 'var(--font-mono)' }}>
                {engineState.statusData?.uptime || 'N/A'}
              </div>
            </div>
            <div style={{ padding: '0.75rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
              <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>QUERY ENGINE STATE</div>
              <div style={{ fontWeight: 600, marginTop: '0.2rem', color: 'var(--warning)', display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
                <span>Materialized Views Active (Ad-hoc SQL Pending)</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
