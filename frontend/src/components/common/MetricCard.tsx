import React from 'react';

export type MetricColor = 'blue' | 'green' | 'purple' | 'amber' | 'slate' | 'fuchsia' | 'rose' | 'indigo';

interface MetricCardProps {
  label: string;
  value: React.ReactNode;
  subtext?: React.ReactNode;
  icon?: React.ReactNode;
  color?: MetricColor;
  badgeNotice?: string;
  trend?: {
    value: string;
    isPositive?: boolean;
  };
}

export const MetricCard: React.FC<MetricCardProps> = ({
  label,
  value,
  subtext,
  icon,
  color = 'purple',
  badgeNotice,
  trend,
}) => {
  const colorStyles: Record<MetricColor, { bg: string; text: string; gradient?: string }> = {
    purple: {
      bg: 'linear-gradient(135deg, rgba(124, 58, 237, 0.15) 0%, rgba(99, 102, 241, 0.1) 100%)',
      text: '#7c3aed',
      gradient: 'linear-gradient(135deg, #7c3aed 0%, #6366f1 100%)',
    },
    blue: {
      bg: 'linear-gradient(135deg, rgba(37, 99, 235, 0.15) 0%, rgba(6, 182, 212, 0.1) 100%)',
      text: '#2563eb',
      gradient: 'linear-gradient(135deg, #2563eb 0%, #06b6d4 100%)',
    },
    green: {
      bg: 'linear-gradient(135deg, rgba(16, 185, 129, 0.15) 0%, rgba(5, 150, 105, 0.1) 100%)',
      text: '#10b981',
      gradient: 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
    },
    amber: {
      bg: 'linear-gradient(135deg, rgba(245, 158, 11, 0.15) 0%, rgba(217, 119, 6, 0.1) 100%)',
      text: '#f59e0b',
      gradient: 'linear-gradient(135deg, #f59e0b 0%, #d97706 100%)',
    },
    fuchsia: {
      bg: 'linear-gradient(135deg, rgba(217, 70, 239, 0.15) 0%, rgba(139, 92, 246, 0.1) 100%)',
      text: '#d946ef',
      gradient: 'linear-gradient(135deg, #d946ef 0%, #8b5cf6 100%)',
    },
    rose: {
      bg: 'linear-gradient(135deg, rgba(244, 63, 94, 0.15) 0%, rgba(225, 29, 72, 0.1) 100%)',
      text: '#f43f5e',
      gradient: 'linear-gradient(135deg, #f43f5e 0%, #e11d48 100%)',
    },
    indigo: {
      bg: 'linear-gradient(135deg, rgba(99, 102, 241, 0.15) 0%, rgba(79, 70, 229, 0.1) 100%)',
      text: '#6366f1',
      gradient: 'linear-gradient(135deg, #6366f1 0%, #4f46e5 100%)',
    },
    slate: {
      bg: 'var(--bg-subtle)',
      text: 'var(--text-muted)',
    },
  };

  const currentStyle = colorStyles[color] || colorStyles.purple;

  return (
    <div className="metric-card">
      <div className="metric-header">
        <span className="metric-label">{label}</span>
        {icon && (
          <div
            className="metric-icon-wrap"
            style={{
              background: currentStyle.bg,
              color: currentStyle.text,
            }}
          >
            {icon}
          </div>
        )}
      </div>

      <div style={{ display: 'flex', alignItems: 'baseline', gap: '0.6rem' }}>
        <div className="metric-value">{value}</div>
        {trend && (
          <span
            style={{
              fontSize: '0.74rem',
              fontWeight: 700,
              color: trend.isPositive !== false ? 'var(--success)' : 'var(--danger)',
              display: 'inline-flex',
              alignItems: 'center',
              gap: '2px',
            }}
          >
            {trend.isPositive !== false ? '↑' : '↓'} {trend.value}
          </span>
        )}
      </div>

      {subtext && <div className="metric-subtext">{subtext}</div>}

      {badgeNotice && (
        <div style={{ marginTop: '0.45rem' }}>
          <span className="metric-badge-unavailable">{badgeNotice}</span>
        </div>
      )}
    </div>
  );
};
