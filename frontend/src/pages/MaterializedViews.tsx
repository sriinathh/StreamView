import React, { useEffect, useState, useCallback, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Plus,
  Trash2,
  Table,
  RefreshCw,
  AlertCircle,
  Search,
  Copy,
  Check,
  Layers,
  CheckCircle2,
  RefreshCcw,
  Database,
  Terminal,
} from 'lucide-react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type {
  View,
  Stream,
  AggregateDefinition,
  CreateViewRequest,
  ViewDataResponse,
} from '../types/api';
import { StatusBadge } from '../components/common/StatusBadge';
import { EmptyState } from '../components/common/EmptyState';
import { Modal } from '../components/common/Modal';
import { EChartContainer } from '../components/common/EChartContainer';
import { ExportActions } from '../components/common/ExportActions';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';
import type { EChartsOption } from 'echarts';

export const MaterializedViews: React.FC = () => {
  const navigate = useNavigate();
  const [views, setViews] = useState<View[]>([]);
  const [streams, setStreams] = useState<Stream[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [copiedId, setCopiedId] = useState<string | null>(null);

  // In-app Toasts
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    const id = Math.random().toString(36).substring(2, 9);
    setToasts((prev) => [...prev, { id, type, title, message }]);
  };
  const dismissToast = (id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  };

  // Create View Modal
  const [isCreateOpen, setIsCreateOpen] = useState(false);
  const [viewName, setViewName] = useState('');
  const [viewDesc, setViewDesc] = useState('');
  const [selectedStreamId, setSelectedStreamId] = useState('');
  const [groupByField, setGroupByField] = useState('');
  const [aggregates, setAggregates] = useState<AggregateDefinition[]>([
    { function: 'count', as: 'event_count' },
    { function: 'sum', field: 'amount', as: 'total_amount' },
  ]);
  // Windowing state (Phase 7)
  const [windowType, setWindowType] = useState<'none' | 'tumbling' | 'sliding'>('none');
  const [windowDuration, setWindowDuration] = useState('1m');
  const [windowSlide, setWindowSlide] = useState('30s');
  const [allowedLateness, setAllowedLateness] = useState('10s');
  const [latePolicy, setLatePolicy] = useState<'drop' | 'update' | 'dead_letter'>('drop');

  const [activeTab, setActiveTab] = useState<'form' | 'sql'>('form');
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  // View Inspector & Computed Rows
  const [inspectingView, setInspectingView] = useState<View | null>(null);
  const [viewData, setViewData] = useState<ViewDataResponse | null>(null);
  const [loadingData, setLoadingData] = useState(false);
  const [dataError, setDataError] = useState<string | null>(null);

  // Delete View Modal
  const [deleteViewId, setDeleteViewId] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [viewDataMap, setViewDataMap] = useState<Record<string, ViewDataResponse>>({});
  const [viewDataErrors, setViewDataErrors] = useState<Record<string, string>>({});

  const loadViewsAndStreams = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vData, sData] = await Promise.all([
        StreamViewAPI.getViews(),
        StreamViewAPI.getStreams(),
      ]);
      setViews(vData);
      setStreams(sData);

      const dataEntries = await Promise.all(
        vData.map(async (view) => {
          try {
            return { id: view.id, data: await StreamViewAPI.getViewData(view.id), error: null };
          } catch (err) {
            return { id: view.id, data: null, error: parseApiError(err) };
          }
        })
      );
      const dataMap: Record<string, ViewDataResponse> = {};
      const dataErrors: Record<string, string> = {};
      for (const entry of dataEntries) {
        if (entry.data) dataMap[entry.id] = entry.data;
        if (entry.error) dataErrors[entry.id] = entry.error;
      }
      setViewDataMap(dataMap);
      setViewDataErrors(dataErrors);

      if (sData.length > 0 && !selectedStreamId) {
        setSelectedStreamId(sData[0].id);
        if (sData[0].fields && sData[0].fields.length > 0) {
          setGroupByField(sData[0].fields[0].name);
        }
      }
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, [selectedStreamId]);

  const getViewComputedSummary = (view: View) => {
    const data = viewDataMap[view.id];
    if (!data) {
      return {
        totalFormatted: viewDataErrors[view.id] ? 'Unavailable' : 'Loading...',
        numRows: null,
        previewKeys: [] as string[],
        primaryAgg: '',
      };
    }
    if (!data.rows || data.rows.length === 0) {
      return { totalFormatted: '0.00', numRows: data.total_rows, previewKeys: [] as string[], primaryAgg: '' };
    }
    const primaryAgg = view.aggregates?.[0]?.as || '';
    let grandSum = 0;
    let hasNumeric = false;
    for (const row of data.rows) {
      if (primaryAgg && typeof row[primaryAgg] === 'number') {
        grandSum += row[primaryAgg];
        hasNumeric = true;
      } else {
        for (const [k, v] of Object.entries(row)) {
          if (k !== view.group_by && typeof v === 'number') {
            grandSum += v;
            hasNumeric = true;
            break;
          }
        }
      }
    }
    const previewKeys = data.rows
      .map((r) => String(r[view.group_by || ''] || ''))
      .filter(Boolean)
      .slice(0, 3);
    return {
      totalFormatted: hasNumeric
        ? grandSum.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 2 })
        : `${data.rows.length} rows`,
      numRows: data.total_rows,
      previewKeys,
      primaryAgg,
    };
  };

  useEffect(() => {
    loadViewsAndStreams();
    const refreshTimer = window.setInterval(loadViewsAndStreams, 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadViewsAndStreams]);

  const handleCopyId = (id: string) => {
    navigator.clipboard.writeText(id);
    setCopiedId(id);
    addToast('info', 'ID Copied', `Copied ${id} to clipboard`);
    setTimeout(() => setCopiedId(null), 2000);
  };

  // Find currently selected stream in Create View dialog
  const currentStream = useMemo(() => {
    return streams.find((s) => s.id === selectedStreamId);
  }, [streams, selectedStreamId]);

  // When selected stream changes, auto-adjust fields
  const handleStreamSelect = (streamId: string) => {
    setSelectedStreamId(streamId);
    const target = streams.find((s) => s.id === streamId);
    if (target?.fields && target.fields.length > 0) {
      setGroupByField(target.fields[0].name);
    } else {
      setGroupByField('');
    }
  };

  // Filtered views by search query
  const filteredViews = useMemo(() => {
    return views.filter((v) => {
      return (
        v.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
        v.id.toLowerCase().includes(searchQuery.toLowerCase()) ||
        (v.group_by || '').toLowerCase().includes(searchQuery.toLowerCase()) ||
        v.stream_id.toLowerCase().includes(searchQuery.toLowerCase()) ||
        v.status.toLowerCase().includes(searchQuery.toLowerCase()) ||
        (searchQuery.toLowerCase() === 'window' && Boolean(v.window))
      );
    });
  }, [views, searchQuery]);

  // Manage Aggregates in Create Form
  const handleAddAggregate = () => {
    setAggregates((prev) => [
      ...prev,
      { function: 'count', field: '', as: `metric_${prev.length + 1}` },
    ]);
  };

  const handleRemoveAggregate = (index: number) => {
    setAggregates((prev) => prev.filter((_, i) => i !== index));
  };

  const handleAggregateChange = (
    index: number,
    key: keyof AggregateDefinition,
    value: string
  ) => {
    setAggregates((prev) => {
      const copy = [...prev];
      copy[index] = { ...copy[index], [key]: value };
      return copy;
    });
  };

  // Live ANSI SQL Preview generator
  const generateSQLPreview = (): string => {
    const streamName = currentStream?.name || selectedStreamId || 'stream_name';
    const aggClauses = aggregates
      .map((agg) => {
        const fn = agg.function.toUpperCase();
        const arg = fn === 'COUNT' && !agg.field ? '*' : agg.field || '*';
        return `  ${fn}(${arg}) AS ${agg.as}`;
      })
      .join(',\n');

    let windowClause = '';
    if (windowType === 'tumbling') {
      windowClause = `\nTUMBLING WINDOW ${windowDuration.toUpperCase()}`;
    } else if (windowType === 'sliding') {
      windowClause = `\nSLIDING WINDOW ${windowDuration.toUpperCase()} SLIDE ${windowSlide.toUpperCase()}`;
    }

    return `-- StreamView Continuous Materialized View Definition\nCREATE MATERIALIZED VIEW ${viewName || 'view_name'}\nWITH (description = '${viewDesc || 'Continuous streaming projection'}')\nAS SELECT\n  ${groupByField || 'group_column'},\n${aggClauses}\nFROM ${streamName}\nGROUP BY ${groupByField || 'group_column'}${windowClause};`;
  };

  const handleCreateView = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!viewName.trim()) {
      setCreateError('View name is required.');
      return;
    }
    if (!selectedStreamId) {
      setCreateError('Please select a source stream.');
      return;
    }

    setCreating(true);
    setCreateError(null);
    try {
      const req: CreateViewRequest = {
        name: viewName.trim(),
        description: viewDesc.trim() || undefined,
        stream_id: selectedStreamId,
        group_by: groupByField.trim() || undefined,
        aggregates: aggregates.map((a) => ({
          function: a.function,
          field: a.field?.trim() || undefined,
          as: a.as.trim(),
        })),
        window: windowType !== 'none' ? {
          type: windowType,
          duration: windowDuration,
          slide: windowType === 'sliding' ? windowSlide : undefined,
          allowed_lateness: allowedLateness,
          late_event_policy: latePolicy,
        } : undefined,
      };
      await StreamViewAPI.createView(req);
      setIsCreateOpen(false);
      setViewName('');
      setViewDesc('');
      setWindowType('none');
      addToast('success', 'View Created', `Materialized View '${req.name}' is now active.`);
      await loadViewsAndStreams();
    } catch (err) {
      setCreateError(parseApiError(err));
    } finally {
      setCreating(false);
    }
  };

  // Inspect View & Fetch Computed Data
  const handleInspectView = async (view: View) => {
    setInspectingView(view);
    setLoadingData(true);
    setDataError(null);
    try {
      const data = await StreamViewAPI.getViewData(view.id);
      setViewData(data);
    } catch (err) {
      setDataError(parseApiError(err));
      setViewData(null);
    } finally {
      setLoadingData(false);
    }
  };

  // Delete View
  const confirmDeleteView = async () => {
    if (!deleteViewId) return;
    setDeleting(true);
    try {
      await StreamViewAPI.deleteView(deleteViewId);
      addToast('success', 'View Deleted', 'Materialized View was dropped.');
      setDeleteViewId(null);
      await loadViewsAndStreams();
    } catch (err) {
      addToast('error', 'Delete Failed', parseApiError(err));
    } finally {
      setDeleting(false);
    }
  };

  // Build ECharts Chart for View Data Inspector
  const buildViewDataChart = (): EChartsOption => {
    if (!viewData || !viewData.rows || viewData.rows.length === 0) {
      return {
        title: {
          text: 'No aggregate rows computed yet',
          left: 'center',
          top: 'center',
          textStyle: { color: 'var(--text-dim)', fontSize: 13, fontWeight: 'normal' },
        },
      };
    }

    const groupKeyName = inspectingView?.group_by || 'group_key';
    const categories = viewData.rows.map((r) => String(r[groupKeyName] || r.group_key || 'key'));

    // Find numeric fields for series
    const sampleRow = viewData.rows[0];
    const numericKeys = Object.keys(sampleRow).filter(
      (k) => k !== groupKeyName && k !== 'group_key' && typeof sampleRow[k] === 'number'
    );

    const series = numericKeys.slice(0, 2).map((key, idx) => ({
      name: key,
      type: 'bar' as const,
      data: viewData.rows.map((r) => r[key] || 0),
      itemStyle: {
        color: idx === 0 ? '#2563eb' : '#8b5cf6',
        borderRadius: [4, 4, 0, 0] as [number, number, number, number],
      },
      barMaxWidth: 35,
    }));

    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
      },
      legend: {
        bottom: 0,
        textStyle: { color: 'var(--text-muted)' },
      },
      grid: {
        top: 25,
        left: 45,
        right: 25,
        bottom: 40,
      },
      xAxis: {
        type: 'category',
        data: categories,
        axisLine: { lineStyle: { color: 'var(--border-color)' } },
        axisLabel: { color: 'var(--text-muted)', fontSize: 11 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'var(--border-subtle)' } },
        axisLabel: { color: 'var(--text-muted)', fontSize: 11 },
      },
      series,
    };
  };

  const [reportDate] = useState(() => new Date().toLocaleString());
  const [dateSlug] = useState(() => new Date().toISOString().slice(0, 10));
  const allViewDataLoaded = views.every((view) => viewDataMap[view.id] !== undefined);
  const totalComputedRows = allViewDataLoaded
    ? views.reduce((total, view) => total + viewDataMap[view.id].total_rows, 0)
    : null;
  const windowedViews = views.filter((view) => Boolean(view.window)).length;
  const activeViewCount = views.filter((view) => view.status.toLowerCase() === 'active').length;

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={dismissToast} />

      {/* Printable Report Header */}
      <div className="print-header">
        <h1 style={{ fontSize: '1.5rem', fontWeight: 700 }}>StreamView — Materialized Views Catalog</h1>
        <p style={{ color: '#4b5563', fontSize: '0.85rem' }}>
          Generated: {reportDate} &bull; Total Views: {views.length}
        </p>
      </div>

      <div className="page-header">
        <div className="page-header-info">
          <h1>Materialized Views</h1>
          <p>Create, manage, and monitor incrementally maintained data views.</p>
        </div>
        <div className="page-actions no-print">
          <ExportActions
            filename={`streamview-views-${dateSlug}`}
            data={views.map((v) => ({
              id: v.id,
              name: v.name,
              stream_id: v.stream_id,
              group_by: v.group_by || '',
              aggregates: v.aggregates?.map((a) => `${a.function}(${a.field || '*'}) AS ${a.as}`).join('; '),
              events_processed: v.events_processed,
              status: v.status,
              created_at: v.created_at,
            }))}
          />
          <button
            type="button"
            className="btn btn-secondary"
            onClick={loadViewsAndStreams}
            disabled={loading}
          >
            <RefreshCw size={15} style={{ animation: loading ? 'spin 1s linear infinite' : 'none' }} />
            <span>Refresh</span>
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => setIsCreateOpen(true)}
          >
            <Plus size={16} />
            <span>Create View</span>
          </button>
        </div>
      </div>

      {error && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>{error}</div>
        </div>
      )}
      {Object.keys(viewDataErrors).length > 0 && (
        <div className="callout callout-warning">
          <AlertCircle size={18} />
          <div>
            Computed data could not be loaded for {Object.keys(viewDataErrors).length} view(s):{' '}
            {Object.entries(viewDataErrors).map(([id, message]) => `${id} (${message})`).join('; ')}
          </div>
        </div>
      )}

      {/* KPI Cards Row */}
      <div className="kpi-row no-print views-kpi-row" style={{ marginBottom: '1.25rem' }}>
        <div className="kpi-card clickable-kpi" onClick={() => setIsCreateOpen(true)} role="button" tabIndex={0} title="Create a materialized view">
          <div className="kpi-card-inner">
            <span className="kpi-title">Total Views</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: 'var(--primary-light)', color: 'var(--primary)' }}>
              <Layers size={16} />
            </div>
          </div>
          <div className="kpi-value">{views.length}</div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Registered</span>
            <span>Continuous query pipelines</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setSearchQuery('active')} role="button" tabIndex={0} title="Filter active views">
          <div className="kpi-card-inner">
            <span className="kpi-title">Active Views</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#DCFCE7', color: 'var(--success)' }}>
              <CheckCircle2 size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {views.filter((v) => v.status.toLowerCase() === 'active').length}
          </div>
          <div className="kpi-footer">
            <span className={`kpi-badge ${activeViewCount > 0 ? 'kpi-badge-success' : 'kpi-badge-neutral'}`}>
              {activeViewCount} active
            </span>
            <span>Status reported by backend</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setSearchQuery('')} role="button" tabIndex={0} title="Show all continuously updating views">
          <div className="kpi-card-inner">
            <span className="kpi-title">Updating Views</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#E0E7FF', color: 'var(--secondary)' }}>
              <RefreshCcw size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {views.filter((v) => v.status.toLowerCase() === 'active' || v.status.toLowerCase() === 'updating').length}
          </div>
          <div className="kpi-footer">
            <span className="kpi-badge kpi-badge-purple">Continuous</span>
            <span>Delta accumulator updates</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setSearchQuery('')} role="button" tabIndex={0} title="Show all computed records">
          <div className="kpi-card-inner">
            <span className="kpi-title">View Events Processed</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#FEF3C7', color: 'var(--warning)' }}>
              <Database size={16} />
            </div>
          </div>
          <div className="kpi-value">
            {views.reduce((acc, v) => acc + (v.events_processed || 0), 0).toLocaleString()}
          </div>
          <div className="kpi-footer">
            <span className={`kpi-badge ${totalComputedRows === null ? 'kpi-badge-neutral' : 'kpi-badge-success'}`}>
              {totalComputedRows === null ? 'Unavailable' : 'Live'}
            </span>
            <span>{totalComputedRows === null ? 'Computed rows unavailable' : `${totalComputedRows.toLocaleString()} computed rows`}</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setSearchQuery('window')} role="button" tabIndex={0} title="Filter windowed views">
          <div className="kpi-card-inner">
            <span className="kpi-title">Windowed Views</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#F3E8FF', color: '#9333EA' }}>
              <RefreshCcw size={16} />
            </div>
          </div>
          <div className="kpi-value">{windowedViews}</div>
          <div className="kpi-footer">
            <span className="kpi-badge" style={{ color: '#9333EA', background: '#F3E8FF' }}>Event-time</span>
            <span>Tumbling / sliding</span>
          </div>
        </div>

        <div className="kpi-card clickable-kpi" onClick={() => setIsCreateOpen(true)} role="button" tabIndex={0} title="Deploy a view from a stream">
          <div className="kpi-card-inner">
            <span className="kpi-title">Source Streams</span>
            <div className="kpi-icon-wrap" style={{ backgroundColor: '#E0F2FE', color: '#0284C7' }}>
              <Layers size={16} />
            </div>
          </div>
          <div className="kpi-value">{new Set(views.map((view) => view.stream_id)).size}</div>
          <div className="kpi-footer">
            <span className="kpi-badge" style={{ color: '#0284C7', background: '#E0F2FE' }}>Linked</span>
            <span>Streams feeding views</span>
          </div>
        </div>
      </div>

      {/* Search Bar */}
      <div className="search-filter-bar no-print">
        <div className="search-input-wrap">
          <Search size={16} className="search-input-icon" />
          <input
            type="text"
            className="search-input"
            placeholder="Search views by name, ID, or group key..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
        </div>
      </div>

      {/* Views Table Card */}
      <div className="card">
        <div className="card-header">
          <div>
            <h3>Active Materialized Projections ({filteredViews.length})</h3>
            <p>Real-time continuous aggregations updated synchronously on event ingest</p>
          </div>
        </div>
        <div className="card-body" style={{ padding: 0 }}>
          {filteredViews.length === 0 ? (
            <div style={{ padding: '3rem 2rem' }}>
              <EmptyState
                title="No Materialized Views Found"
                description={
                  searchQuery
                    ? 'No views match your search criteria.'
                    : 'Deploy a materialized view to continuously calculate aggregates over your streams.'
                }
                actionLabel={searchQuery ? 'Clear Search' : 'Create View'}
                onAction={() => (searchQuery ? setSearchQuery('') : setIsCreateOpen(true))}
              />
            </div>
          ) : (
            <div className="table-responsive" style={{ border: 'none' }}>
              <table className="data-table">
                <thead>
                  <tr>
                    <th>View Name &amp; ID</th>
                    <th>Source Stream</th>
                    <th>Status</th>
                    <th>Records</th>
                    <th>Last Updated</th>
                    <th>Processing Information</th>
                    <th className="no-print" style={{ textAlign: 'right' }}>Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredViews.map((view) => {
                    const parentStream = streams.find((s) => s.id === view.stream_id);
                    const summary = getViewComputedSummary(view);
                    return (
                      <tr key={view.id}>
                        <td>
                          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.2rem' }}>
                            <button
                              type="button"
                              className="btn-ghost"
                              style={{
                                padding: 0,
                                border: 'none',
                                background: 'none',
                                textAlign: 'left',
                                cursor: 'pointer',
                                display: 'inline-flex',
                                alignItems: 'center',
                                gap: '0.35rem',
                              }}
                              onClick={() => handleInspectView(view)}
                              title="Click to inspect live calculated data"
                            >
                              <strong style={{ color: 'var(--primary)', fontSize: '0.9rem' }}>
                                {view.name}
                              </strong>
                              <Table size={13} color="var(--primary)" />
                            </button>
                            <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
                              <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.72rem', color: 'var(--text-dim)' }}>
                                {view.id}
                              </span>
                              <button
                                type="button"
                                className="btn-ghost no-print"
                                style={{ padding: '0.1rem', cursor: 'pointer', border: 'none' }}
                                onClick={() => handleCopyId(view.id)}
                                title="Copy View ID"
                              >
                                {copiedId === view.id ? <Check size={12} color="var(--success)" /> : <Copy size={12} />}
                              </button>
                            </div>
                          </div>
                        </td>
                        <td>
                          <span style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', fontWeight: 500 }}>
                            {parentStream?.name || view.stream_id}
                          </span>
                        </td>
                        <td>
                          <StatusBadge status={view.status} />
                        </td>
                        <td>
                          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.15rem' }}>
                            <strong style={{ color: 'var(--success)', fontSize: '0.88rem', fontFamily: 'var(--font-mono)' }}>
                              {(view.events_processed || 0).toLocaleString()} events
                            </strong>
                            <span style={{ fontSize: '0.72rem', color: 'var(--text-dim)' }}>
                              {summary.numRows === null
                                ? summary.totalFormatted
                                : `${summary.numRows} row${summary.numRows !== 1 ? 's' : ''} (${summary.totalFormatted})`}
                            </span>
                          </div>
                        </td>
                        <td>
                          <span style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                            {new Date(view.updated_at).toLocaleString([], {
                              month: 'short',
                              day: 'numeric',
                              hour: '2-digit',
                              minute: '2-digit',
                            })}
                          </span>
                        </td>
                        <td>
                          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.3rem', maxWidth: '320px' }}>
                            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
                              <span style={{ fontSize: '0.7rem', color: 'var(--text-muted)', fontWeight: 600 }}>GROUP BY:</span>
                              <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.75rem', color: 'var(--primary)', fontWeight: 600 }}>
                                {view.group_by || '(global)'}
                              </span>
                              {view.window && (
                                <span
                                  style={{
                                    fontSize: '0.68rem',
                                    padding: '0.1rem 0.35rem',
                                    borderRadius: 'var(--radius-sm)',
                                    backgroundColor: 'rgba(113, 60, 235, 0.1)',
                                    color: 'var(--primary)',
                                    fontWeight: 600,
                                  }}
                                >
                                  {view.window.type} ({view.window.duration})
                                </span>
                              )}
                            </div>
                            <div style={{ display: 'flex', gap: '0.25rem', flexWrap: 'wrap' }}>
                              {view.aggregates?.map((agg, idx) => (
                                <span
                                  key={idx}
                                  style={{
                                    fontSize: '0.7rem',
                                    padding: '0.1rem 0.35rem',
                                    borderRadius: 'var(--radius-sm)',
                                    backgroundColor: 'var(--background)',
                                    border: '1px solid var(--border)',
                                    fontFamily: 'var(--font-mono)',
                                  }}
                                >
                                  {agg.function.toUpperCase()}({agg.field || '*'})
                                </span>
                              ))}
                            </div>
                          </div>
                        </td>
                        <td className="no-print" style={{ textAlign: 'right' }}>
                          <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
                            <button
                              type="button"
                              className="btn btn-sm btn-secondary"
                              onClick={() => handleInspectView(view)}
                              title="Inspect Computed Aggregated Rows"
                            >
                              <Table size={13} />
                              <span>Data</span>
                            </button>
                            <button
                              type="button"
                              className="btn btn-sm btn-ghost"
                              onClick={() => navigate('/sql-workbench')}
                              title="Query in SQL Workbench"
                            >
                              <Terminal size={13} />
                              <span>Query</span>
                            </button>
                            <button
                              type="button"
                              className="btn btn-sm btn-danger"
                              onClick={() => setDeleteViewId(view.id)}
                              title="Drop View"
                            >
                              <Trash2 size={13} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>

      {/* CREATE VIEW MODAL */}
      <Modal
        isOpen={isCreateOpen}
        onClose={() => setIsCreateOpen(false)}
        title="Deploy Materialized Projection View"
        maxWidth="740px"
      >
        <div>
          <div style={{ display: 'flex', gap: '0.5rem', marginBottom: '1.25rem', borderBottom: '1px solid var(--border-color)', paddingBottom: '0.5rem' }}>
            <button
              type="button"
              className={`btn btn-sm ${activeTab === 'form' ? 'btn-primary' : 'btn-ghost'}`}
              onClick={() => setActiveTab('form')}
            >
              Interactive Form
            </button>
            <button
              type="button"
              className={`btn btn-sm ${activeTab === 'sql' ? 'btn-primary' : 'btn-ghost'}`}
              onClick={() => setActiveTab('sql')}
            >
              ANSI SQL DDL Preview
            </button>
          </div>

          {createError && (
            <div className="callout callout-warning">
              <AlertCircle size={16} />
              <div>{createError}</div>
            </div>
          )}

          {activeTab === 'form' ? (
            <form onSubmit={handleCreateView}>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
                <div className="form-group">
                  <label className="form-label">View Name <span style={{ color: 'var(--danger)' }}>*</span></label>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="e.g. revenue_by_country"
                    value={viewName}
                    onChange={(e) => setViewName(e.target.value)}
                    required
                  />
                </div>
                <div className="form-group">
                  <label className="form-label">Source Stream <span style={{ color: 'var(--danger)' }}>*</span></label>
                  <select
                    className="form-select"
                    value={selectedStreamId}
                    onChange={(e) => handleStreamSelect(e.target.value)}
                    required
                  >
                    {streams.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name} ({s.id})
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="form-group">
                <label className="form-label">Group By Key</label>
                <input
                  type="text"
                  className="form-input"
                  placeholder="e.g. country, sensor_id, user_id"
                  value={groupByField}
                  onChange={(e) => setGroupByField(e.target.value)}
                />
                {currentStream?.fields && currentStream.fields.length > 0 && (
                  <div style={{ display: 'flex', gap: '0.35rem', flexWrap: 'wrap', marginTop: '0.4rem' }}>
                    <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)' }}>Available fields:</span>
                    {currentStream.fields.map((f, i) => (
                      <button
                        key={i}
                        type="button"
                        className="btn-ghost"
                        style={{ fontSize: '0.72rem', padding: '0.1rem 0.35rem', borderRadius: 'var(--radius-xs)', backgroundColor: 'var(--bg-subtle)' }}
                        onClick={() => setGroupByField(f.name)}
                      >
                        {f.name}
                      </button>
                    ))}
                  </div>
                )}
              </div>

              {/* Temporal Window Controls (Phase 7) */}
              <div style={{ marginTop: '1rem', padding: '0.85rem', border: '1px solid var(--border-color)', borderRadius: 'var(--radius-md)', backgroundColor: 'var(--bg-subtle)' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
                  <label className="form-label" style={{ margin: 0, fontWeight: 600 }}>
                    Temporal Windowing
                  </label>
                  <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)' }}>Event-time continuous aggregation</span>
                </div>

                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '0.75rem', marginBottom: windowType !== 'none' ? '0.75rem' : '0' }}>
                  <div className="form-group" style={{ margin: 0 }}>
                    <label className="form-label" style={{ fontSize: '0.78rem' }}>Window Type</label>
                    <select
                      className="form-select"
                      style={{ padding: '0.35rem 0.6rem' }}
                      value={windowType}
                      onChange={(e) => setWindowType(e.target.value as any)}
                    >
                      <option value="none">None (Cumulative Lifetime)</option>
                      <option value="tumbling">Tumbling Window (Fixed non-overlapping)</option>
                      <option value="sliding">Sliding Window (Overlapping interval)</option>
                    </select>
                  </div>

                  {windowType !== 'none' && (
                    <div className="form-group" style={{ margin: 0 }}>
                      <label className="form-label" style={{ fontSize: '0.78rem' }}>Window Duration</label>
                      <input
                        type="text"
                        className="form-input"
                        style={{ padding: '0.35rem 0.6rem' }}
                        placeholder="e.g. 10s, 1m, 5m, 1h"
                        value={windowDuration}
                        onChange={(e) => setWindowDuration(e.target.value)}
                        required
                      />
                    </div>
                  )}
                </div>

                {windowType === 'sliding' && (
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '0.75rem', marginTop: '0.75rem' }}>
                    <div className="form-group" style={{ margin: 0 }}>
                      <label className="form-label" style={{ fontSize: '0.78rem' }}>Slide Step</label>
                      <input
                        type="text"
                        className="form-input"
                        style={{ padding: '0.35rem 0.6rem' }}
                        placeholder="e.g. 10s, 30s, 1m"
                        value={windowSlide}
                        onChange={(e) => setWindowSlide(e.target.value)}
                        required
                      />
                    </div>
                    <div className="form-group" style={{ margin: 0 }}>
                      <label className="form-label" style={{ fontSize: '0.78rem' }}>Allowed Lateness</label>
                      <input
                        type="text"
                        className="form-input"
                        style={{ padding: '0.35rem 0.6rem' }}
                        placeholder="e.g. 5s, 10s, 30s"
                        value={allowedLateness}
                        onChange={(e) => setAllowedLateness(e.target.value)}
                      />
                    </div>
                  </div>
                )}

                {windowType !== 'none' && (
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '0.75rem', marginTop: '0.75rem' }}>
                    <div className="form-group" style={{ margin: 0 }}>
                      <label className="form-label" style={{ fontSize: '0.78rem' }}>Late Event Policy</label>
                      <select
                        className="form-select"
                        style={{ padding: '0.35rem 0.6rem' }}
                        value={latePolicy}
                        onChange={(e) => setLatePolicy(e.target.value as any)}
                      >
                        <option value="drop">Drop (Reject after finalization)</option>
                        <option value="update">Update (Accept within lateness)</option>
                        <option value="dead_letter">Dead Letter (Audit log rejected)</option>
                      </select>
                    </div>
                    {windowType === 'tumbling' && (
                      <div className="form-group" style={{ margin: 0 }}>
                        <label className="form-label" style={{ fontSize: '0.78rem' }}>Allowed Lateness</label>
                        <input
                          type="text"
                          className="form-input"
                          style={{ padding: '0.35rem 0.6rem' }}
                          placeholder="e.g. 5s, 10s, 30s"
                          value={allowedLateness}
                          onChange={(e) => setAllowedLateness(e.target.value)}
                        />
                      </div>
                    )}
                  </div>
                )}
              </div>

              <div style={{ marginTop: '1.25rem', marginBottom: '0.75rem', display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <label className="form-label" style={{ margin: 0 }}>
                  Aggregation Functions ({aggregates.length})
                </label>
                <button
                  type="button"
                  className="btn btn-sm btn-secondary"
                  onClick={handleAddAggregate}
                >
                  <Plus size={13} />
                  <span>Add Aggregation</span>
                </button>
              </div>

              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem', maxHeight: '200px', overflowY: 'auto' }}>
                {aggregates.map((agg, idx) => (
                  <div
                    key={idx}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: '0.5rem',
                      padding: '0.5rem',
                      backgroundColor: 'var(--bg-subtle)',
                      borderRadius: 'var(--radius-md)',
                      border: '1px solid var(--border-color)',
                    }}
                  >
                    <select
                      className="form-select"
                      style={{ flex: 1.5, padding: '0.35rem 0.6rem' }}
                      value={agg.function}
                      onChange={(e) => handleAggregateChange(idx, 'function', e.target.value)}
                    >
                      <option value="count">COUNT</option>
                      <option value="sum">SUM</option>
                      <option value="avg">AVG</option>
                      <option value="min">MIN</option>
                      <option value="max">MAX</option>
                    </select>

                    <input
                      type="text"
                      className="form-input"
                      style={{ flex: 2, padding: '0.35rem 0.6rem' }}
                      placeholder={agg.function === 'count' ? 'Field or *' : 'Target numeric field'}
                      value={agg.field || ''}
                      onChange={(e) => handleAggregateChange(idx, 'field', e.target.value)}
                    />

                    <span style={{ fontSize: '0.75rem', color: 'var(--text-dim)', fontWeight: 600 }}>AS</span>

                    <input
                      type="text"
                      className="form-input"
                      style={{ flex: 2, padding: '0.35rem 0.6rem' }}
                      placeholder="Output column alias"
                      value={agg.as}
                      onChange={(e) => handleAggregateChange(idx, 'as', e.target.value)}
                    />

                    <button
                      type="button"
                      className="btn-icon-only btn-danger"
                      style={{ width: '28px', height: '28px' }}
                      onClick={() => handleRemoveAggregate(idx)}
                      title="Remove aggregation"
                    >
                      <Trash2 size={13} />
                    </button>
                  </div>
                ))}
              </div>

              <div className="modal-footer" style={{ marginTop: '1.5rem', padding: 0, background: 'none' }}>
                <button
                  type="button"
                  className="btn btn-secondary"
                  onClick={() => setIsCreateOpen(false)}
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  className="btn btn-primary"
                  disabled={creating}
                >
                  {creating ? 'Deploying...' : 'Deploy View'}
                </button>
              </div>
            </form>
          ) : (
            <div>
              <p style={{ fontSize: '0.85rem', color: 'var(--text-muted)', marginBottom: '0.75rem' }}>
                This standard ANSI SQL DDL is compiled by the StreamView engine to build this view:
              </p>
              <pre
                style={{
                  padding: '1rem',
                  backgroundColor: 'var(--code-bg)',
                  color: 'var(--code-text)',
                  borderRadius: 'var(--radius-md)',
                  fontSize: '0.85rem',
                  lineHeight: 1.6,
                  overflowX: 'auto',
                }}
              >
                {generateSQLPreview()}
              </pre>
            </div>
          )}
        </div>
      </Modal>

      {/* VIEW DATA INSPECTOR MODAL */}
      <Modal
        isOpen={Boolean(inspectingView)}
        onClose={() => setInspectingView(null)}
        title={`Live View Projection: ${inspectingView?.name || ''}`}
        maxWidth="850px"
      >
        <div>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1rem', flexWrap: 'wrap', gap: '0.5rem' }}>
            <div>
              <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                Computed Rows: <strong>{viewData?.total_rows ?? 0}</strong> &bull; Updated: {viewData ? new Date(viewData.updated_at).toLocaleTimeString() : '...'}
              </span>
            </div>
            {viewData && viewData.rows && (
              <ExportActions
                filename={`${inspectingView?.name || 'view'}-data`}
                data={viewData.rows}
              />
            )}
          </div>

          {dataError && (
            <div className="callout callout-warning">
              <AlertCircle size={16} />
              <div>{dataError}</div>
            </div>
          )}

          {/* Top Metric Summary Banner */}
          {viewData && viewData.rows && viewData.rows.length > 0 && (
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))',
                gap: '0.75rem',
                marginBottom: '1rem',
                padding: '0.85rem 1.1rem',
                backgroundColor: 'var(--bg-subtle)',
                borderRadius: 'var(--radius-md)',
                border: '1px solid var(--border-color)',
              }}
            >
              <div>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-dim)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                  Grand Calculated Total
                </span>
                <div style={{ fontFamily: 'var(--font-mono)', fontSize: '1.35rem', fontWeight: 700, color: 'var(--success)', marginTop: '0.15rem' }}>
                  {(() => {
                    const primaryAgg = inspectingView?.aggregates?.[0]?.as || '';
                    let sum = 0;
                    let hasNumeric = false;
                    for (const r of viewData.rows) {
                      if (primaryAgg && typeof r[primaryAgg] === 'number') {
                        sum += r[primaryAgg];
                        hasNumeric = true;
                      } else {
                        for (const [k, v] of Object.entries(r)) {
                          if (k !== inspectingView?.group_by && typeof v === 'number') {
                            sum += v;
                            hasNumeric = true;
                            break;
                          }
                        }
                      }
                    }
                    return hasNumeric
                      ? sum.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 2 })
                      : `${viewData.rows.length} rows`;
                  })()}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-dim)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                  Group Dimension
                </span>
                <div style={{ fontFamily: 'var(--font-mono)', fontSize: '1.1rem', fontWeight: 600, color: 'var(--violet)', marginTop: '0.15rem' }}>
                  {inspectingView?.group_by || '(global)'}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-dim)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                  Active Group Keys
                </span>
                <div style={{ fontFamily: 'var(--font-mono)', fontSize: '1.1rem', fontWeight: 600, color: 'var(--text-main)', marginTop: '0.15rem' }}>
                  {viewData.rows.length}
                </div>
              </div>
              <div>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-dim)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                  Events Ingested
                </span>
                <div style={{ fontFamily: 'var(--font-mono)', fontSize: '1.1rem', fontWeight: 600, color: 'var(--blue)', marginTop: '0.15rem' }}>
                  {(inspectingView?.events_processed || 0).toLocaleString()}
                </div>
              </div>
            </div>
          )}

          {/* ECharts Visualization of Current Rows */}
          {viewData && viewData.rows && viewData.rows.length > 0 && (
            <div style={{ marginBottom: '1.5rem', border: '1px solid var(--border-color)', borderRadius: 'var(--radius-md)', padding: '0.75rem' }}>
              <EChartContainer option={buildViewDataChart()} height="220px" />
            </div>
          )}

          {loadingData ? (
            <p style={{ fontSize: '0.85rem', color: 'var(--text-muted)' }}>Fetching live state accumulators...</p>
          ) : !viewData || !viewData.rows || viewData.rows.length === 0 ? (
            <div style={{ padding: '2rem' }}>
              <EmptyState
                title="No Aggregated Rows Yet"
                description="Publish events to the source stream to see computed groups populated."
                actionLabel="Close"
                onAction={() => setInspectingView(null)}
              />
            </div>
          ) : (
            <div className="table-responsive" style={{ maxHeight: '280px', overflowY: 'auto' }}>
              <table className="data-table">
                <thead>
                  <tr>
                    {Object.keys(viewData.rows[0]).map((col) => (
                      <th key={col}>{col}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {viewData.rows.map((row, rIdx) => (
                    <tr key={rIdx}>
                      {Object.keys(row).map((col) => (
                        <td key={col}>
                          <span style={{ fontFamily: typeof row[col] === 'number' ? 'var(--font-mono)' : 'inherit' }}>
                            {typeof row[col] === 'object' ? JSON.stringify(row[col]) : String(row[col])}
                          </span>
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </Modal>

      {/* DELETE VIEW MODAL */}
      <Modal
        isOpen={Boolean(deleteViewId)}
        onClose={() => setDeleteViewId(null)}
        title="Confirm Drop Materialized View"
        maxWidth="460px"
      >
        <div>
          <p style={{ fontSize: '0.88rem', color: 'var(--text-secondary)', lineHeight: 1.5, marginBottom: '1.25rem' }}>
            Are you sure you want to drop materialized view <code style={{ color: 'var(--danger)', fontWeight: 600 }}>{deleteViewId}</code>?
            Accumulated states in PostgreSQL and cached projections will be removed.
          </p>
          <div className="modal-footer" style={{ padding: 0, background: 'none' }}>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setDeleteViewId(null)}
              disabled={deleting}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-danger"
              onClick={confirmDeleteView}
              disabled={deleting}
            >
              {deleting ? 'Dropping...' : 'Drop View'}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
};
