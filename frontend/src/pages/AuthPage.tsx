import React, { type FormEvent, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle2,
  Eye,
  EyeOff,
  Layers,
  LoaderCircle,
  LockKeyhole,
  Mail,
  ShieldCheck,
  Sparkles,
  Zap,
} from 'lucide-react';
import { parseApiError, SAAS_ENABLED, StreamViewAPI } from '../services/api';
import { useAuth } from '../context/AuthContext';
import './auth.css';

type AuthMode = 'login' | 'register' | 'verify' | 'forgot' | 'reset';

interface AuthPageProps {
  mode: AuthMode;
}

interface AuthPlanItem {
  id: string;
  name: string;
  priceMonthly: number;
  priceYearly: number;
  streams: string;
  views: string;
  throughput: string;
  popular?: boolean;
}

const authPlans: AuthPlanItem[] = [
  {
    id: 'free',
    name: 'Free Developer',
    priceMonthly: 0,
    priceYearly: 0,
    streams: '2 Streams',
    views: '3 Views',
    throughput: '1k eps',
  },
  {
    id: 'starter',
    name: 'Starter',
    priceMonthly: 3999,
    priceYearly: 31990,
    streams: '10 Streams',
    views: '20 Views',
    throughput: '25k eps',
  },
  {
    id: 'pro',
    name: 'Professional',
    priceMonthly: 9999,
    priceYearly: 79990,
    streams: '50 Streams',
    views: '100 Views',
    throughput: '100k eps',
    popular: true,
  },
  {
    id: 'enterprise',
    name: 'Enterprise',
    priceMonthly: 29999,
    priceYearly: 239990,
    streams: 'Unlimited',
    views: 'Unlimited',
    throughput: 'Custom SLAs',
  },
];

export const AuthPage: React.FC<AuthPageProps> = ({ mode }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const { login } = useAuth();

  // Plan Selection State for Registration & Login Context
  const initialPlan = searchParams.get('plan') || location.state?.selectedPlan || 'free';
  const initialCycle = ((searchParams.get('cycle') || location.state?.cycle || 'monthly') === 'yearly' ? 'yearly' : 'monthly') as 'monthly' | 'yearly';
  const [selectedPlanId, setSelectedPlanId] = useState<string>(initialPlan);
  const [billingCycle, setBillingCycle] = useState<'monthly' | 'yearly'>(initialCycle);

  const [fullName, setFullName] = useState('');
  const [companyName, setCompanyName] = useState('');
  const [email, setEmail] = useState(String(location.state?.email ?? searchParams.get('email') ?? ''));
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [code, setCode] = useState('');
  const [resetToken, setResetToken] = useState(searchParams.get('token') ?? '');
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const selectedPlan = authPlans.find((p) => p.id === selectedPlanId) || authPlans[0];
  const selectedPrice = billingCycle === 'yearly' ? selectedPlan.priceYearly : selectedPlan.priceMonthly;

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError('');
    setNotice('');

    if (mode === 'register') {
      if (password !== confirmPassword) {
        setError('Passwords do not match. Please re-enter your password.');
        return;
      }
      if (password.length < 12) {
        setError('Password must be at least 12 characters long.');
        return;
      }
    }

    setBusy(true);
    try {
      if (mode === 'login') {
        await login(email, password);
        const requestedFrom = location.state?.from;

        // If user logged in while selecting a paid plan, direct to pricing checkout
        if (selectedPlanId && selectedPlanId !== 'free') {
          navigate('/pricing', { state: { selectedPlan: selectedPlanId, cycle: billingCycle } });
          return;
        }

        const from = typeof requestedFrom === 'string' && requestedFrom.startsWith('/') && !requestedFrom.startsWith('//')
          ? requestedFrom
          : '/app';
        navigate(from, { replace: true });
      } else if (mode === 'register') {
        const result = await StreamViewAPI.registerAccount({
          full_name: fullName,
          company_name: companyName,
          workspace_name: companyName || `${fullName}'s Workspace`,
          email,
          password,
          confirm_password: confirmPassword,
        });
        const message = result.development_otp
          ? `${result.message} (Development OTP: ${result.development_otp})`
          : result.message;
        navigate('/verify-email', {
          state: {
            email,
            selectedPlan: selectedPlanId,
            cycle: billingCycle,
            developmentMessage: message,
          },
        });
      } else if (mode === 'verify') {
        await StreamViewAPI.verifyEmail(email, code);
        setNotice('Your email is verified successfully! You can now sign in to your workspace.');
      } else if (mode === 'forgot') {
        const result = await StreamViewAPI.requestPasswordReset(email);
        const devToken = result.development_reset_token
          ? ` (Development Token: ${result.development_reset_token})`
          : '';
        setNotice(`${result.message}${devToken}`);
      } else {
        await StreamViewAPI.resetPassword(resetToken, password);
        setNotice('Your password has been updated securely. You can now sign in with your new password.');
      }
    } catch (requestError) {
      setError(parseApiError(requestError));
    } finally {
      setBusy(false);
    }
  };

  const resendCode = async () => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const result = await StreamViewAPI.resendVerification(email);
      const devOtp = result.development_otp ? ` (Development OTP: ${result.development_otp})` : '';
      setNotice(`${result.message}${devOtp}`);
    } catch (requestError) {
      setError(parseApiError(requestError));
    } finally {
      setBusy(false);
    }
  };

  const titles: Record<AuthMode, { title: string; subtitle: string; action: string }> = {
    login: {
      title: 'Welcome back to StreamView',
      subtitle: 'Sign in to access your continuous SQL views and streaming pipelines.',
      action: 'Sign In to Workspace',
    },
    register: {
      title: 'Start Building with StreamView',
      subtitle: 'Select your subscription plan and create your real-time company workspace.',
      action: selectedPlan.id === 'free'
        ? 'Create Free Account & Launch Dashboard'
        : `Register Workspace & Continue to ${selectedPlan.name}`,
    },
    verify: {
      title: 'Verify your business email',
      subtitle: 'Enter the 6-digit confirmation code sent to your email inbox.',
      action: 'Verify & Activate Account',
    },
    forgot: {
      title: 'Reset your password',
      subtitle: 'Enter your work email address and we will send you secure instructions.',
      action: 'Send Reset Link',
    },
    reset: {
      title: 'Choose a new password',
      subtitle: 'Enter your secure token and pick a password with at least 12 characters.',
      action: 'Update Password & Sign In',
    },
  };

  if (!SAAS_ENABLED) {
    return (
      <main className="auth-page">
        <Link to="/" className="landing-brand" style={{ marginBottom: '28px' }}>
          <span className="landing-brand-mark">
            <img src="/favicon.svg" alt="StreamView Logo" />
          </span>
          <span className="landing-brand-title">
            StreamView<span className="brand-cloud">Cloud</span>
          </span>
        </Link>
        <section className="auth-panel auth-disabled">
          <div className="auth-icon"><ShieldCheck size={24} /></div>
          <h1>Cloud Authentication Mode</h1>
          <p>
            StreamView is operating in self-hosted developer mode. To enable multi-tenant company accounts, user authentication, and Razorpay billing, set <code>SAAS_ENABLED=true</code> in your backend and frontend configuration.
          </p>
          <Link className="auth-submit auth-disabled-link" to="/app">
            Open Dashboard Directly <ArrowRight size={17} />
          </Link>
        </section>
        <Link to="/" className="auth-back-link"><ArrowLeft size={15} /> Back to StreamView Home</Link>
      </main>
    );
  }

  const content = titles[mode];

  return (
    <main className="auth-page">
      {/* Brand Logo Header */}
      <Link to="/" className="landing-brand" style={{ marginBottom: '24px' }}>
        <span className="landing-brand-mark">
          <img src="/favicon.svg" alt="StreamView Logo" />
        </span>
        <span className="landing-brand-title">
          StreamView<span className="brand-cloud">Cloud</span>
        </span>
      </Link>

      <section className={`auth-panel ${mode === 'register' ? 'auth-panel-wide' : ''}`}>
        {/* Navigation Switcher: Sign In vs Register With Plan */}
        {(mode === 'login' || mode === 'register') && (
          <div className="auth-tab-nav">
            <button
              type="button"
              className={`auth-tab-btn ${mode === 'login' ? 'active' : ''}`}
              onClick={() => navigate('/login', { state: { selectedPlan: selectedPlanId, cycle: billingCycle } })}
            >
              <ShieldCheck size={14} />
              <span>Sign In</span>
            </button>
            <button
              type="button"
              className={`auth-tab-btn ${mode === 'register' ? 'active' : ''}`}
              onClick={() => navigate('/register', { state: { selectedPlan: selectedPlanId, cycle: billingCycle } })}
            >
              <Sparkles size={14} />
              <span>Register with Plan</span>
            </button>
          </div>
        )}

        {/* Heading & Subtitle */}
        <div className="auth-panel-heading">
          <div className="auth-icon">
            {mode === 'verify' ? (
              <Mail size={22} />
            ) : mode === 'reset' ? (
              <LockKeyhole size={22} />
            ) : mode === 'register' ? (
              <Sparkles size={22} />
            ) : (
              <ShieldCheck size={22} />
            )}
          </div>
          <h1>{content.title}</h1>
          <p>{content.subtitle}</p>
        </div>

        {/* Selected Plan Notification Banner on Login */}
        {mode === 'login' && selectedPlanId && selectedPlanId !== 'free' && (
          <div className="auth-plan-login-banner">
            <div>
              <strong style={{ color: '#7C3AED', display: 'block' }}>Target Tier: {selectedPlan.name}</strong>
              <span>Sign in to link this subscription, or switch to Register with Plan.</span>
            </div>
            <span style={{ fontWeight: 800, color: '#7C3AED' }}>
              ₹{selectedPrice.toLocaleString('en-IN')}/{billingCycle === 'yearly' ? 'yr' : 'mo'}
            </span>
          </div>
        )}

        <form className="auth-form" onSubmit={submit}>
          {/* STEP 1 FOR REGISTER: SELECT SUBSCRIPTION PLAN CARDS */}
          {mode === 'register' && (
            <div className="auth-plans-container">
              <div className="auth-plans-top">
                <span>
                  <Layers size={13} color="#713CEB" /> Step 1: Choose Subscription Tier
                </span>
                <div className="auth-cycle-pills">
                  <button
                    type="button"
                    className={`auth-cycle-pill ${billingCycle === 'monthly' ? 'active' : ''}`}
                    onClick={() => setBillingCycle('monthly')}
                  >
                    Monthly
                  </button>
                  <button
                    type="button"
                    className={`auth-cycle-pill ${billingCycle === 'yearly' ? 'active' : ''}`}
                    onClick={() => setBillingCycle('yearly')}
                  >
                    Yearly (-20%)
                  </button>
                </div>
              </div>

              {/* 4 Plan Grid */}
              <div className="auth-plans-grid">
                {authPlans.map((plan) => {
                  const isSelected = selectedPlanId === plan.id;
                  const price = billingCycle === 'yearly' ? plan.priceYearly : plan.priceMonthly;
                  return (
                    <div
                      key={plan.id}
                      className={`auth-plan-item ${isSelected ? 'selected' : ''}`}
                      onClick={() => setSelectedPlanId(plan.id)}
                    >
                      {plan.popular && <span className="auth-plan-badge">Popular</span>}
                      <div>
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                          <span className="auth-plan-name">{plan.name}</span>
                          {isSelected && <Check size={14} color="#713CEB" />}
                        </div>
                        <div className="auth-plan-price">
                          {price === 0 ? '₹0' : `₹${price.toLocaleString('en-IN')}`}
                          <small style={{ fontSize: '9px', color: '#9CA3AF', fontWeight: 500 }}>
                            /{billingCycle === 'yearly' ? 'yr' : 'mo'}
                          </small>
                        </div>
                        <ul className="auth-plan-features">
                          <li>&bull; {plan.streams}</li>
                          <li>&bull; {plan.views}</li>
                          <li>&bull; {plan.throughput}</li>
                        </ul>
                      </div>
                    </div>
                  );
                })}
              </div>

              {/* Selected Plan Summary Banner */}
              <div className="auth-selected-summary">
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
                  <Zap size={14} color="#713CEB" />
                  <span>
                    Selected: <strong>{selectedPlan.name}</strong> ({selectedPrice === 0 ? 'Free' : `₹${selectedPrice.toLocaleString('en-IN')}/${billingCycle === 'yearly' ? 'yr' : 'mo'}`})
                  </span>
                </div>
                <span style={{ fontSize: '10px', color: '#713CEB', fontWeight: 700 }}>Included with Registration</span>
              </div>
            </div>
          )}

          {/* STEP 2: USER DETAILS */}
          {mode === 'register' && (
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))', gap: '14px' }}>
              <label>
                Full Name
                <input
                  type="text"
                  autoComplete="name"
                  required
                  maxLength={100}
                  value={fullName}
                  onChange={(e) => setFullName(e.target.value)}
                  placeholder="e.g. Alex Morgan"
                />
              </label>

              <label>
                Company / Workspace Name
                <input
                  type="text"
                  autoComplete="organization"
                  required
                  maxLength={120}
                  value={companyName}
                  onChange={(e) => setCompanyName(e.target.value)}
                  placeholder="e.g. Acme FinTech Corp"
                />
              </label>
            </div>
          )}

          {(mode === 'login' || mode === 'register' || mode === 'verify' || mode === 'forgot') && (
            <label>
              Work Email Address
              <input
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@company.com"
              />
            </label>
          )}

          {(mode === 'login' || mode === 'register' || mode === 'reset') && (
            <label>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span>{mode === 'reset' ? 'New Password' : 'Password'}</span>
                <button
                  type="button"
                  style={{
                    background: 'none',
                    border: 'none',
                    color: '#713CEB',
                    cursor: 'pointer',
                    fontSize: '11px',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '3px',
                  }}
                  onClick={() => setShowPassword(!showPassword)}
                >
                  {showPassword ? <EyeOff size={13} /> : <Eye size={13} />} {showPassword ? 'Hide' : 'Show'}
                </button>
              </div>
              <input
                type={showPassword ? 'text' : 'password'}
                autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                required
                minLength={mode === 'login' ? 1 : 12}
                maxLength={72}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={mode === 'login' ? 'Enter your password' : 'At least 12 characters'}
              />
            </label>
          )}

          {mode === 'register' && (
            <label>
              Confirm Password
              <input
                type={showPassword ? 'text' : 'password'}
                autoComplete="new-password"
                required
                minLength={12}
                maxLength={72}
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                placeholder="Repeat your password"
              />
            </label>
          )}

          {mode === 'verify' && (
            <label>
              6-Digit Verification Code
              <input
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]{6}"
                required
                maxLength={6}
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                placeholder="000000"
                style={{ textAlign: 'center', letterSpacing: '0.3em', fontSize: '18px', fontWeight: 700 }}
              />
            </label>
          )}

          {mode === 'reset' && (
            <label>
              Reset Security Token
              <input
                required
                value={resetToken}
                onChange={(e) => setResetToken(e.target.value)}
                placeholder="Paste your token from email"
              />
            </label>
          )}

          {error && <div className="auth-alert auth-alert-error" role="alert">{error}</div>}
          {notice && (
            <div className="auth-alert auth-alert-success" role="status">
              <CheckCircle2 size={17} />
              {notice}
            </div>
          )}

          <button type="submit" className="auth-submit" disabled={busy}>
            {busy ? <LoaderCircle size={17} className="auth-spinner" /> : null}
            {busy ? 'Processing request…' : content.action}
            {!busy && <ArrowRight size={17} />}
          </button>
        </form>

        <div className="auth-links">
          {mode === 'login' && (
            <>
              <Link to="/forgot-password">Forgot password?</Link>
              <span>
                Don't have an account?{' '}
                <Link to="/register" state={{ selectedPlan: selectedPlanId, cycle: billingCycle }}>
                  Register with Plan
                </Link>
              </span>
            </>
          )}
          {mode === 'register' && (
            <span>
              Already have an account? <Link to="/login">Sign in here</Link>
            </span>
          )}
          {mode === 'verify' && (
            <>
              <button type="button" className="auth-text-button" onClick={resendCode} disabled={busy}>
                Resend verification code
              </button>
              {location.state?.developmentMessage && (
                <p className="auth-dev-note">{location.state.developmentMessage}</p>
              )}
              <span>
                Verified? <Link to="/login">Sign in to your account</Link>
              </span>
            </>
          )}
          {mode === 'forgot' && <span>Remember your password? <Link to="/login">Back to Sign In</Link></span>}
          {mode === 'reset' && <span>Ready to sign in? <Link to="/login">Back to Sign In</Link></span>}
        </div>
      </section>

      <p className="auth-footnote">
        <ShieldCheck size={14} /> Encrypted sessions with workspace isolation, tenant-level RBAC &amp; Bcrypt hashing.
      </p>
      <Link to="/" className="auth-back-link">
        <ArrowLeft size={15} /> Return to StreamView Cloud
      </Link>
    </main>
  );
};

export default AuthPage;
