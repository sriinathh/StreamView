import React, { useState } from 'react';
import { NavLink } from 'react-router-dom';
import {
  LayoutDashboard,
  Radio,
  Layers,
  Terminal,
  Activity,
  Settings,
  Waves,
  Zap,
  AlertOctagon,
  Search,
  ChevronLeft,
  ChevronRight,
  Workflow,
  Timer,
  GitBranch,
  Gauge,
} from 'lucide-react';
import { useEngine } from '../../context/EngineContext';

interface SidebarProps {
  isOpen: boolean;
  onCloseMobile: () => void;
}

export const Sidebar: React.FC<SidebarProps> = ({ isOpen, onCloseMobile }) => {
  const { state } = useEngine();
  const [collapsed, setCollapsed] = useState(false);

  const coreEngineItems = [
    { to: '/app', label: 'Dashboard', icon: <LayoutDashboard size={17} color="#FFFFFF" />, end: true },
    { to: '/streams', label: 'Streams', icon: <Radio size={17} color="#FFFFFF" /> },
    { to: '/views', label: 'Materialized Views', icon: <Layers size={17} color="#FFFFFF" /> },
  ];

  const analyticsSqlItems = [
    { to: '/sql-workbench', label: 'SQL Workbench', icon: <Terminal size={17} color="#FFFFFF" /> },
    { to: '/continuous-sql', label: 'Continuous SQL', icon: <Zap size={17} color="#FFFFFF" /> },
    { to: '/stream-insights', label: 'Stream Insights', icon: <Activity size={17} color="#FFFFFF" /> },
    { to: '/query-profiler', label: 'Query Profiler', icon: <Gauge size={17} color="#FFFFFF" /> },
  ];

  const streamProcessingItems = [
    { to: '/pipeline-builder', label: 'Pipeline Builder', icon: <Workflow size={17} color="#FFFFFF" /> },
    { to: '/event-replay', label: 'Event Replay', icon: <Timer size={17} color="#FFFFFF" /> },
    { to: '/schema-registry', label: 'Schema Registry', icon: <GitBranch size={17} color="#FFFFFF" /> },
  ];

  const observabilityItems = [
    { to: '/dlq', label: 'Dead Letter Queue', icon: <AlertOctagon size={17} color="#FFFFFF" /> },
    { to: '/events', label: 'Event Explorer', icon: <Search size={17} color="#FFFFFF" /> },
    { to: '/monitoring', label: 'Monitoring', icon: <Activity size={17} color="#FFFFFF" /> },
  ];

  const advancedObservabilityItems = [
    { to: '/observability', label: 'Observability', icon: <Gauge size={17} color="#FFFFFF" /> },
    ...observabilityItems,
  ];

  const configurationItems = [
    { to: '/settings', label: 'Settings', icon: <Settings size={17} color="#FFFFFF" /> },
  ];

  const dbConnected = state.statusData?.database === 'connected';
  const redisConnected = state.statusData?.redis === 'connected';

  return (
    <aside
      className={`app-sidebar ${isOpen ? 'open' : ''} ${collapsed ? 'collapsed' : ''} no-print`}
      style={{
        width: collapsed ? '72px' : 'var(--sidebar-width)',
        transition: 'width 0.25s cubic-bezier(0.4, 0, 0.2, 1)',
      }}
    >
      {/* Sidebar Branding */}
      <div className="sidebar-header" style={{ position: 'relative' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', width: '100%' }}>
          <NavLink
            to="/app"
            className="brand-badge"
            onClick={onCloseMobile}
            style={{ textDecoration: 'none', display: 'flex', alignItems: 'center', gap: '0.65rem' }}
          >
            <div className="brand-icon">
              <Waves size={18} />
            </div>
            {!collapsed && (
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.45rem' }}>
                <span style={{ fontSize: '1.1rem', fontWeight: 800, color: '#FFFFFF' }}>StreamView</span>
                <span
                  style={{
                    fontSize: '0.6rem',
                    fontFamily: 'var(--font-mono)',
                    background: 'rgba(255, 255, 255, 0.1)',
                    color: '#A882FC',
                    padding: '0.1rem 0.35rem',
                    borderRadius: '4px',
                    fontWeight: 700,
                  }}
                >
                  v0.1.0
                </span>
              </div>
            )}
          </NavLink>

          {/* Collapse/Expand Toggle */}
          <button
            type="button"
            className="btn-ghost"
            style={{
              padding: '0.2rem',
              color: '#8C88A8',
              border: 'none',
              background: 'transparent',
              cursor: 'pointer',
              display: collapsed ? 'none' : 'block',
            }}
            onClick={() => setCollapsed(!collapsed)}
            title="Collapse Sidebar"
          >
            <ChevronLeft size={16} />
          </button>
        </div>

        {!collapsed && (
          <span className="sidebar-subtitle">
            Self-Hosted Streaming Materialized View Engine
          </span>
        )}
      </div>

      {/* Navigation Structure */}
      <nav className="sidebar-nav">
        {/* Group 1: CORE ENGINE */}
        {!collapsed && <div className="nav-section-title">CORE ENGINE</div>}
        {coreEngineItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
            onClick={onCloseMobile}
            title={collapsed ? item.label : undefined}
          >
            {item.icon}
            {!collapsed && <span>{item.label}</span>}
          </NavLink>
        ))}

        {/* Group 2: ANALYTICS & SQL */}
        {!collapsed && <div className="nav-section-title">ANALYTICS &amp; SQL</div>}
        {analyticsSqlItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
            onClick={onCloseMobile}
            title={collapsed ? item.label : undefined}
          >
            {item.icon}
            {!collapsed && <span>{item.label}</span>}
          </NavLink>
        ))}

        {!collapsed && <div className="nav-section-title">STREAM PROCESSING</div>}
        {streamProcessingItems.map((item) => (
          <NavLink key={item.to} to={item.to} className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`} onClick={onCloseMobile} title={collapsed ? item.label : undefined}>
            {item.icon}{!collapsed && <span>{item.label}</span>}
          </NavLink>
        ))}

        {!collapsed && <div className="nav-section-title">OBSERVABILITY &amp; RECOVERY</div>}
        {advancedObservabilityItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
            onClick={onCloseMobile}
            title={collapsed ? item.label : undefined}
          >
            {item.icon}
            {!collapsed && <span>{item.label}</span>}
          </NavLink>
        ))}

        {/* Group 4: CONFIGURATION */}
        {!collapsed && <div className="nav-section-title">CONFIGURATION</div>}
        {configurationItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
            onClick={onCloseMobile}
            title={collapsed ? item.label : undefined}
          >
            {item.icon}
            {!collapsed && <span>{item.label}</span>}
          </NavLink>
        ))}
      </nav>

      {/* Expand button when collapsed */}
      {collapsed && (
        <div style={{ display: 'flex', justifyContent: 'center', padding: '0.5rem 0' }}>
          <button
            type="button"
            className="btn-ghost"
            style={{ color: '#A882FC', padding: '0.4rem', border: 'none', background: 'transparent', cursor: 'pointer' }}
            onClick={() => setCollapsed(false)}
            title="Expand Sidebar"
          >
            <ChevronRight size={18} />
          </button>
        </div>
      )}

      {/* Sidebar Bottom Status Card */}
      <div className="sidebar-footer">
        {!collapsed ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.45rem' }}>
            <div className="engine-status-card">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.45rem' }}>
                <span
                  style={{
                    width: '7px',
                    height: '7px',
                    borderRadius: '50%',
                    backgroundColor: state.isConnected ? '#16A34A' : '#E5484D',
                    boxShadow: state.isConnected ? '0 0 8px #16A34A' : 'none',
                  }}
                />
                <div style={{ display: 'flex', flexDirection: 'column' }}>
                  <span style={{ fontSize: '0.74rem', fontWeight: 700, color: '#FFFFFF', lineHeight: 1.1 }}>
                    {state.isConnected ? 'Engine Running' : 'Engine Offline'}
                  </span>
                  <span style={{ fontSize: '0.62rem', color: '#8C88A8' }}>
                    {state.isConnected
                      ? state.statusData?.mode
                        ? `Mode: ${state.statusData.mode}`
                        : 'Port 8080 Active'
                      : 'Disconnected'}
                  </span>
                </div>
              </div>
              {state.isConnected && state.latencyMs !== null && (
                <span style={{ fontSize: '0.65rem', fontFamily: 'var(--font-mono)', color: '#34D399', fontWeight: 600 }}>
                  {state.latencyMs}ms
                </span>
              )}
            </div>

            {/* Subsystem Health Micro Badges */}
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(4, 1fr)',
                gap: '0.25rem',
                fontSize: '0.58rem',
                color: '#8C88A8',
                textAlign: 'center',
              }}
            >
              <div
                style={{
                  padding: '0.15rem 0.2rem',
                  background: 'rgba(255, 255, 255, 0.04)',
                  borderRadius: '3px',
                  border: '1px solid rgba(255,255,255,0.06)',
                }}
                title="Redpanda Message Broker"
              >
                <span style={{ color: state.isConnected ? '#34D399' : '#E5484D' }}>●</span> Redp
              </div>
              <div
                style={{
                  padding: '0.15rem 0.2rem',
                  background: 'rgba(255, 255, 255, 0.04)',
                  borderRadius: '3px',
                  border: '1px solid rgba(255,255,255,0.06)',
                }}
                title="PostgreSQL Database"
              >
                <span style={{ color: dbConnected ? '#34D399' : state.isConnected ? '#F59E0B' : '#E5484D' }}>●</span> PG
              </div>
              <div
                style={{
                  padding: '0.15rem 0.2rem',
                  background: 'rgba(255, 255, 255, 0.04)',
                  borderRadius: '3px',
                  border: '1px solid rgba(255,255,255,0.06)',
                }}
                title="Redis Cache"
              >
                <span style={{ color: redisConnected ? '#34D399' : state.isConnected ? '#F59E0B' : '#E5484D' }}>●</span> Redis
              </div>
              <div
                style={{
                  padding: '0.15rem 0.2rem',
                  background: 'rgba(255, 255, 255, 0.04)',
                  borderRadius: '3px',
                  border: '1px solid rgba(255,255,255,0.06)',
                }}
                title="gRPC Server"
              >
                <span style={{ color: state.isConnected ? '#34D399' : '#E5484D' }}>●</span> gRPC
              </div>
            </div>
          </div>
        ) : (
          <div style={{ display: 'flex', justifyContent: 'center' }}>
            <span
              style={{
                width: '10px',
                height: '10px',
                borderRadius: '50%',
                backgroundColor: state.isConnected ? '#16A34A' : '#E5484D',
                boxShadow: state.isConnected ? '0 0 10px #16A34A' : 'none',
              }}
              title={state.isConnected ? 'Engine Running' : 'Engine Offline'}
            />
          </div>
        )}

        {/* Subtle purple decorative wave */}
        <div className="sidebar-decorative-wave" />
      </div>
    </aside>
  );
};
