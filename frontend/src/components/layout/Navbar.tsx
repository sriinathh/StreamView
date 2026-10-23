import React from 'react';
import { useLocation } from 'react-router-dom';
import { Menu, RefreshCw, Sun, Moon, Radio } from 'lucide-react';
import { useTheme } from '../../context/ThemeContext';
import { useEngine } from '../../context/EngineContext';
import { getApiBaseUrl } from '../../services/api';

interface NavbarProps {
  onToggleMobileSidebar: () => void;
}

export const Navbar: React.FC<NavbarProps> = ({ onToggleMobileSidebar }) => {
  const { theme, toggleTheme } = useTheme();
  const { state, refreshStatus } = useEngine();
  const location = useLocation();

  const getPageTitle = (path: string): string => {
    switch (path) {
      case '/':
        return 'System Overview';
      case '/streams':
        return 'Registered Streams';
      case '/views':
        return 'Materialized Views';
      case '/query':
        return 'Query Explorer';
      case '/monitoring':
        return 'Telemetry & Metrics';
      case '/settings':
        return 'Engine Settings';
      default:
        return 'Dashboard';
    }
  };

  return (
    <header className="top-navbar">
      <div className="navbar-left">
        <button
          type="button"
          className="btn-icon-only"
          onClick={onToggleMobileSidebar}
          style={{ display: 'none' }}
          aria-label="Toggle Navigation"
        >
          <Menu size={18} />
        </button>
        <span className="page-title-crumb">{getPageTitle(location.pathname)}</span>
      </div>

      <div className="navbar-right">
        {state.isConnected && state.latencyMs !== null && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.4rem',
              fontSize: '0.75rem',
              color: 'var(--text-muted)',
              backgroundColor: 'var(--bg-subtle)',
              padding: '0.25rem 0.6rem',
              borderRadius: 'var(--radius-sm)',
              border: '1px solid var(--border-color)',
              fontFamily: 'var(--font-mono)',
            }}
            title={`Connected to ${getApiBaseUrl()}`}
          >
            <Radio size={12} color="var(--success)" />
            <span>{state.latencyMs}ms</span>
          </div>
        )}

        <button
          type="button"
          className="btn-icon-only"
          onClick={() => refreshStatus()}
          title="Refresh Engine Status"
          aria-label="Refresh Status"
        >
          <RefreshCw
            size={16}
            style={{
              animation: state.isChecking ? 'spin 1s linear infinite' : 'none',
            }}
          />
        </button>

        <button
          type="button"
          className="btn-icon-only"
          onClick={toggleTheme}
          title={theme === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode'}
          aria-label="Toggle Theme"
        >
          {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
        </button>
      </div>

      <style>{`
        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
        @media (max-width: 900px) {
          .top-navbar .btn-icon-only {
            display: inline-flex !important;
          }
        }
      `}</style>
    </header>
  );
};
