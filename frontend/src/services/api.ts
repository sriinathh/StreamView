import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios';
import type {
  Stream,
  CreateStreamRequest,
  StreamEvent,
  StreamEventStats,
  IngestEventRequest,
  IngestEventResponse,
  View,
  CreateViewRequest,
  ViewDataResponse,
  StatusResponse,
  HealthResponse,
  StreamWatermark,
  ObservabilityResponse,
  EventSchema,
  Pipeline,
  PipelineNode,
  PipelineValidation,
  DeadLetterEvent,
  ReplayJob,
  StreamInsight,
  CustomerAccount,
  AuthMessage,
  SubscriptionPlan,
  WorkspaceSubscription,
  PaymentTransaction,
  APIKeyItem,
  CreatedAPIKey,
  AdminStats,
  AdminWorkspaceItem,
} from '../types/api';

export const loadRazorpayScript = (): Promise<boolean> => {
  return new Promise((resolve) => {
    if (typeof window === 'undefined') return resolve(false);
    if ((window as any).Razorpay) return resolve(true);
    const script = document.createElement('script');
    script.src = 'https://checkout.razorpay.com/v1/checkout.js';
    script.async = true;
    script.onload = () => resolve(true);
    script.onerror = () => resolve(false);
    document.body.appendChild(script);
  });
};

const DEFAULT_API_BASE_URL = 'http://localhost:8080';
const STORAGE_KEY_BASE_URL = 'streamview_api_base_url';
export const SAAS_ENABLED = import.meta.env.VITE_SAAS_ENABLED === 'true';
let refreshInFlight: Promise<void> | null = null;

type RetryableRequestConfig = InternalAxiosRequestConfig & { authRetry?: boolean };

export const getApiBaseUrl = (): string => {
  if (typeof window !== 'undefined') {
    const customUrl = localStorage.getItem(STORAGE_KEY_BASE_URL);
    if (customUrl && customUrl.trim()) {
      return customUrl.trim().replace(/\/+$/, '');
    }
  }
  const envUrl = import.meta.env.VITE_API_BASE_URL;
  if (envUrl && typeof envUrl === 'string' && envUrl.trim()) {
    return envUrl.trim().replace(/\/+$/, '');
  }
  return DEFAULT_API_BASE_URL;
};

export const setCustomApiBaseUrl = (url: string | null): void => {
  if (typeof window !== 'undefined') {
    if (!url || !url.trim() || url.trim() === DEFAULT_API_BASE_URL) {
      localStorage.removeItem(STORAGE_KEY_BASE_URL);
    } else {
      localStorage.setItem(STORAGE_KEY_BASE_URL, url.trim().replace(/\/+$/, ''));
    }
  }
};

export const createApiClient = () => {
  const client = axios.create({
    baseURL: getApiBaseUrl(),
    timeout: 8000,
    withCredentials: SAAS_ENABLED,
    headers: {
      'Content-Type': 'application/json',
    },
  });
  if (SAAS_ENABLED) {
    client.interceptors.response.use(undefined, async (error: AxiosError) => {
      const request = error.config as RetryableRequestConfig | undefined;
      if (!request || error.response?.status !== 401 || request.authRetry || request.url?.includes('/api/v1/auth/')) {
        return Promise.reject(error);
      }
      request.authRetry = true;
      refreshInFlight ??= axios.post(
        `${getApiBaseUrl()}/api/v1/auth/refresh`,
        {},
        { withCredentials: true, timeout: 8000 },
      ).then(() => undefined).finally(() => {
        refreshInFlight = null;
      });
      try {
        await refreshInFlight;
        return client.request(request);
      } catch {
        return Promise.reject(error);
      }
    });
  }
  return client;
};

export const parseApiError = (err: unknown): string => {
  if (axios.isAxiosError(err)) {
    const axiosErr = err as AxiosError<{ error?: string; details?: string }>;
    if (axiosErr.response?.data?.error) {
      return axiosErr.response.data.details
        ? `${axiosErr.response.data.error}: ${axiosErr.response.data.details}`
        : axiosErr.response.data.error;
    }
    if (axiosErr.code === 'ERR_NETWORK') {
      return `Cannot reach StreamView backend at ${getApiBaseUrl()}. Please verify the Go server is running on port 8080.`;
    }
    return axiosErr.message || 'An unexpected network error occurred.';
  }
  if (err instanceof Error) {
    return err.message;
  }
  return 'Unknown error occurred.';
};

export const StreamViewAPI = {
  async registerAccount(payload: {
    email: string;
    password: string;
    workspace_name: string;
    full_name?: string;
    company_name?: string;
    confirm_password?: string;
  }): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/register', payload);
    return res.data;
  },

  async verifyEmail(email: string, code: string): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/verify-email', { email, code });
    return res.data;
  },

  async resendVerification(email: string): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/resend-verification', { email });
    return res.data;
  },

  async login(email: string, password: string): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/login', { email, password });
    return res.data;
  },

  async logout(): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/logout');
    return res.data;
  },

  async refreshSession(): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/refresh');
    return res.data;
  },

  async requestPasswordReset(email: string): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/forgot-password', { email });
    return res.data;
  },

  async resetPassword(token: string, password: string): Promise<AuthMessage> {
    const res = await createApiClient().post<AuthMessage>('/api/v1/auth/reset-password', { token, password });
    return res.data;
  },

  async getAccount(): Promise<CustomerAccount> {
    const res = await createApiClient().get<CustomerAccount>('/api/v1/account');
    return res.data;
  },

  async getBillingPlans(): Promise<SubscriptionPlan[]> {
    const res = await createApiClient().get<SubscriptionPlan[]>('/api/v1/billing/plans');
    return Array.isArray(res.data) ? res.data : [];
  },

  async getWorkspaceSubscription(): Promise<WorkspaceSubscription> {
    const res = await createApiClient().get<WorkspaceSubscription>('/api/v1/billing/subscription');
    return res.data;
  },

  async createSubscriptionOrder(planId: string, cycle: 'monthly' | 'yearly'): Promise<any> {
    const res = await createApiClient().post('/api/v1/billing/subscribe', { plan_id: planId, cycle });
    return res.data;
  },

  async verifyPayment(payload: {
    payment_id: string;
    order_id: string;
    signature: string;
    plan_id: string;
    cycle: string;
  }): Promise<any> {
    const res = await createApiClient().post('/api/v1/billing/verify', payload);
    return res.data;
  },

  async cancelSubscription(): Promise<{ message: string }> {
    const res = await createApiClient().post<{ message: string }>('/api/v1/billing/cancel');
    return res.data;
  },

  async getBillingTransactions(): Promise<PaymentTransaction[]> {
    const res = await createApiClient().get<PaymentTransaction[]>('/api/v1/billing/transactions');
    return Array.isArray(res.data) ? res.data : [];
  },

  async getAPIKeys(): Promise<APIKeyItem[]> {
    const res = await createApiClient().get<APIKeyItem[]>('/api/v1/account/api-keys');
    return Array.isArray(res.data) ? res.data : [];
  },

  async createAPIKey(name: string): Promise<CreatedAPIKey> {
    const res = await createApiClient().post<CreatedAPIKey>('/api/v1/account/api-keys', { name });
    return res.data;
  },

  async revokeAPIKey(id: string): Promise<{ message: string }> {
    const res = await createApiClient().delete<{ message: string }>(`/api/v1/account/api-keys/${encodeURIComponent(id)}`);
    return res.data;
  },

  async updateProfile(payload: { full_name?: string; company_name?: string; website?: string }): Promise<{ message: string }> {
    const res = await createApiClient().put<{ message: string }>('/api/v1/account/profile', payload);
    return res.data;
  },

  async getAdminStats(): Promise<AdminStats> {
    const res = await createApiClient().get<AdminStats>('/api/v1/admin/stats');
    return res.data;
  },

  async listAdminWorkspaces(): Promise<AdminWorkspaceItem[]> {
    const res = await createApiClient().get<AdminWorkspaceItem[]>('/api/v1/admin/workspaces');
    return Array.isArray(res.data) ? res.data : [];
  },

  async setAdminWorkspacePlan(id: string, plan_id: string): Promise<{ message: string }> {
    const res = await createApiClient().post<{ message: string }>(`/api/v1/admin/workspaces/${encodeURIComponent(id)}/plan`, { plan_id });
    return res.data;
  },

  async listAdminTransactions(): Promise<PaymentTransaction[]> {
    const res = await createApiClient().get<PaymentTransaction[]>('/api/v1/admin/transactions');
    return Array.isArray(res.data) ? res.data : [];
  },

  async getHealth(): Promise<HealthResponse> {
    const client = createApiClient();
    const res = await client.get<HealthResponse>('/api/v1/health');
    return res.data;
  },

  async getStatus(): Promise<{ data: StatusResponse; latencyMs: number }> {
    const client = createApiClient();
    const start = performance.now();
    const res = await client.get<StatusResponse>('/api/v1/status');
    const latencyMs = Math.round(performance.now() - start);
    return { data: res.data, latencyMs };
  },

  async getObservability(): Promise<ObservabilityResponse> {
    const client = createApiClient();
    const res = await client.get<ObservabilityResponse>('/api/v1/observability');
    return res.data;
  },

  async getInsights(): Promise<StreamInsight[]> {
    const res = await createApiClient().get<{ insights: StreamInsight[] }>('/api/v1/insights');
    return Array.isArray(res.data.insights) ? res.data.insights : [];
  },

  async getStreams(): Promise<Stream[]> {
    const client = createApiClient();
    const res = await client.get<Stream[]>('/api/v1/streams');
    return Array.isArray(res.data) ? res.data : [];
  },

  async getStreamById(id: string): Promise<Stream> {
    const client = createApiClient();
    const res = await client.get<Stream>(`/api/v1/streams/${encodeURIComponent(id)}`);
    return res.data;
  },

  async createStream(payload: CreateStreamRequest): Promise<Stream> {
    const client = createApiClient();
    const res = await client.post<Stream>('/api/v1/streams', payload);
    return res.data;
  },

  async deleteStream(id: string): Promise<{ message: string }> {
    const client = createApiClient();
    const res = await client.delete<{ message: string }>(`/api/v1/streams/${encodeURIComponent(id)}`);
    return res.data;
  },

  async ingestEvent(streamId: string, payload: IngestEventRequest): Promise<IngestEventResponse> {
    const client = createApiClient();
    const res = await client.post<IngestEventResponse>(
      `/api/v1/streams/${encodeURIComponent(streamId)}/events`,
      payload
    );
    return res.data;
  },

  async getStreamEvents(streamId: string, limit = 100): Promise<StreamEvent[]> {
    const client = createApiClient();
    const res = await client.get<StreamEvent[]>(
      `/api/v1/streams/${encodeURIComponent(streamId)}/events`,
      { params: { limit } },
    );
    return Array.isArray(res.data) ? res.data : [];
  },

  async getStreamEventStats(streamId: string): Promise<StreamEventStats> {
    const client = createApiClient();
    const res = await client.get<StreamEventStats>(
      `/api/v1/streams/${encodeURIComponent(streamId)}/metrics`
    );
    return res.data;
  },

  async getStreamWatermark(streamId: string): Promise<StreamWatermark> {
    const client = createApiClient();
    const res = await client.get<StreamWatermark>(
      `/api/v1/streams/${encodeURIComponent(streamId)}/watermark`
    );
    return res.data;
  },

  async getViews(): Promise<View[]> {
    const client = createApiClient();
    const res = await client.get<View[]>('/api/v1/views');
    return Array.isArray(res.data) ? res.data : [];
  },

  async getViewById(id: string): Promise<View> {
    const client = createApiClient();
    const res = await client.get<View>(`/api/v1/views/${encodeURIComponent(id)}`);
    return res.data;
  },

  async createView(payload: CreateViewRequest): Promise<View> {
    const client = createApiClient();
    const res = await client.post<View>('/api/v1/views', payload);
    return res.data;
  },

  async deleteView(id: string): Promise<{ message: string }> {
    const client = createApiClient();
    const res = await client.delete<{ message: string }>(`/api/v1/views/${encodeURIComponent(id)}`);
    return res.data;
  },

  async getViewData(id: string): Promise<ViewDataResponse> {
    const client = createApiClient();
    const res = await client.get<ViewDataResponse>(`/api/v1/views/${encodeURIComponent(id)}/data`);
    return res.data;
  },

  async compileQuery(sql: string): Promise<{ valid: boolean; statement_type: string; ast: Record<string, any> }> {
    const client = createApiClient();
    const res = await client.post<{ valid: boolean; statement_type: string; ast: Record<string, any> }>(
      '/api/v1/query/compile',
      { sql }
    );
    return res.data;
  },

  async executeQuery(sql: string): Promise<{
    statement_type: string;
    view?: View;
    data?: ViewDataResponse;
    message?: string;
    execution_plan?: string;
    plan_cached?: boolean;
    execution_duration_ms?: number;
  }> {
    const client = createApiClient();
    const res = await client.post<{
      statement_type: string;
      view?: View;
      data?: ViewDataResponse;
      message?: string;
      execution_plan?: string;
      plan_cached?: boolean;
      execution_duration_ms?: number;
    }>('/api/v1/query/execute', { sql });
    return res.data;
  },

  async listSchemas(): Promise<EventSchema[]> {
    const res = await createApiClient().get<EventSchema[]>('/api/v1/schemas');
    return Array.isArray(res.data) ? res.data : [];
  },

  async registerSchema(name: string, definition: string): Promise<EventSchema> {
    const res = await createApiClient().post<EventSchema>('/api/v1/schemas', {
      name,
      definition: JSON.parse(definition) as Record<string, unknown>,
    });
    return res.data;
  },

  async validateSchemaPayload(name: string, payload: string): Promise<{ valid: boolean; errors: string[] }> {
    const res = await createApiClient().post<{ valid: boolean; errors: string[] }>(
      `/api/v1/schemas/${encodeURIComponent(name)}/validate`,
      { payload: JSON.parse(payload) as unknown },
    );
    return res.data;
  },

  async listPipelines(): Promise<Pipeline[]> {
    const res = await createApiClient().get<Pipeline[]>('/api/v1/pipelines');
    return Array.isArray(res.data) ? res.data : [];
  },

  async savePipeline(nodes: PipelineNode[], id = '', name = 'StreamView Pipeline', createdAt?: string): Promise<Pipeline> {
    const res = await createApiClient().post<Pipeline>('/api/v1/pipelines', {
      id,
      name,
      nodes,
      created_at: createdAt,
    });
    return res.data;
  },

  async validatePipeline(nodes: PipelineNode[]): Promise<PipelineValidation> {
    const res = await createApiClient().post<PipelineValidation>('/api/v1/pipelines/validate', {
      nodes,
    });
    return res.data;
  },

  async getDeadLetters(limit = 100): Promise<DeadLetterEvent[]> {
    const res = await createApiClient().get<DeadLetterEvent[]>('/api/v1/dlq', { params: { limit } });
    return Array.isArray(res.data) ? res.data : [];
  },

  async retryDeadLetter(id: string): Promise<DeadLetterEvent> {
    const res = await createApiClient().post<DeadLetterEvent>('/api/v1/dlq/retry', { id });
    return res.data;
  },

  async startReplay(payload: {
    stream_id: string;
    from_offset: number;
    to_offset: number;
    speed: string;
  }): Promise<ReplayJob> {
    const res = await createApiClient().post<ReplayJob>('/api/v1/replay', payload);
    return res.data;
  },

  async getReplay(id: string): Promise<ReplayJob> {
    const res = await createApiClient().get<ReplayJob>(`/api/v1/replay/${encodeURIComponent(id)}`);
    return res.data;
  },

  async stopReplay(id: string): Promise<ReplayJob> {
    const res = await createApiClient().post<ReplayJob>(`/api/v1/replay/${encodeURIComponent(id)}/stop`);
    return res.data;
  },
};

/**
 * Cleanly exports an array of objects to CSV in browser.
 */
export const exportToCsv = (filename: string, rows: Record<string, any>[]): void => {
  if (!rows || rows.length === 0) return;
  const headers = Object.keys(rows[0]);
  const csvContent = [
    headers.join(','),
    ...rows.map((row) =>
      headers
        .map((h) => {
          const val = row[h];
          if (val === null || val === undefined) return '""';
          const str = typeof val === 'object' ? JSON.stringify(val) : String(val);
          return `"${str.replace(/"/g, '""')}"`;
        })
        .join(',')
    ),
  ].join('\r\n');

  const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.setAttribute('href', url);
  link.setAttribute('download', filename.endsWith('.csv') ? filename : `${filename}.csv`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
};

/**
 * Cleanly exports JSON payload as a formatted file in browser.
 */
export const exportToJson = (filename: string, data: any): void => {
  const jsonStr = JSON.stringify(data, null, 2);
  const blob = new Blob([jsonStr], { type: 'application/json;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.setAttribute('href', url);
  link.setAttribute('download', filename.endsWith('.json') ? filename : `${filename}.json`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
};
