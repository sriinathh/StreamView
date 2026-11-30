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
  event_time: string;
  ingested_at: string;
  idempotency_key?: string;
}

export interface StreamEventStats {
  stream_id: string;
  event_count: number;
  events_last_minute: number;
  last_event_at: string | null;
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

export interface WindowDefinition {
  type: 'tumbling' | 'sliding';
  duration: string;
  slide?: string;
  allowed_lateness?: string;
  late_event_policy?: 'drop' | 'update' | 'dead_letter';
}

export interface View {
  id: string;
  name: string;
  description?: string;
  stream_id: string;
  group_by?: string;
  aggregates: AggregateDefinition[];
  window?: WindowDefinition;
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
  window?: WindowDefinition;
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
  database?: string;
  redis?: string;
  broker?: string;
  mode?: string;
  worker_id?: string;
}

export interface ObservabilityMetric {
  value: number;
  count?: number;
  sum?: number;
  rate_per_second?: number;
}

export interface ObservabilityResponse {
  status: StatusResponse;
  metrics: Record<string, ObservabilityMetric>;
  memory_bytes: number;
  goroutines: number;
  cpu_seconds: number;
  collected_at: string;
}

export interface BackendConnectionState {
  isConnected: boolean;
  isChecking: boolean;
  latencyMs: number | null;
  error: string | null;
  statusData: StatusResponse | null;
  lastChecked: Date | null;
}

export interface SQLQueryRequest {
  sql: string;
}

export interface SQLQueryResult {
  statement_type: string;
  view?: View;
  data?: ViewDataResponse;
  message?: string;
  execution_plan?: string;
  plan_cached?: boolean;
}

export interface SQLCompileResult {
  valid: boolean;
  statement_type: string;
  ast: Record<string, any>;
}

export interface StreamWatermark {
  stream_id: string;
  watermark: string;
  max_event_time: string;
  watermark_seconds: number;
}

export interface EventSchema {
  id: string;
  name: string;
  version: number;
  definition: string;
  created_at: string;
}

export interface PipelineNode {
  id: string;
  label: string;
  icon: string;
  x: number;
  y: number;
}

export interface Pipeline {
  id: string;
  name: string;
  nodes: PipelineNode[];
  created_at: string;
  updated_at: string;
}

export interface PipelineValidation {
  valid: boolean;
  errors: string[];
}

export interface DeadLetterEvent {
  id: string;
  stream_id: string;
  payload: string;
  category: string;
  error: string;
  status: string;
  attempts: number;
  created_at: string;
  last_attempt_at?: string;
}

export interface ReplayJob {
  id: string;
  stream_id: string;
  status: string;
  total: number;
  processed: number;
  from_offset: number;
  to_offset: number;
  speed: string;
  started_at: string;
  completed_at?: string;
  error?: string;
}

export interface StreamInsight {
  id: string;
  category: 'anomaly' | 'optimization' | 'health' | 'sql';
  severity: 'low' | 'medium' | 'high' | 'info';
  title: string;
  description: string;
  metricTarget: string;
  suggestedAction: string;
  actionRoute: string;
}

export interface SubscriptionPlan {
  id: string;
  name: string;
  description: string;
  price_monthly_inr: number;
  price_yearly_inr: number;
  max_streams: number;
  max_views: number;
  max_events_per_sec: number;
  history_days: number;
  features: string[];
  is_active: boolean;
}

export interface WorkspaceSubscription {
  id: string;
  workspace_id: string;
  plan_id: string;
  plan_name: string;
  billing_cycle: 'monthly' | 'yearly' | string;
  status: 'active' | 'past_due' | 'canceled' | 'trialing' | string;
  current_period_start: string;
  current_period_end: string;
  cancel_at_period_end: boolean;
  razorpay_subscription_id?: string;
  max_streams: number;
  max_views: number;
  active_streams: number;
  active_views: number;
  price_monthly_inr: number;
  price_yearly_inr: number;
}

export interface PaymentTransaction {
  id: string;
  workspace_id: string;
  subscription_id: string;
  razorpay_payment_id: string;
  razorpay_order_id: string;
  amount_inr: number;
  currency: string;
  status: 'success' | 'failed' | 'pending' | string;
  error_code?: string;
  error_description?: string;
  invoice_url?: string;
  created_at: string;
}

export interface APIKeyItem {
  id: string;
  name: string;
  key_prefix: string;
  last_used_at?: string;
  created_at: string;
}

export interface CreatedAPIKey {
  id: string;
  name: string;
  key: string;
  key_prefix: string;
  created_at: string;
}

export interface AdminStats {
  total_workspaces: number;
  active_users: number;
  active_subscriptions: number;
  free_accounts: number;
  mrr: number;
  arr: number;
  total_transactions: number;
  failed_payments: number;
  system_status: string;
  generated_at: string;
}

export interface AdminWorkspaceItem {
  id: string;
  name: string;
  company_name: string;
  contact_email: string;
  owner_email: string;
  plan_id: string;
  plan_name: string;
  status: string;
  streams_count: number;
  views_count: number;
  created_at: string;
}

export interface CustomerAccount {
  id: string;
  email: string;
  full_name?: string;
  email_verified: boolean;
  workspace_id: string;
  workspace_name: string;
  company_name?: string;
  role: 'owner' | 'admin' | 'member' | 'viewer' | string;
  is_super_admin?: boolean;
  subscription?: WorkspaceSubscription;
  created_at: string;
}

export interface AuthMessage {
  message: string;
  development_only?: boolean;
  development_otp?: string;
  development_reset_token?: string;
}
