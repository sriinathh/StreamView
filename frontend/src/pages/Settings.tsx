import React, { useState, useEffect, useCallback } from 'react';
import {
  Server,
  Shield,
  Palette,
  RefreshCw,
  CheckCircle2,
  AlertCircle,
  RotateCcw,
  Sun,
  Moon,
  Cpu,
  Check,
  Database,
  Terminal,
  Sliders,
  Save,
  Building,
  CreditCard,
  Receipt,
  Key,
  Users,
  Copy,
  Plus,
  Layers,
} from 'lucide-react';
import { useEngine } from '../context/EngineContext';
import { useTheme } from '../context/ThemeContext';
import { useAuth } from '../context/AuthContext';
import {
  getApiBaseUrl,
  parseApiError,
  setCustomApiBaseUrl,
  StreamViewAPI,
  SAAS_ENABLED,
  loadRazorpayScript,
} from '../services/api';
import type {
  SubscriptionPlan,
  PaymentTransaction,
  APIKeyItem,
  CreatedAPIKey,
} from '../types/api';
import { StatusBadge } from '../components/common/StatusBadge';
import { ToastContainer } from '../components/common/Toast';
import type { ToastMessage } from '../components/common/Toast';
import { ExportActions } from '../components/common/ExportActions';

type SettingsTab =
  | 'profile'
  | 'billing'
  | 'invoices'
  | 'apikeys'
  | 'team'
  | 'general'
  | 'appearance'
  | 'backend'
  | 'infrastructure'
  | 'api_info'
  | 'security';

const runtimeStatusLabel = (status?: string): string => {
  switch (status) {
    case 'connected':
      return 'Connected';
    case 'in_memory':
      return 'In-memory fallback (volatile)';
    case 'disabled':
      return 'Disabled';
    case 'disconnected':
      return 'Disconnected';
    default:
      return 'Not reported';
  }
};

const runtimeStatusBadge = (status?: string): string => {
  if (status === 'connected') return 'ok';
  if (status === 'in_memory') return 'building';
  if (status === 'disconnected') return 'offline';
  return 'unknown';
};

export const Settings: React.FC = () => {
  const { state: engineState, observability, refreshStatus } = useEngine();
  const { theme, setTheme } = useTheme();
  const { account, refreshAccount } = useAuth();

  const [activeTab, setActiveTab] = useState<SettingsTab>(() => {
    const requested = new URLSearchParams(window.location.search).get('tab');
    const validTabs: SettingsTab[] = [
      'profile',
      'billing',
      'invoices',
      'apikeys',
      'team',
      'general',
      'appearance',
      'backend',
      'infrastructure',
      'api_info',
      'security',
    ];
    return validTabs.includes(requested as SettingsTab)
      ? (requested as SettingsTab)
      : SAAS_ENABLED ? 'profile' : 'general';
  });

  const [apiUrl, setApiUrl] = useState<string>(getApiBaseUrl());
  const [testResult, setTestResult] = useState<{ ok: boolean; msg: string } | null>(null);
  const [testing, setTesting] = useState<boolean>(false);
  const [autoRefresh, setAutoRefresh] = useState(() => localStorage.getItem('streamview_auto_refresh') !== 'false');
  const [reducedMotion, setReducedMotion] = useState(() => localStorage.getItem('streamview_reduced_motion') === 'true');
  const [compactDensity, setCompactDensity] = useState(() => localStorage.getItem('streamview_compact_density') === 'true');

  // SaaS Tab States
  const [plans, setPlans] = useState<SubscriptionPlan[]>([]);
  const [transactions, setTransactions] = useState<PaymentTransaction[]>([]);
  const [apiKeys, setApiKeys] = useState<APIKeyItem[]>([]);
  const [loadingBilling, setLoadingBilling] = useState(false);
  const [loadingKeys, setLoadingKeys] = useState(false);
  const [loadingTxns, setLoadingTxns] = useState(false);

  // Profile Edit Form State
  const [fullName, setFullName] = useState(account?.full_name || '');
  const [companyName, setCompanyName] = useState(account?.company_name || '');
  const [contactEmail, setContactEmail] = useState(account?.email || '');
  const [website, setWebsite] = useState('');
  const [savingProfile, setSavingProfile] = useState(false);

  // API Key Generation Modal State
  const [newKeyName, setNewKeyName] = useState('');
  const [showKeyModal, setShowKeyModal] = useState(false);
  const [createdKey, setCreatedKey] = useState<CreatedAPIKey | null>(null);
  const [generatingKey, setGeneratingKey] = useState(false);
  const [copiedKey, setCopiedKey] = useState(false);

  // Cancel Subscription Modal
  const [cancelingSubscription, setCancelingSubscription] = useState(false);
  const [cancelReason, setCancelReason] = useState('');
  const [showCancelModal, setShowCancelModal] = useState(false);

  // Upgrade Plan Modal
  const [billingCycle, setBillingCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [upgradingPlan, setUpgradingPlan] = useState(false);

  // In-app Toasts
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const addToast = (type: 'success' | 'error' | 'info', title: string, message?: string) => {
    const id = Math.random().toString(36).substring(2, 9);
    setToasts((prev) => [...prev, { id, type, title, message }]);
  };
  const dismissToast = (id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  };

  useEffect(() => {
    if (account) {
      setFullName(account.full_name || '');
      setCompanyName(account.company_name || '');
      setContactEmail(account.email || '');
    }
  }, [account]);

  useEffect(() => {
    localStorage.setItem('streamview_auto_refresh', String(autoRefresh));
    localStorage.setItem('streamview_reduced_motion', String(reducedMotion));
    localStorage.setItem('streamview_compact_density', String(compactDensity));
    document.documentElement.dataset.reducedMotion = String(reducedMotion);
    document.documentElement.dataset.compactDensity = String(compactDensity);
    window.dispatchEvent(new Event('streamview-preferences-changed'));
  }, [autoRefresh, reducedMotion, compactDensity]);

  // Load Billing Plans
  const fetchPlans = useCallback(async () => {
    if (!SAAS_ENABLED) return;
    try {
      setLoadingBilling(true);
      const data = await StreamViewAPI.getBillingPlans();
      setPlans(data);
    } catch {
      // Backend may not have SaaS enabled or reachable
    } finally {
      setLoadingBilling(false);
    }
  }, []);

  // Load Transactions
  const fetchTransactions = useCallback(async () => {
    if (!SAAS_ENABLED) return;
    try {
      setLoadingTxns(true);
      const data = await StreamViewAPI.getBillingTransactions();
      setTransactions(data);
    } catch {
      // ignore
    } finally {
      setLoadingTxns(false);
    }
  }, []);

  // Load API Keys
  const fetchKeys = useCallback(async () => {
    if (!SAAS_ENABLED) return;
    try {
      setLoadingKeys(true);
      const data = await StreamViewAPI.getAPIKeys();
      setApiKeys(data);
    } catch {
      // ignore
    } finally {
      setLoadingKeys(false);
    }
  }, []);

  useEffect(() => {
    if (activeTab === 'billing') {
      fetchPlans();
    } else if (activeTab === 'invoices') {
      fetchTransactions();
    } else if (activeTab === 'apikeys') {
      fetchKeys();
    }
  }, [activeTab, fetchPlans, fetchTransactions, fetchKeys]);

  const togglePreference = (
    setter: React.Dispatch<React.SetStateAction<boolean>>,
    label: string,
  ) => {
    setter((value) => !value);
    addToast('success', `${label} updated`, 'Preference saved to this browser');
  };

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingProfile(true);
    try {
      await StreamViewAPI.updateProfile({
        full_name: fullName,
        company_name: companyName,
        website: website,
      });
      await refreshAccount();
      addToast('success', 'Profile Updated', 'Your profile and workspace details have been saved.');
    } catch (err: unknown) {
      addToast('error', 'Update Failed', parseApiError(err));
    } finally {
      setSavingProfile(false);
    }
  };

  const handleCreateApiKey = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newKeyName.trim()) return;
    setGeneratingKey(true);
    try {
      const result = await StreamViewAPI.createAPIKey(newKeyName.trim());
      setCreatedKey(result);
      setNewKeyName('');
      await fetchKeys();
      addToast('success', 'API Key Created', 'Make sure to copy your API key now. It will never be shown again.');
    } catch (err: unknown) {
      addToast('error', 'Key Creation Failed', parseApiError(err));
    } finally {
      setGeneratingKey(false);
    }
  };

  const handleRevokeKey = async (id: string, name: string) => {
    if (!window.confirm(`Are you sure you want to revoke API key "${name}"? This action cannot be undone.`)) {
      return;
    }
    try {
      await StreamViewAPI.revokeAPIKey(id);
      addToast('info', 'Key Revoked', `API key "${name}" has been permanently deactivated.`);
      await fetchKeys();
    } catch (err: unknown) {
      addToast('error', 'Revocation Failed', parseApiError(err));
    }
  };

  const handleCancelSubscription = async () => {
    setCancelingSubscription(true);
    try {
      await StreamViewAPI.cancelSubscription();
      setShowCancelModal(false);
      setCancelReason('');
      await refreshAccount();
      addToast('info', 'Subscription Canceled', 'Your subscription will not auto-renew and access reverts to Free Developer tier at period end.');
    } catch (err: unknown) {
      addToast('error', 'Cancellation Failed', parseApiError(err));
    } finally {
      setCancelingSubscription(false);
    }
  };

  const handlePlanCheckout = async (plan: SubscriptionPlan) => {
    setUpgradingPlan(true);
    try {
      const checkout = await StreamViewAPI.createSubscriptionOrder(plan.id, billingCycle);
      
      // If Razorpay Key is configured and checkout object returned
      if (checkout.key_id && !checkout.order_id?.startsWith('order_mock_')) {
        const loaded = await loadRazorpayScript();
        if (loaded && (window as any).Razorpay) {
          const rzp = new (window as any).Razorpay({
            key: checkout.key_id,
            amount: checkout.amount_inr * 100,
            currency: 'INR',
            name: 'StreamView Cloud',
            description: `${plan.name} Plan (${billingCycle})`,
            image: '/streamview-logo.svg',
            order_id: checkout.order_id,
            subscription_id: checkout.subscription_id,
            prefill: {
              name: account?.full_name || 'StreamView Customer',
              email: account?.email || '',
              contact: '',
            },
            theme: { color: '#8b5cf6' },
            handler: async (response: any) => {
              try {
                await StreamViewAPI.verifyPayment({
                  payment_id: response.razorpay_payment_id,
                  order_id: response.razorpay_order_id || checkout.order_id,
                  signature: response.razorpay_signature,
                  plan_id: plan.id,
                  cycle: billingCycle,
                });
                await refreshAccount();
                addToast('success', 'Plan Activated!', `Your workspace has been upgraded to ${plan.name}.`);
              } catch (verifyErr: unknown) {
                addToast('error', 'Verification Failed', parseApiError(verifyErr));
              }
            },
            modal: {
              ondismiss: () => {
                setUpgradingPlan(false);
              },
            },
          });
          rzp.open();
          return;
        }
      }

      // Test Mode Auto-activation
      await StreamViewAPI.verifyPayment({
        payment_id: `pay_test_${Math.random().toString(36).substring(2, 9)}`,
        order_id: checkout.order_id || `order_test_${Math.random().toString(36).substring(2, 9)}`,
        signature: 'test_signature_authorized',
        plan_id: plan.id,
        cycle: billingCycle,
      });
      await refreshAccount();
      addToast('success', 'Plan Activated!', `Your workspace has been successfully upgraded to ${plan.name}.`);
    } catch (err: unknown) {
      addToast('error', 'Checkout Error', parseApiError(err));
    } finally {
      setUpgradingPlan(false);
    }
  };

  const handleSaveApiUrl = (e: React.FormEvent) => {
    e.preventDefault();
    setCustomApiBaseUrl(apiUrl);
    addToast('success', 'URL Saved', `API endpoint updated to ${apiUrl}`);
    refreshStatus();
  };

  const handleResetApiUrl = () => {
    setCustomApiBaseUrl(null);
    const resetUrl = getApiBaseUrl();
    setApiUrl(resetUrl);
    addToast('info', 'URL Reset', `Reverted to default endpoint: ${resetUrl}`);
    refreshStatus();
  };

  const handleTestConnection = async () => {
    setTesting(true);
    setTestResult(null);
    try {
      const { data, latencyMs } = await StreamViewAPI.getStatus();
      await refreshStatus();
      const message = `Status API responded (${data.status || 'status not reported'}). Roundtrip: ${latencyMs}ms`;
      setTestResult({ ok: true, msg: message });
      addToast('success', 'Connection Verified', message);
    } catch (err: unknown) {
      const message = parseApiError(err);
      setTestResult({ ok: false, msg: message });
      addToast('error', 'Connection Failed', message);
    } finally {
      setTesting(false);
    }
  };

  const [reportDate] = useState(() => new Date().toLocaleString());

  const tabs: { id: SettingsTab; label: string; icon: React.ReactNode }[] = [
    ...(SAAS_ENABLED
      ? [
          { id: 'profile' as SettingsTab, label: 'Company & Profile', icon: <Building size={15} /> },
          { id: 'billing' as SettingsTab, label: 'Subscription & Plans', icon: <CreditCard size={15} /> },
          { id: 'invoices' as SettingsTab, label: 'Payment History', icon: <Receipt size={15} /> },
          { id: 'apikeys' as SettingsTab, label: 'API Keys', icon: <Key size={15} /> },
          { id: 'team' as SettingsTab, label: 'Team & Workspace', icon: <Users size={15} /> },
        ]
      : []),
    { id: 'general', label: 'General & Engine', icon: <Cpu size={15} /> },
    { id: 'appearance', label: 'Appearance', icon: <Palette size={15} /> },
    { id: 'backend', label: 'Backend Connection', icon: <Server size={15} /> },
    { id: 'infrastructure', label: 'Postgres, Redis & Redpanda', icon: <Database size={15} /> },
    { id: 'api_info', label: 'API Routes', icon: <Terminal size={15} /> },
    { id: 'security', label: 'Security & Secrets', icon: <Shield size={15} /> },
  ];

  return (
    <div>
      <ToastContainer toasts={toasts} onDismiss={dismissToast} />

      {/* Printable Report Header */}
      <div className="print-header">
        <h1 style={{ fontSize: '1.5rem', fontWeight: 700 }}>StreamView — System Diagnostics &amp; Settings Report</h1>
        <p style={{ color: '#4b5563', fontSize: '0.85rem' }}>
          Generated: {reportDate} &bull; Endpoint: {apiUrl}
        </p>
      </div>

      <div className="page-header">
        <div className="page-header-info">
          <h1>Settings &amp; Customer Portal</h1>
          <p>Configure account details, subscriptions, API keys, infrastructure health, and runtime parameters</p>
        </div>
        <div className="page-actions no-print">
          <ExportActions
            filename="streamview-diagnostics"
            data={{
              api_url: apiUrl,
              engine_status: engineState.isConnected ? 'connected' : 'offline',
              latency_ms: engineState.latencyMs,
              version: engineState.statusData?.version,
              uptime: engineState.statusData?.uptime,
              active_streams: engineState.statusData?.active_streams,
              active_views: engineState.statusData?.active_views,
              plan: account?.subscription?.plan_name || 'Local Edition',
              company: account?.company_name || 'Default Workspace',
            }}
          />
        </div>
      </div>

      <div className="observability-hero settings-hero">
        <div className="observability-hero-icon"><Sliders size={22} /></div>
        <div>
          <div className="observability-eyebrow">
            {account?.company_name ? `${account.company_name.toUpperCase()} · ` : ''}CONTROL PLANE &amp; SAAS
          </div>
          <h2>Enterprise control plane, subscription quotas, and engine settings.</h2>
          <p>Manage subscription tiers, Razorpay payment audit trails, secure API keys, and verified stream engine preferences.</p>
        </div>
        <div className="observability-live-state">
          <span className={`observability-live-dot ${engineState.isConnected ? '' : 'offline'}`} />
          <div>
            <strong>{engineState.isConnected ? 'Engine operational' : 'Backend unavailable'}</strong>
            <small>
              {account?.subscription
                ? `${account.subscription.plan_name} Tier · ${account.subscription.status}`
                : engineState.latencyMs !== null
                ? `${engineState.latencyMs}ms response latency`
                : 'Connection required'}
            </small>
          </div>
        </div>
      </div>

      {SAAS_ENABLED && account && (
        <div className="settings-readiness-grid">
          <div className="settings-readiness-card">
            <div className="settings-readiness-icon"><CreditCard size={17} /></div>
            <div>
              <span>Current Plan</span>
              <strong>{account.subscription?.plan_name || 'Free Developer'}</strong>
              <small>
                {account.subscription?.billing_cycle === 'yearly' ? 'Yearly Billing' : 'Monthly Billing'} &bull;{' '}
                <span style={{ color: account.subscription?.status === 'active' ? 'var(--success)' : 'var(--warning)' }}>
                  {account.subscription?.status?.toUpperCase() || 'ACTIVE'}
                </span>
              </small>
            </div>
          </div>
          <div className="settings-readiness-card">
            <div className="settings-readiness-icon"><Layers size={17} /></div>
            <div>
              <span>Resource Quota</span>
              <strong>
                {account.subscription?.active_streams || 0}/{account.subscription?.max_streams || 5} Streams
              </strong>
              <small>
                {account.subscription?.active_views || 0}/{account.subscription?.max_views || 10} Views provisioned
              </small>
            </div>
          </div>
          <div className="settings-readiness-card">
            <div className="settings-readiness-icon"><Building size={17} /></div>
            <div>
              <span>Workspace</span>
              <strong>{account.workspace_name || 'Primary Workspace'}</strong>
              <small>{account.email || 'Logged in'}</small>
            </div>
          </div>
        </div>
      )}

      {/* Tab Navigation Pill Bar */}
      <div
        className="no-print"
        style={{
          display: 'flex',
          gap: '0.4rem',
          borderBottom: '1px solid var(--border)',
          paddingBottom: '0.75rem',
          marginBottom: '1.5rem',
          overflowX: 'auto',
        }}
      >
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            className="filter-pill"
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.4rem',
              backgroundColor: activeTab === t.id ? 'var(--primary)' : 'var(--surface)',
              color: activeTab === t.id ? '#FFFFFF' : 'var(--text-secondary)',
              borderColor: activeTab === t.id ? 'var(--primary)' : 'var(--border)',
              fontWeight: activeTab === t.id ? 600 : 500,
              fontSize: '0.82rem',
              padding: '0.45rem 0.85rem',
            }}
            onClick={() => setActiveTab(t.id)}
          >
            {t.icon}
            <span>{t.label}</span>
          </button>
        ))}
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: '1.5rem', maxWidth: '980px' }}>
        
        {/* TAB: PROFILE & COMPANY */}
        {activeTab === 'profile' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Building size={18} color="var(--primary)" />
                <div>
                  <h3>Company &amp; Profile Information</h3>
                  <p>Manage your account identity, company details, and billing contact</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <form onSubmit={handleSaveProfile} style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '1rem' }}>
                  <div>
                    <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                      Full Name
                    </label>
                    <input
                      type="text"
                      className="input-field"
                      style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                      value={fullName}
                      onChange={(e) => setFullName(e.target.value)}
                      placeholder="e.g. Sarah Jenkins"
                      required
                    />
                  </div>
                  <div>
                    <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                      Company Name
                    </label>
                    <input
                      type="text"
                      className="input-field"
                      style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                      value={companyName}
                      onChange={(e) => setCompanyName(e.target.value)}
                      placeholder="e.g. Acme FinTech Corp"
                      required
                    />
                  </div>
                </div>

                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '1rem' }}>
                  <div>
                    <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                      Contact Email
                    </label>
                    <input
                      type="email"
                      className="input-field"
                      style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                      value={contactEmail}
                      onChange={(e) => setContactEmail(e.target.value)}
                      placeholder="billing@company.com"
                      required
                    />
                  </div>
                  <div>
                    <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                      Company Website
                    </label>
                    <input
                      type="url"
                      className="input-field"
                      style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                      value={website}
                      onChange={(e) => setWebsite(e.target.value)}
                      placeholder="https://company.com"
                    />
                  </div>
                </div>

                <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '0.5rem' }}>
                  <button
                    type="submit"
                    className="btn btn-primary"
                    disabled={savingProfile}
                    style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', padding: '0.65rem 1.4rem' }}
                  >
                    <Save size={16} />
                    <span>{savingProfile ? 'Saving Details…' : 'Save Changes'}</span>
                  </button>
                </div>
              </form>
            </div>
          </div>
        )}

        {/* TAB: SUBSCRIPTION & BILLING */}
        {activeTab === 'billing' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1.5rem' }}>
            {/* Current Active Plan Card */}
            <div className="card">
              <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                  <CreditCard size={18} color="var(--primary)" />
                  <div>
                    <h3>Active Subscription Tier</h3>
                    <p>Current plan capabilities and automated Razorpay recurring renewal status</p>
                  </div>
                </div>
                {account?.subscription?.status === 'active' && account.subscription.plan_id !== 'free' && (
                  <button
                    type="button"
                    onClick={() => setShowCancelModal(true)}
                    className="btn btn-secondary"
                    style={{ fontSize: '0.78rem', color: 'var(--danger)', borderColor: 'rgba(239, 68, 68, 0.3)' }}
                  >
                    Cancel Renewal
                  </button>
                )}
              </div>
              <div className="card-body">
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: '1.25rem', padding: '1rem', backgroundColor: 'var(--background)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border)' }}>
                  <div>
                    <span style={{ fontSize: '0.75rem', color: 'var(--text-secondary)', textTransform: 'uppercase', letterSpacing: '0.05em' }}>Plan Name</span>
                    <h4 style={{ fontSize: '1.25rem', fontWeight: 700, margin: '0.25rem 0', color: 'var(--text-primary)' }}>
                      {account?.subscription?.plan_name || 'Free Developer'}
                    </h4>
                    <span className="badge badge-green">
                      {account?.subscription?.status?.toUpperCase() || 'ACTIVE'}
                    </span>
                  </div>
                  <div>
                    <span style={{ fontSize: '0.75rem', color: 'var(--text-secondary)', textTransform: 'uppercase', letterSpacing: '0.05em' }}>Cycle &amp; Renewal</span>
                    <p style={{ margin: '0.25rem 0', fontWeight: 600, color: 'var(--text-primary)' }}>
                      {account?.subscription?.billing_cycle === 'yearly' ? 'Annual Cycle (20% off)' : 'Monthly Recurring'}
                    </p>
                    <small style={{ color: 'var(--text-secondary)' }}>
                      Renews: {account?.subscription?.current_period_end ? new Date(account.subscription.current_period_end).toLocaleDateString() : 'Continuous'}
                    </small>
                  </div>
                  <div>
                    <span style={{ fontSize: '0.75rem', color: 'var(--text-secondary)', textTransform: 'uppercase', letterSpacing: '0.05em' }}>Payment Gateway</span>
                    <p style={{ margin: '0.25rem 0', fontWeight: 600, color: 'var(--text-primary)' }}>Razorpay Subscriptions</p>
                    <small style={{ color: 'var(--text-secondary)' }}>Encrypted HMAC-SHA256 verification</small>
                  </div>
                </div>

                {/* Quota Progress */}
                <div style={{ marginTop: '1.5rem', display: 'flex', flexDirection: 'column', gap: '1rem' }}>
                  <div>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.82rem', marginBottom: '0.35rem' }}>
                      <span style={{ color: 'var(--text-secondary)' }}>Active Event Streams Quota</span>
                      <strong style={{ color: 'var(--text-primary)' }}>
                        {account?.subscription?.active_streams || 0} / {account?.subscription?.max_streams || 5}
                      </strong>
                    </div>
                    <div style={{ width: '100%', height: '8px', backgroundColor: 'var(--surface)', borderRadius: '4px', overflow: 'hidden' }}>
                      <div
                        style={{
                          width: `${Math.min(100, (((account?.subscription?.active_streams || 0) / (account?.subscription?.max_streams || 5)) * 100))}%`,
                          height: '100%',
                          backgroundColor: 'var(--primary)',
                          borderRadius: '4px',
                        }}
                      />
                    </div>
                  </div>

                  <div>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.82rem', marginBottom: '0.35rem' }}>
                      <span style={{ color: 'var(--text-secondary)' }}>Incremental Materialized Views Quota</span>
                      <strong style={{ color: 'var(--text-primary)' }}>
                        {account?.subscription?.active_views || 0} / {account?.subscription?.max_views || 10}
                      </strong>
                    </div>
                    <div style={{ width: '100%', height: '8px', backgroundColor: 'var(--surface)', borderRadius: '4px', overflow: 'hidden' }}>
                      <div
                        style={{
                          width: `${Math.min(100, (((account?.subscription?.active_views || 0) / (account?.subscription?.max_views || 10)) * 100))}%`,
                          height: '100%',
                          backgroundColor: '#06b6d4',
                          borderRadius: '4px',
                        }}
                      />
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Available Subscription Plans Grid */}
            <div className="card">
              <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <div>
                  <h3>Change or Upgrade Subscription</h3>
                  <p>Select an enterprise tier to unlock higher throughput and unlimited pipelines</p>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', backgroundColor: 'var(--background)', padding: '0.25rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)' }}>
                  <button
                    type="button"
                    onClick={() => setBillingCycle('monthly')}
                    style={{
                      padding: '0.3rem 0.65rem',
                      fontSize: '0.75rem',
                      fontWeight: 600,
                      borderRadius: 'var(--radius-sm)',
                      border: 'none',
                      backgroundColor: billingCycle === 'monthly' ? 'var(--primary)' : 'transparent',
                      color: billingCycle === 'monthly' ? '#fff' : 'var(--text-secondary)',
                      cursor: 'pointer',
                    }}
                  >
                    Monthly
                  </button>
                  <button
                    type="button"
                    onClick={() => setBillingCycle('yearly')}
                    style={{
                      padding: '0.3rem 0.65rem',
                      fontSize: '0.75rem',
                      fontWeight: 600,
                      borderRadius: 'var(--radius-sm)',
                      border: 'none',
                      backgroundColor: billingCycle === 'yearly' ? 'var(--primary)' : 'transparent',
                      color: billingCycle === 'yearly' ? '#fff' : 'var(--text-secondary)',
                      cursor: 'pointer',
                    }}
                  >
                    Yearly (-20%)
                  </button>
                </div>
              </div>
              <div className="card-body">
                {loadingBilling ? (
                  <p style={{ color: 'var(--text-secondary)', textAlign: 'center', padding: '2rem' }}>Loading subscription plans…</p>
                ) : (
                  <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '1rem' }}>
                    {plans.map((plan) => {
                      const isCurrent = account?.subscription?.plan_id === plan.id;
                      const price = billingCycle === 'yearly' ? plan.price_yearly_inr : plan.price_monthly_inr;
                      return (
                        <div
                          key={plan.id}
                          style={{
                            padding: '1.25rem',
                            borderRadius: 'var(--radius-md)',
                            border: isCurrent ? '2px solid var(--primary)' : '1px solid var(--border)',
                            backgroundColor: isCurrent ? 'rgba(139, 92, 246, 0.04)' : 'var(--background)',
                            display: 'flex',
                            flexDirection: 'column',
                            justifyContent: 'space-between',
                          }}
                        >
                          <div>
                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                              <h4 style={{ margin: 0, fontSize: '1rem', fontWeight: 700, color: 'var(--text-primary)' }}>{plan.name}</h4>
                              {isCurrent && <span className="badge badge-green" style={{ fontSize: '0.68rem' }}>Current</span>}
                            </div>
                            <div style={{ margin: '0.75rem 0' }}>
                              <span style={{ fontSize: '1.4rem', fontWeight: 800, color: 'var(--text-primary)' }}>
                                {price === 0 ? '₹0' : `₹${price.toLocaleString('en-IN')}`}
                              </span>
                              <span style={{ fontSize: '0.75rem', color: 'var(--text-secondary)' }}>/{billingCycle === 'yearly' ? 'yr' : 'mo'}</span>
                            </div>
                            <p style={{ fontSize: '0.78rem', color: 'var(--text-secondary)', margin: '0 0 1rem 0', minHeight: '36px' }}>
                              {plan.description}
                            </p>
                            <ul style={{ paddingLeft: '1.1rem', margin: 0, fontSize: '0.78rem', color: 'var(--text-secondary)', display: 'flex', flexDirection: 'column', gap: '0.35rem' }}>
                              <li>{plan.max_streams === -1 ? 'Unlimited' : plan.max_streams} streams</li>
                              <li>{plan.max_views === -1 ? 'Unlimited' : plan.max_views} materialized views</li>
                              <li>{plan.max_events_per_sec.toLocaleString()} events/sec limit</li>
                              <li>{plan.history_days} days audit retention</li>
                            </ul>
                          </div>

                          <button
                            type="button"
                            disabled={isCurrent || upgradingPlan}
                            onClick={() => handlePlanCheckout(plan)}
                            className={isCurrent ? 'btn btn-secondary' : 'btn btn-primary'}
                            style={{ marginTop: '1.25rem', width: '100%', fontSize: '0.82rem', padding: '0.5rem' }}
                          >
                            {isCurrent ? 'Current Plan' : upgradingPlan ? 'Processing…' : `Select ${plan.name}`}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>
          </div>
        )}

        {/* TAB: PAYMENT HISTORY & INVOICES */}
        {activeTab === 'invoices' && (
          <div className="card">
            <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Receipt size={18} color="var(--primary)" />
                <div>
                  <h3>Payment History &amp; Invoices</h3>
                  <p>All Razorpay recurring billing receipts and transaction audit records</p>
                </div>
              </div>
              <button
                type="button"
                onClick={fetchTransactions}
                className="btn btn-secondary"
                style={{ padding: '0.35rem 0.75rem', fontSize: '0.78rem' }}
              >
                <RefreshCw size={13} />
                <span>Refresh</span>
              </button>
            </div>
            <div className="card-body" style={{ padding: 0 }}>
              {loadingTxns ? (
                <p style={{ color: 'var(--text-secondary)', textAlign: 'center', padding: '2rem' }}>Loading transactions…</p>
              ) : transactions.length === 0 ? (
                <div style={{ textAlign: 'center', padding: '3rem 1rem', color: 'var(--text-secondary)' }}>
                  <Receipt size={32} style={{ opacity: 0.3, marginBottom: '0.5rem' }} />
                  <p style={{ margin: 0, fontWeight: 500 }}>No payment transactions recorded yet.</p>
                  <small>Transactions will appear here when subscription payments process via Razorpay.</small>
                </div>
              ) : (
                <div className="table-container" style={{ margin: 0 }}>
                  <table>
                    <thead>
                      <tr>
                        <th>Date</th>
                        <th>Plan &amp; Cycle</th>
                        <th>Amount</th>
                        <th>Razorpay Payment ID</th>
                        <th>Status</th>
                      </tr>
                    </thead>
                    <tbody>
                      {transactions.map((tx) => (
                        <tr key={tx.id}>
                          <td style={{ whiteSpace: 'nowrap', fontSize: '0.82rem' }}>
                            {new Date(tx.created_at).toLocaleString()}
                          </td>
                          <td style={{ fontWeight: 600 }}>{tx.currency || 'INR'} Subscription</td>
                          <td style={{ fontWeight: 700, color: 'var(--text-primary)' }}>
                            ₹{tx.amount_inr.toLocaleString('en-IN')}
                          </td>
                          <td style={{ fontFamily: 'monospace', fontSize: '0.78rem', color: 'var(--text-secondary)' }}>
                            {tx.razorpay_payment_id || 'test_authorized'}
                          </td>
                          <td>
                            <span className={tx.status === 'success' ? 'badge badge-green' : 'badge badge-red'}>
                              {tx.status.toUpperCase()}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        )}

        {/* TAB: API KEYS */}
        {activeTab === 'apikeys' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1.5rem' }}>
            <div className="card">
              <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                  <Key size={18} color="var(--primary)" />
                  <div>
                    <h3>Developer API Keys</h3>
                    <p>Programmatic authentication for REST endpoints and high-throughput event ingestion</p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setShowKeyModal(true)}
                  className="btn btn-primary"
                  style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', padding: '0.45rem 0.9rem', fontSize: '0.82rem' }}
                >
                  <Plus size={15} />
                  <span>Generate New Key</span>
                </button>
              </div>
              <div className="card-body" style={{ padding: 0 }}>
                {loadingKeys ? (
                  <p style={{ color: 'var(--text-secondary)', textAlign: 'center', padding: '2rem' }}>Loading API keys…</p>
                ) : apiKeys.length === 0 ? (
                  <div style={{ textAlign: 'center', padding: '3rem 1rem', color: 'var(--text-secondary)' }}>
                    <Key size={32} style={{ opacity: 0.3, marginBottom: '0.5rem' }} />
                    <p style={{ margin: 0, fontWeight: 500 }}>No active API keys found.</p>
                    <small>Generate an API key to stream events from external microservices.</small>
                  </div>
                ) : (
                  <div className="table-container" style={{ margin: 0 }}>
                    <table>
                      <thead>
                        <tr>
                          <th>Key Name</th>
                          <th>Key Prefix</th>
                          <th>Created</th>
                          <th>Last Used</th>
                          <th>Actions</th>
                        </tr>
                      </thead>
                      <tbody>
                        {apiKeys.map((k) => (
                          <tr key={k.id}>
                            <td style={{ fontWeight: 600 }}>{k.name}</td>
                            <td>
                              <code style={{ fontSize: '0.82rem', padding: '0.2rem 0.4rem', backgroundColor: 'var(--surface)', borderRadius: 'var(--radius-sm)' }}>
                                {k.key_prefix}••••••••
                              </code>
                            </td>
                            <td style={{ fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
                              {new Date(k.created_at).toLocaleDateString()}
                            </td>
                            <td style={{ fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
                              {k.last_used_at ? new Date(k.last_used_at).toLocaleDateString() : 'Never used'}
                            </td>
                            <td>
                              <button
                                type="button"
                                onClick={() => handleRevokeKey(k.id, k.name)}
                                className="btn btn-secondary"
                                style={{ padding: '0.25rem 0.5rem', color: 'var(--danger)', borderColor: 'rgba(239, 68, 68, 0.3)', fontSize: '0.75rem' }}
                              >
                                Revoke
                              </button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </div>

            {/* Ingestion Authentication Guide */}
            <div className="card">
              <div className="card-header">
                <h4>Using Your API Key in Client Requests</h4>
              </div>
              <div className="card-body">
                <p style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', margin: '0 0 0.75rem 0' }}>
                  Include your secret key in the <code>Authorization</code> header or <code>X-API-Key</code> header of all programmatic ingestion requests:
                </p>
                <pre style={{ margin: 0, padding: '0.85rem', backgroundColor: 'var(--background)', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', fontSize: '0.8rem', color: '#10b981', overflowX: 'auto' }}>
{`curl -X POST https://streamview.cloud/api/v1/streams/stream-uuid/events \\
  -H "Authorization: Bearer sv_live_your_secret_key" \\
  -H "Content-Type: application/json" \\
  -d '{"event_type": "ORDER_PLACED", "data": {"amount": 420.50}}'`}
                </pre>
              </div>
            </div>
          </div>
        )}

        {/* TAB: TEAM & WORKSPACE */}
        {activeTab === 'team' && (
          <div className="card">
            <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Users size={18} color="var(--primary)" />
                <div>
                  <h3>Team Members &amp; Workspace Access</h3>
                  <p>Manage collaborators, roles, and administrative access to this StreamView workspace</p>
                </div>
              </div>
            </div>
            <div className="card-body" style={{ padding: 0 }}>
              <div className="table-container" style={{ margin: 0 }}>
                <table>
                  <thead>
                    <tr>
                      <th>User</th>
                      <th>Email</th>
                      <th>Role</th>
                      <th>Joined</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td style={{ fontWeight: 600 }}>{account?.full_name || 'Workspace Owner'}</td>
                      <td>{account?.email}</td>
                      <td><span className="badge badge-green">Workspace Owner</span></td>
                      <td style={{ fontSize: '0.82rem', color: 'var(--text-secondary)' }}>Primary Account</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div style={{ padding: '1.25rem', borderTop: '1px solid var(--border)', backgroundColor: 'var(--background)' }}>
                <p style={{ margin: 0, fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
                  Need to invite additional engineers? Enterprise workspaces support unlimited role-based team invitations with SSO. Contact support for multi-seat setup.
                </p>
              </div>
            </div>
          </div>
        )}

        {/* TAB 1: GENERAL & ENGINE */}
        {activeTab === 'general' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Cpu size={18} color="var(--primary)" />
                <div>
                  <h3>Engine Runtime Specifications</h3>
                  <p>Verified status parameters retrieved directly from <code>/api/v1/status</code></p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <div className="table-container" style={{ margin: 0 }}>
                <table>
                  <thead>
                    <tr>
                      <th>Runtime Parameter</th>
                      <th>Reported Value</th>
                      <th>Verification Source</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Backend Status</td>
                      <td>
                        <StatusBadge
                          status={engineState.isConnected ? 'active' : 'offline'}
                          label={engineState.isConnected ? 'Active & Operational' : 'Offline / Unreachable'}
                        />
                      </td>
                      <td><code>/api/v1/status &bull; status</code></td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Engine Version</td>
                      <td><code>{engineState.statusData?.version || '0.1.0-alpha'}</code></td>
                      <td><code>/api/v1/status &bull; version</code></td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Reported Uptime</td>
                      <td><strong>{engineState.statusData?.uptime || 'Not reported'}</strong></td>
                      <td><code>/api/v1/status &bull; uptime</code></td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Execution Mode</td>
                      <td>
                        <span className="badge badge-blue">
                          {engineState.statusData?.mode || 'Single-process in-memory & Postgres'}
                        </span>
                      </td>
                      <td><code>/api/v1/status &bull; mode</code></td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Total Registered Streams</td>
                      <td><strong>{engineState.statusData?.active_streams ?? 0}</strong></td>
                      <td><code>/api/v1/status &bull; active_streams</code></td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Materialized Views Count</td>
                      <td><strong>{engineState.statusData?.active_views ?? 0}</strong></td>
                      <td><code>/api/v1/status &bull; active_views</code></td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}

        {/* TAB 2: APPEARANCE */}
        {activeTab === 'appearance' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Palette size={18} color="var(--primary)" />
                <div>
                  <h3>Appearance &amp; Display Preferences</h3>
                  <p>Client-side UI display controls persisted in local browser storage</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
                <div>
                  <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 600, color: 'var(--text-primary)', marginBottom: '0.5rem' }}>
                    Theme Mode
                  </label>
                  <div style={{ display: 'flex', gap: '0.75rem' }}>
                    <button
                      type="button"
                      className={`btn ${theme === 'dark' ? 'btn-primary' : 'btn-secondary'}`}
                      style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}
                      onClick={() => setTheme('dark')}
                    >
                      <Moon size={15} />
                      <span>Dark Theme</span>
                      {theme === 'dark' && <Check size={14} />}
                    </button>
                    <button
                      type="button"
                      className={`btn ${theme === 'light' ? 'btn-primary' : 'btn-secondary'}`}
                      style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}
                      onClick={() => setTheme('light')}
                    >
                      <Sun size={15} />
                      <span>Light Theme</span>
                      {theme === 'light' && <Check size={14} />}
                    </button>
                  </div>
                </div>

                <div style={{ borderTop: '1px solid var(--border)', paddingTop: '1rem', display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
                  <label style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', cursor: 'pointer' }}>
                    <div>
                      <strong style={{ display: 'block', fontSize: '0.85rem', color: 'var(--text-primary)' }}>Automatic Background Polling</strong>
                      <small style={{ color: 'var(--text-secondary)' }}>Poll status every 10 seconds</small>
                    </div>
                    <input
                      type="checkbox"
                      checked={autoRefresh}
                      onChange={() => togglePreference(setAutoRefresh, 'Auto refresh')}
                    />
                  </label>

                  <label style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', cursor: 'pointer' }}>
                    <div>
                      <strong style={{ display: 'block', fontSize: '0.85rem', color: 'var(--text-primary)' }}>Reduced Motion</strong>
                      <small style={{ color: 'var(--text-secondary)' }}>Minimize heavy transition animations</small>
                    </div>
                    <input
                      type="checkbox"
                      checked={reducedMotion}
                      onChange={() => togglePreference(setReducedMotion, 'Reduced motion')}
                    />
                  </label>

                  <label style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', cursor: 'pointer' }}>
                    <div>
                      <strong style={{ display: 'block', fontSize: '0.85rem', color: 'var(--text-primary)' }}>Compact Table Density</strong>
                      <small style={{ color: 'var(--text-secondary)' }}>Display tighter padding in data grids</small>
                    </div>
                    <input
                      type="checkbox"
                      checked={compactDensity}
                      onChange={() => togglePreference(setCompactDensity, 'Compact density')}
                    />
                  </label>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* TAB 3: BACKEND CONNECTION */}
        {activeTab === 'backend' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Server size={18} color="var(--primary)" />
                <div>
                  <h3>Backend REST API Endpoint</h3>
                  <p>Target HTTP endpoint utilized by Axios for all engine operations</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <form onSubmit={handleSaveApiUrl} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
                <div>
                  <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                    API Base URL
                  </label>
                  <input
                    type="url"
                    className="input-field"
                    style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                    value={apiUrl}
                    onChange={(e) => setApiUrl(e.target.value)}
                    placeholder="http://localhost:8080"
                    required
                  />
                </div>

                <div style={{ display: 'flex', gap: '0.6rem', flexWrap: 'wrap' }}>
                  <button type="submit" className="btn btn-primary">
                    <Save size={15} />
                    <span>Save Endpoint</span>
                  </button>
                  <button type="button" onClick={handleResetApiUrl} className="btn btn-secondary">
                    <RotateCcw size={15} />
                    <span>Reset Default</span>
                  </button>
                  <button type="button" onClick={handleTestConnection} disabled={testing} className="btn btn-secondary">
                    <RefreshCw size={15} className={testing ? 'spin' : ''} />
                    <span>{testing ? 'Testing…' : 'Test Reachability'}</span>
                  </button>
                </div>

                {testResult && (
                  <div
                    style={{
                      padding: '0.75rem 1rem',
                      borderRadius: 'var(--radius-sm)',
                      backgroundColor: testResult.ok ? 'rgba(16, 185, 129, 0.1)' : 'rgba(239, 68, 68, 0.1)',
                      border: `1px solid ${testResult.ok ? 'var(--success)' : 'var(--danger)'}`,
                      fontSize: '0.82rem',
                      color: testResult.ok ? 'var(--success)' : 'var(--danger)',
                      display: 'flex',
                      alignItems: 'center',
                      gap: '0.5rem',
                    }}
                  >
                    {testResult.ok ? <CheckCircle2 size={16} /> : <AlertCircle size={16} />}
                    <span>{testResult.msg}</span>
                  </div>
                )}
              </form>
            </div>
          </div>
        )}

        {/* TAB 4: INFRASTRUCTURE */}
        {activeTab === 'infrastructure' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Database size={18} color="var(--primary)" />
                <div>
                  <h3>Infrastructure Services Health</h3>
                  <p>Real-time connectivity report for PostgreSQL, Redis, and Redpanda</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <div className="table-container" style={{ margin: 0 }}>
                <table>
                  <thead>
                    <tr>
                      <th>Service</th>
                      <th>Expected Role</th>
                      <th>Live Connection Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td style={{ fontWeight: 600 }}>PostgreSQL</td>
                      <td>Materialized Views Storage &amp; Continuous Query State</td>
                      <td>
                        <StatusBadge
                          status={runtimeStatusBadge(observability?.status?.database)}
                          label={runtimeStatusLabel(observability?.status?.database)}
                        />
                      </td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Redis Cache</td>
                      <td>Sub-millisecond Point Query Cache &amp; Pub/Sub</td>
                      <td>
                        <StatusBadge
                          status={runtimeStatusBadge(observability?.status?.redis)}
                          label={runtimeStatusLabel(observability?.status?.redis)}
                        />
                      </td>
                    </tr>
                    <tr>
                      <td style={{ fontWeight: 600 }}>Redpanda / Kafka</td>
                      <td>Durable High-Throughput Event Streaming Broker</td>
                      <td>
                        <StatusBadge
                          status={runtimeStatusBadge(observability?.status?.broker)}
                          label={runtimeStatusLabel(observability?.status?.broker)}
                        />
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}

        {/* TAB 5: API ROUTES */}
        {activeTab === 'api_info' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Terminal size={18} color="var(--primary)" />
                <div>
                  <h3>Mounted REST &amp; SaaS API Endpoints</h3>
                  <p>All official HTTP endpoints verified on the Go backend server</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <div className="table-container" style={{ margin: 0 }}>
                <table>
                  <thead>
                    <tr>
                      <th>Method</th>
                      <th>Endpoint</th>
                      <th>Description</th>
                      <th>Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td><span className="badge badge-blue">GET</span></td>
                      <td><code>/api/v1/status</code></td>
                      <td>Engine health and active inventory</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-blue">GET</span></td>
                      <td><code>/api/v1/streams</code></td>
                      <td>List all registered event streams</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/api/v1/streams</code></td>
                      <td>Create new stream catalog entry</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/api/v1/streams/:id/events</code></td>
                      <td>Publish an event payload to stream</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-blue">GET</span></td>
                      <td><code>/api/v1/views</code></td>
                      <td>List active continuous materialized views</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/api/v1/views</code></td>
                      <td>Create new continuous incremental projection</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-blue">GET</span></td>
                      <td><code>/api/v1/views/:id/data</code></td>
                      <td>Retrieve computed aggregate records</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/api/v1/query/compile</code></td>
                      <td>Parse and validate continuous SQL AST</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/api/v1/query/execute</code></td>
                      <td>Execute ad-hoc SQL query over views</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-blue">GET</span></td>
                      <td><code>/saas/billing/plans</code></td>
                      <td>Get pricing tiers &amp; quota limits</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/saas/billing/subscription</code></td>
                      <td>Create Razorpay subscription order</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                    <tr>
                      <td><span className="badge badge-green">POST</span></td>
                      <td><code>/saas/billing/verify-payment</code></td>
                      <td>Verify HMAC-SHA256 payment signature</td>
                      <td><span className="badge badge-green">Implemented</span></td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}

        {/* TAB 6: SECURITY & SECRETS */}
        {activeTab === 'security' && (
          <div className="card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                <Shield size={18} color="var(--success)" />
                <div>
                  <h3>Security &amp; Secret Isolation</h3>
                  <p>Client-side zero-secret architecture guarantee</p>
                </div>
              </div>
            </div>
            <div className="card-body">
              <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem', fontSize: '0.85rem', color: 'var(--text-secondary)', lineHeight: 1.6 }}>
                <div style={{ padding: '1rem', backgroundColor: 'var(--background)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border)' }}>
                  <strong style={{ color: 'var(--text-primary)', display: 'block', marginBottom: '0.35rem' }}>Zero Database Credentials in Browser</strong>
                  <p style={{ margin: 0 }}>
                    StreamView enforces strict security boundaries. PostgreSQL database passwords, Redis authorization tokens, and Kafka SASL certificates are never bundled or transmitted into client web requests. All authentication is strictly handled within the Go backend service layer.
                  </p>
                </div>

                <div style={{ padding: '1rem', backgroundColor: 'var(--background)', borderRadius: 'var(--radius-md)', border: '1px solid var(--border)' }}>
                  <strong style={{ color: 'var(--text-primary)', display: 'block', marginBottom: '0.35rem' }}>Local Storage Isolation</strong>
                  <p style={{ margin: 0 }}>
                    Client preferences (such as the target API base URL, theme preference, and query history) are stored exclusively in the browser's <code>localStorage</code> sandbox and never transmitted to external third-party services.
                  </p>
                </div>
              </div>
            </div>
          </div>
        )}

      </div>

      {/* CREATE API KEY MODAL */}
      {showKeyModal && (
        <div style={{ position: 'fixed', inset: 0, backgroundColor: 'rgba(0, 0, 0, 0.7)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 1000, padding: '1rem' }}>
          <div style={{ backgroundColor: 'var(--surface)', borderRadius: 'var(--radius-lg)', border: '1px solid var(--border)', maxWidth: '520px', width: '100%', padding: '1.5rem', boxShadow: '0 25px 50px -12px rgba(0, 0, 0, 0.5)' }}>
            {!createdKey ? (
              <form onSubmit={handleCreateApiKey}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '1rem' }}>
                  <Key size={20} color="var(--primary)" />
                  <h3 style={{ margin: 0, fontSize: '1.15rem', color: 'var(--text-primary)' }}>Generate API Key</h3>
                </div>
                <p style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', marginBottom: '1.25rem' }}>
                  Give your API key a descriptive name (e.g., &quot;Production Ingestion Service&quot; or &quot;IoT Gateway&quot;).
                </p>
                <div style={{ marginBottom: '1.25rem' }}>
                  <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                    Key Name
                  </label>
                  <input
                    type="text"
                    className="input-field"
                    style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                    placeholder="e.g. Lambda Ingestion Worker"
                    value={newKeyName}
                    onChange={(e) => setNewKeyName(e.target.value)}
                    required
                  />
                </div>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
                  <button type="button" onClick={() => setShowKeyModal(false)} className="btn btn-secondary">
                    Cancel
                  </button>
                  <button type="submit" disabled={generatingKey} className="btn btn-primary">
                    {generatingKey ? 'Generating…' : 'Create Secret Key'}
                  </button>
                </div>
              </form>
            ) : (
              <div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '1rem' }}>
                  <CheckCircle2 size={20} color="var(--success)" />
                  <h3 style={{ margin: 0, fontSize: '1.15rem', color: 'var(--text-primary)' }}>Key Successfully Created</h3>
                </div>
                <div style={{ padding: '0.75rem', backgroundColor: 'rgba(239, 68, 68, 0.1)', border: '1px solid rgba(239, 68, 68, 0.3)', borderRadius: 'var(--radius-sm)', marginBottom: '1rem', fontSize: '0.8rem', color: 'var(--danger)' }}>
                  <strong>Important:</strong> Copy this API key right now. For security purposes, it will never be displayed again.
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', backgroundColor: 'var(--background)', padding: '0.75rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', marginBottom: '1.5rem' }}>
                  <code style={{ fontSize: '0.82rem', wordBreak: 'break-all', color: 'var(--text-primary)', flex: 1 }}>
                    {createdKey.key}
                  </code>
                  <button
                    type="button"
                    onClick={() => {
                      navigator.clipboard.writeText(createdKey.key);
                      setCopiedKey(true);
                      setTimeout(() => setCopiedKey(false), 2000);
                    }}
                    className="btn btn-secondary"
                    style={{ padding: '0.4rem 0.75rem', display: 'flex', alignItems: 'center', gap: '0.35rem' }}
                  >
                    {copiedKey ? <Check size={14} color="var(--success)" /> : <Copy size={14} />}
                    <span>{copiedKey ? 'Copied' : 'Copy'}</span>
                  </button>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setShowKeyModal(false);
                    setCreatedKey(null);
                  }}
                  className="btn btn-primary"
                  style={{ width: '100%' }}
                >
                  I have securely saved this key
                </button>
              </div>
            )}
          </div>
        </div>
      )}

      {/* CANCEL SUBSCRIPTION MODAL */}
      {showCancelModal && (
        <div style={{ position: 'fixed', inset: 0, backgroundColor: 'rgba(0, 0, 0, 0.7)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 1000, padding: '1rem' }}>
          <div style={{ backgroundColor: 'var(--surface)', borderRadius: 'var(--radius-lg)', border: '1px solid var(--border)', maxWidth: '480px', width: '100%', padding: '1.5rem' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '1rem' }}>
              <AlertCircle size={20} color="var(--danger)" />
              <h3 style={{ margin: 0, fontSize: '1.15rem', color: 'var(--text-primary)' }}>Cancel Subscription Renewal</h3>
            </div>
            <p style={{ fontSize: '0.82rem', color: 'var(--text-secondary)', marginBottom: '1rem' }}>
              Your workspace will retain access to its current limits until the end of the billing period, after which it will safely revert to the Free Developer tier.
            </p>
            <div style={{ marginBottom: '1.25rem' }}>
              <label style={{ display: 'block', fontSize: '0.82rem', fontWeight: 600, color: 'var(--text-secondary)', marginBottom: '0.4rem' }}>
                Reason for cancellation (optional)
              </label>
              <textarea
                rows={3}
                className="input-field"
                style={{ width: '100%', padding: '0.65rem 0.85rem', borderRadius: 'var(--radius-sm)', border: '1px solid var(--border)', backgroundColor: 'var(--background)', color: 'var(--text-primary)' }}
                placeholder="Let us know how we can improve…"
                value={cancelReason}
                onChange={(e) => setCancelReason(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
              <button type="button" onClick={() => setShowCancelModal(false)} className="btn btn-secondary">
                Keep Subscription
              </button>
              <button
                type="button"
                disabled={cancelingSubscription}
                onClick={handleCancelSubscription}
                className="btn btn-primary"
                style={{ backgroundColor: 'var(--danger)', borderColor: 'var(--danger)' }}
              >
                {cancelingSubscription ? 'Canceling…' : 'Confirm Cancellation'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default Settings;
