export interface StreamField {
  name: string;
  type: 'string' | 'int' | 'float' | 'bool' | 'timestamp';
  required?: boolean;
}

export interface Stream {
  id: string;
  name: string;
  description?: string;
  source?: string;
  fields?: StreamField[];
  created_at: string;
  updated_at: string;
  status: 'active' | 'paused' | string;
  metadata?: Record<string, string>;
}

export interface CreateStreamRequest {
  name: string;
  description?: string;
  source?: string;
  fields?: StreamField[];
  metadata?: Record<string, string>;
}

export interface StreamEvent {
  id: string;
  stream_id: string;
  payload: Record<string, any>;
  ingested_at: string;
}

export interface IngestEventRequest {
  payload: Record<string, any>;
}

export interface IngestEventResponse {
  event_id: string;
  stream_id: string;
  ingested_at: string;
  status: string;
}

export interface AggregateDefinition {
  function: 'count' | 'sum' | 'avg' | 'min' | 'max';
  field?: string;
  as: string;
}

export interface View {
  id: string;
  name: string;
  description?: string;
  stream_id: string;
  group_by?: string;
  aggregates: AggregateDefinition[];
  created_at: string;
  updated_at: string;
  status: 'active' | 'building' | 'paused' | string;
  events_processed: number;
}

export interface CreateViewRequest {
  name: string;
  description?: string;
  stream_id: string;
  group_by?: string;
  aggregates: AggregateDefinition[];
}

export interface ViewDataResponse {
  view_id: string;
  view_name: string;
  updated_at: string;
  total_rows: number;
  rows: Record<string, any>[];
}

export interface HealthResponse {
  status: string;
  service: string;
}

export interface StatusResponse {
  service: string;
  version: string;
  status: string;
  uptime: string;
  timestamp: string;
  active_streams: number;
  active_views: number;
}

export interface BackendConnectionState {
  isConnected: boolean;
  isChecking: boolean;
  latencyMs: number | null;
  error: string | null;
  statusData: StatusResponse | null;
  lastChecked: Date | null;
}
