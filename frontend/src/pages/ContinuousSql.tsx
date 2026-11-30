import React, { useState, useEffect, useCallback } from 'react';
import { Link } from 'react-router-dom';
import { useEngine } from '../context/EngineContext';
import {
  Play,
  CheckCircle2,
  AlertCircle,
  Copy,
  Check,
  Code,
  Sliders,
  ArrowRight,
  Info,
  Sparkles,
  Activity,
  Gauge,
  Timer,
  Layers,
  Database,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { SQLQueryResult, SQLCompileResult, Stream, View } from '../types/api';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';

const isSqlIdentifier = (value: string): boolean => /^[A-Za-z_][A-Za-z0-9_]*$/.test(value);

const buildViewSql = (stream: Stream, suffix: string, windowClause = '', views: View[] = []): string | null => {
  if (!isSqlIdentifier(stream.name)) return null;

  const groupField = stream.fields?.find((field) => isSqlIdentifier(field.name))?.name;
  const numericField = stream.fields?.find(
    (field) => (field.type === 'int' || field.type === 'float') && isSqlIdentifier(field.name)
  )?.name;
  const baseName = `view_${stream.name.toLowerCase()}_${suffix}`;
  let viewName = baseName;
  let index = 2;
  while (views.some((view) => view.name.toLowerCase() === viewName.toLowerCase())) {
    viewName = `${baseName}_${index}`;
    index += 1;
  }
  const groupProjection = groupField ? `  ${groupField},\n` : '';
  const aggregates = [
    '  COUNT(*) AS event_count',
    numericField ? `  SUM(${numericField}) AS total_value` : '',
  ].filter(Boolean).join(',\n');
  const groupBy = groupField ? `\nGROUP BY ${groupField}` : '';
  const window = windowClause ? `\n${windowClause}` : '';

  return `CREATE MATERIALIZED VIEW ${viewName} AS\nSELECT\n${groupProjection}${aggregates}\nFROM ${stream.name}${groupBy}${window};`;
};

export const ContinuousSql: React.FC = () => {
  const { state: engineState } = useEngine();
  const [sqlInput, setSqlInput] = useState('');
  const [streams, setStreams] = useState<Stream[]>([]);
  const [views, setViews] = useState<View[]>([]);
  const [selectedStreamId, setSelectedStreamId] = useState('');
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [catalogError, setCatalogError] = useState('');

  const [compiling, setCompiling] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [compileResult, setCompileResult] = useState<SQLCompileResult | null>(null);
  const [queryResult, setQueryResult] = useState<SQLQueryResult | null>(null);
  const [executionError, setExecutionError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [lastActionMs, setLastActionMs] = useState<number | null>(null);
  const [activeTemplate, setActiveTemplate] = useState('Custom SQL');

  const loadCatalog = useCallback(async () => {
    try {
      const [streamData, viewData] = await Promise.all([
        StreamViewAPI.getStreams(),
        StreamViewAPI.getViews(),
      ]);
      setStreams(streamData);
      setViews(viewData);
      setSelectedStreamId((current) =>
        streamData.some((stream) => stream.id === current) ? current : streamData[0]?.id || ''
      );
      setCatalogError('');
    } catch (err) {
      setCatalogError(parseApiError(err));
    } finally {
      setCatalogLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCatalog();
    const refreshTimer = window.setInterval(() => void loadCatalog(), 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadCatalog]);

  const selectedStream = streams.find((stream) => stream.id === selectedStreamId);

  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    setToasts((prev) => [...prev, { id: `toast-${Date.now()}-${Math.random()}`, type, title, message }]);
  };

  const handleCopy = () => {
    navigator.clipboard.writeText(sqlInput);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
    addToast('info', 'SQL Copied', 'Query copied to clipboard');
  };

  const handleCompile = async () => {
    if (!sqlInput.trim()) return;
    setCompiling(true);
    setExecutionError(null);
    setCompileResult(null);
    setQueryResult(null);
    const startedAt = performance.now();
    try {
      const res = await StreamViewAPI.compileQuery(sqlInput);
      setCompileResult(res);
      addToast('success', 'AST Validation Passed', `Statement type: ${res.statement_type}`);
    } catch (err) {
      const msg = parseApiError(err);
      setExecutionError(msg);
      addToast('error', 'Compilation Error', msg);
    } finally {
      setLastActionMs(Math.round(performance.now() - startedAt));
      setCompiling(false);
    }
  };

  const handleExecute = async () => {
    if (!sqlInput.trim()) return;
    setExecuting(true);
    setExecutionError(null);
    setCompileResult(null);
    setQueryResult(null);
    const startedAt = performance.now();
    try {
      const res = await StreamViewAPI.executeQuery(sqlInput);
      setLastActionMs(Math.round(performance.now() - startedAt));
      setQueryResult(res);
      addToast('success', 'Execution Succeeded', `Processed ${res.statement_type} query`);
      if (res.view) void loadCatalog();
    } catch (err) {
      setLastActionMs(Math.round(performance.now() - startedAt));
      const msg = parseApiError(err);
      setExecutionError(msg);
      addToast('error', 'Execution Error', msg);
    } finally {
      setExecuting(false);
    }
  };

  useEffect(() => {
    const handleShortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key === 'Enter' && !compiling && !executing && sqlInput.trim()) {
        event.preventDefault();
        void handleExecute();
      }
    };
    window.addEventListener('keydown', handleShortcut);
    return () => window.removeEventListener('keydown', handleShortcut);
  }, [sqlInput, compiling, executing]);

  const templates = [
    {
      title: 'Tumbling Window View (Supported)',
      desc: 'Builds a 5-minute tumbling window against the selected backend stream.',
      status: 'Supported',
      buildSql: (stream: Stream) => buildViewSql(stream, 'tumbling_5m', 'TUMBLING WINDOW 5 MINUTES', views),
    },
    {
      title: 'Sliding Window View (Supported)',
      desc: 'Builds a 10-minute sliding window with a 1-minute step on the selected stream.',
      status: 'Supported',
      buildSql: (stream: Stream) => buildViewSql(stream, 'sliding_10m', 'SLIDING WINDOW 10 MINUTES SLIDE 1 MINUTE', views),
    },
    {
      title: 'Lifetime Aggregate View (Supported)',
      desc: 'Builds a non-windowed aggregate over the selected backend stream.',
      status: 'Supported',
      buildSql: (stream: Stream) => buildViewSql(stream, 'lifetime', '', views),
    },
  ];
  const statementType = sqlInput
    .split('\n')
    .map((line) => line.replace(/--.*$/, '').trim())
    .find(Boolean)
    ?.split(/\s+/)[0]
    ?.toUpperCase() || 'EMPTY';

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))} />

      <div className="page-header">
        <div className="page-header-info">
          <h1>Continuous SQL</h1>
          <p>
            Compile and execute materialized-view SQL against the live stream catalog using the backend parser.
          </p>
        </div>
        <div className="page-actions">
          <span
            style={{
              fontSize: '0.75rem',
              fontWeight: 700,
              padding: '0.25rem 0.65rem',
              borderRadius: 'var(--radius-full)',
              background: 'var(--primary-subtle)',
              color: 'var(--primary)',
              border: '1px solid var(--primary-border)',
            }}
          >
            {engineState.isConnected ? 'Backend connected' : 'Backend unavailable'}
          </span>
        </div>
      </div>

      <div className="card" style={{ marginBottom: '1.5rem' }}>
        <div className="card-body" style={{ display: 'flex', alignItems: 'center', gap: '1rem', flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.55rem' }}>
            <Database size={16} color="var(--primary)" />
            <label htmlFor="continuous-source-stream" style={{ fontWeight: 700, fontSize: '0.85rem' }}>
              Source stream
            </label>
          </div>
          <select
            id="continuous-source-stream"
            className="form-select"
            value={selectedStreamId}
            onChange={(event) => setSelectedStreamId(event.target.value)}
            disabled={catalogLoading || streams.length === 0}
            style={{ minWidth: '220px', maxWidth: '100%' }}
          >
            <option value="">Select a backend stream</option>
            {streams.map((stream) => <option key={stream.id} value={stream.id}>{stream.name}</option>)}
          </select>
          <span style={{ color: 'var(--text-muted)', fontSize: '0.78rem' }}>
            {catalogLoading ? 'Loading catalog...' : `${streams.length} streams · ${views.length} views`}
          </span>
          <div style={{ display: 'flex', gap: '0.5rem', marginLeft: 'auto' }}>
            <Link to="/streams" className="btn btn-sm btn-secondary">Manage streams</Link>
            <Link to="/views" className="btn btn-sm btn-secondary">View catalog</Link>
          </div>
        </div>
        {catalogError && (
          <div className="advanced-error" role="alert" style={{ margin: '0 1rem 1rem' }}>
            <AlertCircle size={16} />
            <span>Could not load the backend stream/view catalog: {catalogError}</span>
          </div>
        )}
        {!catalogLoading && !catalogError && streams.length === 0 && (
          <div className="advanced-note" style={{ margin: '0 1rem 1rem' }}>
            No streams are registered yet. Create a stream before generating executable SQL templates.
          </div>
        )}
        {selectedStream && !isSqlIdentifier(selectedStream.name) && (
          <div className="advanced-note" style={{ margin: '0 1rem 1rem' }}>
            The selected stream name is not a valid identifier in the current SQL grammar, so generated templates are disabled.
          </div>
        )}
      </div>

      <div className="continuous-hero">
        <div>
          <div className="continuous-eyebrow">STREAM PROCESSING WORKSPACE</div>
          <h2>Design incremental views with confidence.</h2>
          <p>Validate supported window and aggregation syntax, then execute it against the live backend.</p>
        </div>
        <div className={`continuous-live-badge ${engineState.isConnected ? 'online' : 'offline'}`}>
          <span />
          {engineState.isConnected ? 'Backend connected' : 'Backend unavailable'}
        </div>
      </div>

      <div className="workbench-metrics">
        <div className="workbench-status-card accent-purple">
          <div className="workbench-status-icon"><Layers size={17} /></div>
          <div><span>Active template</span><strong>{activeTemplate.split(' (')[0]}</strong><small>Generated from selected stream</small></div>
        </div>
        <div className="workbench-status-card accent-blue">
          <div className="workbench-status-icon"><Activity size={17} /></div>
          <div><span>Statement type</span><strong>{statementType}</strong><small>{sqlInput.split('\n').length} lines · {sqlInput.length} characters</small></div>
        </div>
        <div className="workbench-status-card accent-green">
          <div className="workbench-status-icon"><Gauge size={17} /></div>
          <div><span>Compile state</span><strong>{compileResult ? 'Validated' : 'Ready'}</strong><small>{compileResult?.statement_type || 'Backend validation on demand'}</small></div>
        </div>
        <div className="workbench-status-card accent-amber">
          <div className="workbench-status-icon"><Timer size={17} /></div>
          <div><span>Last action</span><strong>{lastActionMs !== null ? `${lastActionMs} ms` : 'Not run'}</strong><small>Ctrl + Enter to execute</small></div>
        </div>
      </div>

      {/* Feature Compatibility Ribbon */}
      <div
        className="card"
        style={{
          marginBottom: '1.5rem',
          background: 'linear-gradient(135deg, rgba(124, 58, 237, 0.05) 0%, rgba(99, 102, 241, 0.05) 100%)',
          borderColor: 'var(--primary-border)',
        }}
      >
        <div className="card-body" style={{ padding: '1.25rem' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem', marginBottom: '0.65rem' }}>
            <Sparkles size={18} color="var(--primary)" />
            <h3 style={{ fontSize: '0.95rem', fontWeight: 700, color: 'var(--primary)' }}>
              Backend SQL Feature Status
            </h3>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '0.85rem' }}>
            <div style={{ padding: '0.65rem 0.85rem', background: 'var(--bg-surface)', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border-color)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <span style={{ fontSize: '0.82rem', fontWeight: 700 }}>Tumbling Windows</span>
                <span style={{ fontSize: '0.68rem', fontWeight: 700, color: 'var(--success-text)', background: 'var(--success-bg)', padding: '0.1rem 0.45rem', borderRadius: 'var(--radius-full)' }}>ACTIVE</span>
              </div>
              <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '4px' }}>
                Disjoint, fixed-size windows with incremental accumulator state.
              </p>
            </div>

            <div style={{ padding: '0.65rem 0.85rem', background: 'var(--bg-surface)', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border-color)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <span style={{ fontSize: '0.82rem', fontWeight: 700 }}>Sliding Windows</span>
                <span style={{ fontSize: '0.68rem', fontWeight: 700, color: 'var(--success-text)', background: 'var(--success-bg)', padding: '0.1rem 0.45rem', borderRadius: 'var(--radius-full)' }}>ACTIVE</span>
              </div>
              <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '4px' }}>
                Sliding windows are parsed and applied through the materialized-view API.
              </p>
            </div>

            <div style={{ padding: '0.65rem 0.85rem', background: 'var(--bg-surface)', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border-color)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <span style={{ fontSize: '0.82rem', fontWeight: 700 }}>Late-event SQL clauses</span>
                <span style={{ fontSize: '0.68rem', fontWeight: 700, color: 'var(--warning-text)', background: 'var(--warning-bg)', padding: '0.1rem 0.45rem', borderRadius: 'var(--radius-full)' }}>UNSUPPORTED</span>
              </div>
              <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '4px' }}>
                Watermark and lateness policy clauses are not supported by the SQL parser.
              </p>
            </div>

            <div style={{ padding: '0.65rem 0.85rem', background: 'var(--bg-surface)', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border-color)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <span style={{ fontSize: '0.82rem', fontWeight: 700 }}>SQL joins</span>
                <span style={{ fontSize: '0.68rem', fontWeight: 700, color: 'var(--warning-text)', background: 'var(--warning-bg)', padding: '0.1rem 0.45rem', borderRadius: 'var(--radius-full)' }}>UNSUPPORTED</span>
              </div>
              <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '4px' }}>
                The current compiler accepts a single source stream per statement.
              </p>
            </div>
          </div>
        </div>
      </div>

      {/* Main Workbench Grid */}
      <div className="continuous-workspace-grid">
        {/* Code Editor */}
        <div className="card">
          <div className="card-header">
            <h3>
              <Code size={16} color="var(--primary)" />
              <span>Continuous Query Definition</span>
            </h3>
            <div style={{ display: 'flex', gap: '0.5rem' }}>
              <button type="button" className="btn btn-sm btn-secondary" onClick={handleCopy}>
                {copied ? <Check size={14} color="var(--success)" /> : <Copy size={14} />}
                <span>{copied ? 'Copied' : 'Copy'}</span>
              </button>
            </div>
          </div>

          <div className="sql-editor-container" style={{ border: 'none', borderRadius: 0 }}>
            <div className="sql-editor-toolbar">
              <span style={{ color: '#9d99c0', fontSize: '0.75rem' }}>StreamView SQL backend compiler</span>
              <span style={{ color: '#9d99c0', fontSize: '0.75rem' }}>Compile to validate syntax</span>
            </div>
            <textarea
              className="sql-textarea"
              style={{ minHeight: '260px' }}
              value={sqlInput}
              placeholder="Select a backend stream and load a supported template, or enter StreamView SQL..."
              onChange={(event) => {
                setSqlInput(event.target.value);
                setActiveTemplate('Custom SQL');
                setExecutionError(null);
                setCompileResult(null);
                setQueryResult(null);
              }}
            />
            <div className="sql-editor-footer">
              <span style={{ fontSize: '0.75rem', color: '#9d99c0' }}>
                SELECT, CREATE MATERIALIZED VIEW, aggregates, GROUP BY, TUMBLING/SLIDING WINDOW
              </span>
              <div style={{ display: 'flex', gap: '0.65rem' }}>
                <button
                  type="button"
                  className="btn btn-sm btn-secondary"
                  onClick={handleCompile}
                  disabled={compiling || executing || !sqlInput.trim()}
                >
                  <Code size={14} />
                  <span>{compiling ? 'Compiling...' : 'Compile AST'}</span>
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-primary"
                  onClick={handleExecute}
                  disabled={compiling || executing || !sqlInput.trim()}
                >
                  <Play size={14} />
                  <span>{executing ? 'Executing...' : 'Execute Query'}</span>
                </button>
              </div>
            </div>
          </div>

          {/* Compilation / Execution Results */}
          {executionError && (
            <div style={{ padding: '1rem', borderTop: '1px solid var(--border-color)', backgroundColor: 'var(--danger-bg)' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', color: 'var(--danger)', fontWeight: 700, fontSize: '0.85rem' }}>
                <AlertCircle size={16} />
                <span>Compiler / Runtime Diagnostic</span>
              </div>
              <pre style={{ marginTop: '0.5rem', fontSize: '0.78rem', color: 'var(--danger-text)', whiteSpace: 'pre-wrap', fontFamily: 'var(--font-mono)' }}>
                {executionError}
              </pre>
            </div>
          )}

          {compileResult && !executionError && (
            <div style={{ padding: '1rem', borderTop: '1px solid var(--border-color)', backgroundColor: 'var(--success-bg)' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', color: 'var(--success-text)', fontWeight: 700, fontSize: '0.85rem' }}>
                <CheckCircle2 size={16} />
                <span>AST Compilation Successful</span>
              </div>
              <div style={{ marginTop: '0.5rem', fontSize: '0.78rem', color: 'var(--success-text)' }}>
                Validated statement type: <strong>{compileResult.statement_type}</strong>
              </div>
            </div>
          )}

          {queryResult && (
            <div style={{ padding: '1.25rem', borderTop: '1px solid var(--border-color)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.75rem' }}>
                <strong style={{ fontSize: '0.85rem', color: 'var(--text-main)' }}>
                  Execution Result ({queryResult.statement_type})
                </strong>
                {queryResult.plan_cached && (
                  <span style={{ fontSize: '0.7rem', color: 'var(--success-text)', background: 'var(--success-bg)', padding: '0.1rem 0.45rem', borderRadius: 'var(--radius-full)', fontWeight: 700 }}>
                    Plan Cache Hit
                  </span>
                )}
              </div>

              {queryResult.execution_plan && (
                <div style={{ padding: '0.65rem 0.85rem', background: 'var(--bg-subtle)', borderRadius: 'var(--radius-sm)', marginBottom: '0.85rem', fontSize: '0.75rem', fontFamily: 'var(--font-mono)' }}>
                  <strong style={{ color: 'var(--text-muted)' }}>Execution Plan: </strong>
                  {queryResult.execution_plan}
                </div>
              )}

              {queryResult.data && queryResult.data.rows && queryResult.data.rows.length > 0 ? (
                <div className="table-responsive" style={{ maxHeight: '200px', overflowY: 'auto' }}>
                  <table className="data-table">
                    <thead>
                      <tr>
                        {Object.keys(queryResult.data.rows[0]).map((col) => (
                          <th key={col}>{col}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {queryResult.data.rows.map((row, idx) => (
                        <tr key={idx}>
                          {Object.values(row).map((val, cIdx) => (
                            <td key={cIdx}>{typeof val === 'object' ? JSON.stringify(val) : String(val)}</td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <div style={{ fontSize: '0.8rem', color: 'var(--text-muted)', padding: '0.5rem 0' }}>
                  {queryResult.message || 'Statement applied. No tabular rows returned.'}
                </div>
              )}
            </div>
          )}
        </div>

        {/* Templates & Examples */}
        <div className="card">
          <div className="card-header">
            <h3>
              <Sliders size={16} color="var(--primary)" />
              <span>Query Templates &amp; Patterns</span>
            </h3>
          </div>
          <div className="card-body" style={{ padding: '1rem', display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            {templates.map((tpl, idx) => (
              <div
                key={idx}
                className={`continuous-template ${activeTemplate === tpl.title ? 'active' : ''}`}
                style={{
                  padding: '0.85rem 1rem',
                  borderRadius: 'var(--radius-sm)',
                  border: '1px solid var(--border-color)',
                  background: 'var(--bg-subtle)',
                  cursor: selectedStream && isSqlIdentifier(selectedStream.name) ? 'pointer' : 'not-allowed',
                  opacity: selectedStream && isSqlIdentifier(selectedStream.name) ? 1 : 0.6,
                  transition: 'all 0.15s ease',
                }}
                onClick={() => {
                  if (!selectedStream || compiling || executing) return;
                  const generatedSql = tpl.buildSql(selectedStream);
                  if (!generatedSql) return;
                  setSqlInput(generatedSql);
                  setActiveTemplate(tpl.title);
                  setExecutionError(null);
                  setCompileResult(null);
                  setQueryResult(null);
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                  <strong style={{ fontSize: '0.85rem', color: 'var(--text-main)' }}>{tpl.title}</strong>
                  <span
                    style={{
                      fontSize: '0.68rem',
                      fontWeight: 700,
                      padding: '0.1rem 0.45rem',
                      borderRadius: 'var(--radius-full)',
                      background:
                        tpl.status === 'Supported' ? 'var(--success-bg)' : 'var(--primary-subtle)',
                      color:
                        tpl.status === 'Supported' ? 'var(--success-text)' : 'var(--primary)',
                    }}
                  >
                    {tpl.status}
                  </span>
                </div>
                <p style={{ fontSize: '0.78rem', color: 'var(--text-muted)', marginTop: '0.35rem' }}>{tpl.desc}</p>
                <div style={{ marginTop: '0.5rem', display: 'flex', alignItems: 'center', gap: '0.35rem', color: 'var(--primary)', fontSize: '0.74rem', fontWeight: 600 }}>
                  <span>{selectedStream && isSqlIdentifier(selectedStream.name) ? 'Load generated SQL' : 'Select a compatible stream first'}</span>
                  <ArrowRight size={12} />
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* SQL Grammar Reference */}
      <div className="card">
        <div className="card-header">
          <h3>
            <Info size={16} color="var(--primary)" />
            <span>Backend SQL Syntax &amp; Execution</span>
          </h3>
        </div>
        <div className="card-body">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: '1.25rem' }}>
            <div>
              <strong style={{ fontSize: '0.85rem', color: 'var(--text-main)', display: 'block', marginBottom: '0.5rem' }}>
                Incremental Accumulators
              </strong>
              <ul style={{ fontSize: '0.8rem', color: 'var(--text-secondary)', paddingLeft: '1.25rem', lineHeight: 1.8 }}>
                <li><code>COUNT(*)</code> — Running event counter</li>
                <li><code>SUM(field)</code> — Cumulative floating or numeric sum</li>
                <li><code>AVG(field)</code> — Dynamic running mean via (sum / count)</li>
                <li><code>MIN(field)</code> — Bounded minimum value tracker</li>
                <li><code>MAX(field)</code> — Bounded maximum value tracker</li>
              </ul>
            </div>

            <div>
              <strong style={{ fontSize: '0.85rem', color: 'var(--text-main)', display: 'block', marginBottom: '0.5rem' }}>
                Windowing Semantics
              </strong>
              <ul style={{ fontSize: '0.8rem', color: 'var(--text-secondary)', paddingLeft: '1.25rem', lineHeight: 1.8 }}>
                <li><code>TUMBLING WINDOW 5 MINUTES</code> — Fixed-duration windows</li>
                <li><code>SLIDING WINDOW 10 MINUTES SLIDE 1 MINUTE</code> — Overlapping windows</li>
                <li>Window duration and slide are validated by the backend compiler.</li>
                <li>Late-event policy clauses are not part of the current SQL grammar.</li>
              </ul>
            </div>

            <div>
              <strong style={{ fontSize: '0.85rem', color: 'var(--text-main)', display: 'block', marginBottom: '0.5rem' }}>
                Execution Results
              </strong>
              <ul style={{ fontSize: '0.8rem', color: 'var(--text-secondary)', paddingLeft: '1.25rem', lineHeight: 1.8 }}>
                <li><code>SELECT</code> reads registered materialized-view data.</li>
                <li><code>CREATE MATERIALIZED VIEW</code> registers a backend view.</li>
                <li>Execution plan and cache status are shown when returned by the API.</li>
                <li>Use the backend diagnostic to identify unsupported syntax or sources.</li>
              </ul>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
