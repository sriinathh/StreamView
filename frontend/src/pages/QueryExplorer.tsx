import React, { useState, useEffect } from 'react';
import { Link } from 'react-router-dom';
import {
  Terminal,
  Play,
  Layers,
  Clock,
  Sparkles,
  CheckCircle2,
  AlertCircle,
  FileCode,
  Table,
  Cpu,
  Trash2,
  Copy,
  Check,
  History,
  RotateCcw,
  Zap,
  Database,
  Gauge,
  Keyboard,
  Search,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { SQLQueryResult, View } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { ExportActions } from '../components/common/ExportActions';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';

interface QueryHistoryItem {
  id: string;
  sql: string;
  timestamp: string;
  status: 'success' | 'error';
  durationMs: number;
}

const STORAGE_KEY_HISTORY = 'streamview_sql_history';

export const QueryExplorer: React.FC = () => {
  const { state: engineState } = useEngine();
  const [sqlQuery, setSqlQuery] = useState('');

  const [availableViews, setAvailableViews] = useState<View[]>([]);
  const [viewsLoading, setViewsLoading] = useState(true);
  const [viewsError, setViewsError] = useState('');
  const [selectedView, setSelectedView] = useState('');
  const [executing, setExecuting] = useState(false);
  const [compiling, setCompiling] = useState(false);
  const [executionResult, setExecutionResult] = useState<SQLQueryResult | null>(null);
  const [compileResult, setCompileResult] = useState<{ valid: boolean; statement_type: string; ast: Record<string, any> } | null>(null);
  const [executionError, setExecutionError] = useState<string | null>(null);
  const [executionDurationMs, setExecutionDurationMs] = useState<number | null>(null);
  const [activeTab, setActiveTab] = useState<'results' | 'ast' | 'history'>('results');
  const [copiedQuery, setCopiedQuery] = useState(false);
  const [history, setHistory] = useState<QueryHistoryItem[]>(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY_HISTORY);
      return saved ? JSON.parse(saved) : [];
    } catch {
      return [];
    }
  });

  // Toasts
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    const id = Math.random().toString(36).substring(2, 9);
    setToasts((prev) => [...prev, { id, type, title, message }]);
  };
  const dismissToast = (id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  };

  useEffect(() => {
    const loadViews = async () => {
      try {
        const views = await StreamViewAPI.getViews();
        setAvailableViews(views);
        setSelectedView((current) =>
          views.some((view) => view.name === current) ? current : views[0]?.name || ''
        );
        setViewsError('');
      } catch (err) {
        setViewsError(parseApiError(err));
      } finally {
        setViewsLoading(false);
      }
    };
    void loadViews();
    const refreshTimer = window.setInterval(loadViews, 5000);
    return () => window.clearInterval(refreshTimer);
  }, []);

  useEffect(() => {
    const handleShortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
        event.preventDefault();
        if (!executing && !compiling && sqlQuery.trim()) {
          void handleRunQuery();
        }
      }
    };
    window.addEventListener('keydown', handleShortcut);
    return () => window.removeEventListener('keydown', handleShortcut);
  }, [sqlQuery, executing, compiling]);

  const saveHistory = (sql: string, status: 'success' | 'error', durationMs: number) => {
    const item: QueryHistoryItem = {
      id: `hist-${Date.now()}`,
      sql,
      timestamp: new Date().toLocaleTimeString(),
      status,
      durationMs,
    };
    const updated = [item, ...history.filter((h) => h.sql !== sql)].slice(0, 15);
    setHistory(updated);
    try {
      localStorage.setItem(STORAGE_KEY_HISTORY, JSON.stringify(updated));
    } catch {
      // ignore
    }
  };

  const clearHistory = () => {
    setHistory([]);
    try {
      localStorage.removeItem(STORAGE_KEY_HISTORY);
    } catch {
      // ignore
    }
    addToast('info', 'History Cleared', 'Local query history was reset');
  };

  const sampleQueries = availableViews.map((view) => ({
    title: `Select ${view.name}`,
    sql: `SELECT *\nFROM ${view.name}\nLIMIT 25;\n`,
  }));

  // Execute SQL statement
  const handleRunQuery = async () => {
    if (!sqlQuery.trim()) return;
    setExecuting(true);
    setExecutionError(null);
    setExecutionResult(null);
    setCompileResult(null);
    setActiveTab('results');

    const start = performance.now();
    try {
      const res = await StreamViewAPI.executeQuery(sqlQuery.trim());
      const duration = Math.round(performance.now() - start);
      setExecutionDurationMs(duration);
      setExecutionResult(res);
      saveHistory(sqlQuery.trim(), 'success', duration);
      addToast(
        'success',
        'Query Executed',
        res.message || `${res.statement_type} query executed in ${duration}ms`
      );
    } catch (err) {
      const duration = Math.round(performance.now() - start);
      setExecutionDurationMs(duration);
      const errMsg = parseApiError(err);
      setExecutionError(errMsg);
      saveHistory(sqlQuery.trim(), 'error', duration);
      addToast('error', 'Execution Error', errMsg);
    } finally {
      setExecuting(false);
    }
  };

  // Compile / Validate SQL statement
  const handleCompileQuery = async () => {
    if (!sqlQuery.trim()) return;
    setCompiling(true);
    setExecutionError(null);
    setCompileResult(null);
    setExecutionResult(null);
    try {
      const res = await StreamViewAPI.compileQuery(sqlQuery.trim());
      setCompileResult(res);
      setActiveTab('ast');
      addToast('success', 'Syntax Valid', `Compiled ${res.statement_type} statement successfully`);
    } catch (err) {
      setCompileResult(null);
      setExecutionError(parseApiError(err));
      addToast('error', 'Syntax Error', parseApiError(err));
    } finally {
      setCompiling(false);
    }
  };

  const handleCopyQuery = () => {
    navigator.clipboard.writeText(sqlQuery);
    setCopiedQuery(true);
    setTimeout(() => setCopiedQuery(false), 2000);
  };

  const lineCount = sqlQuery.split('\n').length;
  const charCount = sqlQuery.length;
  const queryType = sqlQuery.trim().split(/\s+/)[0]?.toUpperCase() || 'EMPTY';
  const resultRows = executionResult?.data?.rows?.length ?? 0;
  const loadViewQuery = (viewName: string) => {
    setSelectedView(viewName);
    setSqlQuery(`SELECT *\nFROM ${viewName}\nLIMIT 25;\n`);
    setExecutionError(null);
    setCompileResult(null);
    setExecutionResult(null);
    setActiveTab('results');
  };

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={dismissToast} />

      <div className="page-header">
        <div className="page-header-info">
          <h1>SQL Workbench</h1>
          <p>Compile StreamView SQL and run it against the live materialized-view catalog.</p>
        </div>
        <div className="page-actions no-print">
          <Link to="/continuous-sql" className="btn btn-secondary">
            <Zap size={15} />
            <span>Continuous SQL Specs</span>
          </Link>
          <Link to="/views" className="btn btn-primary">
            <Layers size={15} />
            <span>Materialized Views</span>
          </Link>
        </div>
      </div>

      <div className="workbench-metrics">
        <div className="workbench-status-card accent-purple">
          <div className="workbench-status-icon"><Terminal size={17} /></div>
          <div><span>Query mode</span><strong>{queryType}</strong><small>{lineCount} lines · {charCount} chars</small></div>
        </div>
        <div className="workbench-status-card accent-blue">
          <div className="workbench-status-icon"><Database size={17} /></div>
          <div><span>Available views</span><strong>{availableViews.length}</strong><small>{engineState.isConnected ? 'Live catalog' : 'Backend offline'}</small></div>
        </div>
        <div className="workbench-status-card accent-green">
          <div className="workbench-status-icon"><Gauge size={17} /></div>
          <div><span>Last execution</span><strong>{executionDurationMs !== null ? `${executionDurationMs} ms` : 'Ready'}</strong><small>{resultRows ? `${resultRows} rows returned` : 'No result loaded'}</small></div>
        </div>
        <div className="workbench-status-card accent-amber">
          <div className="workbench-status-icon"><Keyboard size={17} /></div>
          <div><span>Fast run</span><strong>Ctrl + Enter</strong><small>Compile and execute query</small></div>
        </div>
      </div>
      {viewsError && (
        <div className="advanced-error" role="alert" style={{ marginBottom: '1rem' }}>
          <AlertCircle size={16} />
          <span>Could not refresh the materialized-view catalog: {viewsError}</span>
        </div>
      )}

      {/* SQL Editor Surface */}
      <div className="card" style={{ marginBottom: '1.5rem' }}>
        <div className="sql-editor-container">
          <div className="sql-editor-toolbar">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', color: '#c4b5fd' }}>
                <Terminal size={15} />
                <span style={{ fontWeight: 700 }}>StreamView SQL Editor</span>
              </div>
              <span style={{ color: '#475569' }}>&bull;</span>
              <span style={{ color: '#94a3b8', fontSize: '0.74rem' }}>POST /api/v1/query/compile &amp; execute</span>
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
              {engineState.isConnected ? (
                <span style={{ color: 'var(--success)', fontSize: '0.72rem', display: 'flex', alignItems: 'center', gap: '0.3rem', fontWeight: 600 }}>
                  <span className="status-dot" style={{ backgroundColor: 'var(--success)' }} />
                  <span>Engine Online</span>
                </span>
              ) : (
                <span style={{ color: 'var(--danger)', fontSize: '0.72rem', display: 'flex', alignItems: 'center', gap: '0.3rem' }}>
                  <Clock size={12} />
                  <span>Engine Offline</span>
                </span>
              )}
              <button
                type="button"
                className="btn-ghost"
                style={{ padding: '0.2rem 0.5rem', fontSize: '0.74rem', color: '#94a3b8' }}
                onClick={handleCopyQuery}
                title="Copy SQL"
              >
                {copiedQuery ? <Check size={13} color="var(--success)" /> : <Copy size={13} />}
                <span style={{ marginLeft: '4px' }}>{copiedQuery ? 'Copied' : 'Copy'}</span>
              </button>
            </div>
          </div>

          <div className="workbench-editor-tools">
            <div className="workbench-view-picker">
              <Database size={14} />
              <label htmlFor="active-view">Active view</label>
              <select
                id="active-view"
                value={selectedView}
                onChange={(event) => loadViewQuery(event.target.value)}
                disabled={availableViews.length === 0 || executing || compiling}
              >
                <option value="">Select a materialized view</option>
                {availableViews.map((view) => <option key={view.id} value={view.name}>{view.name}</option>)}
              </select>
              <span className="workbench-view-count">
                {viewsLoading ? 'Loading catalog...' : `${availableViews.length} loaded`}
              </span>
            </div>
            <button
              type="button"
              className="workbench-insert-button"
              onClick={() => selectedView && loadViewQuery(selectedView)}
              disabled={!selectedView || executing || compiling}
            >
              <Search size={13} />
              <span>Load SELECT</span>
            </button>
          </div>

          <textarea
            className="sql-textarea"
            value={sqlQuery}
            onChange={(e) => {
              setSqlQuery(e.target.value);
              setExecutionError(null);
              setCompileResult(null);
              setExecutionResult(null);
            }}
            placeholder="Type your continuous SQL statement here..."
            spellCheck={false}
            style={{ minHeight: '190px' }}
          />

          <div className="sql-editor-footer">
            <div style={{ display: 'flex', alignItems: 'center', gap: '1rem', fontSize: '0.75rem', color: '#94a3b8' }}>
              <span>Lines: {lineCount}</span>
              <span>Characters: {charCount}</span>
              {executionDurationMs !== null && (
                <span style={{ color: '#6ee7b7' }}>Latency: {executionDurationMs}ms</span>
              )}
              {executionResult?.plan_cached && (
                <span style={{ color: '#a78bfa', fontWeight: 600 }}>✓ Plan Cached</span>
              )}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: '0.6rem' }}>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => {
                  setSqlQuery('');
                  setExecutionError(null);
                  setCompileResult(null);
                  setExecutionResult(null);
                }}
                disabled={executing || compiling}
                title="Clear editor"
              >
                <Trash2 size={13} />
                <span>Clear</span>
              </button>

              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={handleCompileQuery}
                disabled={compiling || executing || !sqlQuery.trim()}
                title="Compile and validate query AST"
              >
                <FileCode size={13} />
                <span>{compiling ? 'Compiling...' : 'Compile AST'}</span>
              </button>

              <button
                type="button"
                className="btn btn-sm btn-primary"
                onClick={handleRunQuery}
                disabled={executing || compiling || !sqlQuery.trim()}
                title="Execute query over materialized views"
              >
                <Play size={13} />
                <span>{executing ? 'Executing...' : 'Run Query'}</span>
              </button>
            </div>
          </div>
        </div>
      </div>

      {/* Query Templates Quick Bar */}
      <div className="card" style={{ marginBottom: '1.5rem' }}>
        <div className="card-header">
          <div>
            <h3>
              <Sparkles size={16} color="var(--primary)" />
              <span>Query Templates &amp; Quick Snippets</span>
            </h3>
            <p>Snippets are generated from the live materialized-view catalog</p>
          </div>
        </div>
        <div className="card-body" style={{ padding: '0.85rem 1.25rem' }}>
          <div style={{ display: 'flex', gap: '0.65rem', flexWrap: 'wrap' }}>
            {sampleQueries.map((item) => (
              <button
                key={item.title}
                type="button"
                className="filter-pill"
                onClick={() => {
                  setSqlQuery(item.sql);
                  setExecutionError(null);
                  setCompileResult(null);
                  setExecutionResult(null);
                }}
                title="Load into editor"
              >
                <span>{item.title}</span>
              </button>
            ))}
            {!viewsLoading && availableViews.length === 0 && (
              <span style={{ color: 'var(--text-muted)', fontSize: '0.8rem' }}>
                {viewsError ? 'Catalog unavailable; retrying automatically.' : 'No views yet. Create one from Continuous SQL or the Views page.'}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* Results / AST / History Panel */}
      <div className="card">
        <div className="card-header">
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
            <div style={{ display: 'flex', gap: '4px' }}>
              <button
                type="button"
                className={`filter-pill ${activeTab === 'results' ? 'active' : ''}`}
                onClick={() => setActiveTab('results')}
              >
                <Table size={13} style={{ marginRight: '4px' }} />
                <span>Results</span>
              </button>
              <button
                type="button"
                className={`filter-pill ${activeTab === 'ast' ? 'active' : ''}`}
                onClick={() => setActiveTab('ast')}
              >
                <Cpu size={13} style={{ marginRight: '4px' }} />
                <span>Compiled AST</span>
              </button>
              <button
                type="button"
                className={`filter-pill ${activeTab === 'history' ? 'active' : ''}`}
                onClick={() => setActiveTab('history')}
              >
                <History size={13} style={{ marginRight: '4px' }} />
                <span>History ({history.length})</span>
              </button>
            </div>
          </div>

          {executionResult?.data?.rows && executionResult.data.rows.length > 0 && (
            <ExportActions
              filename="streamview-query-results"
              data={executionResult.data.rows}
            />
          )}
        </div>

        <div className="card-body" style={{ padding: 0 }}>
          {/* Error Banner */}
          {executionError && (
            <div style={{ padding: '1.25rem', backgroundColor: 'var(--danger-bg)', borderBottom: '1px solid var(--danger-border)' }}>
              <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.75rem' }}>
                <AlertCircle size={18} color="var(--danger)" style={{ flexShrink: 0, marginTop: '2px' }} />
                <div>
                  <strong style={{ color: 'var(--danger)', fontSize: '0.9rem' }}>SQL Diagnostic Error</strong>
                  <pre style={{ marginTop: '0.45rem', fontSize: '0.8rem', color: 'var(--danger-text)', whiteSpace: 'pre-wrap', fontFamily: 'var(--font-mono)' }}>
                    {executionError}
                  </pre>
                </div>
              </div>
            </div>
          )}

          {/* Results Tab */}
          {activeTab === 'results' && (
            <div>
              {executionResult?.execution_plan && (
                <div style={{ padding: '0.75rem 1.25rem', backgroundColor: 'var(--bg-subtle)', borderBottom: '1px solid var(--border-color)', display: 'flex', alignItems: 'center', gap: '0.5rem', fontSize: '0.78rem', fontFamily: 'var(--font-mono)' }}>
                  <Cpu size={13} color="var(--primary)" />
                  <strong style={{ color: 'var(--text-muted)' }}>Execution Plan:</strong>
                  <span style={{ color: 'var(--text-main)' }}>{executionResult.execution_plan}</span>
                </div>
              )}

              {executionResult?.data?.rows && executionResult.data.rows.length > 0 ? (
                <div className="table-responsive" style={{ border: 'none' }}>
                  <table className="data-table">
                    <thead>
                      <tr>
                        {Object.keys(executionResult.data.rows[0]).map((col) => (
                          <th key={col} style={{ textTransform: 'capitalize' }}>
                            {col}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {executionResult.data.rows.map((row, idx) => (
                        <tr key={idx}>
                          {Object.values(row).map((val, cIdx) => (
                            <td key={cIdx}>
                              {val === null || val === undefined ? (
                                <span style={{ color: 'var(--text-dim)', fontStyle: 'italic' }}>null</span>
                              ) : typeof val === 'number' ? (
                                <span style={{ fontFamily: 'var(--font-mono)', fontWeight: 600, color: 'var(--success)' }}>
                                  {val.toLocaleString()}
                                </span>
                              ) : typeof val === 'object' ? (
                                <code style={{ fontSize: '0.75rem' }}>{JSON.stringify(val)}</code>
                              ) : (
                                String(val)
                              )}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <div style={{ textAlign: 'center', padding: '3.5rem 1.5rem', color: 'var(--text-muted)' }}>
                  <Terminal size={32} style={{ marginBottom: '0.75rem', color: 'var(--text-dim)' }} />
                  <p style={{ fontSize: '0.9rem' }}>
                    {executionResult?.message || 'No rows returned. Execute a SELECT statement to preview materialized records.'}
                  </p>
                </div>
              )}
            </div>
          )}

          {/* AST Tab */}
          {activeTab === 'ast' && (
            <div style={{ padding: '1.25rem' }}>
              {compileResult ? (
                <div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '0.75rem' }}>
                    <CheckCircle2 size={16} color="var(--success)" />
                    <strong style={{ fontSize: '0.88rem', color: 'var(--text-main)' }}>
                      Valid AST ({compileResult.statement_type})
                    </strong>
                  </div>
                  <pre
                    style={{
                      padding: '1rem',
                      borderRadius: 'var(--radius-sm)',
                      backgroundColor: 'var(--code-bg)',
                      color: 'var(--code-text)',
                      fontFamily: 'var(--font-mono)',
                      fontSize: '0.82rem',
                      lineHeight: 1.5,
                      maxHeight: '400px',
                      overflowY: 'auto',
                    }}
                  >
                    {JSON.stringify(compileResult.ast, null, 2)}
                  </pre>
                </div>
              ) : (
                <div style={{ textAlign: 'center', padding: '3rem 1.5rem', color: 'var(--text-muted)' }}>
                  <FileCode size={32} style={{ marginBottom: '0.75rem', color: 'var(--text-dim)' }} />
                  <p style={{ fontSize: '0.9rem' }}>
                    Click "Compile AST" to inspect the syntax tree generated by the StreamView Go compiler.
                  </p>
                </div>
              )}
            </div>
          )}

          {/* History Tab */}
          {activeTab === 'history' && (
            <div style={{ padding: '1rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.75rem' }}>
                <strong style={{ fontSize: '0.85rem' }}>Recent Queries in this session</strong>
                {history.length > 0 && (
                  <button type="button" className="btn btn-sm btn-ghost" onClick={clearHistory}>
                    <Trash2 size={12} />
                    <span>Clear History</span>
                  </button>
                )}
              </div>

              {history.length === 0 ? (
                <p style={{ color: 'var(--text-muted)', fontSize: '0.82rem', textAlign: 'center', padding: '2rem 0' }}>
                  No previous queries executed yet.
                </p>
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.65rem' }}>
                  {history.map((item) => (
                    <div
                      key={item.id}
                      style={{
                        padding: '0.75rem 1rem',
                        background: 'var(--bg-subtle)',
                        borderRadius: 'var(--radius-sm)',
                        border: '1px solid var(--border-color)',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: '1rem',
                      }}
                    >
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '3px' }}>
                          <span
                            style={{
                              fontSize: '0.65rem',
                              fontWeight: 700,
                              color: item.status === 'success' ? 'var(--success-text)' : 'var(--danger-text)',
                              background: item.status === 'success' ? 'var(--success-bg)' : 'var(--danger-bg)',
                              padding: '0.1rem 0.4rem',
                              borderRadius: 'var(--radius-full)',
                            }}
                          >
                            {item.status.toUpperCase()} ({item.durationMs}ms)
                          </span>
                          <span style={{ fontSize: '0.7rem', color: 'var(--text-muted)' }}>{item.timestamp}</span>
                        </div>
                        <code style={{ fontSize: '0.78rem', color: 'var(--text-main)', display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {item.sql}
                        </code>
                      </div>
                      <button
                        type="button"
                        className="btn btn-sm btn-secondary"
                        onClick={() => {
                          setSqlQuery(item.sql);
                          setActiveTab('results');
                        }}
                      >
                        <RotateCcw size={12} />
                        <span>Load</span>
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
