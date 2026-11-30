import React, { useEffect, useState, useCallback, useMemo } from 'react';
import {
  Plus,
  Trash2,
  Send,
  RefreshCw,
  AlertCircle,
  CheckCircle2,
  Search,
  Copy,
  Check,
  Eye,
  Radio,
  Activity,
  Clock,
  AlertTriangle,
  Database,
} from 'lucide-react';
import { useEngine } from '../context/EngineContext';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { Stream, StreamField, StreamEvent, StreamEventStats, CreateStreamRequest } from '../types/api';
import { StatusBadge } from '../components/common/StatusBadge';
import { EmptyState } from '../components/common/EmptyState';
import { Modal } from '../components/common/Modal';
import { ExportActions } from '../components/common/ExportActions';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';

export const Streams: React.FC = () => {
  const { state: engineState } = useEngine();
  const [streams, setStreams] = useState<Stream[]>([]);
  const [streamMetrics, setStreamMetrics] = useState<Record<string, StreamEventStats | null>>({});
  const [streamMetricErrors, setStreamMetricErrors] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'paused'>('all');
  const [copiedId, setCopiedId] = useState<string | null>(null);

  // In-app Toast notifications
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    const id = Math.random().toString(36).substring(2, 9);
    setToasts((prev) => [...prev, { id, type, title, message }]);
  };
  const dismissToast = (id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  };

  // Create Stream Modal
  const [isCreateOpen, setIsCreateOpen] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createDesc, setCreateDesc] = useState('');
  const [createSource, setCreateSource] = useState('http-webhook');
  const [createSchemaName, setCreateSchemaName] = useState('');
  const [createFields, setCreateFields] = useState<StreamField[]>([
    { name: 'user_id', type: 'string', required: true },
    { name: 'amount', type: 'float', required: true },
    { name: 'country', type: 'string', required: false },
  ]);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  // Ingest Event Modal
  const [ingestStream, setIngestStream] = useState<Stream | null>(null);
  const [payloadText, setPayloadText] = useState('{}');
  const [ingesting, setIngesting] = useState(false);
  const [ingestResponse, setIngestResponse] = useState<any | null>(null);
  const [jsonValidationError, setJsonValidationError] = useState<string | null>(null);

  // Stream Details / Inspector Modal
  const [detailStream, setDetailStream] = useState<Stream | null>(null);
  const [streamEvents, setStreamEvents] = useState<StreamEvent[]>([]);
  const [loadingEvents, setLoadingEvents] = useState(false);
  const [streamEventsError, setStreamEventsError] = useState<string | null>(null);

  // Delete Confirmation Modal
  const [deleteStreamId, setDeleteStreamId] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadStreams = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await StreamViewAPI.getStreams();
      setStreams(data);
      const metricEntries = await Promise.all(
        data.map(async (stream) => {
          try {
            return { id: stream.id, stats: await StreamViewAPI.getStreamEventStats(stream.id), error: null };
          } catch (err) {
            return { id: stream.id, stats: null, error: parseApiError(err) };
          }
        })
      );
      setStreamMetrics(Object.fromEntries(metricEntries.map(({ id, stats }) => [id, stats ?? null])));
      setStreamMetricErrors(Object.fromEntries(
        metricEntries.flatMap(({ id, error }) => error ? [[id, error]] : [])
      ));
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadStreams();
    const refreshTimer = window.setInterval(loadStreams, 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadStreams]);

  const handleCopyId = (id: string) => {
    navigator.clipboard.writeText(id);
    setCopiedId(id);
    addToast('info', 'ID Copied', `Copied ${id} to clipboard`);
    setTimeout(() => setCopiedId(null), 2000);
  };

  // Filtered Streams
  const filteredStreams = useMemo(() => {
    return streams.filter((s) => {
      const matchesSearch =
        s.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
        s.id.toLowerCase().includes(searchQuery.toLowerCase()) ||
        (s.description || '').toLowerCase().includes(searchQuery.toLowerCase());
      const matchesStatus =
        statusFilter === 'all' || s.status.toLowerCase() === statusFilter.toLowerCase();
      return matchesSearch && matchesStatus;
    });
  }, [streams, searchQuery, statusFilter]);

  // Field Management in Create Modal
  const handleAddField = () => {
    setCreateFields((prev) => [...prev, { name: '', type: 'string', required: false }]);
  };

  const handleRemoveField = (index: number) => {
    setCreateFields((prev) => prev.filter((_, i) => i !== index));
  };

  const handleFieldChange = (index: number, key: keyof StreamField, value: any) => {
    setCreateFields((prev) => {
      const copy = [...prev];
      copy[index] = { ...copy[index], [key]: value };
      return copy;
    });
  };

  const handleCreateStream = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!createName.trim()) {
      setCreateError('Stream name is required.');
      return;
    }
    setCreating(true);
    setCreateError(null);
    try {
      const req: CreateStreamRequest = {
        name: createName.trim(),
        description: createDesc.trim() || undefined,
        source: createSource.trim() || 'http-webhook',
        fields: createFields.filter((f) => f.name.trim() !== ''),
        metadata: createSchemaName.trim() ? { schema_name: createSchemaName.trim() } : undefined,
      };
      await StreamViewAPI.createStream(req);
      setIsCreateOpen(false);
      setCreateName('');
      setCreateDesc('');
      setCreateSchemaName('');
      addToast('success', 'Stream Created', `Stream '${req.name}' registered successfully.`);
      await loadStreams();
    } catch (err) {
      setCreateError(parseApiError(err));
    } finally {
      setCreating(false);
    }
  };

  // Open Ingestion Dialog with Auto-generated Schema Sample
  const handleOpenIngest = (stream: Stream) => {
    setIngestStream(stream);
    setIngestResponse(null);
    setJsonValidationError(null);

    // Build sample payload from fields
    const sample: Record<string, any> = {};
    if (stream.fields && stream.fields.length > 0) {
      stream.fields.forEach((f) => {
        switch (f.type) {
          case 'string':
            sample[f.name] = `${f.name}_val`;
            break;
          case 'int':
            sample[f.name] = 100;
            break;
          case 'float':
            sample[f.name] = 49.99;
            break;
          case 'bool':
            sample[f.name] = true;
            break;
          case 'timestamp':
            sample[f.name] = new Date().toISOString();
            break;
          default:
            sample[f.name] = 'example';
        }
      });
    } else {
      sample['sample_key'] = 'sample_value';
    }

    setPayloadText(JSON.stringify(sample, null, 2));
  };

  const handleSendEvent = async () => {
    if (!ingestStream) return;
    setJsonValidationError(null);
    setIngestResponse(null);

    let parsedPayload: Record<string, any>;
    try {
      parsedPayload = JSON.parse(payloadText);
    } catch (err: any) {
      setJsonValidationError(`Invalid JSON syntax: ${err.message}`);
      return;
    }

    setIngesting(true);
    try {
      const res = await StreamViewAPI.ingestEvent(ingestStream.id, { payload: parsedPayload });
      setIngestResponse(res);
      addToast('success', 'Event Ingested', `Event ${res.event_id} committed to stream.`);
      await loadStreams();
    } catch (err) {
      setJsonValidationError(parseApiError(err));
    } finally {
      setIngesting(false);
    }
  };

  // Inspect Stream & Load History
  const handleInspectStream = async (stream: Stream) => {
    setDetailStream(stream);
    setLoadingEvents(true);
    setStreamEventsError(null);
    try {
      const evts = await StreamViewAPI.getStreamEvents(stream.id);
      setStreamEvents(evts);
    } catch (err) {
      setStreamEvents([]);
      setStreamEventsError(parseApiError(err));
    } finally {
      setLoadingEvents(false);
    }
  };

  // Delete Stream
  const confirmDeleteStream = async () => {
    if (!deleteStreamId) return;
    setDeleting(true);
    try {
      await StreamViewAPI.deleteStream(deleteStreamId);
      addToast('success', 'Stream Deleted', 'Stream and related projections were removed.');
      setDeleteStreamId(null);
      await loadStreams();
    } catch (err) {
      addToast('error', 'Delete Failed', parseApiError(err));
    } finally {
      setDeleting(false);
    }
  };

  const [reportDate] = useState(() => new Date().toLocaleString());
  const [dateSlug] = useState(() => new Date().toISOString().slice(0, 10));
  const metricsResolved = streams.every((stream) => Object.prototype.hasOwnProperty.call(streamMetrics, stream.id));
  const totalTrackedEvents = metricsResolved
    ? streams.reduce((total, stream) => total + (streamMetrics[stream.id]?.event_count ?? 0), 0)
    : null;
  const activeStreamCount = streams.filter((stream) => stream.status.toLowerCase() === 'active').length;
  const liveRate = metricsResolved
    ? streams.reduce((total, stream) => total + (streamMetrics[stream.id]?.events_last_minute ?? 0), 0)
    : null;
  const maxLiveRate = Math.max(...streams.map((stream) => streamMetrics[stream.id]?.events_last_minute ?? 0), 1);
  const totalSchemaFields = streams.reduce((total, stream) => total + (stream.fields?.length || 0), 0);

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={dismissToast} />

      {/* Printable Report Header */}
      <div className="print-header">
        <h1 style={{ fontSize: '1.5rem', fontWeight: 700 }}>StreamView — Event Stream Registry</h1>
        <p style={{ color: '#4b5563', fontSize: '0.85rem' }}>
          Generated: {reportDate} &bull; Total Streams: {streams.length}
        </p>
      </div>

      <div className="page-header">
        <div className="page-header-info">
          <h1>Stream Catalog</h1>
          <p>Manage, monitor, and inspect your event streams.</p>
        </div>
        <div className="page-actions no-print">
          <ExportActions
            filename={`streamview-streams-${dateSlug}`}
            data={streams.map((s) => ({
              id: s.id,
              name: s.name,
              description: s.description || '',
              source: s.source || '',
              status: s.status,
              fields_count: s.fields?.length || 0,
              created_at: s.created_at,
            }))}
          />
          <button
            type="button"
            className="btn btn-secondary"
            onClick={loadStreams}
            disabled={loading}
            title="Refresh Streams"
          >
            <RefreshCw size={15} style={{ animation: loading ? 'spin 1s linear infinite' : 'none' }} />
            <span>Refresh</span>
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => setIsCreateOpen(true)}
          >
            <Plus size={16} />
            <span>Create Stream</span>
          </button>
        </div>
      </div>

      {error && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>{error}</div>
        </div>
      )}
      {Object.keys(streamMetricErrors).length > 0 && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>
            Event metrics could not be loaded for {Object.keys(streamMetricErrors).length} stream(s):{' '}
            {Object.entries(streamMetricErrors).map(([id, message]) => `${id} (${message})`).join('; ')}
          </div>
        </div>
      )}

      {/* KPI Cards Row */}
      <div className="kpi-row no-print" style={{ marginBottom: '1.25rem' }}>
        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Total Streams</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: 'var(--primary-light)', color: 'var(--primary)' }}>
              <Radio size={16} />
            </div>
          </div>
          <div className="kpi-value">{streams.length}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Registered</span>
            <span>All event topics</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Running Streams</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#DCFCE7', color: 'var(--success)' }}>
              <CheckCircle2 size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {streams.filter((s) => s.status.toLowerCase() === 'active').length}
          </div>
          <div className="kpi-footer">
            <span className={`kpi-badge ${engineState.latencyMs !== null ? 'kpi-badge-success' : 'kpi-badge-neutral'}`}>
              {engineState.latencyMs !== null ? `${engineState.latencyMs}ms` : 'Unavailable'}
            </span>
            <span>REST check latency</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Inactive Streams</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#FEF3C7', color: 'var(--warning)' }}>
              <Clock size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {streams.filter((s) => s.status.toLowerCase() !== 'active').length}
          </div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-neutral">Paused / Idle</span>
            <span>Non-active status</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Total Events</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#E0E7FF', color: 'var(--secondary)' }}>
              <Activity size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {totalTrackedEvents === null ? '—' : totalTrackedEvents.toLocaleString()}
          </div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Committed</span>
            <span>Persisted events</span>
          </div>
        </div>

        <div className="kpi-card">
          <div className="kpi-card-inner">
            <span className="kpi-title">Throughput</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#FEE2E2', color: 'var(--danger)' }}>
              <AlertTriangle size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {liveRate === null ? '—' : `${liveRate.toLocaleString()} evt/min`}
          </div>
          <div className="kpi-footer">
            <span className={`kpi-badge ${liveRate !== null ? 'kpi-badge-success' : 'kpi-badge-neutral'}`}>
              {liveRate !== null ? 'Measured' : 'Unavailable'}
            </span>
            <span>{activeStreamCount} active topics</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setIsCreateOpen(true)} role="button" tabIndex={0} title="Register a stream with a typed schema">
          <div className="kpi-card-inner">
            <span className="kpi-title">Schema Fields</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#E0F2FE', color: '#0284C7' }}>
              <Database size={16} />
            </div>
          </div>
          <div className="kpi-value">{totalSchemaFields.toLocaleString()}</div>
          <div className="kpi-footer">
            <span className="kpi-badge" style={{ color: '#0284C7', background: '#E0F2FE' }}>Typed</span>
            <span>Across registered streams</span>
          </div>
        </div>
      </div>

      {/* Search and Filters Bar */}
      <div className="search-filter-bar no-print">
        <div className="search-input-wrap">
          <Search size={16} className="search-input-icon" />
          <input
            type="text"
            className="search-input"
            placeholder="Search streams by name, ID, or description..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
        </div>
        <div className="filter-pills">
          <button
            type="button"
            className={`filter-pill ${statusFilter === 'all' ? 'active' : ''}`}
            onClick={() => setStatusFilter('all')}
          >
            All Streams ({streams.length})
          </button>
          <button
            type="button"
            className={`filter-pill ${statusFilter === 'active' ? 'active' : ''}`}
            onClick={() => setStatusFilter('active')}
          >
            Active
          </button>
          <button
            type="button"
            className={`filter-pill ${statusFilter === 'paused' ? 'active' : ''}`}
            onClick={() => setStatusFilter('paused')}
          >
            Paused
          </button>
        </div>
      </div>

      {/* Streams Table Card */}
      <div className="card">
        <div className="card-header">
          <div>
            <h3>Stream Registry ({filteredStreams.length})</h3>
            <p>Streams and their backend-reported event activity</p>
          </div>
        </div>
        <div className="card-body" style={{ padding: 0 }}>
          {filteredStreams.length === 0 ? (
            <div style={{ padding: '3rem 2rem' }}>
              <EmptyState
                title="No Matching Streams Found"
                description={
                  searchQuery
                    ? 'No stream names or IDs match your search query.'
                    : 'Get started by registering your first high-throughput event stream.'
                }
                actionLabel={searchQuery ? 'Clear Search' : 'Register Stream'}
                onAction={() => (searchQuery ? setSearchQuery('') : setIsCreateOpen(true))}
              />
            </div>
          ) : (
            <div className="table-responsive" style={{ border: 'none' }}>
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Stream Name &amp; ID</th>
                    <th>Status</th>
                    <th>Event Count</th>
                    <th>Live Activity</th>
                    <th>Last Event</th>
                    <th>Created At</th>
                    <th>Last Updated</th>
                    <th className="no-print" style={{ textAlign: 'right' }}>Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredStreams.map((stream) => {
                    const stats = streamMetrics[stream.id];
                    return (
                    <tr key={stream.id}>
                      <td>
                        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.2rem' }}>
                          <span style={{ fontWeight: 600, color: 'var(--text-main)', fontSize: '0.9rem' }}>
                            {stream.name}
                          </span>
                          <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
                            <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.72rem', color: 'var(--text-dim)' }}>
                              {stream.id}
                            </span>
                            <button
                              type="button"
                              className="btn-ghost no-print"
                              style={{ padding: '0.1rem', cursor: 'pointer', border: 'none' }}
                              onClick={() => handleCopyId(stream.id)}
                              title="Copy Stream ID"
                            >
                              {copiedId === stream.id ? <Check size={12} color="var(--success)" /> : <Copy size={12} />}
                            </button>
                          </div>
                          {stream.description && (
                            <span style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>
                              {stream.description}
                            </span>
                          )}
                        </div>
                      </td>
                      <td>
                        <StatusBadge status={stream.status} />
                      </td>
                      <td>
                        <span style={{ fontFamily: 'var(--font-mono)', fontWeight: 600, fontSize: '0.82rem', color: 'var(--text-primary)' }}>
                          {stats ? stats.event_count.toLocaleString() : '—'}
                        </span>
                      </td>
                      <td>
                        <div className="stream-activity-cell">
                          <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.78rem', color: 'var(--primary)', fontWeight: 600 }}>
                            {stats ? `${stats.events_last_minute.toLocaleString()} evt/min` : 'Unavailable'}
                          </span>
                          <span className="stream-activity-track">
                            <span
                              className="stream-activity-fill"
                              style={{ width: `${stats ? Math.max(4, (stats.events_last_minute / maxLiveRate) * 100) : 0}%` }}
                            />
                          </span>
                        </div>
                      </td>
                      <td>
                        <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                          <span style={{ fontSize: '0.78rem', fontWeight: 600, color: 'var(--text-main)' }}>
                            {stats?.last_event_at
                              ? new Date(stats.last_event_at).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
                              : stats ? 'No events yet' : 'Unavailable'}
                          </span>
                        </div>
                      </td>
                      <td>
                        <span style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                          {new Date(stream.created_at).toLocaleDateString()}
                        </span>
                      </td>
                      <td>
                        <span style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                          {new Date(stream.updated_at).toLocaleString([], {
                            month: 'short',
                            day: 'numeric',
                            hour: '2-digit',
                            minute: '2-digit',
                          })}
                        </span>
                      </td>
                      <td className="no-print" style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
                          <button
                            type="button"
                            className="btn btn-sm btn-secondary"
                            onClick={() => handleOpenIngest(stream)}
                            title="Publish real-time events to this stream"
                          >
                            <Send size={13} />
                            <span>Ingest</span>
                          </button>
                          <button
                            type="button"
                            className="btn btn-sm btn-ghost"
                            onClick={() => handleInspectStream(stream)}
                            title="Inspect Schema & Event History"
                          >
                            <Eye size={13} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-sm btn-danger"
                            onClick={() => setDeleteStreamId(stream.id)}
                            title="Delete Stream"
                          >
                            <Trash2 size={13} />
                          </button>
                        </div>
                      </td>
                    </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>

      {/* CREATE STREAM MODAL */}
      <Modal
        isOpen={isCreateOpen}
        onClose={() => setIsCreateOpen(false)}
        title="Register New Event Stream"
        maxWidth="680px"
      >
        <form onSubmit={handleCreateStream}>
          {createError && (
            <div className="callout callout-warning">
              <AlertCircle size={16} />
              <div>{createError}</div>
            </div>
          )}

          <div className="form-group">
            <label className="form-label">
              Stream Identifier Name <span style={{ color: 'var(--danger)' }}>*</span>
            </label>
            <input
              type="text"
              className="form-input"
              placeholder="e.g. orders, user_signups, telemetry_readings"
              value={createName}
              onChange={(e) => setCreateName(e.target.value)}
              required
            />
            <span className="form-hint">Unique alphanumeric name used in SQL FROM clauses and topics.</span>
          </div>

          <div className="form-group">
            <label className="form-label">Description (Optional)</label>
            <input
              type="text"
              className="form-input"
              placeholder="e.g. High-velocity e-commerce payment transactions"
              value={createDesc}
              onChange={(e) => setCreateDesc(e.target.value)}
            />
          </div>

          <div className="form-group">
            <label className="form-label">Source Protocol</label>
            <select
              className="form-select"
              value={createSource}
              onChange={(e) => setCreateSource(e.target.value)}
            >
              <option value="http-webhook">HTTP REST Webhook (/events)</option>
              <option value="kafka-redpanda">Redpanda / Kafka Topic</option>
              <option value="grpc-stream">gRPC Bi-directional Stream</option>
            </select>
          </div>

          <div className="form-group">
            <label className="form-label" htmlFor="create-stream-schema">Registered event schema (optional)</label>
            <input id="create-stream-schema" className="form-input" value={createSchemaName} onChange={(event) => setCreateSchemaName(event.target.value)} placeholder="Schema Registry name" />
            <small style={{ color: 'var(--text-muted)' }}>When set, backend ingestion validates events against the latest registered version and sends invalid events to the DLQ.</small>
          </div>

          <div style={{ marginTop: '1.25rem', marginBottom: '0.75rem', display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <label className="form-label" style={{ margin: 0 }}>
              Schema Fields &amp; Typed Validations ({createFields.length})
            </label>
            <button
              type="button"
              className="btn btn-sm btn-secondary"
              onClick={handleAddField}
            >
              <Plus size={13} />
              <span>Add Field</span>
            </button>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem', maxHeight: '220px', overflowY: 'auto' }}>
            {createFields.map((field, idx) => (
              <div
                key={idx}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '0.5rem',
                  padding: '0.5rem',
                  backgroundColor: 'var(--bg-subtle)',
                  borderRadius: 'var(--radius-md)',
                  border: '1px solid var(--border-color)',
                }}
              >
                <input
                  type="text"
                  className="form-input"
                  style={{ flex: 2, padding: '0.35rem 0.6rem' }}
                  placeholder="Field name (e.g. amount)"
                  value={field.name}
                  onChange={(e) => handleFieldChange(idx, 'name', e.target.value)}
                />
                <select
                  className="form-select"
                  style={{ flex: 1.5, padding: '0.35rem 0.6rem' }}
                  value={field.type}
                  onChange={(e) => handleFieldChange(idx, 'type', e.target.value)}
                >
                  <option value="string">string</option>
                  <option value="int">int</option>
                  <option value="float">float</option>
                  <option value="bool">bool</option>
                  <option value="timestamp">timestamp</option>
                </select>
                <label style={{ display: 'flex', alignItems: 'center', gap: '0.3rem', fontSize: '0.75rem', cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={field.required || false}
                    onChange={(e) => handleFieldChange(idx, 'required', e.target.checked)}
                  />
                  <span>Req</span>
                </label>
                <button
                  type="button"
                  className="btn-icon-only btn-danger"
                  style={{ width: '28px', height: '28px' }}
                  onClick={() => handleRemoveField(idx)}
                  title="Remove field"
                >
                  <Trash2 size={13} />
                </button>
              </div>
            ))}
          </div>

          <div className="modal-footer" style={{ marginTop: '1.5rem', padding: 0, background: 'none' }}>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setIsCreateOpen(false)}
            >
              Cancel
            </button>
            <button
              type="submit"
              className="btn btn-primary"
              disabled={creating}
            >
              {creating ? 'Registering...' : 'Register Stream'}
            </button>
          </div>
        </form>
      </Modal>

      {/* INGEST EVENT MODAL */}
      <Modal
        isOpen={Boolean(ingestStream)}
        onClose={() => setIngestStream(null)}
        title={`Publish Event to Stream: ${ingestStream?.name || ''}`}
        maxWidth="620px"
      >
        <div>
          <p style={{ fontSize: '0.85rem', color: 'var(--text-muted)', marginBottom: '1rem' }}>
            Durable ingestion endpoint: <code style={{ color: 'var(--primary)' }}>POST /api/v1/streams/{ingestStream?.id}/events</code>
          </p>

          {jsonValidationError && (
            <div className="callout callout-warning">
              <AlertCircle size={16} />
              <div>{jsonValidationError}</div>
            </div>
          )}

          {ingestResponse && (
            <div className="callout callout-success">
              <CheckCircle2 size={16} />
              <div>
                <strong>Ingestion Successful!</strong>
                <div style={{ fontSize: '0.75rem', fontFamily: 'var(--font-mono)', marginTop: '0.2rem' }}>
                  Event ID: {ingestResponse.event_id} &bull; Status: {ingestResponse.status}
                </div>
              </div>
            </div>
          )}

          <div className="form-group">
            <label className="form-label">
              JSON Event Data Payload
            </label>
            <textarea
              className="form-textarea"
              rows={8}
              style={{ fontFamily: 'var(--font-mono)', fontSize: '0.85rem', lineHeight: 1.5 }}
              value={payloadText}
              onChange={(e) => setPayloadText(e.target.value)}
              spellCheck={false}
            />
          </div>

          <div className="modal-footer" style={{ padding: 0, background: 'none' }}>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setIngestStream(null)}
            >
              Close
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={handleSendEvent}
              disabled={ingesting}
            >
              <Send size={14} />
              <span>{ingesting ? 'Publishing...' : 'Publish Event'}</span>
            </button>
          </div>
        </div>
      </Modal>

      {/* STREAM DETAILS / INSPECTOR MODAL */}
      <Modal
        isOpen={Boolean(detailStream)}
        onClose={() => setDetailStream(null)}
        title={`Stream Details: ${detailStream?.name || ''}`}
        maxWidth="750px"
      >
        {detailStream && (
          <div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem', marginBottom: '1.25rem' }}>
              <div style={{ padding: '0.85rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase' }}>Stream ID</span>
                <p style={{ fontFamily: 'var(--font-mono)', fontWeight: 600, fontSize: '0.85rem', marginTop: '0.2rem' }}>
                  {detailStream.id}
                </p>
              </div>
              <div style={{ padding: '0.85rem', backgroundColor: 'var(--bg-subtle)', borderRadius: 'var(--radius-md)' }}>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', textTransform: 'uppercase' }}>Created Timestamp</span>
                <p style={{ fontSize: '0.85rem', fontWeight: 600, marginTop: '0.2rem' }}>
                  {new Date(detailStream.created_at).toLocaleString()}
                </p>
              </div>
            </div>

            <h4 style={{ fontSize: '0.9rem', marginBottom: '0.5rem' }}>Schema Definitions</h4>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.4rem', marginBottom: '1.25rem' }}>
              {detailStream.fields?.map((f, i) => (
                <span
                  key={i}
                  style={{
                    padding: '0.35rem 0.65rem',
                    borderRadius: 'var(--radius-sm)',
                    border: '1px solid var(--border-color)',
                    backgroundColor: 'var(--bg-surface)',
                    fontFamily: 'var(--font-mono)',
                    fontSize: '0.8rem',
                  }}
                >
                  {f.name}: <strong>{f.type}</strong> {f.required && <em style={{ color: 'var(--danger)' }}>*</em>}
                </span>
              ))}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
              <h4 style={{ fontSize: '0.9rem', margin: 0 }}>Recent Ingested Events</h4>
              <ExportActions
                filename={`${detailStream.name}-events`}
                data={streamEvents}
              />
            </div>

            {streamEventsError ? (
              <div className="callout callout-warning">
                <AlertCircle size={16} />
                <div>{streamEventsError}</div>
              </div>
            ) : loadingEvents ? (
              <p style={{ fontSize: '0.85rem', color: 'var(--text-muted)' }}>Loading event buffer...</p>
            ) : streamEvents.length === 0 ? (
              <p style={{ fontSize: '0.85rem', color: 'var(--text-dim)' }}>
                No events in buffer yet. Use the Ingest button to publish events.
              </p>
            ) : (
              <div className="table-responsive" style={{ maxHeight: '220px', overflowY: 'auto' }}>
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Event ID</th>
                      <th>Payload Data</th>
                      <th>Ingested At</th>
                    </tr>
                  </thead>
                  <tbody>
                    {streamEvents.map((evt) => (
                      <tr key={evt.id}>
                        <td>
                          <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.75rem' }}>{evt.id}</span>
                        </td>
                        <td>
                          <code style={{ fontSize: '0.75rem' }}>{JSON.stringify(evt.payload)}</code>
                        </td>
                        <td>
                          <span style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>
                            {new Date(evt.ingested_at).toLocaleTimeString()}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
      </Modal>

      {/* DELETE CONFIRMATION MODAL */}
      <Modal
        isOpen={Boolean(deleteStreamId)}
        onClose={() => setDeleteStreamId(null)}
        title="Confirm Stream Deletion"
        maxWidth="460px"
      >
        <div>
          <p style={{ fontSize: '0.88rem', color: 'var(--text-secondary)', lineHeight: 1.5, marginBottom: '1.25rem' }}>
            Are you sure you want to delete stream <code style={{ color: 'var(--danger)', fontWeight: 600 }}>{deleteStreamId}</code>?
            All connected materialized views and projections will be dropped immediately.
          </p>
          <div className="modal-footer" style={{ padding: 0, background: 'none' }}>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setDeleteStreamId(null)}
              disabled={deleting}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-danger"
              onClick={confirmDeleteStream}
              disabled={deleting}
            >
              {deleting ? 'Deleting...' : 'Delete Stream'}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
};
