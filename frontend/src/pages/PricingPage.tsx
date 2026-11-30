import React, { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, Check, CheckCircle2, HelpCircle, LoaderCircle, ShieldCheck, Sparkles, Zap } from 'lucide-react';
import confetti from 'canvas-confetti';
import { loadRazorpayScript, parseApiError, SAAS_ENABLED, StreamViewAPI } from '../services/api';
import { useAuth } from '../context/AuthContext';
import type { SubscriptionPlan, WorkspaceSubscription } from '../types/api';
import './landing.css';

export const PricingPage: React.FC = () => {
  const navigate = useNavigate();
  const { account, refreshAccount } = useAuth();
  const [plans, setPlans] = useState<SubscriptionPlan[]>([]);
  const [currentSub, setCurrentSub] = useState<WorkspaceSubscription | null>(null);
  const [cycle, setCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [actionBusy, setActionBusy] = useState<string | null>(null);
  const [statusMessage, setStatusMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  const [testModalOrder, setTestModalOrder] = useState<any | null>(null);

  useEffect(() => {
    let active = true;
    Promise.allSettled([
      StreamViewAPI.getBillingPlans(),
      account ? StreamViewAPI.getWorkspaceSubscription() : Promise.resolve(null),
    ]).then(([plansRes, subRes]) => {
      if (!active) return;
      if (plansRes.status === 'fulfilled' && plansRes.value.length > 0) {
        setPlans(plansRes.value);
      } else {
        // Fallback default plans if offline
        setPlans([
          {
            id: 'free',
            name: 'Free Developer',
            description: 'For testing, prototype development and local streaming exploration.',
            price_monthly_inr: 0,
            price_yearly_inr: 0,
            max_streams: 2,
            max_views: 3,
            max_events_per_sec: 1000,
            history_days: 7,
            features: ['Up to 2 active streams', 'Up to 3 materialized views', '1,000 events/sec throughput', 'Continuous SQL queries', 'Community support'],
            is_active: true,
          },
          {
            id: 'starter',
            name: 'Starter',
            description: 'For growing applications needing reliable real-time event analytics.',
            price_monthly_inr: 3999,
            price_yearly_inr: 39990,
            max_streams: 10,
            max_views: 20,
            max_events_per_sec: 25000,
            history_days: 30,
            features: ['Up to 10 active streams', 'Up to 20 materialized views', '25,000 events/sec throughput', 'Event Replay & Dead Letter Queue', 'Email & Webhook alerts', 'Standard business support'],
            is_active: true,
          },
          {
            id: 'pro',
            name: 'Professional',
            description: 'High throughput and advanced stream insights for scaling production systems.',
            price_monthly_inr: 9999,
            price_yearly_inr: 99990,
            max_streams: 50,
            max_views: 100,
            max_events_per_sec: 100000,
            history_days: 90,
            features: ['Up to 50 active streams', 'Up to 100 materialized views', '100,000 events/sec throughput', 'Query Profiler & Schema Registry', 'Multi-tenant isolation', 'Priority 24/7 support'],
            is_active: true,
          },
          {
            id: 'enterprise',
            name: 'Enterprise',
            description: 'Custom SLAs, unlimited scale, dedicated tenant cluster and compliance.',
            price_monthly_inr: 29999,
            price_yearly_inr: 299990,
            max_streams: -1,
            max_views: -1,
            max_events_per_sec: -1,
            history_days: 365,
            features: ['Unlimited streams & materialized views', 'Custom throughput & latencies', 'Dedicated cluster deployment', 'Audit logs & SAML SSO', 'Dedicated Solutions Architect'],
            is_active: true,
          },
        ]);
      }
      if (subRes.status === 'fulfilled' && subRes.value) {
        setCurrentSub(subRes.value);
      }
    });
    return () => {
      active = false;
    };
  }, [account]);

  const handleSelectPlan = async (plan: SubscriptionPlan) => {
    setStatusMessage(null);

    // If user is not logged in, redirect to login
    if (SAAS_ENABLED && !account) {
      navigate('/login', { state: { from: '/pricing', selectedPlan: plan.id, cycle } });
      return;
    }

    setActionBusy(plan.id);

    try {
      const order = await StreamViewAPI.createSubscriptionOrder(plan.id, cycle);

      // 1. Free plan: direct activation
      if (order.status === 'active' || plan.price_monthly_inr === 0) {
        confetti({ particleCount: 80, spread: 60, origin: { y: 0.6 } });
        setStatusMessage({ type: 'success', text: `Switched to ${plan.name} successfully!` });
        await refreshAccount();
        const updatedSub = await StreamViewAPI.getWorkspaceSubscription();
        setCurrentSub(updatedSub);
        setActionBusy(null);
        return;
      }

      // 2. Paid plan: open Razorpay Checkout
      const scriptLoaded = await loadRazorpayScript();
      const hasRazorpay = scriptLoaded && typeof (window as any).Razorpay !== 'undefined';

      if (hasRazorpay && order.key_id) {
        const options = {
          key: order.key_id,
          amount: order.amount_paise,
          currency: 'INR',
          name: 'StreamView Cloud',
          description: `${plan.name} (${cycle})`,
          order_id: order.order_id,
          prefill: {
            name: account?.full_name || account?.workspace_name || '',
            email: account?.email || '',
          },
          theme: {
            color: '#713CEB',
          },
          handler: async (response: any) => {
            try {
              setActionBusy(plan.id);
              await StreamViewAPI.verifyPayment({
                payment_id: response.razorpay_payment_id,
                order_id: response.razorpay_order_id || order.order_id,
                signature: response.razorpay_signature || 'simulated_sig',
                plan_id: plan.id,
                cycle,
              });
              confetti({ particleCount: 100, spread: 70, origin: { y: 0.6 } });
              setStatusMessage({ type: 'success', text: `Congratulations! Your ${plan.name} plan is now active.` });
              await refreshAccount();
              const updatedSub = await StreamViewAPI.getWorkspaceSubscription();
              setCurrentSub(updatedSub);
              setTimeout(() => navigate('/app'), 1200);
            } catch (err) {
              setStatusMessage({ type: 'error', text: parseApiError(err) });
            } finally {
              setActionBusy(null);
            }
          },
          modal: {
            ondismiss: () => {
              setActionBusy(null);
            },
          },
        };
        const rzp = new (window as any).Razorpay(options);
        rzp.open();
      } else {
        // Fallback for development/testing when keys or Razorpay script are simulated
        setTestModalOrder(order);
      }
    } catch (err) {
      setStatusMessage({ type: 'error', text: parseApiError(err) });
      setActionBusy(null);
    }
  };

  const simulateTestPayment = async () => {
    if (!testModalOrder) return;
    setActionBusy(testModalOrder.plan_id);
    try {
      await StreamViewAPI.verifyPayment({
        payment_id: `pay_test_${Math.random().toString(36).substring(2, 10)}`,
        order_id: testModalOrder.order_id,
        signature: 'simulated_verified_signature',
        plan_id: testModalOrder.plan_id,
        cycle: testModalOrder.cycle,
      });
      confetti({ particleCount: 100, spread: 70, origin: { y: 0.6 } });
      setStatusMessage({ type: 'success', text: `Test Authorization verified! ${testModalOrder.plan_name} is active.` });
      setTestModalOrder(null);
      await refreshAccount();
      const updatedSub = await StreamViewAPI.getWorkspaceSubscription();
      setCurrentSub(updatedSub);
      setTimeout(() => navigate('/app'), 1200);
    } catch (err) {
      setStatusMessage({ type: 'error', text: parseApiError(err) });
    } finally {
      setActionBusy(null);
    }
  };

  return (
    <div className="landing-page" style={{ minHeight: '100vh', background: '#F0EFFB' }}>
      {/* Navigation Header */}
      <header className="landing-nav">
        <Link to="/" className="landing-brand">
          <span className="landing-brand-mark">
            <img src="/favicon.svg" alt="StreamView Logo" />
          </span>
          <span className="landing-brand-title">
            StreamView<span className="brand-cloud">Cloud</span>
          </span>
        </Link>
        <div style={{ display: 'flex', alignItems: 'center', gap: '20px' }}>
          <Link to="/" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Home</Link>
          <Link to="/integrations" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Integrations</Link>
          <Link to="/security" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Security</Link>
          <Link to="/docs" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Docs</Link>
          {account ? (
            <Link to="/app" className="landing-button landing-button-small">
              Go to Dashboard <ArrowRight size={14} />
            </Link>
          ) : (
            <Link to="/login" className="landing-button landing-button-small">
              Sign In <ArrowRight size={14} />
            </Link>
          )}
        </div>
      </header>

      <main style={{ padding: '60px clamp(20px, 8vw, 120px) 100px', maxWidth: '1440px', margin: '0 auto' }}>
        {/* Eyebrow & Headline */}
        <div style={{ textAlign: 'center', maxWidth: '750px', margin: '0 auto 40px' }}>
          <div className="hero-kicker" style={{ justifyContent: 'center' }}>
            <Sparkles size={14} /> SIMPLE, PREDICTABLE CLOUD PRICING
          </div>
          <h1 style={{ fontSize: 'clamp(36px, 5vw, 54px)', fontWeight: 800, color: '#17162F', letterSpacing: '-0.04em', margin: '12px 0' }}>
            Choose the plan that powers your <span style={{ color: '#713CEB' }}>live event streams</span>
          </h1>
          <p style={{ color: '#77758F', fontSize: '15px', lineHeight: 1.7 }}>
            All plans include continuous SQL materialized views, sub-millisecond query caching, and seamless database connectivity.
          </p>

          {/* Monthly / Yearly Switch */}
          <div style={{ display: 'inline-flex', alignItems: 'center', background: '#FFFFFF', padding: '5px', borderRadius: '30px', border: '1px solid #E4E1F1', marginTop: '25px', boxShadow: '0 2px 8px rgba(0,0,0,0.03)' }}>
            <button
              onClick={() => setCycle('monthly')}
              style={{
                border: 'none',
                background: cycle === 'monthly' ? '#713CEB' : 'transparent',
                color: cycle === 'monthly' ? '#FFFFFF' : '#77758F',
                padding: '8px 20px',
                borderRadius: '25px',
                fontWeight: 700,
                fontSize: '13px',
                cursor: 'pointer',
                transition: 'all 0.2s',
              }}
            >
              Monthly Billing
            </button>
            <button
              onClick={() => setCycle('yearly')}
              style={{
                border: 'none',
                background: cycle === 'yearly' ? '#713CEB' : 'transparent',
                color: cycle === 'yearly' ? '#FFFFFF' : '#77758F',
                padding: '8px 20px',
                borderRadius: '25px',
                fontWeight: 700,
                fontSize: '13px',
                cursor: 'pointer',
                transition: 'all 0.2s',
                display: 'flex',
                alignItems: 'center',
                gap: '6px',
              }}
            >
              Annual Billing
              <span style={{ background: cycle === 'yearly' ? '#FFFFFF' : '#DCFCE7', color: cycle === 'yearly' ? '#713CEB' : '#15803D', fontSize: '10px', padding: '2px 7px', borderRadius: '10px', fontWeight: 800 }}>
                SAVE 17%
              </span>
            </button>
          </div>
        </div>

        {statusMessage && (
          <div
            style={{
              maxWidth: '800px',
              margin: '0 auto 30px',
              padding: '14px 20px',
              borderRadius: '10px',
              background: statusMessage.type === 'success' ? '#DCFCE7' : '#FEE2E2',
              color: statusMessage.type === 'success' ? '#15803D' : '#B91C1C',
              border: `1px solid ${statusMessage.type === 'success' ? '#BBF7D0' : '#FECACA'}`,
              display: 'flex',
              alignItems: 'center',
              gap: '10px',
              fontWeight: 600,
              fontSize: '14px',
            }}
          >
            {statusMessage.type === 'success' && <CheckCircle2 size={18} />}
            {statusMessage.text}
          </div>
        )}

        {/* Pricing Cards Grid */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '24px', alignItems: 'stretch' }}>
          {plans.map((plan) => {
            const isCurrent = currentSub?.plan_id === plan.id;
            const isFeatured = plan.id === 'pro';
            const price = cycle === 'yearly' ? plan.price_yearly_inr : plan.price_monthly_inr;

            return (
              <div
                key={plan.id}
                style={{
                  background: '#FFFFFF',
                  borderRadius: '16px',
                  border: isFeatured ? '2px solid #713CEB' : '1px solid #E4E1F1',
                  padding: '32px 28px',
                  position: 'relative',
                  display: 'flex',
                  flexDirection: 'column',
                  boxShadow: isFeatured ? '0 12px 35px rgba(113, 60, 235, 0.15)' : '0 4px 15px rgba(0,0,0,0.02)',
                  transform: isFeatured ? 'scale(1.02)' : 'none',
                  transition: 'transform 0.2s',
                }}
              >
                {isFeatured && (
                  <div
                    style={{
                      position: 'absolute',
                      top: '-12px',
                      right: '24px',
                      background: 'linear-gradient(135deg, #713CEB, #5122CD)',
                      color: '#FFFFFF',
                      fontSize: '11px',
                      fontWeight: 800,
                      padding: '4px 12px',
                      borderRadius: '20px',
                      letterSpacing: '0.06em',
                    }}
                  >
                    MOST POPULAR
                  </div>
                )}

                <div style={{ marginBottom: '18px' }}>
                  <h3 style={{ fontSize: '20px', fontWeight: 800, color: '#17162F', margin: 0 }}>{plan.name}</h3>
                  <p style={{ fontSize: '13px', color: '#77758F', margin: '6px 0 0', lineHeight: 1.5, minHeight: '40px' }}>
                    {plan.description}
                  </p>
                </div>

                <div style={{ margin: '14px 0 24px', borderBottom: '1px solid #ECEAF5', paddingBottom: '20px' }}>
                  <div style={{ display: 'flex', alignItems: 'baseline', gap: '4px' }}>
                    <span style={{ fontSize: '38px', fontWeight: 900, color: '#17162F', letterSpacing: '-0.03em' }}>
                      {price === 0 ? 'Free' : `₹${price.toLocaleString()}`}
                    </span>
                    {price > 0 && (
                      <span style={{ color: '#77758F', fontSize: '14px', fontWeight: 600 }}>
                        /{cycle === 'yearly' ? 'year' : 'month'}
                      </span>
                    )}
                  </div>
                  {price > 0 && cycle === 'yearly' && (
                    <span style={{ fontSize: '11px', color: '#16A34A', fontWeight: 700 }}>
                      Equivalent to ₹{Math.round(price / 12).toLocaleString()}/month
                    </span>
                  )}
                </div>

                {/* Limits summary */}
                <div style={{ background: '#F7F6FD', padding: '12px 14px', borderRadius: '8px', marginBottom: '20px', fontSize: '12px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', margin: '4px 0', color: '#55516C' }}>
                    <span>Active Streams:</span>
                    <strong style={{ color: '#17162F' }}>{plan.max_streams < 0 ? 'Unlimited' : plan.max_streams}</strong>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', margin: '4px 0', color: '#55516C' }}>
                    <span>Materialized Views:</span>
                    <strong style={{ color: '#17162F' }}>{plan.max_views < 0 ? 'Unlimited' : plan.max_views}</strong>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', margin: '4px 0', color: '#55516C' }}>
                    <span>Throughput Limit:</span>
                    <strong style={{ color: '#17162F' }}>{plan.max_events_per_sec < 0 ? 'Custom SLA' : `${plan.max_events_per_sec.toLocaleString()} eps`}</strong>
                  </div>
                </div>

                {/* Features list */}
                <ul style={{ listStyle: 'none', padding: 0, margin: '0 0 28px', flex: 1 }}>
                  {plan.features.map((feat, i) => (
                    <li key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: '10px', fontSize: '13px', color: '#55516C', margin: '10px 0' }}>
                      <Check size={16} color="#16A34A" style={{ flexShrink: 0, marginTop: '2px' }} />
                      <span>{feat}</span>
                    </li>
                  ))}
                </ul>

                {/* Action button */}
                <button
                  onClick={() => handleSelectPlan(plan)}
                  disabled={actionBusy === plan.id || isCurrent}
                  style={{
                    width: '100%',
                    padding: '12px',
                    borderRadius: '8px',
                    fontWeight: 700,
                    fontSize: '13px',
                    cursor: isCurrent ? 'default' : 'pointer',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: '8px',
                    border: 'none',
                    background: isCurrent
                      ? '#E4E1F1'
                      : isFeatured
                      ? 'linear-gradient(135deg, #713CEB 0%, #5122CD 100%)'
                      : '#191432',
                    color: isCurrent ? '#77758F' : '#FFFFFF',
                    boxShadow: isFeatured && !isCurrent ? '0 4px 14px rgba(113, 60, 235, 0.35)' : 'none',
                    transition: 'all 0.2s',
                  }}
                >
                  {actionBusy === plan.id ? (
                    <>
                      <LoaderCircle size={16} className="auth-spinner" /> Processing…
                    </>
                  ) : isCurrent ? (
                    'Current Plan'
                  ) : (
                    <>
                      {plan.price_monthly_inr === 0 ? 'Choose Free Developer' : `Upgrade to ${plan.name}`} <ArrowRight size={14} />
                    </>
                  )}
                </button>
              </div>
            );
          })}
        </div>

        {/* Development simulated payment modal */}
        {testModalOrder && (
          <div style={{ position: 'fixed', inset: 0, background: 'rgba(0,0,0,0.6)', display: 'grid', placeItems: 'center', zIndex: 100, padding: '20px' }}>
            <div style={{ background: '#fff', borderRadius: '14px', maxWidth: '480px', width: '100%', padding: '28px', boxShadow: '0 20px 40px rgba(0,0,0,0.3)' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '10px', color: '#713CEB', marginBottom: '12px' }}>
                <Zap size={24} />
                <h3 style={{ margin: 0, fontSize: '18px', fontWeight: 800 }}>Razorpay Test Mode Checkout</h3>
              </div>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: '0 0 20px' }}>
                You are subscribing to <strong>{testModalOrder.plan_name}</strong> for <strong>₹{testModalOrder.amount_inr}</strong> ({testModalOrder.cycle}). Since test mode is active, you can authorize payment simulation immediately.
              </p>
              <div style={{ background: '#F7F6FD', padding: '14px', borderRadius: '8px', fontSize: '12px', fontFamily: 'monospace', color: '#55516C', marginBottom: '24px' }}>
                <div>Order ID: {testModalOrder.order_id}</div>
                <div>Amount: ₹{testModalOrder.amount_inr}</div>
                <div>Currency: {testModalOrder.currency}</div>
              </div>
              <div style={{ display: 'flex', gap: '12px' }}>
                <button
                  onClick={() => setTestModalOrder(null)}
                  style={{ flex: 1, padding: '10px', border: '1px solid #E4E1F1', background: '#fff', borderRadius: '8px', fontWeight: 600, cursor: 'pointer' }}
                >
                  Cancel
                </button>
                <button
                  onClick={simulateTestPayment}
                  style={{ flex: 1, padding: '10px', border: 'none', background: '#713CEB', color: '#fff', borderRadius: '8px', fontWeight: 700, cursor: 'pointer' }}
                >
                  Authorize Payment
                </button>
              </div>
            </div>
          </div>
        )}

        {/* Feature Comparison Matrix */}
        <section style={{ marginTop: '80px', background: '#FFFFFF', borderRadius: '16px', padding: '40px 32px', border: '1px solid #E4E1F1' }}>
          <h2 style={{ fontSize: '26px', fontWeight: 800, color: '#17162F', marginBottom: '8px', textAlign: 'center' }}>
            Detailed Plan Comparison
          </h2>
          <p style={{ textAlign: 'center', color: '#77758F', fontSize: '14px', marginBottom: '32px' }}>
            Compare specifications, feature limits, and cloud architecture across tiers.
          </p>

          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '13px' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #E4E1F1', color: '#17162F' }}>
                  <th style={{ padding: '12px 16px', fontWeight: 800 }}>Capability</th>
                  <th style={{ padding: '12px 16px', fontWeight: 800 }}>Free Developer</th>
                  <th style={{ padding: '12px 16px', fontWeight: 800 }}>Starter</th>
                  <th style={{ padding: '12px 16px', fontWeight: 800, color: '#713CEB' }}>Professional</th>
                  <th style={{ padding: '12px 16px', fontWeight: 800 }}>Enterprise</th>
                </tr>
              </thead>
              <tbody>
                {[
                  ['Active Event Streams', '2 streams', '10 streams', '50 streams', 'Unlimited'],
                  ['Materialized Views', '3 views', '20 views', '100 views', 'Unlimited'],
                  ['Throughput Limit', '1,000 eps', '25,000 eps', '100,000 eps', 'Custom SLA (500k+ eps)'],
                  ['Continuous SQL Engine', '✓', '✓', '✓', '✓'],
                  ['Sub-Millisecond Query Cache', '✓', '✓', '✓', '✓'],
                  ['Event Replay & Dead Letter Queue', '—', '✓', '✓', '✓'],
                  ['Schema Registry & Validation', '—', '✓', '✓', '✓'],
                  ['Visual Pipeline Builder', '✓', '✓', '✓', '✓'],
                  ['Query Profiler & Plan Cache', '—', '—', '✓', '✓'],
                  ['Custom Event Retention', '7 days', '30 days', '90 days', '365 days / Custom'],
                  ['Database Connectors', 'PostgreSQL, Redis', 'PostgreSQL, Redis, Redpanda', 'All supported + gRPC', 'Dedicated custom sinks'],
                  ['Support SLA', 'Community Discord', 'Email (24-48h)', 'Priority 24/7 (4h SLA)', 'Dedicated architect (1h SLA)'],
                ].map(([cap, free, starter, pro, ent], idx) => (
                  <tr key={idx} style={{ borderBottom: '1px solid #ECEAF5', color: '#55516C' }}>
                    <td style={{ padding: '12px 16px', fontWeight: 600, color: '#17162F' }}>{cap}</td>
                    <td style={{ padding: '12px 16px' }}>{free}</td>
                    <td style={{ padding: '12px 16px' }}>{starter}</td>
                    <td style={{ padding: '12px 16px', fontWeight: 700, color: '#713CEB', background: 'rgba(113, 60, 235, 0.02)' }}>{pro}</td>
                    <td style={{ padding: '12px 16px' }}>{ent}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        {/* Security & Guarantees Strip */}
        <section style={{ marginTop: '50px', display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: '20px' }}>
          <div style={{ background: '#fff', borderRadius: '12px', padding: '22px', border: '1px solid #E4E1F1', display: 'flex', gap: '14px' }}>
            <ShieldCheck size={26} color="#713CEB" style={{ flexShrink: 0 }} />
            <div>
              <strong style={{ display: 'block', fontSize: '14px', color: '#17162F', marginBottom: '4px' }}>Tenant Isolation Guaranteed</strong>
              <p style={{ margin: 0, fontSize: '12px', color: '#77758F', lineHeight: 1.5 }}>
                Every customer's streams, views, and aggregate states are isolated with workspace-scoped permissions.
              </p>
            </div>
          </div>
          <div style={{ background: '#fff', borderRadius: '12px', padding: '22px', border: '1px solid #E4E1F1', display: 'flex', gap: '14px' }}>
            <HelpCircle size={26} color="#713CEB" style={{ flexShrink: 0 }} />
            <div>
              <strong style={{ display: 'block', fontSize: '14px', color: '#17162F', marginBottom: '4px' }}>Transparent Billing & Cancellation</strong>
              <p style={{ margin: 0, fontSize: '12px', color: '#77758F', lineHeight: 1.5 }}>
                Cancel anytime with one click. Your workspace stays active through the remainder of your billing cycle.
              </p>
            </div>
          </div>
        </section>
      </main>
    </div>
  );
};
