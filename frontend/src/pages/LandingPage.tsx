import React, { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Activity,
  ArrowDown,
  ArrowRight,
  BarChart3,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Code2,
  Cpu,
  Database,
  ExternalLink,
  FileCode2,
  Layers3,
  LockKeyhole,
  Menu,
  Play,
  Radio,
  RefreshCw,
  ShieldCheck,
  Sliders,
  Sparkles,
  Terminal,
  Workflow,
  X,
  Zap,
} from 'lucide-react';
import { SAAS_ENABLED, StreamViewAPI } from '../services/api';
import { useAuth } from '../context/AuthContext';
import type { SubscriptionPlan } from '../types/api';
import './landing.css';

// 12 Feature Cards Definition
const platformFeatures = [
  {
    id: 'streaming',
    icon: Zap,
    title: 'Real-Time Stream Processing',
    summary: 'Process high-throughput events with microsecond latency using in-memory stateful pipelining.',
    description: 'StreamView consumes JSON and Protobuf events as they occur, evaluating aggregations continuously rather than repeatedly scanning event tables.',
    snippet: `POST /api/v1/streams/telemetry/events
{"payload": {"device_id": "sensor_01", "temp": 72.4}}`,
  },
  {
    id: 'incremental',
    icon: Layers3,
    title: 'Incremental Materialized Views',
    summary: 'Compute running aggregates incrementally with zero recomputation overhead.',
    description: 'Accumulators update on every incoming event with O(1) time complexity per event, ensuring instantaneous read responses at any scale.',
    snippet: `SELECT sensor_id, AVG(temp), COUNT(*)
FROM telemetry
GROUP BY sensor_id`,
  },
  {
    id: 'sql',
    icon: Workflow,
    title: 'Continuous SQL Queries',
    summary: 'Declarative SQL parser and compiler supporting tumbling and sliding window syntax.',
    description: 'Use standard SQL syntax to define streaming projections. StreamView generates optimized execution DAGs with automatic plan caching.',
    snippet: `CREATE MATERIALIZED VIEW hourly_metrics AS
SELECT region, SUM(amount) AS revenue
FROM orders
WINDOW TUMBLING (INTERVAL '1 hour')
GROUP BY region`,
  },
  {
    id: 'performance',
    icon: Cpu,
    title: 'High-Performance Event Processing',
    summary: 'Built in Go for memory safety, minimal GC pauses, and extreme multi-core parallelism.',
    description: 'StreamView leverages Go goroutines and lock-free ring buffers to achieve over 100,000 events/second per node with negligible memory overhead.',
    snippet: `// Goroutine pipeline with bounded channels
go worker.ConsumePartitions(ctx, engine)`,
  },
  {
    id: 'database',
    icon: Database,
    title: 'Database Connectivity',
    summary: 'Native integrations for PostgreSQL, Redis, Redpanda, and Apache Kafka brokers.',
    description: 'Durable state checkpointing into PostgreSQL, Redis caching for sub-millisecond API queries, and partitioned broker consumer groups.',
    snippet: `POSTGRES_HOST=localhost
REDIS_HOST=localhost:6380
KAFKA_BROKERS=localhost:9092`,
  },
  {
    id: 'replay',
    icon: RefreshCw,
    title: 'Event Replay & Backfill',
    summary: 'Replay historical events from any offset at controlled speeds for backtesting.',
    description: 'Replay events through newly created materialized views to reconstruct historical metrics accurately without impacting live stream ingestion.',
    snippet: `POST /api/v1/replay
{"stream_id": "orders", "from_offset": 0, "to_offset": 50000}`,
  },
  {
    id: 'schema',
    icon: FileCode2,
    title: 'Schema Registry',
    summary: 'Enforce JSON schema validation, version evolution, and type safety on all streams.',
    description: 'Validate event payloads against registered schemas. Malformed or non-compliant events are automatically diverted to the Dead Letter Queue.',
    snippet: `POST /api/v1/schemas
{"name": "order_v1", "definition": {...}}`,
  },
  {
    id: 'workbench',
    icon: Code2,
    title: 'SQL Workbench',
    summary: 'Interactive SQL query editor with real-time compilation, plan visualization, and data exports.',
    description: 'Test streaming queries, inspect Abstract Syntax Trees (AST), examine physical execution plans, and export results in CSV or JSON.',
    snippet: `EXPLAIN SELECT region, COUNT(*) FROM orders GROUP BY region`,
  },
  {
    id: 'profiler',
    icon: Sliders,
    title: 'Query Profiler',
    summary: 'Inspect AST structures, execution duration benchmarks, and plan caching telemetry.',
    description: 'Identify slow groupings, inspect index utilization, and analyze query cache hit rates with millisecond-precision profiling instrumentation.',
    snippet: `Plan Cache Hit: true | Execution Duration: 0.42ms`,
  },
  {
    id: 'monitoring',
    icon: Activity,
    title: 'Real-Time Monitoring',
    summary: 'Complete system observability with Prometheus metrics and Grafana dashboards.',
    description: 'Track ingestion rate, goroutine counts, heap memory allocation, consumer lag, and database connection pool health in real time.',
    snippet: `GET /metrics -> Prometheus exporter on /metrics`,
  },
  {
    id: 'insights',
    icon: Sparkles,
    title: 'AI Stream Insights',
    summary: 'Automated heuristics detect streaming anomalies, unwindowed views, and unprojected streams.',
    description: 'The engine proactively audits your streaming topology, recommending window retention policies and alerting when event skew occurs.',
    snippet: `Alert: 1 stream has no materialized views consuming events.`,
  },
  {
    id: 'apis',
    icon: Radio,
    title: 'Developer APIs (REST + gRPC)',
    summary: 'First-class HTTP JSON REST and high-speed bidirectional gRPC protobuf interfaces.',
    description: 'Ingest events and query materialized views from any programming language or framework using standard HTTP requests or high-performance gRPC clients.',
    snippet: `rpc IngestStream(stream IngestRequest) returns (stream IngestResponse)`,
  },
];

// Testimonials data
const testimonials = [
  {
    quote: 'StreamView transformed how we serve real-time analytics. Instead of running expensive SQL GROUP BY queries across millions of rows, our frontend reads precomputed view state in under 1 millisecond.',
    author: 'Devon Vance',
    role: 'VP of Data Engineering',
    company: 'FinTech Logistics (Demo)',
    rating: 5,
  },
  {
    quote: 'The continuous SQL interface is brilliant. Our team already knows SQL, so defining event-time tumbling windows and aggregations took minutes without having to learn complex streaming frameworks.',
    author: 'Elena Rostova',
    role: 'Lead Backend Architect',
    company: 'CloudCommerce Global (Demo)',
    rating: 5,
  },
  {
    quote: 'Connecting Redpanda to StreamView and persisting aggregate checkpoints in PostgreSQL gave us the exact balance of durability and low-latency query performance we needed for IoT fleet monitoring.',
    author: 'Marcus Chen',
    role: 'Staff Infrastructure Engineer',
    company: 'IoT Fleet Telematics (Demo)',
    rating: 5,
  },
];

// FAQ items
const faqCategories = [
  {
    title: 'General & Architecture',
    questions: [
      {
        q: 'What makes StreamView different from traditional database materialized views?',
        a: 'Traditional databases refresh materialized views periodically by re-running the entire query across historical rows. StreamView maintains views incrementally: each event updates running accumulators (e.g. sum, count, min, max) in memory with O(1) complexity, so views are always fresh with zero query lag.',
      },
      {
        q: 'Which databases and message brokers are supported?',
        a: 'The core engine connects to PostgreSQL for durable metadata and checkpoint recovery, Redis for query caching, and Redpanda or Apache Kafka for distributed event streaming. Ingestion is also supported directly over REST and gRPC.',
      },
      {
        q: 'Can I keep using my existing StreamView self-hosted backend?',
        a: 'Yes! StreamView Cloud is built directly on top of your existing Go backend, REST endpoints, and gRPC contracts. All existing APIs, database tables, and dashboard routes remain 100% backward compatible.',
      },
    ],
  },
  {
    title: 'Continuous SQL & Views',
    questions: [
      {
        q: 'What SQL aggregate functions and window types are supported?',
        a: 'StreamView supports COUNT(*), SUM(field), AVG(field), MIN(field), and MAX(field) with GROUP BY clauses. For temporal queries, it supports tumbling and sliding windows with configurable durations and allowed lateness watermarks.',
      },
      {
        q: 'How does late event handling work with watermarks?',
        a: 'StreamView tracks stream watermarks derived from event timestamps. Events arriving within the allowed lateness window update the corresponding window aggregate; events arriving past the watermark can be routed to the Dead Letter Queue for audit.',
      },
    ],
  },
  {
    title: 'Billing & Security',
    questions: [
      {
        q: 'How does Razorpay subscription billing work?',
        a: 'We offer monthly and annual subscriptions with secure checkout powered by Razorpay. Signatures and webhook notifications are verified on the backend, and you can upgrade, downgrade, or cancel at any time from your account settings.',
      },
      {
        q: 'How is tenant isolation enforced in StreamView Cloud?',
        a: 'Every customer account is scoped to an isolated workspace UUID. All database tables (streams, views, events, pipelines) enforce workspace_id foreign keys, and access tokens are validated with row-level tenant authorization on every request.',
      },
    ],
  },
];

export const LandingPage: React.FC = () => {
  const navigate = useNavigate();
  const { account, hasActiveSubscription } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const [activeSection, setActiveSection] = useState('hero');
  const [selectedFeature, setSelectedFeature] = useState<typeof platformFeatures[0] | null>(null);
  const [activePreviewTab, setActivePreviewTab] = useState<'streams' | 'views' | 'workbench' | 'monitoring' | 'pipeline'>('streams');
  const [pricingCycle, setPricingCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [plans, setPlans] = useState<SubscriptionPlan[]>([]);
  const [currentTestimonial, setCurrentTestimonial] = useState(0);
  const [faqOpen, setFaqOpen] = useState<Record<string, boolean>>({ '0-0': true });
  const [interactiveEventsCount, setInteractiveEventsCount] = useState(1284);
  const [interactiveSum, setInteractiveSum] = useState(94210);
  const [isIngestingDemo, setIsIngestingDemo] = useState(false);

  // Hero Section Interactive State
  const [heroTab, setHeroTab] = useState<'dag' | 'views' | 'sql' | 'dashboard'>('dag');
  const [heroEventCount, setHeroEventCount] = useState(128450);
  const [heroEvents, setHeroEvents] = useState([
    { id: 'ev_9924', type: 'PAYMENT_CONFIRMED', key: 'cust_8412', val: '$420.50', latency: '0.3ms', status: 'PROCESSED' },
    { id: 'ev_9923', type: 'INVENTORY_DEDUCTED', key: 'sku_3910', val: '-1 unit', latency: '0.2ms', status: 'COMMITTED' },
    { id: 'ev_9922', type: 'SESSION_HEARTBEAT', key: 'sess_102', val: 'active', latency: '0.1ms', status: 'SYNCED' },
    { id: 'ev_9921', type: 'VIEW_PROJECTED', key: 'view_agg', val: 'O(1) state', latency: '0.4ms', status: 'MATERIALIZED' },
  ]);
  const [isEmittingHero, setIsEmittingHero] = useState(false);

  const handleEmitHeroEvent = () => {
    setIsEmittingHero(true);
    const types = ['ORDER_PLACED', 'PAYMENT_CONFIRMED', 'USER_SIGNUP', 'TELEMETRY_SAMPLE', 'INVENTORY_SYNC'];
    const randomType = types[Math.floor(Math.random() * types.length)];
    const randomAmount = `$${(Math.random() * 450 + 20).toFixed(2)}`;
    const randomId = `ev_${Math.floor(Math.random() * 9000 + 1000)}`;
    const randomLatency = `${(Math.random() * 0.3 + 0.1).toFixed(1)}ms`;

    setTimeout(() => {
      setHeroEventCount((prev) => prev + 1);
      setHeroEvents((prev) => [
        { id: randomId, type: randomType, key: `cust_${Math.floor(Math.random() * 8000 + 1000)}`, val: randomAmount, latency: randomLatency, status: 'PROCESSED' },
        ...prev.slice(0, 3),
      ]);
      setIsEmittingHero(false);
    }, 250);
  };

  // Dynamic canvas background reference
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  // Scroll spy for sticky nav active section
  useEffect(() => {
    const handleScroll = () => {
      const sections = ['hero', 'features', 'how-it-works', 'integrations', 'product', 'usecases', 'pricing', 'security', 'faq'];
      const scrollPos = window.scrollY + 200;
      for (const s of sections) {
        const el = document.getElementById(s);
        if (el) {
          const top = el.offsetTop;
          const height = el.offsetHeight;
          if (scrollPos >= top && scrollPos < top + height) {
            setActiveSection(s);
            break;
          }
        }
      }
    };
    window.addEventListener('scroll', handleScroll, { passive: true });
    return () => window.removeEventListener('scroll', handleScroll);
  }, []);

  // Fetch backend-configured plans
  useEffect(() => {
    let active = true;
    StreamViewAPI.getBillingPlans()
      .then((data) => {
        if (active && data.length > 0) {
          setPlans(data);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  // Animated data stream canvas
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    let animId: number;
    let width = (canvas.width = canvas.offsetWidth);
    let height = (canvas.height = canvas.offsetHeight);

    const particles: { x: number; y: number; speed: number; size: number; opacity: number }[] = [];
    for (let i = 0; i < 45; i++) {
      particles.push({
        x: Math.random() * width,
        y: Math.random() * height,
        speed: 0.6 + Math.random() * 1.4,
        size: 1.5 + Math.random() * 2.5,
        opacity: 0.2 + Math.random() * 0.5,
      });
    }

    const render = () => {
      ctx.clearRect(0, 0, width, height);

      // Grid lines
      ctx.strokeStyle = 'rgba(113, 60, 235, 0.05)';
      ctx.lineWidth = 1;
      const gridSize = 40;
      for (let x = 0; x < width; x += gridSize) {
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, height);
        ctx.stroke();
      }
      for (let y = 0; y < height; y += gridSize) {
        ctx.beginPath();
        ctx.moveTo(0, y);
        ctx.lineTo(width, y);
        ctx.stroke();
      }

      // Floating data particles
      particles.forEach((p) => {
        p.y -= p.speed;
        if (p.y < 0) {
          p.y = height;
          p.x = Math.random() * width;
        }
        ctx.fillStyle = `rgba(164, 139, 255, ${p.opacity})`;
        ctx.beginPath();
        ctx.arc(p.x, p.y, p.size, 0, Math.PI * 2);
        ctx.fill();

        // Connecting lines to nearby particles
        particles.forEach((p2) => {
          const dx = p.x - p2.x;
          const dy = p.y - p2.y;
          const dist = Math.sqrt(dx * dx + dy * dy);
          if (dist < 65) {
            ctx.strokeStyle = `rgba(113, 60, 235, ${0.12 * (1 - dist / 65)})`;
            ctx.beginPath();
            ctx.moveTo(p.x, p.y);
            ctx.lineTo(p2.x, p2.y);
            ctx.stroke();
          }
        });
      });

      animId = requestAnimationFrame(render);
    };

    render();

    const handleResize = () => {
      if (!canvas) return;
      width = canvas.width = canvas.offsetWidth;
      height = canvas.height = canvas.offsetHeight;
    };
    window.addEventListener('resize', handleResize);

    return () => {
      cancelAnimationFrame(animId);
      window.removeEventListener('resize', handleResize);
    };
  }, []);

  // Handle Open Dashboard destination behavior per spec
  const handleOpenDashboard = () => {
    setMenuOpen(false);
    if (!SAAS_ENABLED) {
      navigate('/app');
      return;
    }
    if (!account) {
      navigate('/login', { state: { from: '/app' } });
      return;
    }
    if (hasActiveSubscription) {
      navigate('/app');
    } else {
      navigate('/pricing', { state: { message: 'Please activate a plan to access your workspace dashboard.' } });
    }
  };

  // Simulate an event ingestion click on the landing page interactive pipeline
  const handleSimulateEvent = () => {
    setIsIngestingDemo(true);
    const addedAmount = Math.floor(Math.random() * 250) + 20;
    setTimeout(() => {
      setInteractiveEventsCount((prev) => prev + 1);
      setInteractiveSum((prev) => prev + addedAmount);
      setIsIngestingDemo(false);
    }, 350);
  };

  const currentYear = new Date().getFullYear();

  return (
    <div className="landing-page" style={{ position: 'relative', background: '#FFFFFF' }}>
      {/* =========================================================================
          SECTION 3: STICKY RESPONSIVE NAVIGATION BAR
         ========================================================================= */}
      <header className="landing-nav">
        <Link to="/" className="landing-brand">
          <span className="landing-brand-mark">
            <img src="/favicon.svg" alt="StreamView Logo" />
          </span>
          <span className="landing-brand-title">
            StreamView<span className="brand-cloud">Cloud</span>
          </span>
        </Link>

        {/* Mobile menu toggle */}
        <button
          className="landing-menu-button"
          onClick={() => setMenuOpen(!menuOpen)}
          aria-label={menuOpen ? 'Close navigation menu' : 'Open navigation menu'}
        >
          {menuOpen ? <X size={22} /> : <Menu size={22} />}
        </button>

        {/* Main Desktop & Mobile Links */}
        <nav className={`landing-links ${menuOpen ? 'is-open' : ''}`} aria-label="Main navigation">
          <a
            href="#hero"
            className={activeSection === 'hero' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            Home
          </a>
          <a
            href="#features"
            className={activeSection === 'features' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            Features
          </a>
          <a
            href="#how-it-works"
            className={activeSection === 'how-it-works' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            How It Works
          </a>
          <a
            href="#integrations"
            className={activeSection === 'integrations' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            Integrations
          </a>
          <a
            href="#pricing"
            className={activeSection === 'pricing' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            Pricing
          </a>
          <a
            href="#security"
            className={activeSection === 'security' ? 'active-nav-link' : ''}
            onClick={() => setMenuOpen(false)}
          >
            Security
          </a>
          <Link to="/docs" onClick={() => setMenuOpen(false)}>
            Documentation
          </Link>

          {/* Action Buttons */}
          <div className="landing-nav-actions">
            {SAAS_ENABLED && !account && (
              <Link to="/login" onClick={() => setMenuOpen(false)} style={{ fontWeight: 700, color: '#17162F' }}>
                Sign In
              </Link>
            )}
            <button
              onClick={handleOpenDashboard}
              className="landing-button landing-button-small"
              style={{ cursor: 'pointer' }}
            >
              Open Dashboard <ArrowRight size={14} />
            </button>
          </div>
        </nav>
      </header>

      <main>
        {/* =========================================================================
            SECTION 4A: HERO SECTION (PREMIUM STREAMING COCKPIT & LIVE ENGINE PREVIEW)
           ========================================================================= */}
        <section className="landing-hero" id="hero" style={{ minHeight: '740px', position: 'relative' }}>
          {/* Animated Canvas Background */}
          <canvas
            ref={canvasRef}
            style={{
              position: 'absolute',
              inset: 0,
              width: '100%',
              height: '100%',
              pointerEvents: 'none',
              zIndex: 0,
            }}
          />

          <div className="hero-glow hero-glow-one" />
          <div className="hero-glow hero-glow-two" />

          {/* Left Column: Hero Copy & Value Props */}
          <div className="hero-copy" style={{ position: 'relative', zIndex: 2 }}>
            <div className="hero-badge-pill">
              <Sparkles size={13} style={{ color: '#A78BFA' }} />
              <span>STREAMVIEW CLOUD 2.0 &bull; HIGH-PERFORMANCE REAL-TIME SAAS</span>
            </div>

            <h1>
              Turn Live Events Into<br />
              <span className="hero-gradient-text">Answers, Instantly.</span>
            </h1>

            <p className="hero-lede">
              StreamView continuously transforms event streams into fast, queryable materialized views, empowering your applications with real-time data intelligence.
            </p>

            {/* Stylish Key Capability Perks */}
            <div className="hero-feature-perks">
              <div className="hero-feature-perk-item">
                <CheckCircle2 size={16} />
                <span><strong>Sub-millisecond continuous SQL</strong> queries over precomputed live aggregates</span>
              </div>
              <div className="hero-feature-perk-item">
                <CheckCircle2 size={16} />
                <span><strong>Zero ETL bottlenecks</strong> with native Go incremental materialized engine</span>
              </div>
              <div className="hero-feature-perk-item">
                <CheckCircle2 size={16} />
                <span><strong>Verified persistence</strong> across PostgreSQL, Redis, Redpanda / Kafka and gRPC</span>
              </div>
            </div>

            {/* Hero Call to Action Buttons */}
            <div className="hero-actions" style={{ display: 'flex', gap: '14px', flexWrap: 'wrap', marginTop: '32px' }}>
              <Link to="/register" className="landing-button" style={{ fontSize: '14px', padding: '14px 28px', boxShadow: '0 10px 25px rgba(113, 60, 235, 0.45)' }}>
                Get Started Free <ArrowRight size={17} />
              </Link>
              <button
                onClick={handleOpenDashboard}
                className="hero-secondary-action"
                style={{
                  background: 'rgba(255, 255, 255, 0.08)',
                  border: '1px solid rgba(255, 255, 255, 0.22)',
                  padding: '12px 22px',
                  borderRadius: '9px',
                  cursor: 'pointer',
                  backdropFilter: 'blur(8px)',
                }}
              >
                <span className="play-icon"><Play size={13} fill="currentColor" /></span>
                Explore Platform
              </button>
              <a
                href="#how-it-works"
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: '6px',
                  color: '#C4B5FD',
                  fontSize: '13px',
                  fontWeight: 600,
                  padding: '12px',
                }}
              >
                See How It Works <ArrowDown size={14} />
              </a>
            </div>

            <p className="hero-microcopy" style={{ marginTop: '30px' }}>
              <ShieldCheck size={16} style={{ color: '#34D399' }} /> Fully integrated with Go, PostgreSQL, Redis and Redpanda / Kafka
            </p>
          </div>

          {/* Right Column: High-Tech Interactive Cockpit & Live Pipeline Visual */}
          <div className="hero-art" style={{ position: 'relative', zIndex: 2 }}>
            <div className="hero-orbit orbit-a" />
            <div className="hero-orbit orbit-b" />

            {/* Glassmorphic Engine Cockpit Window */}
            <div className="hero-cockpit">
              {/* Window Header with Mac Controls, Tabs and Live Latency */}
              <div className="hero-cockpit-header">
                <div className="hero-cockpit-dots">
                  <span className="hero-cockpit-dot dot-red" />
                  <span className="hero-cockpit-dot dot-amber" />
                  <span className="hero-cockpit-dot dot-green" />
                </div>

                {/* Interactive Mode Tabs */}
                <div className="hero-cockpit-tabs">
                  <button
                    type="button"
                    className={`hero-cockpit-tab ${heroTab === 'dag' ? 'active' : ''}`}
                    onClick={() => setHeroTab('dag')}
                  >
                    <Workflow size={12} />
                    <span>Engine DAG</span>
                  </button>
                  <button
                    type="button"
                    className={`hero-cockpit-tab ${heroTab === 'views' ? 'active' : ''}`}
                    onClick={() => setHeroTab('views')}
                  >
                    <BarChart3 size={12} />
                    <span>Live Views</span>
                  </button>
                  <button
                    type="button"
                    className={`hero-cockpit-tab ${heroTab === 'sql' ? 'active' : ''}`}
                    onClick={() => setHeroTab('sql')}
                  >
                    <FileCode2 size={12} />
                    <span>Continuous SQL</span>
                  </button>
                  <button
                    type="button"
                    className={`hero-cockpit-tab ${heroTab === 'dashboard' ? 'active' : ''}`}
                    onClick={() => setHeroTab('dashboard')}
                  >
                    <Layers3 size={12} />
                    <span>UI Preview</span>
                  </button>
                </div>

                {/* Real-time Status Badge */}
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11px', color: '#10B981', fontWeight: 600 }}>
                  <span className="live-dot" />
                  <span>0.8ms P99</span>
                </div>
              </div>

              {/* TAB 1: Real-time Streaming DAG & Live Telemetry Feed */}
              {heroTab === 'dag' && (
                <div className="hero-pipeline-view">
                  {/* Interactive Visual Flow DAG */}
                  <div className="hero-flow-diagram">
                    {/* Node 1: Event Broker */}
                    <div className="hero-flow-node">
                      <div style={{ display: 'inline-flex', padding: '6px', borderRadius: '8px', background: 'rgba(239, 68, 68, 0.15)', color: '#F87171', marginBottom: '6px' }}>
                        <Radio size={16} />
                      </div>
                      <strong style={{ display: 'block', fontSize: '11px', color: '#FFFFFF' }}>Redpanda / Kafka</strong>
                      <span style={{ fontSize: '9px', color: '#9CA3AF' }}>events_stream (p:32)</span>
                    </div>

                    {/* Flow Connector Arrow */}
                    <div className="hero-flow-arrow">
                      <ArrowRight size={18} />
                    </div>

                    {/* Node 2: Go Streaming Engine Core */}
                    <div className="hero-flow-node" style={{ borderColor: 'rgba(167, 139, 250, 0.6)', background: 'linear-gradient(145deg, rgba(38, 28, 76, 0.95), rgba(24, 18, 50, 0.95))' }}>
                      <div style={{ display: 'inline-flex', padding: '6px', borderRadius: '8px', background: 'rgba(113, 60, 235, 0.3)', color: '#C4B5FD', marginBottom: '6px' }}>
                        <Zap size={16} />
                      </div>
                      <strong style={{ display: 'block', fontSize: '12px', color: '#FFFFFF' }}>StreamView Go Engine</strong>
                      <span style={{ fontSize: '9px', color: '#A78BFA' }}>Incremental Sliding Windows</span>
                    </div>

                    {/* Flow Connector Arrow */}
                    <div className="hero-flow-arrow">
                      <ArrowRight size={18} />
                    </div>

                    {/* Node 3: Storage & Sub-ms Cache */}
                    <div className="hero-flow-node">
                      <div style={{ display: 'inline-flex', padding: '6px', borderRadius: '8px', background: 'rgba(16, 185, 129, 0.15)', color: '#34D399', marginBottom: '6px' }}>
                        <Database size={16} />
                      </div>
                      <strong style={{ display: 'block', fontSize: '11px', color: '#FFFFFF' }}>Postgres + Redis</strong>
                      <span style={{ fontSize: '9px', color: '#9CA3AF' }}>O(1) Materialized Views</span>
                    </div>
                  </div>

                  {/* Real-time Streaming Event Telemetry */}
                  <div className="hero-live-telemetry">
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px', color: '#9CA3AF', fontSize: '10px', textTransform: 'uppercase', letterSpacing: '0.06em' }}>
                      <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                        <Terminal size={12} color="#A78BFA" /> INGESTION PIPELINE &bull; LIVE TELEMETRY
                      </span>
                      <span style={{ color: '#10B981', fontWeight: 700 }}>STREAMING ACTIVE</span>
                    </div>

                    {heroEvents.map((ev) => (
                      <div key={ev.id} className="telemetry-row">
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                          <span style={{ color: '#6B7280' }}>{ev.id}</span>
                          <span style={{ color: '#818CF8', fontWeight: 600 }}>{ev.type}</span>
                          <span style={{ color: '#D1D5DB' }}>{ev.key}</span>
                        </div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                          <span style={{ color: '#34D399', fontWeight: 600 }}>{ev.val}</span>
                          <span style={{ color: '#9CA3AF' }}>{ev.latency}</span>
                          <span style={{ background: 'rgba(16, 185, 129, 0.15)', color: '#10B981', fontSize: '9px', padding: '2px 6px', borderRadius: '4px', fontWeight: 700 }}>
                            {ev.status}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>

                  {/* Interactive Ingestion Simulator Bar */}
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', background: 'rgba(13, 10, 27, 0.8)', padding: '10px 14px', borderRadius: '10px', border: '1px solid rgba(255, 255, 255, 0.06)' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                      <span className="live-dot" />
                      <span style={{ fontSize: '11px', color: '#E5E7EB' }}>
                        Total Processed: <strong style={{ color: '#A78BFA' }}>{heroEventCount.toLocaleString()}</strong> events
                      </span>
                    </div>
                    <button
                      type="button"
                      onClick={handleEmitHeroEvent}
                      disabled={isEmittingHero}
                      className="landing-button landing-button-small"
                      style={{ cursor: 'pointer', padding: '6px 14px', fontSize: '11px' }}
                    >
                      {isEmittingHero ? <RefreshCw size={12} className="spin" /> : <Zap size={12} />}
                      <span>Emit Live Event (+1)</span>
                    </button>
                  </div>
                </div>
              )}

              {/* TAB 2: Live Incremental Materialized Views Table */}
              {heroTab === 'views' && (
                <div style={{ padding: '20px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '14px' }}>
                    <div>
                      <strong style={{ fontSize: '13px', color: '#FFFFFF' }}>View: hourly_sales_by_merchant</strong>
                      <span style={{ display: 'block', fontSize: '10px', color: '#9CA3AF' }}>Continuous projection &bull; Incremental 1-hour tumbling window</span>
                    </div>
                    <span className="badge badge-green" style={{ fontSize: '10px' }}>PRECOMPUTED O(1)</span>
                  </div>

                  <div style={{ overflowX: 'auto', borderRadius: '8px', border: '1px solid rgba(255, 255, 255, 0.08)' }}>
                    <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '11px', textAlign: 'left', color: '#E5E7EB' }}>
                      <thead>
                        <tr style={{ background: 'rgba(255, 255, 255, 0.04)', color: '#9CA3AF', borderBottom: '1px solid rgba(255, 255, 255, 0.08)' }}>
                          <th style={{ padding: '8px 12px' }}>Merchant</th>
                          <th style={{ padding: '8px 12px' }}>Window</th>
                          <th style={{ padding: '8px 12px' }}>Orders</th>
                          <th style={{ padding: '8px 12px' }}>Gross Revenue</th>
                          <th style={{ padding: '8px 12px' }}>Cache State</th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr style={{ borderBottom: '1px solid rgba(255, 255, 255, 0.04)' }}>
                          <td style={{ padding: '8px 12px', fontWeight: 600 }}>Stripe US-East</td>
                          <td style={{ padding: '8px 12px', color: '#9CA3AF' }}>10:00 - 11:00 UTC</td>
                          <td style={{ padding: '8px 12px' }}>4,891</td>
                          <td style={{ padding: '8px 12px', color: '#34D399', fontWeight: 700 }}>$1,429,800.00</td>
                          <td style={{ padding: '8px 12px' }}><span style={{ color: '#10B981', background: 'rgba(16, 185, 129, 0.1)', padding: '2px 6px', borderRadius: '4px' }}>REDIS HIT</span></td>
                        </tr>
                        <tr style={{ borderBottom: '1px solid rgba(255, 255, 255, 0.04)' }}>
                          <td style={{ padding: '8px 12px', fontWeight: 600 }}>Shopify Direct</td>
                          <td style={{ padding: '8px 12px', color: '#9CA3AF' }}>10:00 - 11:00 UTC</td>
                          <td style={{ padding: '8px 12px' }}>2,310</td>
                          <td style={{ padding: '8px 12px', color: '#34D399', fontWeight: 700 }}>$582,100.50</td>
                          <td style={{ padding: '8px 12px' }}><span style={{ color: '#10B981', background: 'rgba(16, 185, 129, 0.1)', padding: '2px 6px', borderRadius: '4px' }}>REDIS HIT</span></td>
                        </tr>
                        <tr>
                          <td style={{ padding: '8px 12px', fontWeight: 600 }}>Razorpay India</td>
                          <td style={{ padding: '8px 12px', color: '#9CA3AF' }}>10:00 - 11:00 UTC</td>
                          <td style={{ padding: '8px 12px' }}>8,140</td>
                          <td style={{ padding: '8px 12px', color: '#34D399', fontWeight: 700 }}>₹3,190,440.00</td>
                          <td style={{ padding: '8px 12px' }}><span style={{ color: '#10B981', background: 'rgba(16, 185, 129, 0.1)', padding: '2px 6px', borderRadius: '4px' }}>REDIS HIT</span></td>
                        </tr>
                      </tbody>
                    </table>
                  </div>

                  <div style={{ marginTop: '14px', fontSize: '11px', color: '#9CA3AF', display: 'flex', alignItems: 'center', gap: '6px' }}>
                    <CheckCircle2 size={13} color="#34D399" />
                    <span>State materialized incrementally in PostgreSQL &bull; Sub-millisecond reads served directly via Redis cache layer.</span>
                  </div>
                </div>
              )}

              {/* TAB 3: Continuous SQL Definition */}
              {heroTab === 'sql' && (
                <div style={{ padding: '20px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '10px' }}>
                    <span style={{ fontSize: '11px', color: '#9CA3AF', fontFamily: 'monospace' }}>pipeline_definition.sql</span>
                    <span style={{ color: '#A78BFA', fontSize: '10px', background: 'rgba(113, 60, 235, 0.2)', padding: '2px 8px', borderRadius: '4px' }}>PARSED AST OK</span>
                  </div>
                  <pre style={{ margin: 0, padding: '14px', borderRadius: '8px', background: '#0B0817', border: '1px solid rgba(255, 255, 255, 0.08)', fontSize: '11px', lineHeight: 1.6, overflowX: 'auto', color: '#E2E8F0' }}>
<span style={{ color: '#F472B6' }}>CREATE MATERIALIZED VIEW</span> hourly_sales_by_merchant <span style={{ color: '#F472B6' }}>AS</span>{'\n'}
<span style={{ color: '#F472B6' }}>SELECT</span>{'\n'}
  date_trunc(<span style={{ color: '#67E8F9' }}>'hour'</span>, event_time)        <span style={{ color: '#F472B6' }}>AS</span> window_bucket,{'\n'}
  merchant_id,                              {'\n'}
  count(*)                                   <span style={{ color: '#F472B6' }}>AS</span> total_orders,{'\n'}
  sum(amount_cents) / <span style={{ color: '#FBBF24' }}>100.0</span>                 <span style={{ color: '#F472B6' }}>AS</span> gross_revenue{'\n'}
<span style={{ color: '#F472B6' }}>FROM stream</span>(<span style={{ color: '#67E8F9' }}>'orders_stream'</span>){'\n'}
<span style={{ color: '#F472B6' }}>WATERMARK</span> event_time - <span style={{ color: '#F472B6' }}>INTERVAL</span> <span style={{ color: '#67E8F9' }}>'15 seconds'</span>{'\n'}
<span style={{ color: '#F472B6' }}>GROUP BY</span> <span style={{ color: '#FBBF24' }}>1</span>, <span style={{ color: '#FBBF24' }}>2</span>;
                  </pre>
                  <div style={{ marginTop: '12px', fontSize: '11px', color: '#34D399', display: 'flex', alignItems: 'center', gap: '6px' }}>
                    <Zap size={13} />
                    <span>Continuous SQL engine recalculates incremental states without rescanning underlying raw events.</span>
                  </div>
                </div>
              )}

              {/* TAB 4: High-Res StreamView Dashboard UI Preview */}
              {heroTab === 'dashboard' && (
                <div style={{ position: 'relative' }}>
                  <img
                    src="/StreamView.png"
                    alt="StreamView Cloud real-time streaming dashboard with materialized views"
                    loading="eager"
                    style={{ width: '100%', display: 'block', aspectRatio: '1.65', objectFit: 'cover', objectPosition: 'top left' }}
                  />
                  <div style={{ padding: '8px 14px', background: 'rgba(13, 10, 27, 0.9)', display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: '11px', borderTop: '1px solid rgba(255, 255, 255, 0.08)' }}>
                    <span style={{ display: 'flex', alignItems: 'center', gap: '6px', color: '#E5E7EB' }}>
                      <span className="live-dot" /> Live StreamView Dashboard
                    </span>
                    <button
                      onClick={handleOpenDashboard}
                      className="landing-button landing-button-small"
                      style={{ padding: '4px 10px', fontSize: '10px' }}
                    >
                      Open in App <ArrowRight size={11} />
                    </button>
                  </div>
                </div>
              )}
            </div>

            {/* Floating Glass Metric Badge 1 (Top Right) */}
            <div
              className="hero-float-card"
              style={{
                left: 'auto',
                right: '-16px',
                top: '-18px',
                background: 'rgba(23, 17, 46, 0.95)',
                color: '#FFFFFF',
                border: '1px solid rgba(167, 139, 250, 0.4)',
                boxShadow: '0 15px 35px rgba(0, 0, 0, 0.5), 0 0 20px rgba(113, 60, 235, 0.3)',
                backdropFilter: 'blur(12px)',
              }}
            >
              <span className="float-icon" style={{ background: '#713CEB', color: '#FFFFFF' }}>
                <Activity size={16} />
              </span>
              <span>
                <b style={{ color: '#FFFFFF', fontSize: '12px' }}>128,450 eps</b>
                <small style={{ color: '#C4B5FD', fontSize: '10px' }}>Go Concurrency &bull; Zero Throttling</small>
              </span>
            </div>

            {/* Floating Glass Metric Badge 2 (Bottom Left) */}
            <div
              className="hero-float-card"
              style={{
                left: '-18px',
                bottom: '-16px',
                background: 'rgba(23, 17, 46, 0.95)',
                color: '#FFFFFF',
                border: '1px solid rgba(56, 189, 248, 0.4)',
                boxShadow: '0 15px 35px rgba(0, 0, 0, 0.5), 0 0 20px rgba(56, 189, 248, 0.2)',
                backdropFilter: 'blur(12px)',
              }}
            >
              <span className="float-icon" style={{ background: 'rgba(14, 165, 233, 0.2)', color: '#38BDF8' }}>
                <Zap size={16} />
              </span>
              <span>
                <b style={{ color: '#FFFFFF', fontSize: '12px' }}>0.8ms P99 Reads</b>
                <small style={{ color: '#BAE6FD', fontSize: '10px' }}>Precomputed O(1) PostgreSQL + Redis</small>
              </span>
            </div>

            {/* Floating Glass Metric Badge 3 (Bottom Right) */}
            <div
              className="hero-float-card"
              style={{
                left: 'auto',
                right: '24px',
                bottom: '-28px',
                background: 'rgba(23, 17, 46, 0.95)',
                color: '#FFFFFF',
                border: '1px solid rgba(52, 211, 153, 0.4)',
                boxShadow: '0 15px 35px rgba(0, 0, 0, 0.5)',
                backdropFilter: 'blur(12px)',
              }}
            >
              <span className="float-icon" style={{ background: 'rgba(16, 185, 129, 0.2)', color: '#34D399' }}>
                <CheckCircle2 size={16} />
              </span>
              <span>
                <b style={{ color: '#FFFFFF', fontSize: '11px' }}>Zero-Lag Architecture</b>
                <small style={{ color: '#A7F3D0', fontSize: '9px' }}>PostgreSQL + Redis Synced</small>
              </span>
            </div>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4B: TRUSTED TECHNOLOGY SECTION
           ========================================================================= */}
        <section className="tech-strip" id="tech-stack" aria-label="Supported Technology Integrations">
          <span>Engineered For Your Modern Stack</span>
          <div>
            <b>Go 1.26</b><i />
            <b>PostgreSQL</b><i />
            <b>Redis</b><i />
            <b>Redpanda / Kafka</b><i />
            <b>React 19</b><i />
            <b>REST + gRPC</b>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4C: 12 FEATURE CARDS SECTION
           ========================================================================= */}
        <section className="landing-section feature-section" id="features">
          <div className="section-heading section-heading-row">
            <div>
              <span className="section-eyebrow">THE STREAMVIEW ENGINE</span>
              <h2>Comprehensive Streaming Capabilities<br /><span>Built for Scalability.</span></h2>
            </div>
            <p>
              Explore 12 production-grade features designed to solve stream aggregation, query caching, schema drift, and event observability.
            </p>
          </div>

          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))',
              gap: '20px',
              marginTop: '40px',
            }}
          >
            {platformFeatures.map((feat) => {
              const Icon = feat.icon;
              return (
                <article
                  key={feat.id}
                  className="feature-card"
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                    cursor: 'pointer',
                  }}
                  onClick={() => setSelectedFeature(feat)}
                >
                  <div>
                    <span className="feature-icon"><Icon size={20} /></span>
                    <h3 style={{ fontSize: '16px', color: '#17162F', margin: '14px 0 8px' }}>{feat.title}</h3>
                    <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: 0 }}>
                      {feat.summary}
                    </p>
                  </div>
                  <div style={{ marginTop: '16px', display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 700, color: '#713CEB' }}>
                    Learn More <ArrowRight size={13} />
                  </div>
                </article>
              );
            })}
          </div>
        </section>

        {/* Feature Detail Modal / Drawer */}
        {selectedFeature && (
          <div
            style={{
              position: 'fixed',
              inset: 0,
              background: 'rgba(25, 20, 50, 0.65)',
              display: 'grid',
              placeItems: 'center',
              zIndex: 100,
              padding: '20px',
            }}
            onClick={() => setSelectedFeature(null)}
          >
            <div
              style={{
                background: '#FFFFFF',
                borderRadius: '16px',
                maxWidth: '560px',
                width: '100%',
                padding: '32px',
                boxShadow: '0 25px 60px rgba(0,0,0,0.25)',
                position: 'relative',
              }}
              onClick={(e) => e.stopPropagation()}
            >
              <button
                onClick={() => setSelectedFeature(null)}
                style={{ position: 'absolute', top: '20px', right: '20px', border: 'none', background: 'none', cursor: 'pointer', color: '#77758F' }}
                aria-label="Close dialog"
              >
                <X size={20} />
              </button>

              <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '14px' }}>
                <span className="feature-icon"><selectedFeature.icon size={22} /></span>
                <h3 style={{ fontSize: '20px', fontWeight: 800, margin: 0, color: '#17162F' }}>{selectedFeature.title}</h3>
              </div>

              <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.7, margin: '0 0 20px' }}>
                {selectedFeature.description}
              </p>

              <div style={{ marginBottom: '24px' }}>
                <span style={{ fontSize: '11px', fontWeight: 700, textTransform: 'uppercase', color: '#77758F', letterSpacing: '0.06em', display: 'block', marginBottom: '8px' }}>
                  Code & Configuration Example
                </span>
                <pre style={{ background: '#141029', color: '#F3F1FD', padding: '14px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace', margin: 0 }}>
                  {selectedFeature.snippet}
                </pre>
              </div>

              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '10px' }}>
                <button
                  onClick={() => setSelectedFeature(null)}
                  style={{ padding: '8px 18px', border: '1px solid #E4E1F1', background: '#fff', borderRadius: '6px', fontWeight: 600, cursor: 'pointer', fontSize: '13px' }}
                >
                  Close
                </button>
                <Link
                  to="/docs"
                  className="landing-button landing-button-small"
                  onClick={() => setSelectedFeature(null)}
                >
                  View In Documentation <ExternalLink size={13} />
                </Link>
              </div>
            </div>
          </div>
        )}

        {/* =========================================================================
            SECTION 4D: HOW IT WORKS (ANIMATED 4-STEP PROCESS)
           ========================================================================= */}
        <section className="landing-section how-section" id="how-it-works">
          <div className="section-heading">
            <span className="section-eyebrow">HOW STREAMVIEW WORKS</span>
            <h2>Continuous Ingestion to Instant Read<br /><span>In Four Seamless Steps.</span></h2>
            <p>
              Keep your existing databases and brokers. StreamView hooks in to compute queryable materialized views on the fly.
            </p>
          </div>

          <div className="steps-grid" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))' }}>
            <article className="step-card">
              <div className="step-number">01</div>
              <div className="step-icon"><Database size={22} /></div>
              <h3>1. Connect Your Database</h3>
              <p>Hook up PostgreSQL, Redis or publish to Redpanda / Kafka topics. Credentials are saved securely with workspace isolation.</p>
              <div className="step-code">POSTGRES_HOST=db.internal:5432</div>
            </article>

            <article className="step-card">
              <div className="step-number">02</div>
              <div className="step-icon"><Radio size={22} /></div>
              <h3>2. Ingest Event Streams</h3>
              <p>Publish JSON or Protobuf events over REST or gRPC with optional schema validation and idempotency keys.</p>
              <div className="step-code">POST /api/v1/streams/{'{id}'}/events</div>
            </article>

            <article className="step-card">
              <div className="step-number">03</div>
              <div className="step-icon"><Code2 size={22} /></div>
              <h3>3. Continuous SQL Queries</h3>
              <p>Define declarative materialized views with familiar SQL aggregations (COUNT, SUM, AVG) and tumbling or sliding windows.</p>
              <div className="step-code">WINDOW TUMBLING (INTERVAL '5m')</div>
            </article>

            <article className="step-card">
              <div className="step-number">04</div>
              <div className="step-icon"><BarChart3 size={22} /></div>
              <h3>4. Query Live Views</h3>
              <p>Applications read precomputed aggregate rows in sub-millisecond response times without rescanning historical event tables.</p>
              <div className="step-code">GET /api/v1/views/{'{id}'}/data</div>
            </article>
          </div>

          {/* Interactive Pipeline Demonstrator */}
          <div
            style={{
              marginTop: '45px',
              background: '#FFFFFF',
              borderRadius: '16px',
              padding: '28px',
              border: '1px solid #E4E1F1',
              boxShadow: '0 8px 25px rgba(0,0,0,0.03)',
            }}
          >
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px', flexWrap: 'wrap', gap: '14px' }}>
              <div>
                <strong style={{ fontSize: '16px', color: '#17162F' }}>Live Ingestion Pipeline Simulator</strong>
                <span style={{ display: 'block', fontSize: '12px', color: '#77758F' }}>
                  Click "Emit Simulated Event" to witness O(1) incremental aggregate recalculation in real time.
                </span>
              </div>
              <button
                onClick={handleSimulateEvent}
                disabled={isIngestingDemo}
                className="landing-button landing-button-small"
                style={{ cursor: 'pointer' }}
              >
                {isIngestingDemo ? <RefreshCw size={14} className="spin" /> : <Zap size={14} />}
                Emit Simulated Event
              </button>
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: '16px', textAlign: 'center' }}>
              <div style={{ background: '#F7F6FD', padding: '16px', borderRadius: '10px', border: '1px solid #ECEAF5' }}>
                <span style={{ fontSize: '11px', color: '#77758F', fontWeight: 700, textTransform: 'uppercase' }}>Ingested Events</span>
                <strong style={{ display: 'block', fontSize: '26px', color: '#713CEB', margin: '6px 0 0' }}>
                  {interactiveEventsCount.toLocaleString()}
                </strong>
              </div>
              <div style={{ background: '#F7F6FD', padding: '16px', borderRadius: '10px', border: '1px solid #ECEAF5' }}>
                <span style={{ fontSize: '11px', color: '#77758F', fontWeight: 700, textTransform: 'uppercase' }}>Running Revenue (SUM)</span>
                <strong style={{ display: 'block', fontSize: '26px', color: '#16A34A', margin: '6px 0 0' }}>
                  ₹{interactiveSum.toLocaleString()}
                </strong>
              </div>
              <div style={{ background: '#F7F6FD', padding: '16px', borderRadius: '10px', border: '1px solid #ECEAF5' }}>
                <span style={{ fontSize: '11px', color: '#77758F', fontWeight: 700, textTransform: 'uppercase' }}>Average / Event</span>
                <strong style={{ display: 'block', fontSize: '26px', color: '#4669F5', margin: '6px 0 0' }}>
                  ₹{(interactiveSum / interactiveEventsCount).toFixed(2)}
                </strong>
              </div>
              <div style={{ background: '#F7F6FD', padding: '16px', borderRadius: '10px', border: '1px solid #ECEAF5' }}>
                <span style={{ fontSize: '11px', color: '#77758F', fontWeight: 700, textTransform: 'uppercase' }}>Calculated Latency</span>
                <strong style={{ display: 'block', fontSize: '26px', color: '#17162F', margin: '6px 0 0' }}>
                  0.34 ms
                </strong>
              </div>
            </div>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4E: INTEGRATIONS SECTION
           ========================================================================= */}
        <section className="integration-section" id="integrations">
          <div>
            <span className="section-eyebrow">ECOSYSTEM COMPATIBILITY</span>
            <h2>Integrate, Don't Rebuild.</h2>
            <p>
              StreamView connects with your verified data infrastructure to power real-time queries with zero lock-in.
            </p>
            <div style={{ marginTop: '20px' }}>
              <Link to="/integrations" className="landing-text-link">
                View Full Integration Specs & Connection Guides <ArrowRight size={15} />
              </Link>
            </div>
          </div>

          <div className="integration-list">
            <span>
              <b>PostgreSQL</b>
              <small>Persistent State (Verified)</small>
            </span>
            <span>
              <b>Redis</b>
              <small>Query Cache (Verified)</small>
            </span>
            <span>
              <b>Redpanda / Kafka</b>
              <small>Event Transport (Verified)</small>
            </span>
            <span>
              <b>REST APIs</b>
              <small>HTTP/JSON (Verified)</small>
            </span>
            <span>
              <b>gRPC Streaming</b>
              <small>Protobuf v3 (Verified)</small>
            </span>
            <span style={{ borderStyle: 'dashed', background: '#F9F8FD' }}>
              <b style={{ color: '#88849E' }}>MySQL CDC</b>
              <small style={{ color: '#B45309' }}>Planned Roadmap</small>
            </span>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4F: ENTERPRISE USE CASES
           ========================================================================= */}
        <section className="landing-section usecase-section" id="usecases">
          <div className="section-heading">
            <span className="section-eyebrow">ENTERPRISE APPLICATIONS</span>
            <h2>Powering Live Decisions<br /><span>Across Every Vertical.</span></h2>
            <p>From financial transaction auditing to IoT telemetry, StreamView delivers precomputed answers in milliseconds.</p>
          </div>

          <div className="usecase-grid" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))' }}>
            <article>
              <span>01 / FINANCIAL SYSTEMS</span>
              <h3>Transaction Analytics & Fraud Spikes</h3>
              <p>
                Maintain running balances, detect sudden velocity anomalies across credit card transactions, and compute customer risk scores on a continuous 5-minute sliding window.
              </p>
            </article>

            <article>
              <span>02 / E-COMMERCE & RETAIL</span>
              <h3>Live Inventory & Order Rate Trends</h3>
              <p>
                Track flash-sale order spikes, regional stock depletion rates, and checkout abandonment metrics in real time without bogging down transactional relational databases.
              </p>
            </article>

            <article>
              <span>03 / REAL-TIME BUSINESS INTELLIGENCE</span>
              <h3>Executive Operational Dashboards</h3>
              <p>
                Feed live charts, conversions, and revenue metrics directly to management dashboards without polling long-running analytical warehouses.
              </p>
            </article>

            <article>
              <span>04 / IOT & FLEET TELEMETRY</span>
              <h3>Device Health & Temperature Windows</h3>
              <p>
                Aggregate sensor readings, track average battery consumption, and isolate anomalous hardware spikes using tumbling temporal windows with late-event watermarks.
              </p>
            </article>

            <article>
              <span>05 / APPLICATION ANALYTICS</span>
              <h3>User Engagement & Funnel Progression</h3>
              <p>
                Monitor user sign-up steps, active sessions, and live product interactions continuously to trigger personalized customer notifications.
              </p>
            </article>

            <article>
              <span>06 / ENTERPRISE DATA PROCESSING</span>
              <h3>Reliable Dead Letter & Replay Pipelines</h3>
              <p>
                Quarantine malformed payloads in the Dead Letter Queue, evolve schemas safely, and replay historical stream segments with deterministic accuracy.
              </p>
            </article>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4G: PRODUCT PREVIEW WALKTHROUGH
           ========================================================================= */}
        <section className="product-section" id="product">
          <div className="product-copy">
            <span className="section-eyebrow">THE OPERATOR DASHBOARD</span>
            <h2>Built For Builders<br /><span>And Operators.</span></h2>
            <p>
              Inspect streams, configure materialized views, run SQL queries in the interactive workbench, and monitor engine throughput from one cohesive interface.
            </p>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', margin: '20px 0 24px' }}>
              {[
                { id: 'streams', label: 'Streams & Event History' },
                { id: 'views', label: 'Materialized Views Manager' },
                { id: 'workbench', label: 'Interactive SQL Workbench' },
                { id: 'monitoring', label: 'Engine Observability & Health' },
                { id: 'pipeline', label: 'Visual Pipeline Builder' },
              ].map((tab) => (
                <button
                  key={tab.id}
                  onClick={() => setActivePreviewTab(tab.id as any)}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    padding: '10px 14px',
                    borderRadius: '8px',
                    border: '1px solid',
                    borderColor: activePreviewTab === tab.id ? '#713CEB' : '#E4E1F1',
                    background: activePreviewTab === tab.id ? '#F5F1FF' : '#FFFFFF',
                    color: activePreviewTab === tab.id ? '#713CEB' : '#55516C',
                    fontWeight: activePreviewTab === tab.id ? 700 : 500,
                    fontSize: '13px',
                    cursor: 'pointer',
                    textAlign: 'left',
                    transition: 'all 0.15s',
                  }}
                >
                  <span>{tab.label}</span>
                  {activePreviewTab === tab.id && <Check size={16} />}
                </button>
              ))}
            </div>

            <button onClick={handleOpenDashboard} className="landing-button landing-button-small" style={{ cursor: 'pointer' }}>
              Open Live Dashboard <ArrowRight size={14} />
            </button>
          </div>

          <div className="product-image-frame">
            <img src="/StreamView.png" alt="StreamView product dashboard live walkthrough preview" loading="lazy" />
            <div className="product-image-caption">
              <span className="live-dot" /> Live UI Preview: <strong>{activePreviewTab.toUpperCase()} MODULE</strong>
              <span>Precomputed aggregates ready</span>
            </div>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4H: PERFORMANCE AND ARCHITECTURE
           ========================================================================= */}
        <section className="landing-section" id="architecture" style={{ background: '#F8F7FC' }}>
          <div className="section-heading">
            <span className="section-eyebrow">ARCHITECTURE DEEP DIVE</span>
            <h2>Engineered For Microsecond Latency<br /><span>And Zero Recomputation.</span></h2>
            <p>
              Understand how StreamView manages stream watermarks, in-memory accumulator states, and automatic checkpointing to PostgreSQL.
            </p>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '20px' }}>
            <div style={{ background: '#FFFFFF', padding: '28px', borderRadius: '12px', border: '1px solid #E4E1F1' }}>
              <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', letterSpacing: '0.08em' }}>STEP 01</span>
              <h3 style={{ fontSize: '17px', color: '#17162F', margin: '8px 0 10px' }}>Durable Event Ingestion</h3>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: 0 }}>
                Events enter via REST or gRPC and optionally land in Redpanda/Kafka topics. Idempotency keys prevent duplicate processing.
              </p>
            </div>
            <div style={{ background: '#FFFFFF', padding: '28px', borderRadius: '12px', border: '1px solid #E4E1F1' }}>
              <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', letterSpacing: '0.08em' }}>STEP 02</span>
              <h3 style={{ fontSize: '17px', color: '#17162F', margin: '8px 0 10px' }}>In-Memory Incremental Engine</h3>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: 0 }}>
                The engine routes events through registered view pipelines. Accumulator structs update in memory with zero table scans.
              </p>
            </div>
            <div style={{ background: '#FFFFFF', padding: '28px', borderRadius: '12px', border: '1px solid #E4E1F1' }}>
              <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', letterSpacing: '0.08em' }}>STEP 03</span>
              <h3 style={{ fontSize: '17px', color: '#17162F', margin: '8px 0 10px' }}>PostgreSQL Checkpointing</h3>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: 0 }}>
                State accumulators flush periodically to PostgreSQL. On server reboot or failover, states restore automatically.
              </p>
            </div>
            <div style={{ background: '#FFFFFF', padding: '28px', borderRadius: '12px', border: '1px solid #E4E1F1' }}>
              <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', letterSpacing: '0.08em' }}>STEP 04</span>
              <h3 style={{ fontSize: '17px', color: '#17162F', margin: '8px 0 10px' }}>Sub-Millisecond Query Layer</h3>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6, margin: 0 }}>
                Applications query <code>/api/v1/views/{'{id}'}/data</code> and receive immediate answers cached in Redis with sub-millisecond roundtrips.
              </p>
            </div>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4I: CUSTOMER TESTIMONIALS CAROUSEL
           ========================================================================= */}
        <section className="stories-section" id="stories">
          <span className="section-eyebrow">CUSTOMER FEEDBACK</span>
          <h2>Made For Teams That<br /><span>Care About Fresh Data.</span></h2>

          <div
            style={{
              maxWidth: '680px',
              margin: '36px auto 0',
              background: '#FFFFFF',
              borderRadius: '16px',
              padding: '36px',
              border: '1px solid #E4E1F1',
              boxShadow: '0 8px 30px rgba(0,0,0,0.04)',
              textAlign: 'left',
              position: 'relative',
            }}
          >
            <span style={{ color: '#713CEB', fontSize: '48px', lineHeight: 0.8, display: 'block', marginBottom: '12px' }}>“</span>
            <p style={{ fontSize: '16px', color: '#17162F', lineHeight: 1.7, fontStyle: 'italic', margin: '0 0 24px' }}>
              {testimonials[currentTestimonial].quote}
            </p>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <strong style={{ display: 'block', fontSize: '15px', color: '#17162F' }}>
                  {testimonials[currentTestimonial].author}
                </strong>
                <span style={{ fontSize: '12px', color: '#77758F' }}>
                  {testimonials[currentTestimonial].role} · <strong>{testimonials[currentTestimonial].company}</strong>
                </span>
              </div>

              <div style={{ display: 'flex', gap: '8px' }}>
                <button
                  onClick={() => setCurrentTestimonial((prev) => (prev > 0 ? prev - 1 : testimonials.length - 1))}
                  style={{ width: '36px', height: '36px', borderRadius: '50%', border: '1px solid #E4E1F1', background: '#fff', cursor: 'pointer', display: 'grid', placeItems: 'center' }}
                  aria-label="Previous testimonial"
                >
                  <ChevronLeft size={16} />
                </button>
                <button
                  onClick={() => setCurrentTestimonial((prev) => (prev < testimonials.length - 1 ? prev + 1 : 0))}
                  style={{ width: '36px', height: '36px', borderRadius: '50%', border: '1px solid #E4E1F1', background: '#fff', cursor: 'pointer', display: 'grid', placeItems: 'center' }}
                  aria-label="Next testimonial"
                >
                  <ChevronRight size={16} />
                </button>
              </div>
            </div>

            <div style={{ marginTop: '16px', paddingTop: '12px', borderTop: '1px dashed #E4E1F1', fontSize: '11px', color: '#9E9BB3' }}>
              Note: Preview customer testimonials represent benchmark usage and architectural feedback.
            </div>
          </div>
        </section>

        {/* =========================================================================
            SECTION 4J: PRICING SECTION (DIRECT CHECKOUT INTEGRATION)
           ========================================================================= */}
        <section className="landing-section pricing-section" id="pricing">
          <div className="section-heading">
            <span className="section-eyebrow">SIMPLE & TRANSPARENT PRICING</span>
            <h2>Plans Built To Fit<br /><span>Your Workload Scale.</span></h2>
            <p>
              Choose a plan to activate your streaming workspace. Upgrade, downgrade, or cancel anytime.
            </p>

            {/* Billing Toggle Switch */}
            <div style={{ display: 'inline-flex', alignItems: 'center', background: '#F0EFFB', padding: '4px', borderRadius: '24px', marginTop: '20px' }}>
              <button
                onClick={() => setPricingCycle('monthly')}
                style={{
                  border: 'none',
                  background: pricingCycle === 'monthly' ? '#713CEB' : 'transparent',
                  color: pricingCycle === 'monthly' ? '#FFFFFF' : '#77758F',
                  padding: '6px 18px',
                  borderRadius: '20px',
                  fontWeight: 700,
                  fontSize: '12px',
                  cursor: 'pointer',
                }}
              >
                Monthly Billing
              </button>
              <button
                onClick={() => setPricingCycle('yearly')}
                style={{
                  border: 'none',
                  background: pricingCycle === 'yearly' ? '#713CEB' : 'transparent',
                  color: pricingCycle === 'yearly' ? '#FFFFFF' : '#77758F',
                  padding: '6px 18px',
                  borderRadius: '20px',
                  fontWeight: 700,
                  fontSize: '12px',
                  cursor: 'pointer',
                  display: 'flex',
                  alignItems: 'center',
                  gap: '6px',
                }}
              >
                Annual Billing
                <span style={{ background: pricingCycle === 'yearly' ? '#FFFFFF' : '#DCFCE7', color: pricingCycle === 'yearly' ? '#713CEB' : '#15803D', fontSize: '9px', padding: '2px 6px', borderRadius: '8px', fontWeight: 800 }}>
                  SAVE 17%
                </span>
              </button>
            </div>
          </div>

          <div className="pricing-grid" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: '20px' }}>
            {(plans.length > 0 ? plans : [
              { id: 'free', name: 'Free Developer', price_monthly_inr: 0, price_yearly_inr: 0, max_streams: 2, max_views: 3, max_events_per_sec: 1000, features: ['Up to 2 active streams', 'Up to 3 materialized views', '1,000 events/sec', 'Continuous SQL queries', 'Community support'] },
              { id: 'starter', name: 'Starter', price_monthly_inr: 3999, price_yearly_inr: 39990, max_streams: 10, max_views: 20, max_events_per_sec: 25000, features: ['Up to 10 active streams', 'Up to 20 materialized views', '25,000 events/sec', 'Event Replay & DLQ', 'Email & Webhook alerts'] },
              { id: 'pro', name: 'Professional', price_monthly_inr: 9999, price_yearly_inr: 99990, max_streams: 50, max_views: 100, max_events_per_sec: 100000, features: ['Up to 50 active streams', 'Up to 100 materialized views', '100,000 events/sec', 'Query Profiler & Schema Registry', 'Priority 24/7 support'] },
              { id: 'enterprise', name: 'Enterprise', price_monthly_inr: 29999, price_yearly_inr: 299990, max_streams: -1, max_views: -1, max_events_per_sec: -1, features: ['Unlimited streams & views', 'Custom throughput SLAs', 'Dedicated cluster', 'SAML SSO & audit logs'] },
            ]).map((plan) => {
              const isPopular = plan.id === 'pro';
              const price = pricingCycle === 'yearly' ? plan.price_yearly_inr : plan.price_monthly_inr;
              return (
                <article
                  key={plan.id}
                  className={`pricing-card ${isPopular ? 'pricing-card-featured' : ''}`}
                  style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}
                >
                  <div>
                    {isPopular && <span className="pricing-badge">MOST POPULAR</span>}
                    <span className="pricing-name">{plan.name}</span>
                    <div className="pricing-price">
                      {price === 0 ? 'Free' : `₹${price.toLocaleString()}`}
                      {price > 0 && <small style={{ fontSize: '12px', color: '#77758F' }}>/{pricingCycle === 'yearly' ? 'yr' : 'mo'}</small>}
                    </div>
                    <p>{plan.id === 'free' ? 'Ideal for exploring continuous streaming views.' : plan.id === 'starter' ? 'For production apps and growing event streams.' : plan.id === 'pro' ? 'For scaling workloads with high throughput.' : 'Dedicated infrastructure and custom SLAs.'}</p>
                    <ul style={{ margin: '16px 0 24px' }}>
                      {plan.features?.map((feat, fidx) => (
                        <li key={fidx}><Check size={14} color="#16A34A" /> {feat}</li>
                      ))}
                    </ul>
                  </div>

                  <Link
                    to="/pricing"
                    className={`landing-button landing-button-full ${!isPopular ? 'landing-button-outline' : ''}`}
                  >
                    Choose {plan.name} <ArrowRight size={14} />
                  </Link>
                </article>
              );
            })}
          </div>

          <p className="pricing-disclaimer">
            All plans include SSL encryption, persistent PostgreSQL state storage, and tenant-level access controls.
          </p>
        </section>

        {/* =========================================================================
            SECTION 4K: SECURITY & COMPLIANCE SECTION
           ========================================================================= */}
        <section className="security-section" id="security">
          <div className="security-icon"><LockKeyhole size={24} /></div>
          <div>
            <span className="section-eyebrow">ENTERPRISE SECURITY & ISOLATION</span>
            <h2>Engineered With Boundaries In Mind.</h2>
            <p>
              StreamView scopes all operations to the authenticated workspace UUID. Passwords use Bcrypt hashing, sessions use HttpOnly cookies with automatic rotation, and API keys are stored as cryptographically secure SHA-256 hashes.
            </p>
          </div>
          <Link to="/security" className="security-link">
            Read Security Whitepaper <ArrowRight size={15} />
          </Link>
        </section>

        {/* =========================================================================
            SECTION 4L: DOCUMENTATION & FAQ ACCORDION
           ========================================================================= */}
        <section className="landing-section faq-section" id="faq">
          <div className="faq-heading">
            <span className="section-eyebrow">ANSWERS UP FRONT</span>
            <h2>Frequently Asked<br /><span>Questions.</span></h2>
            <p style={{ color: '#77758F', fontSize: '13px', lineHeight: 1.6, margin: '14px 0 20px' }}>
              Everything you need to know about the engine, continuous SQL syntax, deployment, and billing.
            </p>
            <Link to="/docs" style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', color: '#713CEB', fontSize: '13px', fontWeight: 700 }}>
              Read Full Developer Guides <ArrowRight size={14} />
            </Link>
          </div>

          <div className="faq-list">
            {faqCategories.map((cat, catIdx) => (
              <div key={catIdx} style={{ marginBottom: '24px' }}>
                <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', letterSpacing: '0.08em', textTransform: 'uppercase', display: 'block', marginBottom: '10px' }}>
                  {cat.title}
                </span>
                {cat.questions.map((item, qIdx) => {
                  const key = `${catIdx}-${qIdx}`;
                  const isOpen = Boolean(faqOpen[key]);
                  return (
                    <details
                      key={qIdx}
                      open={isOpen}
                      onToggle={(e) => {
                        const target = e.target as HTMLDetailsElement;
                        setFaqOpen((prev) => ({ ...prev, [key]: target.open }));
                      }}
                    >
                      <summary>
                        <span>{item.q}</span>
                        <ChevronDown size={18} />
                      </summary>
                      <p>{item.a}</p>
                    </details>
                  );
                })}
              </div>
            ))}
          </div>
        </section>

        {/* =========================================================================
            SECTION 4M: FINAL CTA AND FOOTER
           ========================================================================= */}
        <section className="final-cta">
          <div className="cta-decoration"><span /><span /><span /></div>
          <span className="section-eyebrow">GET STARTED TODAY</span>
          <h2>Your Data. Your Streams.<br />Real-Time Intelligence.</h2>
          <p>
            Turn event streams into queryable materialized views in minutes with the infrastructure you already trust.
          </p>
          <div style={{ display: 'flex', justifyContent: 'center', gap: '14px', flexWrap: 'wrap', marginTop: '24px' }}>
            <Link to="/register" className="landing-button landing-button-light" style={{ padding: '14px 28px', fontSize: '14px' }}>
              Start Free Developer Tier <ArrowRight size={16} />
            </Link>
            <button
              onClick={handleOpenDashboard}
              className="landing-button"
              style={{ background: 'rgba(255,255,255,0.15)', border: '1px solid rgba(255,255,255,0.3)', cursor: 'pointer' }}
            >
              Explore StreamView
            </button>
          </div>
        </section>
      </main>

      {/* Enterprise Multi-Column Footer */}
      <footer className="landing-footer" style={{ borderTop: '1px solid #ECEAF5', padding: '60px clamp(20px, 6vw, 100px) 30px' }}>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', gap: '36px', width: '100%', marginBottom: '40px' }}>
          <div>
            <Link to="/" className="landing-brand" style={{ marginBottom: '14px', display: 'inline-flex' }}>
              <span className="landing-brand-mark">S</span>
              <span>StreamView <span className="brand-cloud">Cloud</span></span>
            </Link>
            <p style={{ fontSize: '12px', color: '#77758F', lineHeight: 1.6, maxWidth: '240px' }}>
              Continuous stream processing and sub-millisecond queryable materialized views.
            </p>
          </div>

          <div>
            <strong style={{ fontSize: '13px', color: '#17162F', display: 'block', marginBottom: '12px' }}>Product</strong>
            <ul style={{ listStyle: 'none', padding: 0, margin: 0, fontSize: '12px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <li><a href="#features">Features</a></li>
              <li><a href="#how-it-works">How It Works</a></li>
              <li><Link to="/integrations">Integrations</Link></li>
              <li><Link to="/pricing">Pricing Plans</Link></li>
              <li><button onClick={handleOpenDashboard} style={{ background: 'none', border: 'none', padding: 0, color: '#713CEB', fontWeight: 700, cursor: 'pointer', fontSize: '12px' }}>Open Dashboard</button></li>
            </ul>
          </div>

          <div>
            <strong style={{ fontSize: '13px', color: '#17162F', display: 'block', marginBottom: '12px' }}>Solutions</strong>
            <ul style={{ listStyle: 'none', padding: 0, margin: 0, fontSize: '12px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <li><a href="#usecases">Financial Analytics</a></li>
              <li><a href="#usecases">E-Commerce Processing</a></li>
              <li><a href="#usecases">Real-Time BI</a></li>
              <li><a href="#usecases">IoT Telemetry</a></li>
              <li><a href="#usecases">Enterprise Ingestion</a></li>
            </ul>
          </div>

          <div>
            <strong style={{ fontSize: '13px', color: '#17162F', display: 'block', marginBottom: '12px' }}>Developers & Docs</strong>
            <ul style={{ listStyle: 'none', padding: 0, margin: 0, fontSize: '12px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <li><Link to="/docs">Quickstart Guide</Link></li>
              <li><Link to="/docs">Continuous SQL Reference</Link></li>
              <li><Link to="/docs">REST APIs</Link></li>
              <li><Link to="/docs">gRPC Protocol</Link></li>
              <li><a href="https://github.com/sriinathh/StreamView" target="_blank" rel="noreferrer">GitHub Repository</a></li>
            </ul>
          </div>

          <div>
            <strong style={{ fontSize: '13px', color: '#17162F', display: 'block', marginBottom: '12px' }}>Company & Security</strong>
            <ul style={{ listStyle: 'none', padding: 0, margin: 0, fontSize: '12px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <li><Link to="/security">Security Architecture</Link></li>
              <li><Link to="/login">Sign In</Link></li>
              <li><Link to="/register">Create Workspace</Link></li>
              <li><a href="mailto:support@streamview.cloud">Contact Support</a></li>
            </ul>
          </div>
        </div>

        <small style={{ width: '100%', paddingTop: '20px', borderTop: '1px solid #ECEAF5', display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '10px' }}>
          <span>© {currentYear} StreamView Cloud. All rights reserved.</span>
          <span>Engineered with Go, React, PostgreSQL & Redpanda.</span>
        </small>
      </footer>
    </div>
  );
};
