import React, { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate, Link } from 'react-router-dom';
import {
  Menu,
  RefreshCw,
  Sun,
  Moon,
  Bell,
  Search,
  ChevronDown,
  ChevronRight,
  CheckCircle2,
  AlertTriangle,
  WifiOff,
  Radio,
} from 'lucide-react';
import { useTheme } from '../../context/ThemeContext';
import { useEngine } from '../../context/EngineContext';
import { useAuth } from '../../context/AuthContext';
import { SAAS_ENABLED } from '../../services/api';

interface NavbarProps {
  onToggleMobileSidebar: () => void;
}

export const Navbar: React.FC<NavbarProps> = ({ onToggleMobileSidebar }) => {
  const { theme, toggleTheme } = useTheme();
  const { state, refreshStatus } = useEngine();
  const { account, logout } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const [searchQuery, setSearchQuery] = useState('');
  const [showNotifications, setShowNotifications] = useState(false);
  const [showProfileMenu, setShowProfileMenu] = useState(false);
  const [refreshMessage, setRefreshMessage] = useState<string | null>(null);
  const [logoutError, setLogoutError] = useState('');
  const searchInputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const handleShortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        searchInputRef.current?.focus();
      }
    };
    window.addEventListener('keydown', handleShortcut);
    return () => window.removeEventListener('keydown', handleShortcut);
  }, []);

  const getPageMeta = (path: string): { title: string; subtitle: string; crumb: string } => {
    switch (path) {
      case '/app':
        return {
          title: 'Dashboard',
          subtitle: 'Real-time streaming, continuous SQL processing, and materialized view analytics.',
          crumb: 'Dashboard',
        };
      case '/streams':
        return {
          title: 'Stream Catalog',
          subtitle: 'Manage, monitor, and inspect your event streams.',
          crumb: 'Streams',
        };
      case '/views':
        return {
          title: 'Materialized Views',
          subtitle: 'Create, manage, and monitor incrementally maintained data views.',
          crumb: 'Materialized Views',
        };
      case '/sql-workbench':
      case '/query':
        return {
          title: 'SQL Workbench',
          subtitle: 'Write, compile, execute and inspect streaming SQL queries.',
          crumb: 'SQL Workbench',
        };
      case '/continuous-sql':
        return {
          title: 'Continuous SQL Engine',
          subtitle: 'Define and manage continuous queries over incoming event streams.',
          crumb: 'Continuous SQL',
        };
      case '/pipeline-builder':
        return { title: 'Pipeline Builder', subtitle: 'Design visual stream processing workflows.', crumb: 'Pipeline Builder' };
      case '/event-replay':
        return { title: 'Event Replay', subtitle: 'Inspect historical events and prepare recovery workflows.', crumb: 'Event Replay' };
      case '/schema-registry':
        return { title: 'Schema Registry', subtitle: 'Manage event contracts and schema evolution.', crumb: 'Schema Registry' };
      case '/query-profiler':
        return { title: 'Query Profiler', subtitle: 'Validate SQL and inspect compiler-backed analysis.', crumb: 'Query Profiler' };
      case '/observability':
        return { title: 'Advanced Observability', subtitle: 'Monitor supported platform telemetry and service health.', crumb: 'Observability' };
      case '/stream-insights':
        return {
          title: 'AI-Powered Stream Insights',
          subtitle: 'Analyze streaming activity and identify unusual patterns.',
          crumb: 'Stream Insights (AI)',
        };
      case '/dlq':
        return {
          title: 'Dead Letter Queue',
          subtitle: 'Inspect failed events and manage supported recovery operations.',
          crumb: 'Dead Letter Queue',
        };
      case '/events':
        return {
          title: 'Event Explorer',
          subtitle: 'Search, inspect and debug events flowing through StreamView.',
          crumb: 'Event Explorer',
        };
      case '/monitoring':
        return {
          title: 'System Monitoring',
          subtitle: 'Observe the health and performance of the StreamView engine.',
          crumb: 'Monitoring',
        };
      case '/settings':
        return {
          title: 'Settings',
          subtitle: 'Manage application preferences and inspect engine configuration.',
          crumb: 'Settings',
        };
      default:
        return {
          title: 'Dashboard',
          subtitle: 'Real-time streaming, continuous SQL processing, and materialized view analytics.',
          crumb: 'Dashboard',
        };
    }
  };

  const handleLogout = async () => {
    setLogoutError('');
    try {
      await logout();
      navigate('/login', { replace: true });
    } catch (requestError) {
      setLogoutError(requestError instanceof Error ? requestError.message : 'Could not sign out.');
    }
  };

  const handleSearchKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' && searchQuery.trim()) {
      const q = searchQuery.toLowerCase().trim();
      if (q.includes('stream')) navigate('/streams');
      else if (q.includes('view')) navigate('/views');
      else if (q.includes('sql') || q.includes('query')) navigate('/sql-workbench');
      else if (q.includes('event')) navigate('/events');
      else if (q.includes('monitor') || q.includes('health')) navigate('/monitoring');
      else if (q.includes('dlq') || q.includes('dead')) navigate('/dlq');
      else if (q.includes('insight') || q.includes('ai')) navigate('/stream-insights');
      else navigate(`/events?search=${encodeURIComponent(searchQuery)}`);
    }
  };

  const handleRefresh = async () => {
    setRefreshMessage(null);
    await refreshStatus();
    setRefreshMessage('Engine status updated');
    window.setTimeout(() => setRefreshMessage(null), 2400);
  };

  const notificationItems = state.isConnected
    ? [
        {
          title: 'Engine online',
          message: `REST API responded in ${state.latencyMs ?? '—'} ms.`,
          tone: 'success',
        },
        {
          title: 'Storage connectivity',
          message: `PostgreSQL ${state.statusData?.database === 'connected' ? 'connected' : 'unavailable'} · Redis ${state.statusData?.redis === 'connected' ? 'connected' : 'unavailable'}.`,
          tone: 'info',
        },
      ]
    : [
        {
          title: 'Engine offline',
          message: state.error || 'Start the StreamView backend to resume live monitoring.',
          tone: 'danger',
        },
        {
          title: 'Telemetry paused',
          message: 'Dashboard data will refresh automatically when the engine becomes reachable.',
          tone: 'warning',
        },
      ];

  const { title, subtitle, crumb } = getPageMeta(location.pathname);
  const isDashboard = location.pathname === '/app';

  return (
    <header className={`top-navbar no-print ${isDashboard ? 'dashboard-navbar' : 'context-navbar'}`}>
      {/* Left: Breadcrumbs + Title + Description */}
      <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
        <button
          type="button"
          className="header-action-btn mobile-menu-btn"
          onClick={onToggleMobileSidebar}
          aria-label="Toggle Navigation"
          style={{ display: 'none' }}
        >
          <Menu size={16} />
        </button>

        <div className="navbar-left">
          <div className="navbar-brand-lockup">
            <Link to="/app" className="navbar-brand-mark" aria-label="Go to StreamView dashboard">
              <Radio size={17} />
            </Link>
            <div className="navbar-brand-copy">
              <Link to="/app" className="navbar-brand-name">StreamView</Link>
              <span className="navbar-brand-version">LIVE WORKSPACE</span>
            </div>
          </div>
          <div className="navbar-breadcrumb">
            {!isDashboard && <><ChevronRight size={11} color="var(--border)" /><span>{crumb}</span></>}
          </div>

          {isDashboard && (
            <>
              <h1 className="navbar-left-title">{title}</h1>
              <p className="navbar-left-subtitle">{subtitle}</p>
            </>
          )}
        </div>
      </div>

      {/* Right: Global search, Ctrl+K, Refresh, Notifications, Theme, User Avatar */}
      <div className="navbar-right">
        {/* Global Search with Ctrl + K */}
        <div className="global-search-wrap">
          <Search size={14} className="global-search-icon" />
          <input
            ref={searchInputRef}
            type="text"
            className="global-search-input"
            placeholder="Search streams, views, SQL..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            onKeyDown={handleSearchKeyDown}
          />
          <span className="global-search-shortcut">Ctrl + K</span>
        </div>

        {/* Refresh Engine Diagnostics Button */}
        <button
          type="button"
          className="header-action-btn"
          onClick={() => void handleRefresh()}
          disabled={state.isChecking}
          title="Refresh Engine Diagnostics"
          aria-label="Refresh Engine"
        >
          <RefreshCw
            size={14}
            style={{
              animation: state.isChecking ? 'spin 1s linear infinite' : 'none',
            }}
          />
        </button>
        {refreshMessage && <span className="navbar-refresh-message">{refreshMessage}</span>}

        {/* Notifications Bell */}
        <div style={{ position: 'relative' }}>
          <button
            type="button"
            className="header-action-btn"
            onClick={() => setShowNotifications((prev) => !prev)}
            title="System Alerts"
            aria-label="Notifications"
          >
            <Bell size={15} />
            <span
              style={{
                position: 'absolute',
                top: '6px',
                right: '6px',
                width: '6px',
                height: '6px',
                borderRadius: '50%',
                backgroundColor: state.isConnected ? 'var(--success)' : 'var(--danger)',
              }}
            />
          </button>

          {showNotifications && (
            <div
              style={{
                position: 'absolute',
                top: '42px',
                right: 0,
                width: '290px',
                backgroundColor: 'var(--surface)',
                border: '1px solid var(--border)',
                borderRadius: 'var(--radius-sm)',
                boxShadow: 'var(--shadow-modal)',
                zIndex: 100,
                padding: '0.85rem',
              }}
            >
              <div className="notification-panel-header">
                <div>
                  <strong>System Alerts</strong>
                  <span>{state.isConnected ? 'Live engine status' : 'Action required'}</span>
                </div>
                <span className={`notification-count ${state.isConnected ? 'is-good' : 'is-alert'}`}>
                  {notificationItems.length}
                </span>
              </div>
              <div className="notification-list">
                {notificationItems.map((item) => (
                  <div className={`notification-item ${item.tone}`} key={item.title}>
                    {item.tone === 'success' ? <CheckCircle2 size={14} /> : item.tone === 'danger' ? <WifiOff size={14} /> : <AlertTriangle size={14} />}
                    <div>
                      <strong>{item.title}</strong>
                      <p>{item.message}</p>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* Theme Toggle (Light / Dark) */}
        <button
          type="button"
          className="header-action-btn"
          onClick={toggleTheme}
          title={theme === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode'}
          aria-label="Toggle Theme"
        >
          {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
        </button>

        {/* User Profile Dropdown */}
        <div style={{ position: 'relative' }}>
          <button
            type="button"
            className="user-profile-menu"
            onClick={() => setShowProfileMenu((prev) => !prev)}
            title="Operator Menu"
          >
            <div className="user-profile-avatar">{account?.email?.slice(0, 2).toUpperCase() ?? 'SV'}</div>
            <div className="user-profile-info">
              <span className="user-profile-name">{account?.workspace_name ?? 'StreamView Admin'}</span>
              <span className="user-profile-role">{account ? `${account.email} · ${account.role}` : state.isConnected ? 'Live Operator' : 'Offline Operator'}</span>
            </div>
            <ChevronDown size={13} color="var(--text-secondary)" />
          </button>

          {showProfileMenu && (
            <div
              className="profile-dropdown"
              role="menu"
              style={{
                position: 'absolute',
                top: '42px',
                right: 0,
                width: '180px',
                backgroundColor: 'var(--surface)',
                border: '1px solid var(--border)',
                borderRadius: 'var(--radius-sm)',
                boxShadow: 'var(--shadow-modal)',
                zIndex: 100,
                padding: '0.45rem',
              }}
            >
              <button
                type="button"
                style={{
                  padding: '0.45rem 0.65rem',
                  fontSize: '0.75rem',
                  color: 'var(--text-primary)',
                  fontWeight: 600,
                  cursor: 'pointer',
                  borderRadius: '4px',
                }}
                onClick={() => {
                  navigate('/settings');
                  setShowProfileMenu(false);
                }}
              >
                Engine Settings
              </button>
              <button
                type="button"
                style={{
                  padding: '0.45rem 0.65rem',
                  fontSize: '0.75rem',
                  color: 'var(--text-secondary)',
                  cursor: 'pointer',
                  borderRadius: '4px',
                }}
                onClick={() => {
                  navigate('/monitoring');
                  setShowProfileMenu(false);
                }}
              >
                Cluster Monitoring
              </button>
              {SAAS_ENABLED && account && (
                <>
                  {logoutError && <p className="auth-alert auth-alert-error" role="alert">{logoutError}</p>}
                  <button
                    type="button"
                    style={{
                      padding: '0.45rem 0.65rem',
                      fontSize: '0.75rem',
                      color: 'var(--danger)',
                      cursor: 'pointer',
                      borderRadius: '4px',
                    }}
                    onClick={() => void handleLogout()}
                  >
                    Sign out
                  </button>
                </>
              )}
            </div>
          )}
        </div>
      </div>

      <style>{`
        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
        @media (max-width: 900px) {
          .mobile-menu-btn {
            display: inline-flex !important;
          }
          .navbar-left-subtitle {
            display: none !important;
          }
          .global-search-wrap {
            width: 170px !important;
          }
        }
      `}</style>
    </header>
  );
};
