import React, { createContext, useContext, useEffect, useState, useCallback } from 'react';
import { StreamViewAPI, parseApiError } from '../services/api';
import type { BackendConnectionState } from '../types/api';

interface EngineContextType {
  state: BackendConnectionState;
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

  const refreshStatus = useCallback(async () => {
    setState((prev) => ({ ...prev, isChecking: true }));
    try {
      const { data, latencyMs } = await StreamViewAPI.getStatus();
      setState({
        isConnected: true,
        isChecking: false,
        latencyMs,
        error: null,
        statusData: data,
        lastChecked: new Date(),
      });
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
    }
  }, []);

  useEffect(() => {
    refreshStatus();
    // Periodically poll backend status every 15 seconds
    const interval = setInterval(refreshStatus, 15000);
    return () => clearInterval(interval);
  }, [refreshStatus]);

  return (
    <EngineContext.Provider value={{ state, refreshStatus }}>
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
