import React from 'react';

export interface StatCardProps {
  title: string;
  value: React.ReactNode;
  icon: React.ReactNode;
  iconBg?: string;
  iconColor?: string;
  badge?: string;
  badgeType?: 'success' | 'purple' | 'warning' | 'danger' | 'info';
  subtext?: string;
  onClick?: () => void;
}

export const StatCard: React.FC<StatCardProps> = ({
  title,
  value,
  icon,
  iconBg = 'var(--primary-light)',
  iconColor = 'var(--primary)',
  badge,
  badgeType = 'success',
  subtext,
  onClick,
}) => {
  const badgeClass =
    badgeType === 'purple'
      ? 'kpi-badge kpi-badge-purple'
      : badgeType === 'warning'
      ? 'kpi-badge'
      : badgeType === 'danger'
      ? 'kpi-badge'
      : 'kpi-badge kpi-badge-success';

  const badgeStyle: React.CSSProperties =
    badgeType === 'warning'
      ? { backgroundColor: '#FEF3C7', color: '#D97706' }
      : badgeType === 'danger'
      ? { backgroundColor: '#FEE2E2', color: '#DC2626' }
      : {};

  return (
    <div
      className="kpi-card"
      onClick={onClick}
      style={{ cursor: onClick ? 'pointer' : 'default' }}
    >
      <div className="kpi-card-inner">
        <span className="kpi-title">{title}</span>
        <div
          className="kpi-icon-wrap"
          style={{ backgroundColor: iconBg, color: iconColor }}
        >
          {icon}
        </div>
      </div>
      <div className="kpi-value">{value}</div>
      {(badge || subtext) && (
        <div className="kpi-footer">
          {badge && (
            <span className={badgeClass} style={badgeStyle}>
              {badge}
            </span>
          )}
          {subtext && <span>{subtext}</span>}
        </div>
      )}
    </div>
  );
};
