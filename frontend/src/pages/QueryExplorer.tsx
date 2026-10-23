import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Terminal,
  Play,
  AlertTriangle,
  Layers,
  Clock,
  Sparkles,
  BookOpen,
} from 'lucide-react';

export const QueryExplorer: React.FC = () => {
  const [sqlQuery, setSqlQuery] = useState<string>(
    `-- StreamView Ad-hoc Streaming SQL Interface\n-- Note: Distributed SQL execution engine is under active development on the backend.\n\nSELECT \n  country,\n  COUNT(*) AS total_transactions,\n  SUM(amount) AS gross_sales,\n  AVG(amount) AS avg_ticket\nFROM orders_stream\nWHERE amount > 10.0\nGROUP BY country\nHAVING COUNT(*) > 1;`
  );
  const [showUnavailableModal, setShowUnavailableModal] = useState<boolean>(false);

  const sampleQueries = [
    {
      title: 'Grouped Aggregates',
      sql: `SELECT \n  country,\n  COUNT(*) as count,\n  SUM(amount) as revenue\nFROM payments_stream\nGROUP BY country;`,
    },
    {
      title: 'Time-Windowed Rollup',
      sql: `SELECT \n  TUMBLE(event_time, INTERVAL '5' MINUTE) as window_time,\n  COUNT(*) as events_in_window\nFROM iot_telemetry\nGROUP BY window_time;`,
    },
    {
      title: 'Stream Filter & Project',
      sql: `SELECT \n  user_id,\n  ip_address,\n  status\nFROM auth_events\nWHERE status = 'failed';`,
    },
  ];

  const handleRunClick = () => {
    // Transparently open the modal explaining that ad-hoc query engine is not implemented yet
    // Never simulate fake SQL execution!
    setShowUnavailableModal(true);
  };

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Query Explorer</h1>
          <p>Interactive SQL workbench for ad-hoc distributed querying over event streams</p>
        </div>
        <div className="page-actions">
          <Link to="/views" className="btn btn-secondary">
            <Layers size={16} />
            <span>Use Materialized Views Instead</span>
          </Link>
        </div>
      </div>

      {/* Honest Status Banner */}
      <div className="callout callout-warning">
        <AlertTriangle size={20} style={{ flexShrink: 0, marginTop: '2px' }} />
        <div>
          <strong style={{ display: 'block', marginBottom: '0.2rem' }}>
            SQL Query Execution Engine Status: Under Development (Roadmap v0.2.0)
          </strong>
          <span>
            The Go backend currently supports continuous streaming aggregation through the{' '}
            <Link to="/views" style={{ textDecoration: 'underline', fontWeight: 600 }}>
              Materialized Views API
            </Link>.
            The ad-hoc SQL query execution engine (AST parser, query planner, and distributed streaming execution) is not yet exposed via HTTP endpoints. Queries typed here will not execute.
          </span>
        </div>
      </div>

      {/* Main SQL Editor Interface */}
      <div className="card" style={{ marginBottom: '1.5rem' }}>
        <div className="sql-editor-container">
          <div className="sql-editor-toolbar">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', color: '#94a3b8' }}>
                <Terminal size={14} />
                <span style={{ fontWeight: 600 }}>StreamView SQL Query Editor</span>
              </div>
              <span style={{ color: '#64748b' }}>&bull;</span>
              <span style={{ color: '#64748b' }}>ANSI SQL-92 Streaming Extension</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <span style={{ color: 'var(--warning)', fontSize: '0.72rem', display: 'flex', alignItems: 'center', gap: '0.25rem' }}>
                <Clock size={12} />
                <span>Engine Unavailable</span>
              </span>
            </div>
          </div>

          <textarea
            className="sql-textarea"
            rows={12}
            value={sqlQuery}
            onChange={(e) => setSqlQuery(e.target.value)}
            spellCheck={false}
          />

          <div
            style={{
              padding: '0.75rem 1rem',
              backgroundColor: 'rgba(255, 255, 255, 0.03)',
              borderTop: '1px solid rgba(255, 255, 255, 0.08)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
            }}
          >
            <div style={{ fontSize: '0.75rem', color: '#94a3b8' }}>
              Lines: {sqlQuery.split('\n').length} &bull; Characters: {sqlQuery.length}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
              <button
                type="button"
                className="btn btn-primary"
                style={{
                  backgroundColor: '#3b82f6',
                  opacity: 0.9,
                  cursor: 'pointer',
                  fontSize: '0.82rem',
                }}
                onClick={handleRunClick}
              >
                <Play size={14} fill="currentColor" />
                <span>Execute Query</span>
              </button>
            </div>
          </div>
        </div>
      </div>

      {/* Query Templates & Alternatives Grid */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: '1.25rem' }}>
        
        {/* Sample Templates */}
        <div className="card">
          <div className="card-header">
            <h3>Sample Query Templates</h3>
            <BookOpen size={16} color="var(--text-muted)" />
          </div>
          <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {sampleQueries.map((item, idx) => (
              <div
                key={idx}
                style={{
                  padding: '0.75rem',
                  backgroundColor: 'var(--bg-subtle)',
                  borderRadius: 'var(--radius-md)',
                  border: '1px solid var(--border-color)',
                  cursor: 'pointer',
                  transition: 'background-color 0.15s ease',
                }}
                onClick={() => setSqlQuery(item.sql)}
              >
                <div style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--text-main)', marginBottom: '0.25rem' }}>
                  {item.title}
                </div>
                <pre style={{ margin: 0, fontSize: '0.72rem', color: 'var(--text-muted)', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                  {item.sql.split('\n')[0]}
                </pre>
              </div>
            ))}
          </div>
        </div>

        {/* Recommended Workflow Notice */}
        <div className="card">
          <div className="card-header">
            <h3>Recommended Real-Time Alternative</h3>
            <Sparkles size={16} color="var(--primary)" />
          </div>
          <div className="card-body">
            <h4 style={{ fontSize: '0.9rem', marginBottom: '0.5rem', color: 'var(--text-main)' }}>
              Continuous Incremental Views
            </h4>
            <p style={{ fontSize: '0.82rem', color: 'var(--text-muted)', lineHeight: 1.6, marginBottom: '1rem' }}>
              Instead of scanning massive event histories on-demand with ad-hoc queries, StreamView is architected for <strong>continuous stream materialization</strong>.
              Aggregates are maintained in memory in real time upon each event arrival.
            </p>
            <Link to="/views" className="btn btn-primary" style={{ width: '100%' }}>
              <Layers size={15} />
              <span>Explore Materialized Views</span>
            </Link>
          </div>
        </div>

      </div>

      {/* Honest Notification Modal when Execute is clicked */}
      {showUnavailableModal && (
        <div
          className="modal-backdrop"
          onClick={() => setShowUnavailableModal(false)}
          role="dialog"
          aria-modal="true"
        >
          <div
            className="modal-box"
            style={{ maxWidth: '540px' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="modal-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', color: 'var(--warning)' }}>
                <AlertTriangle size={18} />
                <h3 style={{ margin: 0, color: 'var(--text-main)' }}>Query Engine Unavailable</h3>
              </div>
            </div>
            <div className="modal-body">
              <p style={{ fontSize: '0.88rem', color: 'var(--text-main)', marginBottom: '0.75rem' }}>
                Ad-hoc distributed SQL execution is currently disabled because the backend HTTP router does not yet have an endpoint for interactive query execution.
              </p>
              <p style={{ fontSize: '0.82rem', color: 'var(--text-muted)', marginBottom: '1rem', lineHeight: 1.6 }}>
                StreamView provides incremental aggregations through the <strong>Materialized Views</strong> engine (<code>GET /api/v1/views/:id/data</code>).
                We do not simulate fake query results to ensure system integrity.
              </p>
              <div
                style={{
                  padding: '0.75rem',
                  backgroundColor: 'var(--bg-subtle)',
                  borderRadius: 'var(--radius-md)',
                  border: '1px solid var(--border-color)',
                  fontSize: '0.78rem',
                  fontFamily: 'var(--font-mono)',
                  color: 'var(--text-muted)',
                }}
              >
                Endpoint targeted: <code>POST /api/v1/query</code> (Scheduled v0.2.0)
              </div>
            </div>
            <div className="modal-footer">
              <button
                type="button"
                className="btn btn-secondary"
                onClick={() => setShowUnavailableModal(false)}
              >
                Dismiss
              </button>
              <Link
                to="/views"
                className="btn btn-primary"
                onClick={() => setShowUnavailableModal(false)}
              >
                Go to Materialized Views
              </Link>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
