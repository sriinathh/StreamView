import React, { useState, useEffect } from 'react';
import {
  AlertOctagon,
  RefreshCw,
  Search,
  RotateCcw,
  Info,
  ShieldAlert,
  Database,
  ArrowRight,
  XCircle,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { MetricCard } from '../components/common/MetricCard';
import { PageHeader } from '../components/common/PageHeader';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { DeadLetterEvent } from '../types/api';
import { useEngine } from '../context/EngineContext';

export const DeadLetterQueue: React.FC = () => {
  const { state: engineState } = useEngine();
  const [searchQuery, setSearchQuery] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [lastChecked, setLastChecked] = useState<Date | null>(null);
  const [events, setEvents] = useState<DeadLetterEvent[]>([]);
  const [retryingId, setRetryingId] = useState<string | null>(null);
  const [error, setError] = useState('');

  const handleRefresh = async () => {
    setRefreshing(true);
    setError('');
    try {
      setEvents(await StreamViewAPI.getDeadLetters(1000));
      setLastChecked(new Date());
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setRefreshing(false);
    }
  };

  useEffect(() => {
    void handleRefresh();
    const timer = window.setInterval(() => void handleRefresh(), 5000);
    return () => window.clearInterval(timer);
  }, []);

  const retryEvent = async (id: string) => {
    setRetryingId(id);
    setError('');
    let retryError = '';
    try {
      await StreamViewAPI.retryDeadLetter(id);
    } catch (err) {
      retryError = parseApiError(err);
    } finally {
      setRetryingId(null);
    }
    await handleRefresh();
    if (retryError) setError(retryError);
  };

  const retryPending = async () => {
    const pending = events.filter((item) => item.status !== 'succeeded');
    setRetryingId('batch');
    setError('');
    const failures: string[] = [];
    for (const event of pending) {
      try {
        await StreamViewAPI.retryDeadLetter(event.id);
      } catch (err) {
        failures.push(`${event.id}: ${parseApiError(err)}`);
      }
    }
    setRetryingId(null);
    await handleRefresh();
    if (failures.length > 0) setError(`${failures.length} retry attempt(s) failed. ${failures[0]}`);
  };
  const filteredEvents = events.filter((event) => {
    const query = searchQuery.trim().toLowerCase();
    return !query || [event.id, event.stream_id, event.category, event.error, event.payload].some((value) => value.toLowerCase().includes(query));
  });
  const pendingCount = events.filter((event) => event.status !== 'succeeded').length;
  const validationDrops = events.filter((event) => event.category.includes('validation')).length;

  return (
    <div>
      <PageHeader
        title="Dead Letter Queue (DLQ) &amp; Poison Event Recovery"
        description="Monitor unprocessable messages, schema validation rejections, and partitioned delivery failures."
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => void handleRefresh()} disabled={refreshing}>
              <RefreshCw size={14} style={{ animation: refreshing ? 'spin 1s linear infinite' : 'none' }} />
              <span>Refresh DLQ</span>
            </button>
            <button type="button" className="btn btn-primary" onClick={() => void retryPending()} disabled={pendingCount === 0 || retryingId !== null}>
              <RotateCcw size={14} />
              <span>Retry pending ({pendingCount})</span>
            </button>
          </>
        }
      />

      {error && <div className="advanced-error" role="alert"><XCircle size={16} /> {error}</div>}
      <div className="metrics-grid">
        <MetricCard
          label="DLQ Event Backlog"
          value={pendingCount}
          subtext="Pending or failed retries"
          icon={<AlertOctagon size={20} />}
          color={pendingCount === 0 ? 'green' : 'amber'}
        />
        <MetricCard
          label="Schema Validation Drops"
          value={validationDrops}
          subtext="Recorded validation failures"
          icon={<ShieldAlert size={20} />}
          color="blue"
        />
        <MetricCard
          label="Events Recorded"
          value={events.length}
          subtext="Backend dead-letter records"
          icon={<Database size={20} />}
          color="purple"
        />
        <MetricCard
          label="Recovery Status"
          value={retryingId ? 'Retrying' : pendingCount === 0 ? 'Standby' : 'Ready'}
          subtext={lastChecked ? `Last checked ${lastChecked.toLocaleTimeString()}` : 'Waiting for backend'}
          icon={<RotateCcw size={20} />}
          color="amber"
        />
      </div>

      {/* DLQ Event Inspector Table */}
      <div className="card">
        <div className="card-header">
          <div>
            <h3>Rejected Events</h3>
            <p>Showing up to 1,000 backend records. Retry results and attempts come from the DLQ API.</p>
          </div>
          <div className="search-input-wrap" style={{ maxWidth: '280px' }}>
            <Search size={14} className="search-input-icon" />
            <input
              type="text"
              className="search-input"
              placeholder="Search event ID or error..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
          </div>
        </div>

        <div className="card-body" style={{ padding: 0 }}>
          <div className="table-responsive" style={{ border: 'none' }}>
            <table className="data-table">
              <thead>
                <tr>
                  <th>Event ID</th>
                  <th>Stream Topic</th>
                  <th>Error Category</th>
                  <th>Diagnostic Message</th>
                  <th>Timestamp</th>
                  <th>Retries</th>
                  <th style={{ textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>{filteredEvents.length === 0 ? (
                <tr><td colSpan={7} style={{ textAlign: 'center', padding: '2.5rem' }}>{error ? 'DLQ data is unavailable; see the backend diagnostic above.' : searchQuery ? 'No events match this search.' : refreshing ? 'Loading dead-letter events...' : 'No dead-letter events were returned by the backend.'}
                  {!searchQuery && !error && events.length === 0 && <div><Link to="/streams" className="btn btn-sm btn-secondary" style={{ marginTop: '0.75rem' }}><span>Inspect Streams</span><ArrowRight size={13} /></Link></div>}
                </td></tr>
              ) : filteredEvents.map((event) => (
                <tr key={event.id}>
                  <td><code>{event.id}</code></td>
                  <td><code>{event.stream_id}</code></td>
                  <td>{event.category}</td>
                  <td title={event.error}>{event.error}</td>
                  <td>{new Date(event.created_at).toLocaleString()}</td>
                  <td>{event.attempts}</td>
                  <td style={{ textAlign: 'right' }}><button type="button" className="btn btn-sm btn-secondary" onClick={() => void retryEvent(event.id)} disabled={event.status === 'succeeded' || retryingId !== null} title={event.status === 'succeeded' ? 'Already retried successfully' : 'Retry this event'}><RotateCcw size={12} />{retryingId === event.id ? 'Retrying...' : event.status === 'succeeded' ? 'Recovered' : 'Retry'}</button></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        </div>
      </div>

      <div className="card" style={{ marginTop: '1.75rem' }}>
        <div className="card-header">
          <h3><Info size={16} color="var(--primary)" /><span>Live DLQ Runtime</span></h3>
        </div>
        <div className="card-body">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))', gap: '1rem' }}>
            <div><strong>Backend storage</strong><p style={{ marginBottom: 0, color: 'var(--text-secondary)' }}>
              {engineState.statusData?.database === 'connected'
                ? 'PostgreSQL reports connected.'
                : engineState.statusData?.database === 'in_memory'
                  ? 'In-memory fallback is active; records may not survive a backend restart.'
                  : engineState.statusData?.database === 'disconnected'
                    ? 'PostgreSQL is disconnected.'
                    : 'Storage status has not been reported.'}
            </p></div>
            <div><strong>Latest backend check</strong><p style={{ marginBottom: 0, color: 'var(--text-secondary)' }}>
              {lastChecked ? lastChecked.toLocaleString() : 'Not checked yet'}
            </p></div>
            <div><strong>Loaded records</strong><p style={{ marginBottom: 0, color: 'var(--text-secondary)' }}>
              {events.length} (maximum 1,000 per refresh)
            </p></div>
          </div>
        </div>
      </div>
    </div>
  );
};
