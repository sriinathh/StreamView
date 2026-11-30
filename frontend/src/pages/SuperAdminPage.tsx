import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Activity, AlertTriangle, ArrowLeft, Building2, CheckCircle2, CreditCard, DollarSign, RefreshCw, Users, Zap } from 'lucide-react';
import { parseApiError, StreamViewAPI } from '../services/api';
import type { AdminStats, AdminWorkspaceItem, PaymentTransaction, SubscriptionPlan } from '../types/api';
import './landing.css';

export const SuperAdminPage: React.FC = () => {
  const [stats, setStats] = useState<AdminStats | null>(null);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceItem[]>([]);
  const [transactions, setTransactions] = useState<PaymentTransaction[]>([]);
  const [plans, setPlans] = useState<SubscriptionPlan[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [selectedWorkspace, setSelectedWorkspace] = useState<AdminWorkspaceItem | null>(null);
  const [newPlanId, setNewPlanId] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');

  const loadData = async () => {
    setLoading(true);
    setError('');
    try {
      const [s, w, t, p] = await Promise.all([
        StreamViewAPI.getAdminStats(),
        StreamViewAPI.listAdminWorkspaces(),
        StreamViewAPI.listAdminTransactions(),
        StreamViewAPI.getBillingPlans(),
      ]);
      setStats(s);
      setWorkspaces(w);
      setTransactions(t);
      setPlans(p);
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadData();
  }, []);

  const handleOverridePlan = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedWorkspace || !newPlanId) return;
    setBusy(true);
    setNotice('');
    try {
      await StreamViewAPI.setAdminWorkspacePlan(selectedWorkspace.id, newPlanId);
      setNotice(`Successfully updated plan for ${selectedWorkspace.name} to ${newPlanId}`);
      setSelectedWorkspace(null);
      await loadData();
    } catch (err) {
      setError(parseApiError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div style={{ minHeight: '100vh', background: '#F0EFFB', color: '#17162F' }}>
      {/* Top Bar */}
      <header style={{ background: '#191432', color: '#fff', padding: '16px 32px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', borderBottom: '2px solid #713CEB' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '14px' }}>
          <span style={{ display: 'grid', placeItems: 'center', width: '32px', height: '32px', background: '#713CEB', color: '#fff', borderRadius: '8px', fontWeight: 800 }}>S</span>
          <div>
            <strong style={{ fontSize: '16px', letterSpacing: '-0.02em' }}>StreamView Cloud — Platform Super Admin</strong>
            <span style={{ display: 'block', fontSize: '11px', color: '#9C83EE' }}>Restricted platform-owner administration portal</span>
          </div>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: '16px' }}>
          <button
            onClick={loadData}
            style={{ background: 'rgba(255,255,255,0.1)', border: 'none', color: '#fff', padding: '6px 14px', borderRadius: '6px', fontSize: '12px', display: 'flex', alignItems: 'center', gap: '6px', cursor: 'pointer' }}
          >
            <RefreshCw size={13} className={loading ? 'spin' : ''} /> {loading ? 'Loading…' : 'Refresh'}
          </button>
          <Link to="/app" style={{ color: '#fff', fontSize: '13px', display: 'flex', alignItems: 'center', gap: '6px', textDecoration: 'none' }}>
            <ArrowLeft size={14} /> Back to Dashboard
          </Link>
        </div>
      </header>

      <main style={{ padding: '32px 32px 80px', maxWidth: '1480px', margin: '0 auto' }}>
        {notice && (
          <div style={{ background: '#DCFCE7', color: '#15803D', padding: '12px 18px', borderRadius: '8px', marginBottom: '20px', fontWeight: 600, fontSize: '14px', display: 'flex', alignItems: 'center', gap: '8px' }}>
            <CheckCircle2 size={16} /> {notice}
          </div>
        )}
        {error && (
          <div style={{ background: '#FEE2E2', color: '#B91C1C', padding: '12px 18px', borderRadius: '8px', marginBottom: '20px', fontWeight: 600, fontSize: '14px', display: 'flex', alignItems: 'center', gap: '8px' }}>
            <AlertTriangle size={16} /> {error}
          </div>
        )}

        {/* Overview Metric Cards */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))', gap: '18px', marginBottom: '32px' }}>
          {[
            { label: 'Total Companies', value: stats?.total_workspaces ?? 0, icon: Building2, color: '#713CEB' },
            { label: 'Registered Users', value: stats?.active_users ?? 0, icon: Users, color: '#4669F5' },
            { label: 'Paid Subscriptions', value: stats?.active_subscriptions ?? 0, icon: CreditCard, color: '#16A34A' },
            { label: 'Free Developer Tiers', value: stats?.free_accounts ?? 0, icon: Zap, color: '#F59E0B' },
            { label: 'Monthly Recurring (MRR)', value: `₹${(stats?.mrr ?? 0).toLocaleString()}`, icon: DollarSign, color: '#10B981' },
            { label: 'Annual Run Rate (ARR)', value: `₹${(stats?.arr ?? 0).toLocaleString()}`, icon: Activity, color: '#8B5CF6' },
            { label: 'Failed Payments', value: stats?.failed_payments ?? 0, icon: AlertTriangle, color: '#E5484D' },
          ].map(({ label, value, icon: Icon, color }, idx) => (
            <div key={idx} style={{ background: '#FFFFFF', borderRadius: '12px', padding: '20px', border: '1px solid #E4E1F1', boxShadow: '0 2px 8px rgba(0,0,0,0.02)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '10px' }}>
                <span style={{ fontSize: '12px', color: '#77758F', fontWeight: 600 }}>{label}</span>
                <span style={{ background: `${color}15`, color, width: '30px', height: '30px', borderRadius: '6px', display: 'grid', placeItems: 'center' }}>
                  <Icon size={16} />
                </span>
              </div>
              <strong style={{ fontSize: '24px', fontWeight: 800, color: '#17162F' }}>{value}</strong>
            </div>
          ))}
        </div>

        {/* Customer Workspaces Management Table */}
        <section style={{ background: '#FFFFFF', borderRadius: '16px', padding: '28px', border: '1px solid #E4E1F1', marginBottom: '32px' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
            <div>
              <h2 style={{ fontSize: '18px', fontWeight: 800, margin: 0 }}>Registered Customer Workspaces</h2>
              <span style={{ fontSize: '12px', color: '#77758F' }}>Manage customer companies, plan subscriptions, and resource usage</span>
            </div>
            <span style={{ fontSize: '12px', color: '#713CEB', fontWeight: 700 }}>{workspaces.length} Companies Total</span>
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '13px' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #E4E1F1', color: '#17162F' }}>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Workspace / Company</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Owner Email</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Current Plan</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Status</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Streams</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Views</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Joined</th>
                  <th style={{ padding: '12px 14px', fontWeight: 700 }}>Action</th>
                </tr>
              </thead>
              <tbody>
                {workspaces.map((w) => (
                  <tr key={w.id} style={{ borderBottom: '1px solid #ECEAF5', color: '#55516C' }}>
                    <td style={{ padding: '12px 14px' }}>
                      <strong style={{ color: '#17162F', display: 'block' }}>{w.name}</strong>
                      <span style={{ fontSize: '11px', color: '#77758F' }}>{w.company_name || 'Individual'}</span>
                    </td>
                    <td style={{ padding: '12px 14px' }}>{w.owner_email || '—'}</td>
                    <td style={{ padding: '12px 14px' }}>
                      <span style={{ padding: '3px 8px', borderRadius: '12px', background: '#EEE7FF', color: '#713CEB', fontWeight: 700, fontSize: '11px' }}>
                        {w.plan_name}
                      </span>
                    </td>
                    <td style={{ padding: '12px 14px' }}>
                      <span style={{ padding: '3px 8px', borderRadius: '12px', background: w.status === 'active' ? '#DCFCE7' : '#FEE2E2', color: w.status === 'active' ? '#15803D' : '#B91C1C', fontWeight: 700, fontSize: '11px', textTransform: 'capitalize' }}>
                        {w.status}
                      </span>
                    </td>
                    <td style={{ padding: '12px 14px' }}>{w.streams_count}</td>
                    <td style={{ padding: '12px 14px' }}>{w.views_count}</td>
                    <td style={{ padding: '12px 14px', fontSize: '12px' }}>
                      {new Date(w.created_at).toLocaleDateString()}
                    </td>
                    <td style={{ padding: '12px 14px' }}>
                      <button
                        onClick={() => { setSelectedWorkspace(w); setNewPlanId(w.plan_id); }}
                        style={{ padding: '4px 10px', background: '#F0EFFB', border: '1px solid #E4E1F1', borderRadius: '6px', fontSize: '11px', fontWeight: 700, color: '#713CEB', cursor: 'pointer' }}
                      >
                        Override Plan
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        {/* Override Plan Modal */}
        {selectedWorkspace && (
          <div style={{ position: 'fixed', inset: 0, background: 'rgba(0,0,0,0.5)', display: 'grid', placeItems: 'center', zIndex: 100, padding: '20px' }}>
            <div style={{ background: '#fff', borderRadius: '14px', maxWidth: '440px', width: '100%', padding: '24px', boxShadow: '0 20px 40px rgba(0,0,0,0.2)' }}>
              <h3 style={{ margin: '0 0 8px', fontSize: '18px', fontWeight: 800 }}>Override Workspace Plan</h3>
              <p style={{ fontSize: '13px', color: '#77758F', margin: '0 0 16px' }}>
                Set plan manually for <strong>{selectedWorkspace.name}</strong>.
              </p>
              <form onSubmit={handleOverridePlan}>
                <label style={{ display: 'block', fontSize: '12px', fontWeight: 700, marginBottom: '6px' }}>Select Target Plan</label>
                <select
                  value={newPlanId}
                  onChange={(e) => setNewPlanId(e.target.value)}
                  style={{ width: '100%', padding: '10px', borderRadius: '8px', border: '1px solid #E4E1F1', fontSize: '13px', marginBottom: '20px' }}
                >
                  {plans.map((p) => (
                    <option key={p.id} value={p.id}>{p.name} (₹{p.price_monthly_inr}/mo)</option>
                  ))}
                </select>
                <div style={{ display: 'flex', gap: '10px' }}>
                  <button
                    type="button"
                    onClick={() => setSelectedWorkspace(null)}
                    style={{ flex: 1, padding: '10px', border: '1px solid #E4E1F1', background: '#fff', borderRadius: '8px', cursor: 'pointer' }}
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={busy}
                    style={{ flex: 1, padding: '10px', border: 'none', background: '#713CEB', color: '#fff', borderRadius: '8px', fontWeight: 700, cursor: 'pointer' }}
                  >
                    {busy ? 'Saving…' : 'Save Plan'}
                  </button>
                </div>
              </form>
            </div>
          </div>
        )}

        {/* Global Transactions Audit Log */}
        <section style={{ background: '#FFFFFF', borderRadius: '16px', padding: '28px', border: '1px solid #E4E1F1' }}>
          <h2 style={{ fontSize: '18px', fontWeight: 800, margin: '0 0 4px' }}>Platform Billing Transactions</h2>
          <p style={{ fontSize: '12px', color: '#77758F', margin: '0 0 20px' }}>Real-time transaction receipts and Razorpay payment signatures</p>
          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '12px' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #E4E1F1', color: '#17162F' }}>
                  <th style={{ padding: '10px 12px', fontWeight: 700 }}>Payment ID</th>
                  <th style={{ padding: '10px 12px', fontWeight: 700 }}>Order ID</th>
                  <th style={{ padding: '10px 12px', fontWeight: 700 }}>Amount</th>
                  <th style={{ padding: '10px 12px', fontWeight: 700 }}>Status</th>
                  <th style={{ padding: '10px 12px', fontWeight: 700 }}>Timestamp</th>
                </tr>
              </thead>
              <tbody>
                {transactions.length === 0 ? (
                  <tr><td colSpan={5} style={{ padding: '20px', textAlign: 'center', color: '#9E9BB3' }}>No transactions recorded yet</td></tr>
                ) : (
                  transactions.map((t) => (
                    <tr key={t.id} style={{ borderBottom: '1px solid #ECEAF5', color: '#55516C' }}>
                      <td style={{ padding: '10px 12px', fontFamily: 'monospace', fontWeight: 700 }}>{t.razorpay_payment_id || t.id.slice(0, 12)}</td>
                      <td style={{ padding: '10px 12px', fontFamily: 'monospace' }}>{t.razorpay_order_id || '—'}</td>
                      <td style={{ padding: '10px 12px', fontWeight: 700, color: '#16A34A' }}>₹{t.amount_inr.toLocaleString()}</td>
                      <td style={{ padding: '10px 12px' }}>
                        <span style={{ padding: '2px 8px', borderRadius: '10px', background: t.status === 'success' ? '#DCFCE7' : '#FEE2E2', color: t.status === 'success' ? '#15803D' : '#B91C1C', fontWeight: 700, textTransform: 'uppercase', fontSize: '10px' }}>
                          {t.status}
                        </span>
                      </td>
                      <td style={{ padding: '10px 12px' }}>{new Date(t.created_at).toLocaleString()}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </section>
      </main>
    </div>
  );
};
