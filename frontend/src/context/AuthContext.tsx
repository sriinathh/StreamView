import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { AxiosError } from 'axios';
import { SAAS_ENABLED, StreamViewAPI } from '../services/api';
import type { CustomerAccount } from '../types/api';

interface AuthContextValue {
  account: CustomerAccount | null;
  loading: boolean;
  error: string | null;
  hasActiveSubscription: boolean;
  isSuperAdmin: boolean;
  refreshAccount: () => Promise<CustomerAccount | null>;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export const AuthProvider: React.FC<React.PropsWithChildren> = ({ children }) => {
  const [account, setAccount] = useState<CustomerAccount | null>(null);
  const [loading, setLoading] = useState(SAAS_ENABLED);
  const [error, setError] = useState<string | null>(null);

  const refreshAccount = useCallback(async () => {
    if (!SAAS_ENABLED) {
      return null;
    }
    try {
      const current = await StreamViewAPI.getAccount();
      setAccount(current);
      setError(null);
      return current;
    } catch (requestError) {
      if (requestError instanceof AxiosError && requestError.response?.status === 401) {
        setAccount(null);
        setError(null);
        return null;
      }
      const message = requestError instanceof Error ? requestError.message : 'Could not load your account.';
      setError(message);
      throw requestError;
    }
  }, []);

  useEffect(() => {
    if (!SAAS_ENABLED) {
      return;
    }
    let active = true;
    StreamViewAPI.getAccount()
      .then((current) => {
        if (active) {
          setAccount(current);
          setError(null);
        }
      })
      .catch((requestError: unknown) => {
        if (!active) {
          return;
        }
        if (requestError instanceof AxiosError && requestError.response?.status === 401) {
          setAccount(null);
          setError(null);
          return;
        }
        setError(requestError instanceof Error ? requestError.message : 'Could not load your account.');
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    await StreamViewAPI.login(email, password);
    await refreshAccount();
  }, [refreshAccount]);

  const logout = useCallback(async () => {
    try {
      await StreamViewAPI.logout();
    } finally {
      setAccount(null);
    }
  }, []);

  const hasActiveSubscription = useMemo(() => {
    if (!SAAS_ENABLED) return true;
    if (!account) return false;
    return account.subscription?.status === 'active';
  }, [account]);

  const isSuperAdmin = useMemo(() => {
    return Boolean(account?.is_super_admin);
  }, [account]);

  const value = useMemo(() => ({
    account, loading, error, hasActiveSubscription, isSuperAdmin, refreshAccount, login, logout,
  }), [account, loading, error, hasActiveSubscription, isSuperAdmin, refreshAccount, login, logout]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
};

export const useAuth = (): AuthContextValue => {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error('useAuth must be used within AuthProvider');
  }
  return value;
};
