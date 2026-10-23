import React, { useState } from 'react';
import {
  Server,
  Shield,
  Palette,
  RefreshCw,
  CheckCircle2,
  AlertCircle,
  RotateCcw,
} from 'lucide-react';
import { useEngine } from '../context/EngineContext';
import { useTheme } from '../context/ThemeContext';
import { getApiBaseUrl, setCustomApiBaseUrl } from '../services/api';
import { StatusBadge } from '../components/common/StatusBadge';

export const Settings: React.FC = () => {
  const { state: engineState, refreshStatus } = useEngine();
  const { theme, setTheme } = useTheme();

  const [apiUrl, setApiUrl] = useState<string>(getApiBaseUrl());
  const [saveSuccess, setSaveSuccess] = useState<boolean>(false);
  const [testResult, setTestResult] = useState<{ ok: boolean; msg: string } | null>(null);
  const [testing, setTesting] = useState<boolean>(false);

  const handleSaveApiUrl = (e: React.FormEvent) => {
    e.preventDefault();
    setCustomApiBaseUrl(apiUrl);
    setSaveSuccess(true);
    setTimeout(() => setSaveSuccess(false), 3000);
    refreshStatus();
  };

  const handleResetApiUrl = () => {
    setCustomApiBaseUrl(null);
    const resetUrl = getApiBaseUrl();
    setApiUrl(resetUrl);
    setSaveSuccess(true);
    setTimeout(() => setSaveSuccess(false), 3000);
    refreshStatus();
  };

  const handleTestConnection = async () => {
    setTesting(true);
    setTestResult(null);
    try {
      await refreshStatus();
      if (engineState.isConnected) {
        setTestResult({
          ok: true,
          msg: `Successfully connected! Latency: ${engineState.latencyMs ?? 5}ms`,
        });
      } else {
        setTestResult({
          ok: false,
          msg: engineState.error || 'Connection failed.',
        });
      }
    } catch (err: any) {
      setTestResult({
        ok: false,
        msg: err.message || 'Connection failed.',
      });
    } finally {
      setTesting(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Settings &amp; Engine Configuration</h1>
          <p>Configure backend API endpoints, theme appearance, and verify server connectivity</p>
        </div>
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: '1.5rem', maxWidth: '850px' }}>
        
        {/* Backend Connection Card */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Server size={18} color="var(--primary)" />
              <h3>Backend API Connectivity</h3>
            </div>
            <StatusBadge
              status={engineState.isConnected ? 'ok' : 'offline'}
              label={engineState.isConnected ? 'Connected' : 'Offline'}
            />
          </div>
          <div className="card-body">
            <form onSubmit={handleSaveApiUrl}>
              <div className="form-group">
                <label className="form-label">StreamView Core API Base URL</label>
                <div style={{ display: 'flex', gap: '0.5rem' }}>
                  <input
                    type="url"
                    className="form-input"
                    value={apiUrl}
                    onChange={(e) => setApiUrl(e.target.value)}
                    placeholder="http://localhost:8080"
                    required
                  />
                  <button type="submit" className="btn btn-primary">
                    Save URL
                  </button>
                  <button
                    type="button"
                    className="btn btn-secondary"
                    onClick={handleResetApiUrl}
                    title="Reset to default (http://localhost:8080)"
                  >
                    <RotateCcw size={15} />
                    <span>Reset</span>
                  </button>
                </div>
                <span className="form-help">
                  Default source: <code>VITE_API_BASE_URL</code> environment variable (fallback: <code>http://localhost:8080</code>).
                </span>
              </div>

              {saveSuccess && (
                <div className="callout" style={{ backgroundColor: 'var(--success-bg)', color: 'var(--success)', borderColor: 'var(--success-border)', margin: '0.75rem 0' }}>
                  <CheckCircle2 size={16} />
                  <div>API endpoint updated successfully.</div>
                </div>
              )}

              <div style={{ marginTop: '1rem', display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
                <button
                  type="button"
                  className="btn btn-secondary"
                  onClick={handleTestConnection}
                  disabled={testing}
                >
                  <RefreshCw size={14} style={{ animation: testing ? 'spin 1s linear infinite' : 'none' }} />
                  <span>{testing ? 'Testing...' : 'Test Connection'}</span>
                </button>

                {engineState.lastChecked && (
                  <span style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>
                    Last pinged at {engineState.lastChecked.toLocaleTimeString()}
                  </span>
                )}
              </div>

              {testResult && (
                <div
                  className="callout"
                  style={{
                    backgroundColor: testResult.ok ? 'var(--success-bg)' : 'var(--danger-bg)',
                    color: testResult.ok ? 'var(--success)' : 'var(--danger)',
                    borderColor: testResult.ok ? 'var(--success-border)' : 'var(--danger-border)',
                    marginTop: '0.75rem',
                  }}
                >
                  {testResult.ok ? <CheckCircle2 size={16} /> : <AlertCircle size={16} />}
                  <div>{testResult.msg}</div>
                </div>
              )}
            </form>
          </div>
        </div>

        {/* Runtime Diagnostics (Zero Secrets Exposed) */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Shield size={18} color="var(--primary)" />
              <h3>Server Runtime Information &amp; Safe Config</h3>
            </div>
            <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)' }}>Zero Secrets Exposed</span>
          </div>
          <div className="table-container">
            <table className="data-table">
              <tbody>
                <tr>
                  <td style={{ fontWeight: 600, width: '220px' }}>Service Name</td>
                  <td style={{ fontFamily: 'var(--font-mono)' }}>
                    {engineState.statusData?.service || 'streamview'}
                  </td>
                </tr>
                <tr>
                  <td style={{ fontWeight: 600 }}>Engine Version</td>
                  <td style={{ fontFamily: 'var(--font-mono)' }}>
                    {engineState.statusData?.version || '0.1.0'}
                  </td>
                </tr>
                <tr>
                  <td style={{ fontWeight: 600 }}>Active Streams</td>
                  <td style={{ fontFamily: 'var(--font-mono)' }}>
                    {engineState.statusData?.active_streams ?? 'N/A'}
                  </td>
                </tr>
                <tr>
                  <td style={{ fontWeight: 600 }}>Active Materialized Views</td>
                  <td style={{ fontFamily: 'var(--font-mono)' }}>
                    {engineState.statusData?.active_views ?? 'N/A'}
                  </td>
                </tr>
                <tr>
                  <td style={{ fontWeight: 600 }}>Current Server Time</td>
                  <td style={{ fontFamily: 'var(--font-mono)' }}>
                    {engineState.statusData?.timestamp ? new Date(engineState.statusData.timestamp).toUTCString() : 'N/A'}
                  </td>
                </tr>
                <tr>
                  <td style={{ fontWeight: 600 }}>CORS Access Policy</td>
                  <td>
                    <span style={{ color: 'var(--success)', fontWeight: 600, fontSize: '0.78rem' }}>
                      Enabled (Wildcard origin allowed for local dev)
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        {/* Appearance Settings */}
        <div className="card">
          <div className="card-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <Palette size={18} color="var(--primary)" />
              <h3>Appearance &amp; Theme</h3>
            </div>
          </div>
          <div className="card-body">
            <div style={{ display: 'flex', gap: '1rem' }}>
              <button
                type="button"
                className={`btn ${theme === 'light' ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => setTheme('light')}
                style={{ flex: 1, padding: '0.85rem' }}
              >
                <span>Clean Light Theme (Default)</span>
              </button>
              <button
                type="button"
                className={`btn ${theme === 'dark' ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => setTheme('dark')}
                style={{ flex: 1, padding: '0.85rem' }}
              >
                <span>Modern Dark Mode</span>
              </button>
            </div>
          </div>
        </div>

      </div>
    </div>
  );
};
