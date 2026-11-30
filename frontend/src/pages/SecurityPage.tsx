import React from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Database, KeyRound, Lock, ShieldAlert, ShieldCheck, Terminal, UserCheck } from 'lucide-react';
import './landing.css';

export const SecurityPage: React.FC = () => {
  return (
    <div className="landing-page" style={{ minHeight: '100vh', background: '#F0EFFB' }}>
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
          <Link to="/features" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Features</Link>
          <Link to="/integrations" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Integrations</Link>
          <Link to="/pricing" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Pricing</Link>
          <Link to="/app" className="landing-button landing-button-small">
            Open Dashboard <ArrowRight size={14} />
          </Link>
        </div>
      </header>

      <main style={{ padding: '60px clamp(20px, 8vw, 120px) 100px', maxWidth: '1280px', margin: '0 auto' }}>
        <div style={{ textAlign: 'center', maxWidth: '750px', margin: '0 auto 60px' }}>
          <div className="hero-kicker" style={{ justifyContent: 'center' }}>
            <ShieldCheck size={14} /> ENTERPRISE SECURITY ARCHITECTURE
          </div>
          <h1 style={{ fontSize: 'clamp(36px, 5vw, 52px)', fontWeight: 800, color: '#17162F', letterSpacing: '-0.04em', margin: '12px 0' }}>
            Security, Isolation & Control Built Into Every Layer
          </h1>
          <p style={{ color: '#77758F', fontSize: '15px', lineHeight: 1.7 }}>
            StreamView Cloud is engineered with strict multi-tenant boundaries, cryptographic security, and automated rate limiting to protect your live stream infrastructure.
          </p>
        </div>

        {/* Core Pillars Grid */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(340px, 1fr))', gap: '24px' }}>
          {[
            {
              icon: Database,
              title: 'Multi-Tenant Isolation',
              desc: 'Every stream, materialized view, event payload, and pipeline is bound to an isolated workspace UUID with foreign key constraints and row-level checks on every query.',
              points: [
                'Database schema isolation with workspace_id enforcement',
                'Zero cross-tenant data leakage in aggregate accumulators',
                'Scoped Kafka and Redpanda consumer group partitioning',
              ],
            },
            {
              icon: Lock,
              title: 'Authentication & Session Rotation',
              desc: 'Secure authentication utilizing industry-standard Bcrypt password hashing, cryptographic 6-digit email OTPs, and sliding JWT refresh-token rotation.',
              points: [
                'Bcrypt hashing with high salt work factors',
                'HttpOnly, SameSite, Secure session cookie management',
                'Automatic refresh token rotation on every 15-minute window',
              ],
            },
            {
              icon: KeyRound,
              title: 'Encrypted Credentials & API Keys',
              desc: 'API keys are generated using cryptographically secure entropy and stored exclusively as SHA-256 hashes. Plaintext keys are never persisted in the database.',
              points: [
                'sv_live_ prefix with irreversible SHA-256 hash storage',
                'Instant key revocation with immediate cache invalidation',
                'Access-controlled API key generation scoped to owners & admins',
              ],
            },
            {
              icon: ShieldAlert,
              title: 'Sliding-Window Rate Limiting',
              desc: 'Continuous protection against denial-of-service, brute force login attempts, and runaway ingestion bursts through persistent token-bucket rate limiters.',
              points: [
                'Per-IP and per-workspace sliding rate limit windows',
                'Automatic Retry-After HTTP headers on throttled requests',
                'Background cleanup of expired rate limit buckets',
              ],
            },
            {
              icon: UserCheck,
              title: 'Role-Based Access Control (RBAC)',
              desc: 'Fine-grained workspace roles (Owner, Admin, Member, Viewer) govern view creation, SQL workbench access, billing operations, and system configuration.',
              points: [
                'Owners manage subscription, billing & company settings',
                'Admins and members deploy streams and materialized views',
                'Viewers have read-only access to query results & telemetry',
              ],
            },
            {
              icon: Terminal,
              title: 'Comprehensive Audit Logs',
              desc: 'Immutable audit logging tracks every security event, configuration alteration, payment transaction, and view deployment with remote IP addresses.',
              points: [
                'Audit trails for member invitations and role changes',
                'Payment transaction verification hashes',
                'Query compilation and schema registration logging',
              ],
            },
          ].map((pillar, i) => {
            const Icon = pillar.icon;
            return (
              <div
                key={i}
                style={{
                  background: '#FFFFFF',
                  borderRadius: '16px',
                  padding: '32px 28px',
                  border: '1px solid #E4E1F1',
                  boxShadow: '0 4px 15px rgba(0,0,0,0.02)',
                }}
              >
                <div style={{ width: '42px', height: '42px', borderRadius: '10px', background: '#F0EBFF', color: '#713CEB', display: 'grid', placeItems: 'center', marginBottom: '18px' }}>
                  <Icon size={22} />
                </div>
                <h3 style={{ fontSize: '18px', fontWeight: 800, color: '#17162F', margin: '0 0 10px' }}>{pillar.title}</h3>
                <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: '0 0 20px' }}>{pillar.desc}</p>
                <ul style={{ listStyle: 'none', padding: 0, margin: 0 }}>
                  {pillar.points.map((pt, j) => (
                    <li key={j} style={{ display: 'flex', alignItems: 'flex-start', gap: '8px', fontSize: '12px', color: '#55516C', margin: '8px 0' }}>
                      <CheckCircle2 size={15} color="#16A34A" style={{ flexShrink: 0, marginTop: '2px' }} />
                      <span>{pt}</span>
                    </li>
                  ))}
                </ul>
              </div>
            );
          })}
        </div>

        {/* Security Disclaimers & Facts */}
        <section style={{ marginTop: '60px', background: '#191432', color: '#fff', borderRadius: '16px', padding: '40px 36px' }}>
          <h2 style={{ fontSize: '24px', fontWeight: 800, margin: '0 0 12px' }}>Our Commitment to Transparency</h2>
          <p style={{ color: '#A09DB8', fontSize: '14px', lineHeight: 1.7, maxWidth: '850px', margin: '0 0 24px' }}>
            We only make verifiable claims about our architecture. StreamView Cloud implements end-to-end multi-tenant isolation, cryptographically hashed credentials, and TLS 1.3 encrypted transport. We do not claim third-party certifications (e.g. SOC 2 or ISO 27001) that have not been formally awarded.
          </p>
          <div style={{ display: 'flex', gap: '16px', flexWrap: 'wrap' }}>
            <Link to="/docs" className="landing-button landing-button-small">
              View API Security Guide <ArrowRight size={14} />
            </Link>
            <Link to="/pricing" style={{ color: '#A48BFF', display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 700 }}>
              Review Enterprise Plan <ArrowRight size={14} />
            </Link>
          </div>
        </section>
      </main>
    </div>
  );
};
