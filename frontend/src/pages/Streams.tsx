import React, { useEffect, useState, useCallback } from 'react';
import {
  Radio,
  Plus,
  Trash2,
  Send,
  RefreshCw,
  AlertCircle,
  CheckCircle2,
  Tag,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { Stream, StreamField, StreamEvent, CreateStreamRequest } from '../types/api';
import { StatusBadge } from '../components/common/StatusBadge';
import { EmptyState } from '../components/common/EmptyState';
import { Modal } from '../components/common/Modal';

export const Streams: React.FC = () => {
  const [streams, setStreams] = useState<Stream[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  // Create Stream Modal
  const [isCreateOpen, setIsCreateOpen] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createDesc, setCreateDesc] = useState('');
  const [createSource, setCreateSource] = useState('http-webhook');
  const [createFields, setCreateFields] = useState<StreamField[]>([
    { name: 'user_id', type: 'string', required: true },
    { name: 'amount', type: 'float', required: true },
    { name: 'country', type: 'string', required: false },
  ]);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  // Ingest / View Events Modal
  const [activeStream, setActiveStream] = useState<Stream | null>(null);
  const [events, setEvents] = useState<StreamEvent[]>([]);
  const [loadingEvents, setLoadingEvents] = useState(false);
  const [payloadText, setPayloadText] = useState('{\n  "user_id": "usr_942",\n  "amount": 49.99,\n  "country": "US"\n}');
  const [ingesting, setIngesting] = useState(false);
  const [ingestSuccess, setIngestSuccess] = useState<string | null>(null);
  const [ingestError, setIngestError] = useState<string | null>(null);

  const loadStreams = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await StreamViewAPI.getStreams();
      setStreams(data);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadStreams();
  }, [loadStreams]);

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
        source: createSource.trim() || 'default-webhook',
        fields: createFields.filter((f) => f.name.trim() !== ''),
      };
      await StreamViewAPI.createStream(req);
      setIsCreateOpen(false);
      setCreateName('');
      setCreateDesc('');
      await loadStreams();
    } catch (err) {
      setCreateError(parseApiError(err));
    } finally {
      setCreating(false);
    }
  };

  const handleDeleteStream = async (id: string, name: string) => {
    if (!window.confirm(`Are you sure you want to delete stream "${name}" (${id})?`)) return;
    try {
      await StreamViewAPI.deleteStream(id);
      await loadStreams();
      if (activeStream?.id === id) {
        setActiveStream(null);
      }
    } catch (err) {
      alert(`Failed to delete stream: ${parseApiError(err)}`);
    }
  };

  const openStreamInspector = async (stream: Stream) => {
    setActiveStream(stream);
    setIngestSuccess(null);
    setIngestError(null);
    setLoadingEvents(true);

    // Build starter payload template based on stream fields
    if (stream.fields && stream.fields.length > 0) {
      const sample: Record<string, any> = {};
      stream.fields.forEach((f) => {
        if (f.type === 'int') sample[f.name] = 10;
        else if (f.type === 'float') sample[f.name] = 29.5;
        else if (f.type === 'bool') sample[f.name] = true;
        else if (f.type === 'timestamp') sample[f.name] = new Date().toISOString();
        else sample[f.name] = `sample_${f.name}`;
      });
      setPayloadText(JSON.stringify(sample, null, 2));
    }

    try {
      const data = await StreamViewAPI.getStreamEvents(stream.id);
      setEvents(data);
    } catch (err) {
      setEvents([]);
    } finally {
      setLoadingEvents(false);
    }
  };

  const handleIngestEvent = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeStream) return;
    let parsed: any;
    try {
      parsed = JSON.parse(payloadText);
    } catch (err) {
      setIngestError('Invalid JSON format. Please verify your payload syntax.');
      return;
    }

    setIngesting(true);
    setIngestError(null);
    setIngestSuccess(null);

    try {
      const res = await StreamViewAPI.ingestEvent(activeStream.id, { payload: parsed });
      setIngestSuccess(`Event successfully ingested! ID: ${res.event_id}`);
      // Refresh events
      const updatedEvents = await StreamViewAPI.getStreamEvents(activeStream.id);
      setEvents(updatedEvents);
    } catch (err) {
      setIngestError(parseApiError(err));
    } finally {
      setIngesting(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Registered Event Streams</h1>
          <p>Define ingestion schemas, inspect streaming topics, and test real-time event publishing</p>
        </div>
        <div className="page-actions">
          <button
            type="button"
            className="btn btn-secondary"
            onClick={loadStreams}
            disabled={loading}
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

      {/* Stream List / Table */}
      <div className="card">
        <div className="table-container">
          {loading && streams.length === 0 ? (
            <div style={{ padding: '3rem', textAlign: 'center', color: 'var(--text-muted)' }}>
              Loading event streams from StreamView engine...
            </div>
          ) : streams.length === 0 ? (
            <EmptyState
              icon={<Radio size={32} />}
              title="No Event Streams Found"
              description="Streams are append-only event logs with defined schema contracts. Create your first stream to start pushing telemetry or transactional records."
              action={
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => setIsCreateOpen(true)}
                >
                  <Plus size={16} />
                  <span>Create Your First Stream</span>
                </button>
              }
            />
          ) : (
            <table className="data-table">
              <thead>
                <tr>
                  <th>Stream Details</th>
                  <th>Source</th>
                  <th>Schema Definition</th>
                  <th>Status</th>
                  <th>Created</th>
                  <th style={{ textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {streams.map((stream) => (
                  <tr key={stream.id}>
                    <td>
                      <div style={{ fontWeight: 600, color: 'var(--text-main)', fontSize: '0.92rem' }}>
                        {stream.name}
                      </div>
                      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)', fontFamily: 'var(--font-mono)' }}>
                        ID: {stream.id}
                      </div>
                      {stream.description && (
                        <div style={{ fontSize: '0.78rem', color: 'var(--text-muted)', marginTop: '0.2rem' }}>
                          {stream.description}
                        </div>
                      )}
                    </td>
                    <td>
                      <span
                        style={{
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: '0.3rem',
                          fontFamily: 'var(--font-mono)',
                          fontSize: '0.78rem',
                          backgroundColor: 'var(--bg-subtle)',
                          padding: '0.2rem 0.5rem',
                          borderRadius: 'var(--radius-sm)',
                        }}
                      >
                        <Tag size={12} />
                        {stream.source || 'http-webhook'}
                      </span>
                    </td>
                    <td>
                      {stream.fields && stream.fields.length > 0 ? (
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.3rem', maxWidth: '300px' }}>
                          {stream.fields.map((f, idx) => (
                            <span
                              key={idx}
                              style={{
                                fontSize: '0.72rem',
                                padding: '0.15rem 0.4rem',
                                borderRadius: 'var(--radius-sm)',
                                backgroundColor: 'var(--bg-subtle)',
                                border: '1px solid var(--border-color)',
                                fontFamily: 'var(--font-mono)',
                              }}
                            >
                              <strong>{f.name}</strong>:{f.type}
                            </span>
                          ))}
                        </div>
                      ) : (
                        <span style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>Schemaless / dynamic</span>
                      )}
                    </td>
                    <td>
                      <StatusBadge status={stream.status} />
                    </td>
                    <td style={{ fontSize: '0.78rem', color: 'var(--text-muted)', whiteSpace: 'nowrap' }}>
                      {new Date(stream.created_at).toLocaleString()}
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                        <button
                          type="button"
                          className="btn btn-secondary"
                          style={{ fontSize: '0.75rem', padding: '0.3rem 0.6rem' }}
                          onClick={() => openStreamInspector(stream)}
                        >
                          <Send size={13} />
                          <span>Ingest &amp; Events</span>
                        </button>
                        <button
                          type="button"
                          className="btn-icon-only"
                          title="Delete Stream"
                          onClick={() => handleDeleteStream(stream.id, stream.name)}
                          style={{ color: 'var(--danger)' }}
                        >
                          <Trash2 size={14} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {/* Modal: Create Stream */}
      <Modal
        isOpen={isCreateOpen}
        onClose={() => setIsCreateOpen(false)}
        title="Create New Event Stream"
        maxWidth="680px"
        footer={
          <>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setIsCreateOpen(false)}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={handleCreateStream}
              disabled={creating}
            >
              {creating ? 'Creating...' : 'Create Stream'}
            </button>
          </>
        }
      >
        <form onSubmit={handleCreateStream}>
          {createError && (
            <div className="callout callout-warning">
              <AlertCircle size={16} />
              <div>{createError}</div>
            </div>
          )}

          <div className="form-group">
            <label className="form-label">Stream Name *</label>
            <input
              type="text"
              className="form-input"
              placeholder="e.g. orders_stream, iot_telemetry, user_logins"
              value={createName}
              onChange={(e) => setCreateName(e.target.value)}
              required
            />
          </div>

          <div className="form-group">
            <label className="form-label">Description</label>
            <input
              type="text"
              className="form-input"
              placeholder="e.g. Ingests payment authorization events from gateway"
              value={createDesc}
              onChange={(e) => setCreateDesc(e.target.value)}
            />
          </div>

          <div className="form-group">
            <label className="form-label">Data Source Provider</label>
            <select
              className="form-select"
              value={createSource}
              onChange={(e) => setCreateSource(e.target.value)}
            >
              <option value="http-webhook">HTTP REST Webhook</option>
              <option value="kafka-connector">Kafka Topic Ingestion</option>
              <option value="iot-gateway">MQTT / IoT Gateway</option>
              <option value="grpc-stream">gRPC Ingestion Pipeline</option>
            </select>
          </div>

          <div style={{ marginTop: '1.25rem' }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
              <label className="form-label" style={{ margin: 0 }}>Field Schema Definitions</label>
              <button
                type="button"
                className="btn btn-secondary"
                style={{ fontSize: '0.72rem', padding: '0.2rem 0.5rem' }}
                onClick={handleAddField}
              >
                <Plus size={12} />
                <span>Add Field</span>
              </button>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
              {createFields.map((field, idx) => (
                <div key={idx} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="Field name (e.g. user_id)"
                    value={field.name}
                    onChange={(e) => handleFieldChange(idx, 'name', e.target.value)}
                    style={{ flex: 2 }}
                  />
                  <select
                    className="form-select"
                    value={field.type}
                    onChange={(e) => handleFieldChange(idx, 'type', e.target.value)}
                    style={{ flex: 1.5 }}
                  >
                    <option value="string">string</option>
                    <option value="int">int</option>
                    <option value="float">float</option>
                    <option value="bool">bool</option>
                    <option value="timestamp">timestamp</option>
                  </select>
                  <label style={{ display: 'flex', alignItems: 'center', gap: '0.25rem', fontSize: '0.75rem', cursor: 'pointer', whiteSpace: 'nowrap' }}>
                    <input
                      type="checkbox"
                      checked={!!field.required}
                      onChange={(e) => handleFieldChange(idx, 'required', e.target.checked)}
                    />
                    <span>Required</span>
                  </label>
                  <button
                    type="button"
                    className="btn-icon-only"
                    onClick={() => handleRemoveField(idx)}
                    title="Remove Field"
                    style={{ color: 'var(--danger)' }}
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              ))}
            </div>
          </div>
        </form>
      </Modal>

      {/* Modal: Ingest Event & Inspect Stream Events */}
      <Modal
        isOpen={!!activeStream}
        onClose={() => setActiveStream(null)}
        title={activeStream ? `Stream Inspector: ${activeStream.name}` : ''}
        maxWidth="800px"
        footer={
          <button
            type="button"
            className="btn btn-secondary"
            onClick={() => setActiveStream(null)}
          >
            Close
          </button>
        }
      >
        {activeStream && (
          <div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1.25rem', marginBottom: '1.25rem' }}>
              
              {/* Left Column: Event Ingest Form */}
              <div>
                <h4 style={{ fontSize: '0.88rem', fontWeight: 600, marginBottom: '0.5rem' }}>
                  Push Ingestion Event
                </h4>
                <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginBottom: '0.75rem' }}>
                  Send a JSON event into stream <code>{activeStream.id}</code>.
                </p>

                {ingestSuccess && (
                  <div className="callout" style={{ backgroundColor: 'var(--success-bg)', color: 'var(--success)', borderColor: 'var(--success-border)', marginBottom: '0.75rem' }}>
                    <CheckCircle2 size={16} />
                    <div style={{ fontSize: '0.75rem' }}>{ingestSuccess}</div>
                  </div>
                )}

                {ingestError && (
                  <div className="callout callout-warning" style={{ marginBottom: '0.75rem' }}>
                    <AlertCircle size={16} />
                    <div style={{ fontSize: '0.75rem' }}>{ingestError}</div>
                  </div>
                )}

                <form onSubmit={handleIngestEvent}>
                  <div className="form-group">
                    <label className="form-label" style={{ fontSize: '0.75rem' }}>JSON Event Payload</label>
                    <textarea
                      className="form-textarea"
                      rows={8}
                      value={payloadText}
                      onChange={(e) => setPayloadText(e.target.value)}
                    />
                  </div>
                  <button
                    type="submit"
                    className="btn btn-primary"
                    style={{ width: '100%' }}
                    disabled={ingesting}
                  >
                    <Send size={14} />
                    <span>{ingesting ? 'Publishing...' : 'Ingest Event'}</span>
                  </button>
                </form>
              </div>

              {/* Right Column: Ingested Events Log */}
              <div>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
                  <h4 style={{ fontSize: '0.88rem', fontWeight: 600 }}>Recent Events Log</h4>
                  <button
                    type="button"
                    className="btn btn-secondary"
                    style={{ fontSize: '0.7rem', padding: '0.2rem 0.45rem' }}
                    onClick={() => openStreamInspector(activeStream)}
                  >
                    <RefreshCw size={12} />
                    <span>Refresh</span>
                  </button>
                </div>

                <div
                  style={{
                    border: '1px solid var(--border-color)',
                    borderRadius: 'var(--radius-md)',
                    maxHeight: '320px',
                    overflowY: 'auto',
                    backgroundColor: 'var(--bg-subtle)',
                    padding: '0.5rem',
                  }}
                >
                  {loadingEvents ? (
                    <div style={{ padding: '2rem', textAlign: 'center', fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                      Fetching stream events...
                    </div>
                  ) : events.length === 0 ? (
                    <div style={{ padding: '2rem', textAlign: 'center', fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                      No events in stream yet. Use the form on the left to push events.
                    </div>
                  ) : (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
                      {events.map((ev) => (
                        <div
                          key={ev.id}
                          style={{
                            padding: '0.5rem',
                            backgroundColor: 'var(--bg-surface)',
                            borderRadius: 'var(--radius-sm)',
                            border: '1px solid var(--border-color)',
                            fontSize: '0.75rem',
                          }}
                        >
                          <div style={{ display: 'flex', justifyContent: 'space-between', color: 'var(--text-muted)', marginBottom: '0.25rem', fontFamily: 'var(--font-mono)', fontSize: '0.7rem' }}>
                            <span>{ev.id}</span>
                            <span>{new Date(ev.ingested_at).toLocaleTimeString()}</span>
                          </div>
                          <pre
                            style={{
                              margin: 0,
                              fontFamily: 'var(--font-mono)',
                              fontSize: '0.72rem',
                              color: 'var(--text-main)',
                              whiteSpace: 'pre-wrap',
                              wordBreak: 'break-all',
                            }}
                          >
                            {JSON.stringify(ev.payload, null, 2)}
                          </pre>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>

            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};
