import React from 'react';
import { Search, X } from 'lucide-react';

interface SearchBarProps {
  value: string;
  onChange: (val: string) => void;
  placeholder?: string;
  filterPills?: {
    id: string;
    label: string;
    count?: number;
    active: boolean;
    onClick: () => void;
  }[];
}

export const SearchBar: React.FC<SearchBarProps> = ({
  value,
  onChange,
  placeholder = 'Search...',
  filterPills,
}) => {
  return (
    <div className="search-filter-bar no-print">
      <div className="search-input-wrap">
        <Search size={16} className="search-input-icon" />
        <input
          type="text"
          className="search-input"
          placeholder={placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
        {value && (
          <button
            type="button"
            className="btn-ghost"
            style={{
              position: 'absolute',
              right: '0.6rem',
              top: '50%',
              transform: 'translateY(-50%)',
              padding: '0.2rem',
              color: 'var(--text-secondary)',
            }}
            onClick={() => onChange('')}
            title="Clear search"
          >
            <X size={14} />
          </button>
        )}
      </div>

      {filterPills && filterPills.length > 0 && (
        <div className="filter-pills">
          {filterPills.map((pill) => (
            <button
              key={pill.id}
              type="button"
              className={`filter-pill ${pill.active ? 'active' : ''}`}
              onClick={pill.onClick}
            >
              <span>{pill.label}</span>
              {typeof pill.count === 'number' && (
                <span
                  style={{
                    fontSize: '0.72rem',
                    padding: '0.1rem 0.4rem',
                    borderRadius: '10px',
                    backgroundColor: pill.active
                      ? 'rgba(255, 255, 255, 0.25)'
                      : 'var(--background)',
                    marginLeft: '0.25rem',
                  }}
                >
                  {pill.count}
                </span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
