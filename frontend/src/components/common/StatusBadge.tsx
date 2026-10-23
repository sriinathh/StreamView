import React from 'react';

interface StatusBadgeProps {
  status: string;
  label?: string;
}

export const StatusBadge: React.FC<StatusBadgeProps> = ({ status, label }) => {
  const normalized = (status || 'unknown').toLowerCase();
  
  let className = 'status-badge status-offline';
  if (['active', 'ok', 'online', 'ready'].includes(normalized)) {
    className = 'status-badge status-active';
  } else if (['building', 'pending', 'starting'].includes(normalized)) {
    className = 'status-badge status-building';
  } else if (['paused', 'offline', 'disconnected', 'stopped'].includes(normalized)) {
    className = 'status-badge status-paused';
  }

  return (
    <span className={className}>
      <span className="status-dot" />
      <span>{label || status}</span>
    </span>
  );
};
