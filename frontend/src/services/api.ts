import axios, { AxiosError } from 'axios';
import type {
  Stream,
  CreateStreamRequest,
  StreamEvent,
  IngestEventRequest,
  IngestEventResponse,
  View,
  CreateViewRequest,
  ViewDataResponse,
  StatusResponse,
  HealthResponse,
} from '../types/api';

const DEFAULT_API_BASE_URL = 'http://localhost:8080';
const STORAGE_KEY_BASE_URL = 'streamview_api_base_url';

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
  return axios.create({
    baseURL: getApiBaseUrl(),
    timeout: 8000,
    headers: {
      'Content-Type': 'application/json',
    },
  });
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

  async getStreamEvents(streamId: string): Promise<StreamEvent[]> {
    const client = createApiClient();
    const res = await client.get<StreamEvent[]>(
      `/api/v1/streams/${encodeURIComponent(streamId)}/events`
    );
    return Array.isArray(res.data) ? res.data : [];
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
};
