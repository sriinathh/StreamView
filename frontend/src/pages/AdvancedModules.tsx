import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Activity, AlertTriangle, Check, ChevronRight, Code2, Database, Gauge, GitBranch, GripVertical, Layers3, Play, Plus, RefreshCw, Save, Search, ShieldCheck, Sparkles, Square, Trash2, Workflow, XCircle, Zap } from 'lucide-react';
import { Link } from 'react-router-dom';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { EventSchema, Pipeline, ReplayJob, SQLCompileResult, Stream, StreamEvent, StreamEventStats, View } from '../types/api';
import { useEngine } from '../context/EngineContext';
import { MetricCard } from '../components/common/MetricCard';
import { PageHeader } from '../components/common/PageHeader';

type PipelineNode = { id: string; label: string; icon: string; x: number; y: number };

export const PipelineBuilder: React.FC = () => {
  const [pipelines, setPipelines] = useState<Pipeline[]>([]);
  const [pipelineId, setPipelineId] = useState('');
  const [pipelineName, setPipelineName] = useState('');
  const [nodes, setNodes] = useState<PipelineNode[]>([]);
  const [selected, setSelected] = useState('');
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loadingPipeline, setLoadingPipeline] = useState(true);
  const [validation, setValidation] = useState<{ valid: boolean; message: string } | null>(null);
  const [error, setError] = useState('');
  const selectedPipelineId = useRef('');
  const palette = ['Stream Input', 'Transform', 'Validation', 'Window Processor', 'Stream Join', 'Output'];

  const applyPipelineList = useCallback((items: Pipeline[]) => {
    setPipelines(items);
    const pipeline = items.find((item) => item.id === selectedPipelineId.current) || items[0];
    if (pipeline) {
      selectedPipelineId.current = pipeline.id;
      setPipelineId(pipeline.id);
      setPipelineName(pipeline.name);
      setNodes(pipeline.nodes);
      setSelected(pipeline.nodes[0]?.id || '');
      setSaved(true);
    } else {
      selectedPipelineId.current = '';
      setPipelineId('');
      setPipelineName('');
      setNodes([]);
      setSelected('');
      setSaved(false);
    }
    setValidation(null);
  }, []);

  const loadPipeline = useCallback(async () => {
    setLoadingPipeline(true);
    setError('');
    try {
      const items = await StreamViewAPI.listPipelines();
      applyPipelineList(items);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoadingPipeline(false);
    }
  }, [applyPipelineList]);

  useEffect(() => {
    let active = true;
    StreamViewAPI.listPipelines()
      .then((items) => { if (active) applyPipelineList(items); })
      .catch((err) => { if (active) setError(parseApiError(err)); })
      .finally(() => { if (active) setLoadingPipeline(false); });
    return () => { active = false; };
  }, [applyPipelineList]);

  const refreshPipeline = () => {
    if (!saved && (pipelineName.trim() || nodes.length > 0) && !window.confirm('Discard the unsaved pipeline design and reload from the backend?')) return;
    void loadPipeline();
  };

  const save = async () => {
    if (!pipelineName.trim()) {
      setError('Enter a pipeline name before saving.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const currentPipeline = pipelines.find((item) => item.id === pipelineId);
      const pipeline = await StreamViewAPI.savePipeline(nodes, pipelineId, pipelineName, currentPipeline?.created_at);
      selectedPipelineId.current = pipeline.id;
      setPipelineId(pipeline.id);
      setPipelineName(pipeline.name);
      setNodes(pipeline.nodes);
      setPipelines((items) => {
        const index = items.findIndex((item) => item.id === pipeline.id);
        if (index < 0) return [pipeline, ...items];
        return items.map((item) => item.id === pipeline.id ? pipeline : item);
      });
      setSaved(true);
      setValidation(null);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setBusy(false);
    }
  };

  const validate = async () => {
    setBusy(true);
    setError('');
    try {
      const result = await StreamViewAPI.validatePipeline(nodes);
      setValidation({
        valid: result.valid,
        message: result.valid ? 'Pipeline structure is valid.' : result.errors.join(' Â· '),
      });
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setBusy(false);
    }
  };

  const addNode = (label: string) => {
    const idBase = label.toLowerCase().replace(/\s+/g, '-');
    let nodeNumber = nodes.length + 1;
    while (nodes.some((existing) => existing.id === `${idBase}-${nodeNumber}`)) {
      nodeNumber += 1;
    }
    const node: PipelineNode = {
      id: `${idBase}-${nodeNumber}`,
      label,
      icon: 'â—‡',
      x: 30 + nodes.length * 180,
      y: 80,
    };
    setNodes((items) => [...items, node]);
    setSelected(node.id);
    setSaved(false);
    setValidation(null);
  };

  const choosePipeline = (id: string) => {
    const pipeline = pipelines.find((item) => item.id === id);
    if (!pipeline) {
      if (!saved && (pipelineName.trim() || nodes.length > 0) && !window.confirm('Discard the unsaved pipeline design?')) return;
      selectedPipelineId.current = '';
      setPipelineId('');
      setPipelineName('');
      setNodes([]);
      setSelected('');
      setSaved(false);
      setValidation(null);
      setError('');
      return;
    }
    if (!saved && (pipelineName.trim() || nodes.length > 0) && !window.confirm('Discard the unsaved pipeline design?')) return;
    selectedPipelineId.current = pipeline.id;
    setPipelineId(pipeline.id);
    setPipelineName(pipeline.name);
    setNodes(pipeline.nodes);
    setSelected(pipeline.nodes[0]?.id || '');
    setSaved(true);
    setValidation(null);
    setError('');
  };

  const moveSelected = (direction: -1 | 1) => {
    const index = nodes.findIndex((node) => node.id === selected);
    const target = index + direction;
    if (index < 0 || target < 0 || target >= nodes.length) return;
    setNodes((items) => {
      const reordered = [...items];
      [reordered[index], reordered[target]] = [reordered[target], reordered[index]];
      return reordered.map((node, position) => ({ ...node, x: 30 + position * 180, y: 80 }));
    });
    setSaved(false);
    setValidation(null);
  };

  const removeSelected = () => {
    const index = nodes.findIndex((node) => node.id === selected);
    if (index < 0) return;
    const remaining = nodes
      .filter((node) => node.id !== selected)
      .map((node, position) => ({ ...node, x: 30 + position * 180, y: 80 }));
    setNodes(remaining);
    setSelected(remaining[Math.min(index, remaining.length - 1)]?.id || '');
    setSaved(false);
    setValidation(null);
  };

  const startNewPipeline = () => {
    if (!saved && (pipelineName.trim() || nodes.length > 0) && !window.confirm('Discard the unsaved pipeline design?')) return;
    selectedPipelineId.current = '';
    setPipelineId('');
    setPipelineName('');
    setNodes([]);
    setSelected('');
    setSaved(false);
    setValidation(null);
    setError('');
  };

  const fitCanvas = () => {
    setNodes((items) => items.map((node, index) => ({ ...node, x: 30 + index * 180, y: 80 })));
    setSaved(false);
    setValidation(null);
  };
  const clearCanvas = () => {
    setNodes([]);
    setSelected('');
    setSaved(false);
    setValidation(null);
  };
  const canvasWidth = Math.max(720, ...nodes.map((node) => Math.max(0, node.x) + 165));
  const selectedNode = nodes.find((node) => node.id === selected);

  return <AdvancedShell
    title="Pipeline Builder"
    subtitle="Create, validate, and save pipeline definitions using the backend registry."
    actions={
      <>
        <button className="btn btn-secondary" onClick={refreshPipeline} disabled={loadingPipeline || busy}>
          <RefreshCw size={14} className={loadingPipeline ? 'icon-spin' : undefined} /> Refresh
        </button>
        <button className="btn btn-secondary" onClick={startNewPipeline} disabled={loadingPipeline || busy}>
          <Plus size={14} /> New pipeline
        </button>
        <button className="btn btn-primary" onClick={() => void save()} disabled={busy || loadingPipeline || saved || !pipelineName.trim()}>
          <Save size={14} /> {busy ? 'Saving...' : saved ? 'Saved' : 'Save design'}
        </button>
      </>
    }
  >
    {error && <div className="advanced-error"><XCircle size={16} /> {error}</div>}
    {loadingPipeline && <div className="advanced-note"><RefreshCw size={14} className="icon-spin" /> Loading saved pipeline definition...</div>}
    <div className="advanced-metrics-row">
      <MetricCard label="Pipeline nodes" value={nodes.length} subtext={saved ? 'Loaded from backend' : 'Current design'} icon={<Workflow size={18} />} color="purple" />
      <MetricCard label="Connections" value={Math.max(0, nodes.length - 1)} subtext="Ordered node sequence" icon={<GitBranch size={18} />} color="blue" />
      <MetricCard label="Persistence" value={saved ? 'Saved' : 'Unsaved'} subtext={pipelineId ? `Backend ID: ${pipelineId}` : 'Not yet saved'} icon={<Database size={18} />} color={saved ? 'green' : 'amber'} />
    </div>
    <section className="advanced-panel pipeline-meta">
      <label className="form-label">
        Pipeline name
        <input className="form-input" value={pipelineName} onChange={(event) => { setPipelineName(event.target.value); setSaved(false); setError(''); }} placeholder="e.g. Orders aggregation" disabled={loadingPipeline || busy} />
      </label>
      <label className="form-label">
        Saved pipeline
        <select className="form-input" value={pipelineId} onChange={(event) => choosePipeline(event.target.value)} disabled={loadingPipeline || busy}>
          <option value="">New design</option>
          {pipelines.map((pipeline) => <option key={pipeline.id} value={pipeline.id}>{pipeline.name}</option>)}
        </select>
      </label>
      <div className="pipeline-meta-note">{pipelines.length} pipeline{pipelines.length === 1 ? '' : 's'} loaded from backend</div>
    </section>
    <div className="pipeline-layout">
      <aside className="advanced-panel pipeline-palette">
        <div className="advanced-panel-title">Node palette</div>
        <p>Click to add a building block</p>
        <div className="pipeline-palette-list">
          {['Event Source', ...palette, 'Aggregation', 'Materialized View'].map((label) => (
            <button key={label} onClick={() => addNode(label)} disabled={loadingPipeline || busy}>
              <GripVertical size={14} /><span>{label}</span><Plus size={13} />
            </button>
          ))}
        </div>
        <div className="advanced-note"><AlertTriangle size={14} /> Definitions are saved on the backend; execution is intentionally separate.</div>
      </aside>
      <section className="advanced-panel pipeline-canvas-wrap">
        <div className="advanced-panel-header">
          <div><strong>Pipeline canvas</strong><small>{nodes.length} nodes Â· {Math.max(0, nodes.length - 1)} connections</small></div>
          <div className="pipeline-controls">
            <button title="Fit canvas" onClick={fitCanvas} disabled={loadingPipeline || nodes.length === 0}><Search size={14} /></button>
            <button title="Clear nodes" onClick={clearCanvas} disabled={loadingPipeline || nodes.length === 0}><Trash2 size={14} /></button>
          </div>
        </div>
        <div className="pipeline-canvas" style={{ width: `${canvasWidth}px` }}>
          {nodes.length === 0 && <div className="advanced-empty"><Workflow size={24} /><strong>Start designing your pipeline</strong><span>Select a node from the palette.</span></div>}
          {nodes.map((node, index) => (
            <React.Fragment key={node.id}>
              <button
                className={`pipeline-node ${selected === node.id ? 'selected' : ''}`}
                style={{ left: `${Math.max(0, node.x)}px`, top: node.y }}
                onClick={() => { setSelected(node.id); setValidation(null); }}
              >
                <span className="pipeline-node-icon">{node.icon}</span><span>{node.label}</span>
                <small>{index === 0 ? 'source' : index === nodes.length - 1 ? 'output' : 'operator'}</small>
              </button>
              {index < nodes.length - 1 && (
                <div className="pipeline-edge" style={{ left: `${Math.max(0, node.x) + 145}px`, top: node.y + 20 }}>
                  <ChevronRight size={16} />
                </div>
              )}
            </React.Fragment>
          ))}
        </div>
      </section>
      <aside className="advanced-panel pipeline-inspector">
        <div className="advanced-panel-title">Node inspector</div>
        {selectedNode ? <>
          <div className="inspector-icon"><Layers3 size={20} /></div>
          <h3>{selectedNode.label}</h3>
          <p>Node {nodes.findIndex((node) => node.id === selected) + 1} of {nodes.length} in the saved sequence.</p>
          <label className="form-label">Node ID</label>
          <div className="advanced-disabled-field">{selectedNode.id}</div>
          <label className="form-label">Execution status</label>
          <div className="advanced-disabled-field">Definition only; no pipeline executor API</div>
          <div className="pipeline-node-actions">
            <button className="btn btn-secondary" onClick={() => moveSelected(-1)} disabled={busy || nodes.findIndex((node) => node.id === selected) <= 0}>Move earlier</button>
            <button className="btn btn-secondary" onClick={() => moveSelected(1)} disabled={busy || nodes.findIndex((node) => node.id === selected) === nodes.length - 1}>Move later</button>
            <button className="btn btn-secondary" onClick={removeSelected} disabled={busy}>Remove node</button>
          </div>
        </> : <div className="advanced-empty"><span>{nodes.length ? 'Select a node' : 'Add a node to begin.'}</span></div>}
        <button className="btn btn-secondary" onClick={() => void validate()} disabled={busy || loadingPipeline}>
          <ShieldCheck size={14} /> {busy ? 'Checking...' : 'Validate pipeline'}
        </button>
        {validation && (
          <div className={`advanced-result ${validation.valid ? '' : 'is-invalid'}`}>
            {validation.valid ? <Check size={14} /> : <AlertTriangle size={14} />} {validation.message}
          </div>
        )}
      </aside>
    </div>
  </AdvancedShell>;
};

export const EventReplay: React.FC = () => {
  const [streams, setStreams] = useState<Stream[]>([]);
  const [events, setEvents] = useState<StreamEvent[]>([]);
  const [previewLoaded, setPreviewLoaded] = useState(false);
  const [streamId, setStreamId] = useState('');
  const [fromOffset, setFromOffset] = useState('0');
  const [toOffset, setToOffset] = useState('');
  const [speed, setSpeed] = useState('1x');
  const [job, setJob] = useState<ReplayJob | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadingStreams, setLoadingStreams] = useState(true);
  const [streamsLoaded, setStreamsLoaded] = useState(false);
  const [error, setError] = useState('');
  const selectedStreamId = useRef('');

  const loadStreams = useCallback(async (showLoading = true) => {
    if (showLoading) {
      setLoadingStreams(true);
      setError('');
    }
    try {
      const items = await StreamViewAPI.getStreams();
      setStreams(items);
      setStreamsLoaded(true);
      if (!items.some((stream) => stream.id === selectedStreamId.current)) {
        const nextStreamId = items[0]?.id || '';
        selectedStreamId.current = nextStreamId;
        setStreamId(nextStreamId);
        setEvents([]);
        setPreviewLoaded(false);
        setJob(null);
      }
      const activeStreamId = items.some((stream) => stream.id === selectedStreamId.current)
        ? selectedStreamId.current
        : items[0]?.id || '';
      if (activeStreamId) {
        const retainedEvents = await StreamViewAPI.getStreamEvents(activeStreamId, 1000);
        setEvents(retainedEvents);
        setPreviewLoaded(true);
      } else {
        setEvents([]);
        setPreviewLoaded(false);
      }
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoadingStreams(false);
    }
  }, []);

  useEffect(() => { void loadStreams(false); }, [loadStreams]);

  const replayJobId = job?.id;
  const replayJobStatus = job?.status;
  useEffect(() => {
    if (!replayJobId || !replayJobStatus?.startsWith('running')) return;
    const timer = window.setInterval(() => {
      StreamViewAPI.getReplay(replayJobId)
        .then((updated) => {
          setJob(updated);
          setError('');
          if (updated.status !== 'running') {
            void StreamViewAPI.getStreamEvents(updated.stream_id, 1000)
              .then((retainedEvents) => { setEvents(retainedEvents); setPreviewLoaded(true); })
              .catch((err) => setError(parseApiError(err)));
          }
        })
        .catch((err) => setError(parseApiError(err)));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [replayJobId, replayJobStatus]);

  const preview = async () => {
    if (!streamId) return;
    setLoading(true);
    setError('');
    setPreviewLoaded(false);
    setEvents([]);
    try {
      setEvents(await StreamViewAPI.getStreamEvents(streamId, 1000));
      setPreviewLoaded(true);
      setJob(null);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  };

  const selectStream = async (nextStreamId: string) => {
    selectedStreamId.current = nextStreamId;
    setStreamId(nextStreamId);
    setEvents([]);
    setPreviewLoaded(false);
    setJob(null);
    setError('');
    if (!nextStreamId) return;
    setLoading(true);
    try {
      setEvents(await StreamViewAPI.getStreamEvents(nextStreamId, 1000));
      setPreviewLoaded(true);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  };

  const startReplay = async () => {
    const start = fromOffset.trim() === '' ? Number.NaN : Number(fromOffset);
    const end = toOffset.trim() === '' ? -1 : Number(toOffset);
    if (!Number.isSafeInteger(start) || start < 0) {
      setError('Start offset must be a non-negative whole number.');
      return;
    }
    if (end !== -1 && (!Number.isSafeInteger(end) || end < start)) {
      setError('End offset must be a whole number greater than or equal to the start offset.');
      return;
    }
    setLoading(true);
    setError('');
    try {
      setJob(await StreamViewAPI.startReplay({ stream_id: streamId, from_offset: start, to_offset: end, speed }));
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  };

  const stopReplay = async () => {
    if (!job) return;
    setError('');
    try {
      const stopped = await StreamViewAPI.stopReplay(job.id);
      setJob(stopped);
      if (stopped.status !== 'running') {
        setEvents(await StreamViewAPI.getStreamEvents(stopped.stream_id, 1000));
        setPreviewLoaded(true);
      }
    } catch (err) {
      setError(parseApiError(err));
    }
  };

  const running = job?.status.startsWith('running') ?? false;
  return <AdvancedShell
    title="Event Replay"
    subtitle="Select retained event offsets and replay them through the live ingestion path with controllable speed."
    actions={
      <>
        <button className="btn btn-secondary" onClick={() => void loadStreams()} disabled={loadingStreams || loading}>
          <RefreshCw size={14} className={loadingStreams ? 'icon-spin' : undefined} /> Refresh streams
        </button>
        <button className="btn btn-secondary" onClick={() => void preview()} disabled={!streamId || loading || loadingStreams}>
          <RefreshCw size={14} className={loading ? 'icon-spin' : undefined} /> {loading ? 'Loading...' : 'Load preview'}
        </button>
      </>
    }
  >
    {error && <div className="advanced-error"><XCircle size={16} /> {error}</div>}
    <div className="advanced-metrics-row"><MetricCard label="Events previewed" value={events.length} subtext="Retained stream events" icon={<Database size={18} />} color="purple" /><MetricCard label="Replay status" value={job?.status || 'Ready'} subtext={job ? `${job.processed} / ${job.total} events re-ingested` : 'Replay publishes new events to the selected stream'} icon={<ShieldCheck size={18} />} color="amber" /><MetricCard label="Playback speed" value={speed} subtext="Backend replay rate" icon={<Zap size={18} />} color="blue" /></div>
    <div className="replay-layout"><section className="advanced-panel"><div className="advanced-panel-header"><div><strong>Replay controls</strong><small>Offsets are zero-based within the retained event list.</small></div><span className="advanced-badge">Re-ingest</span></div>
      <div className="advanced-form-grid"><label className="form-label">Stream<select className="form-input" value={streamId} disabled={loadingStreams || loading} onChange={(e) => void selectStream(e.target.value)}><option value="">{loadingStreams ? 'Loading streams...' : !streamsLoaded ? 'Streams unavailable' : streams.length ? 'Select stream' : 'No streams available'}</option>{streams.map((stream) => <option key={stream.id} value={stream.id}>{stream.name}</option>)}</select></label>
      <label className="form-label">Start offset<input className="form-input" type="number" min="0" step="1" value={fromOffset} onChange={(e) => setFromOffset(e.target.value)} /></label>
      <label className="form-label">End offset<input className="form-input" type="number" min="0" step="1" placeholder="Latest" value={toOffset} onChange={(e) => setToOffset(e.target.value)} /></label>
      <label className="form-label">Playback speed<select className="form-input" value={speed} onChange={(e) => setSpeed(e.target.value)}><option>0.5x</option><option>1x</option><option>2x</option></select></label></div>
      {streamsLoaded && streams.length === 0 && <div className="advanced-empty"><Database size={22} /><span>No streams registered on the backend yet.</span><Link className="btn btn-secondary" to="/streams">Create a stream</Link></div>}
      <div className="replay-actions"><button className="btn btn-primary" onClick={() => void startReplay()} disabled={!streamId || !events.length || loading || running}><Play size={14} /> Start replay</button><button className="btn btn-secondary" onClick={() => void stopReplay()} disabled={!running}><Square size={14} /> Stop</button><span>{job ? `${job.status}${job.error ? `: ${job.error}` : ''}` : 'Load events to begin.'}</span></div>
    </section>
    <section className="advanced-panel"><div className="advanced-panel-header"><div><strong>Event preview</strong><small>Showing {Math.min(events.length, 12)} of {events.length} retained events</small></div></div>{events.length ? <div className="table-responsive"><table className="data-table"><thead><tr><th>Event ID</th><th>Ingested</th><th>Payload</th></tr></thead><tbody>{events.slice(0, 12).map((event) => <tr key={event.id}><td><code>{event.id.slice(0, 12)}</code></td><td>{new Date(event.ingested_at).toLocaleString()}</td><td><code>{JSON.stringify(event.payload).slice(0, 90)}</code></td></tr>)}</tbody></table></div> : <div className="advanced-empty"><Database size={22} /><span>{!streamId ? 'Select a stream and load its preview.' : previewLoaded ? 'No retained events in this stream.' : 'Load the preview to read retained events from this stream.'}</span></div>}</section></div>
  </AdvancedShell>;
};

export const SchemaRegistry: React.FC = () => {
  const [schemas, setSchemas] = useState<EventSchema[]>([]);
  const [name, setName] = useState('event_schema');
  const [definition, setDefinition] = useState('{\n  "type": "object",\n  "properties": {}\n}');
  const [sample, setSample] = useState('{}');
  const [operationResult, setOperationResult] = useState<{
    status: 'Registered' | 'Valid' | 'Invalid';
    message: string;
  } | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [validating, setValidating] = useState(false);
  const [loadingSchemas, setLoadingSchemas] = useState(false);
  const [schemasLoaded, setSchemasLoaded] = useState(false);

  const loadSchemas = async () => {
    setLoadingSchemas(true);
    setError('');
    try {
      setSchemas(await StreamViewAPI.listSchemas());
      setSchemasLoaded(true);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoadingSchemas(false);
    }
  };
  useEffect(() => { void loadSchemas(); }, []);

  const register = async () => {
    setSaving(true);
    setError('');
    setOperationResult(null);
    try {
      const schema = await StreamViewAPI.registerSchema(name, definition);
      setOperationResult({
        status: 'Registered',
        message: `Schema version ${schema.version} persisted on the backend.`,
      });
      await loadSchemas();
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setSaving(false);
    }
  };

  const validate = async () => {
    setError('');
    setOperationResult(null);
    setValidating(true);
    try {
      const result = await StreamViewAPI.validateSchemaPayload(name, sample);
      setOperationResult({
        status: result.valid ? 'Valid' : 'Invalid',
        message: result.valid ? 'Payload matches the latest registered schema.' : result.errors.join(' Â· '),
      });
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setValidating(false);
    }
  };

  const schemaNameCount = new Set(schemas.map((schema) => schema.name)).size;
  return <AdvancedShell
    title="Schema Registry"
    subtitle="Register versioned JSON schemas on the backend and validate sample event payloads."
    actions={
      <>
        <button className="btn btn-secondary" onClick={() => void loadSchemas()} disabled={loadingSchemas || saving}>
          <RefreshCw size={14} className={loadingSchemas ? 'icon-spin' : undefined} /> Refresh
        </button>
        <button className="btn btn-primary" onClick={() => void register()} disabled={saving || loadingSchemas || !name.trim()}>
          <Save size={14} /> {saving ? 'Registering...' : 'Register version'}
        </button>
      </>
    }
  >
    {error && <div className="advanced-error"><XCircle size={16} /> {error}</div>}
    <div className="advanced-metrics-row">
      <MetricCard label="Schema versions" value={schemasLoaded ? schemas.length : 'â€”'} subtext="Persisted by the backend" icon={<GitBranch size={18} />} color="purple" />
      <MetricCard label="Schema names" value={schemasLoaded ? schemaNameCount : 'â€”'} subtext="Distinct registered types" icon={<Database size={18} />} color="blue" />
      <MetricCard
        label="Last operation"
        value={operationResult?.status || 'Not run'}
        subtext={operationResult?.message || 'Register a version or validate a payload'}
        icon={<ShieldCheck size={18} />}
        color={operationResult?.status === 'Invalid' ? 'amber' : operationResult ? 'green' : 'slate'}
      />
    </div>
    <div className="schema-layout">
      <section className="advanced-panel">
        <div className="advanced-panel-title">Schema catalog</div>
        {loadingSchemas && !schemasLoaded ? (
          <div className="advanced-empty"><RefreshCw size={20} className="icon-spin" /><span>Loading schemas...</span></div>
        ) : !schemasLoaded ? (
          <div className="advanced-empty"><Database size={22} /><span>Schema catalog is unavailable.</span></div>
        ) : schemas.length ? schemas.map((schema) => (
          <button
            className="schema-list-item"
            key={schema.id}
            onClick={() => {
              setName(schema.name);
              try {
                setDefinition(JSON.stringify(JSON.parse(schema.definition), null, 2));
              } catch {
                setDefinition(schema.definition);
              }
              setOperationResult(null);
              setError('');
            }}
          >
            <GitBranch size={15} />
            <span><strong>{schema.name}</strong><small>Version {schema.version}</small></span>
            <ChevronRight size={14} />
          </button>
        )) : <div className="advanced-empty"><Database size={22} /><span>No schemas registered.</span></div>}
        <div className="advanced-note"><AlertTriangle size={14} /> Registering the same name creates a new immutable version.</div>
      </section>
      <section className="advanced-panel schema-editor">
        <label className="form-label">
          Schema name
          <input className="form-input" value={name} onChange={(e) => { setName(e.target.value); setOperationResult(null); }} />
        </label>
        <label className="form-label">
          JSON schema
          <textarea className="code-editor" value={definition} onChange={(e) => { setDefinition(e.target.value); setOperationResult(null); }} />
        </label>
        <div className="schema-divider" />
        <label className="form-label">
          Validate event payload
          <textarea className="code-editor compact" value={sample} onChange={(e) => { setSample(e.target.value); setOperationResult(null); }} />
        </label>
        <button className="btn btn-secondary" onClick={() => void validate()} disabled={validating || saving || loadingSchemas || !name.trim()}>
          <ShieldCheck size={14} /> {validating ? 'Validating...' : 'Validate payload'}
        </button>
        {operationResult && (
          <div className={`advanced-result ${operationResult.status === 'Invalid' ? 'is-invalid' : ''}`}>
            {operationResult.status === 'Invalid' ? <AlertTriangle size={14} /> : <Check size={14} />} {operationResult.message}
          </div>
        )}
      </section>
    </div>
  </AdvancedShell>;
};

export const AdvancedObservability: React.FC = () => {
  const { state, observability, refreshStatus } = useEngine();
  const [streams, setStreams] = useState<Stream[]>([]);
  const [views, setViews] = useState<View[]>([]);
  const [eventStats, setEventStats] = useState<Record<string, StreamEventStats>>({});
  const [updated, setUpdated] = useState<Date | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [streamData, viewData] = await Promise.all([
        StreamViewAPI.getStreams(),
        StreamViewAPI.getViews(),
      ]);
      const stats = await Promise.all(
        streamData.map(async (stream) => [stream.id, await StreamViewAPI.getStreamEventStats(stream.id)] as const)
      );
      setStreams(streamData);
      setViews(viewData);
      setEventStats(Object.fromEntries(stats));
      setUpdated(new Date());
      setError('');
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), 5000);
    return () => window.clearInterval(timer);
  }, [load]);

  const events = Object.values(eventStats).reduce((sum, stats) => sum + stats.event_count, 0);
  const processed = observability?.metrics.streamview_events_processed_total?.value;
  const statusItems = [
    { label: 'REST API', value: state.isConnected ? 'connected' : 'disconnected' },
    { label: 'PostgreSQL', value: state.statusData?.database || 'not_reported' },
    { label: 'Redis', value: state.statusData?.redis || 'not_reported' },
    { label: 'Redpanda', value: state.statusData?.broker || 'not_reported' },
  ];
  const statusLabel = (value: string) => ({
    connected: 'Connected',
    disconnected: 'Disconnected',
    in_memory: 'In-memory fallback',
    disabled: 'Disabled',
    not_reported: 'Not reported',
  }[value] || value);
  const statusClass = (value: string) =>
    value === 'connected' ? 'ok' : value === 'disconnected' ? 'bad' : 'unknown';

  return (
    <AdvancedShell
      title="Observability"
      subtitle="Live runtime counters, dependency status, and per-stream event statistics from StreamView APIs."
      actions={
        <button
          className="btn btn-secondary"
          onClick={() => { void load(); void refreshStatus(); }}
          disabled={loading}
        >
          <RefreshCw size={14} /> Refresh metrics
        </button>
      }
    >
      {error && <div className="advanced-error" role="alert"><XCircle size={16} /> {error}</div>}
      <div className="advanced-metrics-row">
        <MetricCard label="Events retained" value={events.toLocaleString()} subtext="Backend stream event counts" icon={<Database size={18} />} color="purple" />
        <MetricCard label="Events processed" value={processed === undefined ? '—' : Math.round(processed).toLocaleString()} subtext="Backend process counter" icon={<Zap size={18} />} color="blue" />
        <MetricCard label="Active streams" value={streams.length} subtext={updated ? `Updated ${updated.toLocaleTimeString()}` : 'Waiting for API'} icon={<ActivityIcon />} color="green" />
        <MetricCard label="Active views" value={views.length} subtext="Registered projections" icon={<Layers3 size={18} />} color="amber" />
        <MetricCard label="Memory" value={observability ? `${Math.round(observability.memory_bytes / 1048576)} MB` : '—'} subtext="Go runtime allocation" icon={<Gauge size={18} />} color="indigo" />
        <MetricCard label="CPU time" value={observability ? `${observability.cpu_seconds.toFixed(2)} s` : '—'} subtext="Process CPU counter" icon={<Gauge size={18} />} color="slate" />
        <MetricCard label="Goroutines" value={observability?.goroutines ?? '—'} subtext="Runtime snapshot" icon={<Gauge size={18} />} color="slate" />
      </div>
      <div className="observability-grid">
        <section className="advanced-panel">
          <div className="advanced-panel-header"><div><strong>Service health</strong><small>Values are reported by the backend status API.</small></div></div>
          {statusItems.map((item) => (
            <div className="health-row" key={item.label}>
              <span><span className={`health-dot ${statusClass(item.value)}`} />{item.label}</span>
              <strong>{statusLabel(item.value)}</strong>
            </div>
          ))}
          <div className="advanced-note">
            <AlertTriangle size={14} />
            Metrics include runtime snapshots and counters. Historical graphs and percentiles are not returned by the current JSON API.
          </div>
        </section>
        <section className="advanced-panel">
          <div className="advanced-panel-header">
            <div><strong>Stream performance</strong><small>Backend event count and last-minute rate</small></div>
            {updated && <span className="advanced-badge">{updated.toLocaleTimeString()}</span>}
          </div>
          {streams.length ? streams.map((stream) => {
            const stats = eventStats[stream.id];
            return (
              <div className="health-row" key={stream.id}>
                <span>{stream.name}</span>
                <code>{stats ? `${stats.event_count} events · ${stats.events_last_minute}/min` : loading ? 'Loading...' : 'Not reported'}</code>
              </div>
            );
          }) : <div className="advanced-empty"><ActivityIcon /><span>{loading ? 'Loading stream telemetry...' : 'No stream telemetry available.'}</span></div>}
        </section>
      </div>
    </AdvancedShell>
  );
};

export const QueryProfiler: React.FC = () => {
  const [sql, setSql] = useState('');
  const [result, setResult] = useState<SQLCompileResult | null>(null);
  const [execution, setExecution] = useState<Awaited<ReturnType<typeof StreamViewAPI.executeQuery>> | null>(null);
  const [error, setError] = useState('');
  const [running, setRunning] = useState(false);
  const [duration, setDuration] = useState<number | null>(null);
  const [views, setViews] = useState<View[]>([]);
  const [selectedView, setSelectedView] = useState('');
  const [loadingViews, setLoadingViews] = useState(true);
  const [catalogError, setCatalogError] = useState('');
  const loadViews = useCallback(async () => {
    try {
      const viewData = await StreamViewAPI.getViews();
      setViews(viewData);
      setSelectedView((current) =>
        viewData.some((view) => view.name === current) ? current : viewData[0]?.name || ''
      );
      setCatalogError('');
    } catch (err) {
      setCatalogError(parseApiError(err));
    } finally {
      setLoadingViews(false);
    }
  }, []);
  useEffect(() => {
    void loadViews();
    const refreshTimer = window.setInterval(() => void loadViews(), 5000);
    return () => window.clearInterval(refreshTimer);
  }, [loadViews]);
  const compile = useCallback(async () => {
    if (!sql.trim() || running) return;
    setRunning(true); setError(''); setExecution(null); setResult(null);
    const start = performance.now();
    try { setResult(await StreamViewAPI.compileQuery(sql)); }
    catch (err) { setError(parseApiError(err)); setResult(null); }
    finally { setDuration(Math.round(performance.now() - start)); setRunning(false); }
  }, [sql, running]);
  const profile = async () => {
    if (!sql.trim() || running) return;
    setRunning(true); setError(''); setResult(null); setExecution(null);
    const start = performance.now();
    let backendDuration: number | undefined;
    try {
      const compiled = await StreamViewAPI.compileQuery(sql);
      setResult(compiled);
      const executed = await StreamViewAPI.executeQuery(sql);
      setExecution(executed);
      backendDuration = executed.execution_duration_ms;
    } catch (err) { setError(parseApiError(err)); setExecution(null); }
    finally { setDuration(backendDuration ?? Math.round(performance.now() - start)); setRunning(false); }
  };
  useEffect(() => { const onKeyDown = (event: KeyboardEvent) => { if ((event.ctrlKey || event.metaKey) && event.key === 'Enter' && sql.trim()) { event.preventDefault(); void compile(); } }; window.addEventListener('keydown', onKeyDown); return () => window.removeEventListener('keydown', onKeyDown); }, [compile, sql]);
  const queryHints = [
    sql.toUpperCase().includes('LIMIT') ? 'Bounded result set detected.' : 'Consider adding LIMIT while exploring large streams.',
    sql.toUpperCase().includes('WHERE') ? 'Filter predicate detected.' : 'Add a selective WHERE clause for high-volume sources.',
    sql.toUpperCase().includes('WINDOW') ? 'Windowing detected for incremental processing.' : 'Windowing may reduce state for continuous workloads.',
  ];
  return (
    <AdvancedShell
      title="Query Profiler"
      subtitle="Compile SQL or execute it against the StreamView backend to inspect returned rows and any plan details supplied by the API."
      actions={
        <>
          <button className="btn btn-secondary" onClick={compile} disabled={running || !sql.trim()}>
            <ShieldCheck size={14} /> Validate only
          </button>
          <button className="btn btn-primary" onClick={profile} disabled={running || !sql.trim()}>
            <Play size={14} /> {running ? 'Profiling...' : 'Run profile'}
          </button>
        </>
      }
    >
      <div className="advanced-metrics-row">
        <MetricCard label="Query length" value={`${sql.length} chars`} subtext="Live editor telemetry" icon={<Code2 size={18} />} color="purple" />
        <MetricCard label="Compiler state" value={running ? 'Running' : result ? 'Validated' : 'Ready'} subtext={duration !== null ? `${duration}ms backend execution` : 'Awaiting validation'} icon={<GaugeIcon />} color="blue" />
        <MetricCard label="Rows returned" value={execution?.data?.rows.length ?? '—'} subtext={execution?.data ? `${execution.data.total_rows} total in view` : 'Run profile to execute'} icon={<Database size={18} />} color="green" />
        <MetricCard label="Plan cache" value={execution ? execution.plan_cached ? 'Hit' : 'Miss' : '—'} subtext="Backend-reported cache state" icon={<Sparkles size={18} />} color="amber" />
      </div>
      <div className="profiler-layout">
        <section className="advanced-panel">
          <div className="advanced-panel-header">
            <div><strong>SQL analysis editor</strong><small>Ctrl + Enter to compile · suggestions are advisory.</small></div>
            {duration !== null && <span className="advanced-badge">{duration}ms</span>}
          </div>
          <div className="workbench-view-picker">
            <Database size={14} />
            <label htmlFor="profiler-view">Live view</label>
            <select
              id="profiler-view"
              value={selectedView}
              onChange={(event) => {
                const name = event.target.value;
                setSelectedView(name);
                if (name) {
                  setSql(`SELECT * FROM ${name} LIMIT 25;`);
                  setResult(null);
                  setExecution(null);
                  setError('');
                }
              }}
              disabled={loadingViews || views.length === 0 || running}
            >
              <option value="">Select a materialized view</option>
              {views.map((view) => <option key={view.id} value={view.name}>{view.name}</option>)}
            </select>
            <span className="workbench-view-count">{loadingViews ? 'Loading...' : `${views.length} loaded`}</span>
          </div>
          {catalogError && <div className="advanced-error" role="alert">{catalogError}</div>}
          {!loadingViews && views.length === 0 && !catalogError && (
            <div className="advanced-note">
              No materialized views are registered. Create one from <Link to="/continuous-sql">Continuous SQL</Link> or the <Link to="/views">Views page</Link>.
            </div>
          )}
          <textarea
            className="code-editor profiler-editor"
            value={sql}
            onChange={(event) => {
              setSql(event.target.value);
              setSelectedView('');
              setExecution(null);
              setResult(null);
              setError('');
            }}
            spellCheck={false}
            placeholder="Enter StreamView SQL to compile or profile..."
          />
          <div className="profiler-footer">
            <span>{execution ? `Backend plan: ${execution.execution_plan || 'not supplied'}` : 'Validation compiles only; Run profile executes the query.'}</span>
            <Link to="/sql-workbench" className="btn btn-secondary">Open Workbench <ChevronRight size={13} /></Link>
          </div>
          {execution?.data?.rows.length ? (
            <div className="table-responsive">
              <table className="data-table">
                <thead><tr>{Object.keys(execution.data.rows[0]).map((column) => <th key={column}>{column}</th>)}</tr></thead>
                <tbody>
                  {execution.data.rows.map((row, index) => (
                    <tr key={index}>{Object.values(row).map((value, cell) => <td key={cell}>{typeof value === 'object' ? JSON.stringify(value) : String(value)}</td>)}</tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : execution && <div className="advanced-note">{execution.message || 'Query completed with no rows returned.'}</div>}
        </section>
        <aside className="advanced-panel">
          <div className="advanced-panel-title">Analysis result</div>
          {error ? <div className="advanced-error"><XCircle size={16} />{error}</div> : result ? (
            <>
              <div className="advanced-result"><Check size={14} /> {result.statement_type} statement is valid.</div>
              <div className="plan-placeholder">
                <Sparkles size={18} /><strong>Advisory optimization</strong>
                {queryHints.map((hint) => <p key={hint}>{hint}</p>)}
              </div>
              <pre className="ast-preview">{JSON.stringify(result.ast, null, 2)}</pre>
            </>
          ) : <div className="advanced-empty"><GaugeIcon /><span>Compile a query to inspect its AST.</span></div>}
        </aside>
      </div>
    </AdvancedShell>
  );
};
const ActivityIcon = () => <Activity size={18} />;
const GaugeIcon = () => <Gauge size={18} />;
const AdvancedShell: React.FC<{ title: string; subtitle: string; actions?: React.ReactNode; children: React.ReactNode }> = ({ title, subtitle, actions, children }) => <div className="advanced-page"><PageHeader title={title} description={subtitle} actions={actions} />{children}</div>;
