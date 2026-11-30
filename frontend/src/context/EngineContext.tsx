import React, { createContext, useContext, useEffect, useState, useCallback } from 'react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { BackendConnectionState, ObservabilityResponse } from '../types/api';

interface EngineContextType {
  state: BackendConnectionState;
  observability: ObservabilityResponse | null;
  refreshStatus: () => Promise<void>;
}

const EngineContext = createContext<EngineContextType | undefined>(undefined);

export const EngineProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [state, setState] = useState<BackendConnectionState>({
    isConnected: false,
    isChecking: true,
    latencyMs: null,
    error: null,
    statusData: null,
    lastChecked: null,
  });
  const [observability, setObservability] = useState<ObservabilityResponse | null>(null);

  const refreshStatus = useCallback(async () => {
    setState((prev) => ({ ...prev, isChecking: true }));
    try {
      const start = performance.now();
      const data = await StreamViewAPI.getObservability();
      const latencyMs = Math.round(performance.now() - start);
      setState({
        isConnected: true,
        isChecking: false,
        latencyMs,
        error: null,
        statusData: data.status,
        lastChecked: new Date(),
      });
      setObservability(data);
    } catch (err) {
      const errMsg = parseApiError(err);
      setState({
        isConnected: false,
        isChecking: false,
        latencyMs: null,
        error: errMsg,
        statusData: null,
        lastChecked: new Date(),
      });
      setObservability(null);
    }
  }, []);

  useEffect(() => {
    refreshStatus();
    const refreshPreference = () => {
      if (localStorage.getItem('streamview_auto_refresh') === 'false') {
        return undefined;
      }
      return window.setInterval(refreshStatus, 5000);
    };
    let interval = refreshPreference();
    const handlePreferenceChange = () => {
      if (interval) window.clearInterval(interval);
      interval = refreshPreference();
    };
    window.addEventListener('streamview-preferences-changed', handlePreferenceChange);
    return () => {
      if (interval) window.clearInterval(interval);
      window.removeEventListener('streamview-preferences-changed', handlePreferenceChange);
    };
  }, [refreshStatus]);

  return (
    <EngineContext.Provider value={{ state, observability, refreshStatus }}>
      {children}
    </EngineContext.Provider>
  );
};

export const useEngine = (): EngineContextType => {
  const context = useContext(EngineContext);
  if (!context) {
    throw new Error('useEngine must be used within an EngineProvider');
  }
  return context;
};
