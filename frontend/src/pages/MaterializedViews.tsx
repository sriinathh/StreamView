import React, { useEffect, useState, useCallback } from 'react';
import {
  Layers,
  Plus,
  Trash2,
  Table,
  RefreshCw,
  AlertCircle,
  BarChart2,
  Code2,
  Zap,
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
import type { EChartsOption } from 'echarts';

export const MaterializedViews: React.FC = () => {
  const [views, setViews] = useState<View[]>([]);
  const [streams, setStreams] = useState<Stream[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Create View Modal
  const [isCreateOpen, setIsCreateOpen] = useState(false);
  const [viewName, setViewName] = useState('');
  const [viewDesc, setViewDesc] = useState('');
  const [selectedStreamId, setSelectedStreamId] = useState('');
  const [groupByField, setGroupByField] = useState('country');
  const [aggregates, setAggregates] = useState<AggregateDefinition[]>([
    { function: 'count', as: 'order_count' },
    { function: 'sum', field: 'amount', as: 'total_revenue' },
  ]);
  const [activeTab, setActiveTab] = useState<'form' | 'sql'>('form');
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  // View Data Inspector
  const [inspectingView, setInspectingView] = useState<View | null>(null);
  const [viewData, setViewData] = useState<ViewDataResponse | null>(null);
  const [loadingData, setLoadingData] = useState(false);
  const [dataError, setDataError] = useState<string | null>(null);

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
      if (sData.length > 0 && !selectedStreamId) {
        setSelectedStreamId(sData[0].id);
      }
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, [selectedStreamId]);

  useEffect(() => {
    loadViewsAndStreams();
  }, [loadViewsAndStreams]);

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

  const generateSQLPreview = (): string => {
    const selectedStream = streams.find((s) => s.id === selectedStreamId);
    const streamName = selectedStream ? selectedStream.name : selectedStreamId || 'stream_target';
    const selectCols: string[] = [];
    if (groupByField.trim()) {
      selectCols.push(groupByField.trim());
    }
    aggregates.forEach((agg) => {
      if (agg.function === 'count') {
        selectCols.push(`COUNT(${agg.field || '*'}) AS ${agg.as || 'count'}`);
      } else {
        selectCols.push(`${agg.function.toUpperCase()}(${agg.field || 'col'}) AS ${agg.as || 'agg'}`);
      }
    });

    const groupByClause = groupByField.trim() ? `\nGROUP BY ${groupByField.trim()}` : '';
    return `CREATE MATERIALIZED VIEW ${viewName.trim() || 'my_stream_view'} AS\nSELECT\n  ${selectCols.join(',\n  ')}\nFROM ${streamName}${groupByClause};`;
  };

  const handleCreateView = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!viewName.trim()) {
      setCreateError('View name is required.');
      return;
    }
    if (!selectedStreamId) {
      setCreateError('Please select a target stream.');
      return;
    }
    if (aggregates.length === 0) {
      setCreateError('At least one aggregation definition is required.');
      return;
    }

    setCreating(true);
    setCreateError(null);
    try {
      const payload: CreateViewRequest = {
        name: viewName.trim(),
        description: viewDesc.trim() || undefined,
        stream_id: selectedStreamId,
        group_by: groupByField.trim() || undefined,
        aggregates: aggregates.filter((a) => a.as.trim() !== ''),
      };
      await StreamViewAPI.createView(payload);
      setIsCreateOpen(false);
      setViewName('');
      setViewDesc('');
      await loadViewsAndStreams();
    } catch (err) {
      setCreateError(parseApiError(err));
    } finally {
      setCreating(false);
    }
  };

  const handleDeleteView = async (id: string, name: string) => {
    if (!window.confirm(`Delete materialized view "${name}" (${id})?`)) return;
    try {
      await StreamViewAPI.deleteView(id);
      await loadViewsAndStreams();
      if (inspectingView?.id === id) {
        setInspectingView(null);
      }
    } catch (err) {
      alert(`Failed to delete view: ${parseApiError(err)}`);
    }
  };

  const openDataInspector = async (view: View) => {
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

  // Build chart options for the inspected view
  const buildChartOption = (): EChartsOption => {
    if (!viewData || !viewData.rows || viewData.rows.length === 0) {
      return {};
    }

    const groupKey = inspectingView?.group_by || 'key';
    const categories = viewData.rows.map((r) => String(r[groupKey] || 'Global'));
    
    // Pick the first numeric aggregate for visualization
    const aggNames = inspectingView?.aggregates.map((a) => a.as) || [];
    const metricCol = aggNames[0] || Object.keys(viewData.rows[0]).find((k) => k !== groupKey) || '';
    const seriesData = viewData.rows.map((r) => Number(r[metricCol]) || 0);

    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
      },
      grid: {
        top: 20,
        left: 50,
        right: 20,
        bottom: 30,
      },
      xAxis: {
        type: 'category',
        data: categories,
        axisLine: { lineStyle: { color: 'var(--border-color)' } },
        axisLabel: { color: 'var(--text-muted)' },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'var(--border-subtle)' } },
        axisLabel: { color: 'var(--text-muted)' },
      },
      series: [
        {
          name: metricCol,
          type: 'bar',
          data: seriesData,
          itemStyle: {
            color: '#2563eb',
            borderRadius: [4, 4, 0, 0],
          },
        },
      ],
    };
  };

  return (
    <div>
      <div className="page-header">
        <div className="page-header-info">
          <h1>Materialized Views</h1>
          <p>Continuous streaming aggregations computed incrementally with zero query latency</p>
        </div>
        <div className="page-actions">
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

      {/* Views Table */}
      <div className="card">
        <div className="table-container">
          {loading && views.length === 0 ? (
            <div style={{ padding: '3rem', textAlign: 'center', color: 'var(--text-muted)' }}>
              Loading materialized views from StreamView engine...
            </div>
          ) : views.length === 0 ? (
            <EmptyState
              icon={<Layers size={32} />}
              title="No Materialized Views Defined"
              description="Materialized views continuously maintain rollups and aggregates over incoming event streams, enabling sub-millisecond data queries."
              action={
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => setIsCreateOpen(true)}
                >
                  <Plus size={16} />
                  <span>Define Your First View</span>
                </button>
              }
            />
          ) : (
            <table className="data-table">
              <thead>
                <tr>
                  <th>View Details</th>
                  <th>Source Stream</th>
                  <th>Group Key</th>
                  <th>Aggregations</th>
                  <th>Events Ingested</th>
                  <th>Status</th>
                  <th style={{ textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {views.map((view) => (
                  <tr key={view.id}>
                    <td>
                      <div style={{ fontWeight: 600, color: 'var(--text-main)', fontSize: '0.92rem' }}>
                        {view.name}
                      </div>
                      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)', fontFamily: 'var(--font-mono)' }}>
                        ID: {view.id}
                      </div>
                      {view.description && (
                        <div style={{ fontSize: '0.78rem', color: 'var(--text-muted)', marginTop: '0.2rem' }}>
                          {view.description}
                        </div>
                      )}
                    </td>
                    <td>
                      <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.78rem' }}>
                        {streams.find((s) => s.id === view.stream_id)?.name || view.stream_id}
                      </span>
                    </td>
                    <td>
                      <span
                        style={{
                          fontSize: '0.78rem',
                          fontFamily: 'var(--font-mono)',
                          padding: '0.15rem 0.45rem',
                          borderRadius: 'var(--radius-sm)',
                          backgroundColor: 'var(--bg-subtle)',
                        }}
                      >
                        {view.group_by || 'Global (None)'}
                      </span>
                    </td>
                    <td>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.3rem', maxWidth: '280px' }}>
                        {view.aggregates?.map((agg, idx) => (
                          <span
                            key={idx}
                            style={{
                              fontSize: '0.72rem',
                              padding: '0.15rem 0.4rem',
                              borderRadius: 'var(--radius-sm)',
                              backgroundColor: 'var(--bg-subtle)',
                              border: '1px solid var(--border-color)',
                              fontFamily: 'var(--font-mono)',
                            }}
                          >
                            {agg.function.toUpperCase()}({agg.field || '*'}) ➔ <strong>{agg.as}</strong>
                          </span>
                        ))}
                      </div>
                    </td>
                    <td>
                      <span style={{ fontFamily: 'var(--font-mono)', fontWeight: 600 }}>
                        {view.events_processed.toLocaleString()}
                      </span>
                    </td>
                    <td>
                      <StatusBadge status={view.status} />
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                        <button
                          type="button"
                          className="btn btn-secondary"
                          style={{ fontSize: '0.75rem', padding: '0.3rem 0.6rem' }}
                          onClick={() => openDataInspector(view)}
                        >
                          <Table size={13} />
                          <span>Inspect Data</span>
                        </button>
                        <button
                          type="button"
                          className="btn-icon-only"
                          title="Delete View"
                          onClick={() => handleDeleteView(view.id, view.name)}
                          style={{ color: 'var(--danger)' }}
                        >
                          <Trash2 size={14} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {/* Modal: Create Materialized View */}
      <Modal
        isOpen={isCreateOpen}
        onClose={() => setIsCreateOpen(false)}
        title="Create Materialized Streaming View"
        maxWidth="720px"
        footer={
          <>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setIsCreateOpen(false)}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={handleCreateView}
              disabled={creating}
            >
              {creating ? 'Creating...' : 'Deploy View'}
            </button>
          </>
        }
      >
        <div>
          {/* Tabs: Declarative Builder vs Future SQL DDL Preview */}
          <div style={{ display: 'flex', gap: '0.5rem', marginBottom: '1.25rem', borderBottom: '1px solid var(--border-color)', paddingBottom: '0.5rem' }}>
            <button
              type="button"
              className={`btn ${activeTab === 'form' ? 'btn-primary' : 'btn-secondary'}`}
              style={{ fontSize: '0.8rem', padding: '0.35rem 0.75rem' }}
              onClick={() => setActiveTab('form')}
            >
              <Zap size={14} />
              <span>Declarative Builder</span>
            </button>
            <button
              type="button"
              className={`btn ${activeTab === 'sql' ? 'btn-primary' : 'btn-secondary'}`}
              style={{ fontSize: '0.8rem', padding: '0.35rem 0.75rem' }}
              onClick={() => setActiveTab('sql')}
            >
              <Code2 size={14} />
              <span>SQL Preview &amp; Future DDL</span>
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
                  <label className="form-label">View Name *</label>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="e.g. hourly_sales_by_country"
                    value={viewName}
                    onChange={(e) => setViewName(e.target.value)}
                    required
                  />
                </div>

                <div className="form-group">
                  <label className="form-label">Target Stream *</label>
                  <select
                    className="form-select"
                    value={selectedStreamId}
                    onChange={(e) => setSelectedStreamId(e.target.value)}
                    required
                  >
                    {streams.length === 0 && (
                      <option value="">No streams found - please create a stream first</option>
                    )}
                    {streams.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name} ({s.id})
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
                <div className="form-group">
                  <label className="form-label">Group By Field (Optional)</label>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="e.g. country, user_id (leave empty for global)"
                    value={groupByField}
                    onChange={(e) => setGroupByField(e.target.value)}
                  />
                  <span className="form-help">Aggregates will be segmented by this field</span>
                </div>

                <div className="form-group">
                  <label className="form-label">Description</label>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="e.g. Tracks total revenue grouped by territory"
                    value={viewDesc}
                    onChange={(e) => setViewDesc(e.target.value)}
                  />
                </div>
              </div>

              <div style={{ marginTop: '1rem' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
                  <label className="form-label" style={{ margin: 0 }}>Incremental Aggregates</label>
                  <button
                    type="button"
                    className="btn btn-secondary"
                    style={{ fontSize: '0.72rem', padding: '0.2rem 0.5rem' }}
                    onClick={handleAddAggregate}
                  >
                    <Plus size={12} />
                    <span>Add Aggregate</span>
                  </button>
                </div>

                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
                  {aggregates.map((agg, idx) => (
                    <div key={idx} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                      <select
                        className="form-select"
                        value={agg.function}
                        onChange={(e) => handleAggregateChange(idx, 'function', e.target.value)}
                        style={{ width: '110px' }}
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
                        placeholder={agg.function === 'count' ? 'Field (optional for count)' : 'Payload field (e.g. amount)'}
                        value={agg.field || ''}
                        onChange={(e) => handleAggregateChange(idx, 'field', e.target.value)}
                        style={{ flex: 1 }}
                      />

                      <span style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>AS</span>

                      <input
                        type="text"
                        className="form-input"
                        placeholder="Alias (e.g. total_rev)"
                        value={agg.as}
                        onChange={(e) => handleAggregateChange(idx, 'as', e.target.value)}
                        style={{ flex: 1 }}
                        required
                      />

                      <button
                        type="button"
                        className="btn-icon-only"
                        onClick={() => handleRemoveAggregate(idx)}
                        title="Remove Aggregate"
                        style={{ color: 'var(--danger)' }}
                      >
                        <Trash2 size={14} />
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            </form>
          ) : (
            <div>
              <div className="callout callout-info">
                <Code2 size={16} />
                <div>
                  <strong>Upcoming Feature:</strong> StreamView is developing a native SQL DDL parser. Below is the SQL representation of this view definition, which will compile directly in future engine releases.
                </div>
              </div>

              <div className="sql-editor-container">
                <div className="sql-editor-toolbar">
                  <span>SQL DDL PREVIEW</span>
                  <span>Dialect: StreamView ANSI SQL</span>
                </div>
                <textarea
                  className="sql-textarea"
                  readOnly
                  rows={8}
                  value={generateSQLPreview()}
                />
              </div>
            </div>
          )}
        </div>
      </Modal>

      {/* Modal: View Real-Time Data Inspector */}
      <Modal
        isOpen={!!inspectingView}
        onClose={() => setInspectingView(null)}
        title={inspectingView ? `Materialized View Inspector: ${inspectingView.name}` : ''}
        maxWidth="850px"
        footer={
          <button
            type="button"
            className="btn btn-secondary"
            onClick={() => setInspectingView(null)}
          >
            Close
          </button>
        }
      >
        {inspectingView && (
          <div>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1rem' }}>
              <div>
                <span style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>
                  Target Stream: <strong>{inspectingView.stream_id}</strong> &bull; Group By: <strong>{inspectingView.group_by || 'Global'}</strong>
                </span>
              </div>
              <button
                type="button"
                className="btn btn-secondary"
                style={{ fontSize: '0.75rem', padding: '0.25rem 0.6rem' }}
                onClick={() => openDataInspector(inspectingView)}
              >
                <RefreshCw size={13} style={{ animation: loadingData ? 'spin 1s linear infinite' : 'none' }} />
                <span>Re-query Data</span>
              </button>
            </div>

            {dataError && (
              <div className="callout callout-warning">
                <AlertCircle size={16} />
                <div>{dataError}</div>
              </div>
            )}

            {loadingData ? (
              <div style={{ padding: '3rem', textAlign: 'center', color: 'var(--text-muted)' }}>
                Querying materialized state...
              </div>
            ) : !viewData || viewData.rows.length === 0 ? (
              <EmptyState
                icon={<Table size={32} />}
                title="No Data in Materialized View Yet"
                description={`This view has processed ${inspectingView.events_processed} events. Ingest events into stream "${inspectingView.stream_id}" to see live incremental calculations.`}
              />
            ) : (
              <div>
                {/* Visual Chart if multi-row grouped data */}
                {viewData.rows.length > 0 && inspectingView.group_by && (
                  <div style={{ marginBottom: '1.5rem', border: '1px solid var(--border-color)', borderRadius: 'var(--radius-md)', padding: '1rem' }}>
                    <div style={{ fontSize: '0.8rem', fontWeight: 600, marginBottom: '0.5rem', color: 'var(--text-muted)', display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
                      <BarChart2 size={15} />
                      <span>Materialized Aggregate Distribution</span>
                    </div>
                    <EChartContainer option={buildChartOption()} height={240} />
                  </div>
                )}

                {/* Table */}
                <div className="table-container" style={{ maxHeight: '350px', overflowY: 'auto' }}>
                  <table className="data-table">
                    <thead>
                      <tr>
                        {Object.keys(viewData.rows[0]).map((colKey) => (
                          <th key={colKey}>{colKey}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {viewData.rows.map((row, rowIdx) => (
                        <tr key={rowIdx}>
                          {Object.keys(row).map((colKey) => (
                            <td key={colKey} style={{ fontFamily: typeof row[colKey] === 'number' ? 'var(--font-mono)' : 'inherit' }}>
                              {String(row[colKey])}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div style={{ marginTop: '0.75rem', fontSize: '0.72rem', color: 'var(--text-dim)', textAlign: 'right' }}>
                  Total Rows: {viewData.total_rows} &bull; Updated: {new Date(viewData.updated_at).toLocaleTimeString()}
                </div>
              </div>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
};
