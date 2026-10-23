import React from 'react';

interface MetricCardProps {
  label: string;
  value: React.ReactNode;
  subtext?: string;
  icon?: React.ReactNode;
  badgeNotice?: string;
}

export const MetricCard: React.FC<MetricCardProps> = ({
  label,
  value,
  subtext,
  icon,
  badgeNotice,
}) => {
  return (
    <div className="metric-card">
      <div className="metric-header">
        <span className="metric-label">{label}</span>
        {icon && <div className="metric-icon-wrap">{icon}</div>}
      </div>
      <div className="metric-value">{value}</div>
      {subtext && <div className="metric-subtext">{subtext}</div>}
      {badgeNotice && (
        <div style={{ marginTop: '0.5rem' }}>
          <span className="metric-badge-unavailable">{badgeNotice}</span>
        </div>
      )}
    </div>
  );
};
