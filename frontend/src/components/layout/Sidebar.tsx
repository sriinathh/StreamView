import React from 'react';
import { NavLink } from 'react-router-dom';
import {
  LayoutDashboard,
  Radio,
  Layers,
  Terminal,
  Activity,
  Settings,
  Zap,
} from 'lucide-react';
import { useEngine } from '../../context/EngineContext';
import { StatusBadge } from '../common/StatusBadge';

interface SidebarProps {
  isOpen: boolean;
  onCloseMobile: () => void;
}

export const Sidebar: React.FC<SidebarProps> = ({ isOpen, onCloseMobile }) => {
  const { state } = useEngine();

  const navItems = [
    { to: '/', label: 'Overview', icon: <LayoutDashboard size={18} /> },
    { to: '/streams', label: 'Streams', icon: <Radio size={18} /> },
    { to: '/views', label: 'Materialized Views', icon: <Layers size={18} /> },
    { to: '/query', label: 'Query Explorer', icon: <Terminal size={18} /> },
    { to: '/monitoring', label: 'Monitoring', icon: <Activity size={18} /> },
    { to: '/settings', label: 'Settings', icon: <Settings size={18} /> },
  ];

  return (
    <aside className={`app-sidebar ${isOpen ? 'open' : ''}`}>
      <div className="sidebar-header">
        <div className="brand-badge">
          <div className="brand-icon">
            <Zap size={16} fill="currentColor" />
          </div>
          <span>StreamView</span>
        </div>
        <span className="brand-version">v0.1.0</span>
      </div>

      <nav className="sidebar-nav">
        <div className="nav-section-title">Core Engine</div>
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.to === '/'}
            className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
            onClick={onCloseMobile}
          >
            {item.icon}
            <span>{item.label}</span>
          </NavLink>
        ))}
      </nav>

      <div className="sidebar-footer">
        <div className="backend-pill-footer">
          <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
            <span style={{ fontSize: '0.68rem', color: 'var(--text-muted)', textTransform: 'uppercase' }}>
              Engine Status
            </span>
            <span style={{ fontWeight: 600, color: 'var(--text-main)' }}>
              {state.isConnected ? 'StreamView Core' : 'Offline'}
            </span>
          </div>
          <StatusBadge
            status={state.isConnected ? 'active' : 'offline'}
            label={state.isConnected ? 'Connected' : 'Offline'}
          />
        </div>
      </div>
    </aside>
  );
};
