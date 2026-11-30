import React, { useState, useEffect, useCallback, useMemo } from 'react';
import {
  Search,
  RefreshCw,
  Filter,
  Eye,
  Radio,
  Clock,
  Copy,
  Check,
  Send,
  Database,
} from 'lucide-react';
import { Link, useSearchParams } from 'react-router-dom';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { Stream, StreamEvent } from '../types/api';
import { Modal } from '../components/common/Modal';
import { MetricCard } from '../components/common/MetricCard';
import { PageHeader } from '../components/common/PageHeader';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';

export const EventExplorer: React.FC = () => {
  const [searchParams] = useSearchParams();
  const initialSearch = searchParams.get('search') || '';

  const [streams, setStreams] = useState<Stream[]>([]);
  const [selectedStreamId, setSelectedStreamId] = useState<string>('all');
  const [eventsMap, setEventsMap] = useState<Record<string, StreamEvent[]>>({});
  const [searchQuery, setSearchQuery] = useState(initialSearch);
  const [inspectEvent, setInspectEvent] = useState<StreamEvent | null>(null);
  const [copied, setCopied] = useState(false);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [loading, setLoading] = useState(false);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);
  const [error, setError] = useState('');

  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    setToasts((prev) => [...prev, { id: `toast-${Date.now()}-${Math.random()}`, type, title, message }]);
  };

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const streamsRes = await StreamViewAPI.getStreams();
      setStreams(streamsRes);
      setSelectedStreamId((current) =>
        current === 'all' || streamsRes.some((stream) => stream.id === current) ? current : 'all'
      );
      const entries = await Promise.all(
        streamsRes.map(async (stream) =>
          [stream.id, await StreamViewAPI.getStreamEvents(stream.id)] as const
        )
      );
      setEventsMap(Object.fromEntries(entries));
      setLastUpdated(new Date());
    } catch (err) {
      const message = parseApiError(err);
      setError(message);
      addToast('error', 'Error Fetching Events', message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
    const timer = window.setInterval(loadData, 5000);
    return () => window.clearInterval(timer);
  }, [loadData]);

  // Flatten events and attach stream name
  const allEvents = useMemo(() => {
    const list: (StreamEvent & { stream_name: string })[] = [];
    for (const [streamId, evts] of Object.entries(eventsMap)) {
      const stream = streams.find((s) => s.id === streamId);
      const name = stream ? stream.name : streamId;
      for (const e of evts) {
        list.push({ ...e, stream_name: name });
      }
    }
    // Sort descending by ingested_at
    return list.sort((a, b) => new Date(b.ingested_at).getTime() - new Date(a.ingested_at).getTime());
  }, [eventsMap, streams]);

  // Filter events by stream and query string
  const filteredEvents = useMemo(() => {
    return allEvents.filter((e) => {
      if (selectedStreamId !== 'all' && e.stream_id !== selectedStreamId) {
        return false;
      }
      if (searchQuery.trim()) {
        const q = searchQuery.toLowerCase();
        const idMatch = e.id.toLowerCase().includes(q);
        const streamMatch = e.stream_name.toLowerCase().includes(q);
        const payloadMatch = JSON.stringify(e.payload).toLowerCase().includes(q);
        return idMatch || streamMatch || payloadMatch;
      }
      return true;
    });
  }, [allEvents, selectedStreamId, searchQuery]);
  const idempotentEvents = allEvents.filter((event) => Boolean(event.idempotency_key)).length;

  const handleCopyPayload = (payload: any) => {
    navigator.clipboard.writeText(JSON.stringify(payload, null, 2));
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
    addToast('info', 'Payload Copied', 'JSON event payload copied to clipboard');
  };

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))} />

      <PageHeader
        title="Event Explorer"
        description="Inspect the latest 100 backend-retained events per stream, including payloads, event times, and idempotency keys."
        actions={
          <>
          <button type="button" className="btn btn-secondary" onClick={() => void loadData()} disabled={loading}>
            <RefreshCw size={14} className={loading ? 'icon-spin' : undefined} />
            <span>{loading ? 'Loading Events...' : 'Refresh Events'}</span>
          </button>
          <Link to="/streams" className="btn btn-primary">
            <Send size={14} />
            <span>Ingest Test Event</span>
          </Link>
          </>
        }
      />

      {error && <div className="advanced-error" role="alert">{error}</div>}

      {/* KPI Stats */}
      <div className="metrics-grid">
        <MetricCard
          label="Total Inspected Events"
          value={allEvents.length}
          subtext={lastUpdated ? `Updated ${lastUpdated.toLocaleTimeString()} · latest 100 per stream` : 'Latest 100 per stream'}
          icon={<Database size={20} />}
          color="purple"
        />
        <MetricCard
          label="Active Ingestion Streams"
          value={streams.length}
          subtext="Available event topics"
          icon={<Radio size={20} />}
          color="blue"
        />
        <MetricCard
          label="Filtered Events"
          value={filteredEvents.length}
          subtext={`Matching query filters`}
          icon={<Filter size={20} />}
          color="green"
        />
        <MetricCard
          label="Events with Idempotency Keys"
          value={idempotentEvents}
          subtext={`Of ${allEvents.length} events currently loaded`}
          icon={<Check size={20} />}
          color="indigo"
        />
      </div>

      {/* Search and Filter Controls */}
      <div className="search-filter-bar">
        <div className="search-input-wrap">
          <Search size={15} className="search-input-icon" />
          <input
            type="text"
            className="search-input"
            placeholder="Search event ID, payload fields, city, amount..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
        </div>

        <div className="filter-pills">
          <button
            type="button"
            className={`filter-pill ${selectedStreamId === 'all' ? 'active' : ''}`}
            onClick={() => setSelectedStreamId('all')}
          >
            All Streams ({allEvents.length})
          </button>
          {streams.map((s) => (
            <button
              key={s.id}
              type="button"
              className={`filter-pill ${selectedStreamId === s.id ? 'active' : ''}`}
              onClick={() => setSelectedStreamId(s.id)}
            >
              {s.name} ({(eventsMap[s.id] || []).length})
            </button>
          ))}
        </div>
      </div>

      {/* Events Table */}
      <div className="card">
        <div className="card-header">
          <div>
            <h3>
              <span>Stream Ingestion Log</span>
              <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)', fontWeight: 500, marginLeft: '0.5rem' }}>
                ({filteredEvents.length} events)
              </span>
            </h3>
            <p>Most recent 100 records returned by GET /api/v1/streams/&#123;id&#125;/events</p>
          </div>
        </div>

        <div className="card-body" style={{ padding: 0 }}>
          {filteredEvents.length === 0 ? (
            <div style={{ textAlign: 'center', padding: '3.5rem 1.5rem' }}>
              <div
                style={{
                  width: '44px',
                  height: '44px',
                  borderRadius: '50%',
                  background: 'var(--primary-subtle)',
                  color: 'var(--primary)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  margin: '0 auto 0.75rem',
                }}
              >
                <Radio size={22} />
              </div>
              <strong style={{ fontSize: '1rem', color: 'var(--text-main)', display: 'block', marginBottom: '0.35rem' }}>
                No events found
              </strong>
              <p style={{ fontSize: '0.84rem', color: 'var(--text-muted)', maxWidth: '420px', margin: '0 auto 1rem' }}>
                {searchQuery || selectedStreamId !== 'all'
                  ? 'No events match your current filter criteria. Try clearing filters or searching another field.'
                  : 'No events have been ingested into this stream topic yet. Ingest an event to see real-time payloads.'}
              </p>
              <Link to="/streams" className="btn btn-sm btn-primary">
                <Send size={13} />
                <span>Go to Streams &amp; Ingest Event</span>
              </Link>
            </div>
          ) : (
            <div className="table-responsive" style={{ border: 'none' }}>
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Event ID</th>
                    <th>Stream Topic</th>
                    <th>Payload Preview</th>
                    <th>Ingested At</th>
                    <th>Idempotency Key</th>
                    <th style={{ textAlign: 'right' }}>Action</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredEvents.map((evt) => (
                    <tr key={evt.id}>
                      <td>
                        <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.82rem', fontWeight: 700, color: 'var(--primary)' }}>
                          {evt.id}
                        </span>
                      </td>
                      <td>
                        <span style={{ fontWeight: 600, fontSize: '0.85rem' }}>
                          {evt.stream_name}
                        </span>
                      </td>
                      <td>
                        <div
                          style={{
                            maxWidth: '360px',
                            whiteSpace: 'nowrap',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            fontSize: '0.78rem',
                            fontFamily: 'var(--font-mono)',
                            color: 'var(--text-secondary)',
                            backgroundColor: 'var(--bg-subtle)',
                            padding: '0.2rem 0.5rem',
                            borderRadius: 'var(--radius-xs)',
                            border: '1px solid var(--border-color)',
                          }}
                        >
                          {JSON.stringify(evt.payload)}
                        </div>
                      </td>
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                          <Clock size={12} />
                          <span>{new Date(evt.ingested_at).toLocaleTimeString()}</span>
                        </div>
                      </td>
                      <td>{evt.idempotency_key ? <code>{evt.idempotency_key}</code> : '—'}</td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className="btn btn-sm btn-secondary"
                          onClick={() => setInspectEvent(evt)}
                        >
                          <Eye size={12} />
                          <span>Inspect</span>
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>

      {/* Inspect Event Modal */}
      {inspectEvent && (
        <Modal
          isOpen={true}
          onClose={() => setInspectEvent(null)}
          title={`Event Envelope — ${inspectEvent.id}`}
          maxWidth="680px"
          footer={
            <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%', alignItems: 'center' }}>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => handleCopyPayload(inspectEvent.payload)}
              >
                {copied ? <Check size={14} color="var(--success)" /> : <Copy size={14} />}
                <span>{copied ? 'Copied' : 'Copy JSON'}</span>
              </button>
              <button
                type="button"
                className="btn btn-sm btn-primary"
                onClick={() => setInspectEvent(null)}
              >
                Done
              </button>
            </div>
          }
        >
          <div>
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
                gap: '0.75rem',
                padding: '0.85rem',
                backgroundColor: 'var(--bg-subtle)',
                borderRadius: 'var(--radius-md)',
                marginBottom: '1rem',
                border: '1px solid var(--border-color)',
              }}
            >
              <div>
                <span style={{ fontSize: '0.7rem', color: 'var(--text-dim)', textTransform: 'uppercase' }}>
                  Stream Topic
                </span>
                <div style={{ fontSize: '0.9rem', fontWeight: 700, color: 'var(--text-main)' }}>
                  {inspectEvent.stream_id}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.7rem', color: 'var(--text-dim)', textTransform: 'uppercase' }}>
                  Event Timestamp
                </span>
                <div style={{ fontSize: '0.82rem', fontFamily: 'var(--font-mono)', color: 'var(--text-main)' }}>
                  {new Date(inspectEvent.event_time).toLocaleString()}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.7rem', color: 'var(--text-dim)', textTransform: 'uppercase' }}>
                  Ingested At
                </span>
                <div style={{ fontSize: '0.82rem', fontFamily: 'var(--font-mono)', color: 'var(--text-main)' }}>
                  {new Date(inspectEvent.ingested_at).toLocaleString()}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.7rem', color: 'var(--text-dim)', textTransform: 'uppercase' }}>
                  Idempotency Key
                </span>
                <div style={{ fontSize: '0.82rem', fontFamily: 'var(--font-mono)', color: 'var(--text-main)' }}>
                  {inspectEvent.idempotency_key || 'Not provided'}
                </div>
              </div>
            </div>

            <strong style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', display: 'block', marginBottom: '0.35rem' }}>
              Event Payload JSON
            </strong>
            <pre
              style={{
                padding: '1rem',
                borderRadius: 'var(--radius-sm)',
                backgroundColor: 'var(--code-bg)',
                color: 'var(--code-text)',
                fontFamily: 'var(--font-mono)',
                fontSize: '0.82rem',
                lineHeight: 1.6,
                maxHeight: '300px',
                overflowY: 'auto',
              }}
            >
              {JSON.stringify(inspectEvent.payload, null, 2)}
            </pre>
          </div>
        </Modal>
      )}
    </div>
  );
};
