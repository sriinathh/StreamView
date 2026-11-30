import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, BookOpen, Code2, Radio, Sparkles, Terminal } from 'lucide-react';
import './landing.css';

export const DocsPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState<'quickstart' | 'sql' | 'rest' | 'grpc'>('quickstart');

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
          <Link to="/pricing" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Pricing</Link>
          <Link to="/integrations" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Integrations</Link>
          <Link to="/security" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Security</Link>
          <Link to="/app" className="landing-button landing-button-small">
            Open Dashboard <ArrowRight size={14} />
          </Link>
        </div>
      </header>

      <main style={{ padding: '40px clamp(20px, 6vw, 100px) 100px', maxWidth: '1380px', margin: '0 auto' }}>
        <div style={{ display: 'grid', gridTemplateColumns: '260px 1fr', gap: '32px', alignItems: 'start' }}>
          {/* Docs Sidebar Nav */}
          <aside style={{ background: '#FFFFFF', borderRadius: '12px', padding: '16px', border: '1px solid #E4E1F1', position: 'sticky', top: '90px' }}>
            <span style={{ fontSize: '11px', fontWeight: 800, color: '#77758F', textTransform: 'uppercase', letterSpacing: '0.08em', padding: '8px 12px', display: 'block' }}>
              Documentation Guide
            </span>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              {[
                { id: 'quickstart', label: '1. Getting Started', icon: Sparkles },
                { id: 'sql', label: '2. Continuous SQL Reference', icon: Code2 },
                { id: 'rest', label: '3. REST API Documentation', icon: Terminal },
                { id: 'grpc', label: '4. gRPC Streaming Guide', icon: Radio },
              ].map(({ id, label, icon: Icon }) => (
                <button
                  key={id}
                  onClick={() => setActiveTab(id as any)}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: '10px',
                    width: '100%',
                    padding: '10px 12px',
                    borderRadius: '8px',
                    border: 'none',
                    background: activeTab === id ? '#EEE7FF' : 'transparent',
                    color: activeTab === id ? '#713CEB' : '#55516C',
                    fontWeight: activeTab === id ? 700 : 500,
                    fontSize: '13px',
                    cursor: 'pointer',
                    textAlign: 'left',
                    transition: 'all 0.15s',
                  }}
                >
                  <Icon size={16} />
                  <span>{label}</span>
                </button>
              ))}
            </div>
            <div style={{ marginTop: '20px', paddingTop: '16px', borderTop: '1px solid #ECEAF5' }}>
              <Link to="/app" style={{ display: 'block', fontSize: '12px', color: '#713CEB', fontWeight: 700, padding: '4px 12px' }}>
                Launch SQL Workbench →
              </Link>
            </div>
          </aside>

          {/* Docs Content Area */}
          <article style={{ background: '#FFFFFF', borderRadius: '16px', padding: '40px', border: '1px solid #E4E1F1', boxShadow: '0 4px 20px rgba(0,0,0,0.02)' }}>
            {activeTab === 'quickstart' && (
              <div>
                <span className="hero-kicker"><BookOpen size={13} /> QUICKSTART TUTORIAL</span>
                <h1 style={{ fontSize: '32px', fontWeight: 800, color: '#17162F', margin: '8px 0 16px' }}>
                  Getting Started with StreamView Cloud
                </h1>
                <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.7, margin: '0 0 28px' }}>
                  Follow this 4-step walkthrough to register a stream, ingest sample event payloads, define a continuous SQL materialized view, and query real-time aggregated metrics.
                </p>

                <div style={{ display: 'flex', flexDirection: 'column', gap: '30px' }}>
                  <div>
                    <h3 style={{ fontSize: '16px', fontWeight: 700, color: '#17162F', marginBottom: '8px' }}>
                      Step 1: Register an Event Stream
                    </h3>
                    <p style={{ fontSize: '13px', color: '#77758F', margin: '0 0 10px' }}>
                      A stream represents an event topic or entity. Register a stream with field definitions:
                    </p>
                    <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`curl -X POST http://localhost:8080/api/v1/streams \\
  -H "Content-Type: application/json" \\
  -d '{
    "name": "ecommerce_orders",
    "description": "Incoming retail transactions",
    "source": "api"
  }'`}
                    </pre>
                  </div>

                  <div>
                    <h3 style={{ fontSize: '16px', fontWeight: 700, color: '#17162F', marginBottom: '8px' }}>
                      Step 2: Ingest JSON Events
                    </h3>
                    <p style={{ fontSize: '13px', color: '#77758F', margin: '0 0 10px' }}>
                      Publish events into the stream via HTTP. Events are immediately processed into active materialized views:
                    </p>
                    <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`curl -X POST http://localhost:8080/api/v1/streams/ecommerce_orders/events \\
  -H "Content-Type: application/json" \\
  -d '{
    "payload": {
      "order_id": "ord_9182",
      "region": "us-east",
      "amount": 149.50,
      "user_id": "usr_301"
    }
  }'`}
                    </pre>
                  </div>

                  <div>
                    <h3 style={{ fontSize: '16px', fontWeight: 700, color: '#17162F', marginBottom: '8px' }}>
                      Step 3: Define a Materialized View
                    </h3>
                    <p style={{ fontSize: '13px', color: '#77758F', margin: '0 0 10px' }}>
                      Create a view with SQL groupings and aggregations:
                    </p>
                    <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`CREATE MATERIALIZED VIEW regional_revenue AS
SELECT region, COUNT(*) AS total_orders, SUM(amount) AS total_revenue
FROM ecommerce_orders
GROUP BY region`}
                    </pre>
                  </div>

                  <div>
                    <h3 style={{ fontSize: '16px', fontWeight: 700, color: '#17162F', marginBottom: '8px' }}>
                      Step 4: Query the Live Result
                    </h3>
                    <p style={{ fontSize: '13px', color: '#77758F', margin: '0 0 10px' }}>
                      Read the precomputed view data in sub-millisecond response time:
                    </p>
                    <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`curl http://localhost:8080/api/v1/views/regional_revenue/data`}
                    </pre>
                  </div>
                </div>
              </div>
            )}

            {activeTab === 'sql' && (
              <div>
                <span className="hero-kicker"><Code2 size={13} /> STREAMVIEW SQL</span>
                <h1 style={{ fontSize: '32px', fontWeight: 800, color: '#17162F', margin: '8px 0 16px' }}>
                  Continuous SQL Syntax Reference
                </h1>
                <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.7, margin: '0 0 28px' }}>
                  StreamView supports continuous streaming SQL queries with incremental aggregate maintenance and event-time tumbling and sliding windows.
                </p>

                <h3 style={{ fontSize: '18px', fontWeight: 700, color: '#17162F', marginBottom: '12px' }}>
                  Supported Aggregate Functions
                </h3>
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '14px', marginBottom: '32px' }}>
                  {[
                    { fn: 'COUNT(*)', desc: 'Maintains running count of events' },
                    { fn: 'SUM(field)', desc: 'Incremental numeric summation' },
                    { fn: 'AVG(field)', desc: 'Maintains sum / count state' },
                    { fn: 'MIN(field)', desc: 'Minimum value across window' },
                    { fn: 'MAX(field)', desc: 'Maximum value across window' },
                  ].map(({ fn, desc }) => (
                    <div key={fn} style={{ background: '#F7F6FD', padding: '14px', borderRadius: '8px', border: '1px solid #E4E1F1' }}>
                      <code style={{ color: '#713CEB', fontWeight: 700, fontSize: '13px' }}>{fn}</code>
                      <p style={{ fontSize: '12px', color: '#77758F', margin: '4px 0 0' }}>{desc}</p>
                    </div>
                  ))}
                </div>

                <h3 style={{ fontSize: '18px', fontWeight: 700, color: '#17162F', marginBottom: '12px' }}>
                  Windowing Syntax
                </h3>
                <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`-- Tumbling 5-minute window
CREATE MATERIALIZED VIEW hourly_sales AS
SELECT region, SUM(amount) AS revenue
FROM transactions
WINDOW TUMBLING (INTERVAL '5 minutes')
GROUP BY region;

-- Sliding window with slide duration
CREATE MATERIALIZED VIEW sliding_traffic AS
SELECT service_name, COUNT(*) AS request_count
FROM http_logs
WINDOW SLIDING (INTERVAL '15 minutes', INTERVAL '1 minute')
GROUP BY service_name;`}
                </pre>
              </div>
            )}

            {activeTab === 'rest' && (
              <div>
                <span className="hero-kicker"><Terminal size={13} /> HTTP REST APIS</span>
                <h1 style={{ fontSize: '32px', fontWeight: 800, color: '#17162F', margin: '8px 0 16px' }}>
                  REST API Endpoints Reference
                </h1>
                <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.7, margin: '0 0 28px' }}>
                  All endpoints accept and return JSON. Authenticated requests use session cookies or <code>Authorization: Bearer &lt;api_key&gt;</code>.
                </p>

                <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
                  {[
                    { method: 'GET', path: '/api/v1/streams', desc: 'List all registered event streams in workspace' },
                    { method: 'POST', path: '/api/v1/streams', desc: 'Register a new event stream' },
                    { method: 'POST', path: '/api/v1/streams/{id}/events', desc: 'Ingest single JSON event payload' },
                    { method: 'GET', path: '/api/v1/views', desc: 'List all active materialized views' },
                    { method: 'POST', path: '/api/v1/views', desc: 'Create a materialized view with aggregate functions' },
                    { method: 'GET', path: '/api/v1/views/{id}/data', desc: 'Fetch precomputed materialized view rows' },
                    { method: 'POST', path: '/api/v1/query/execute', desc: 'Compile & execute StreamView continuous SQL' },
                    { method: 'GET', path: '/api/v1/observability', desc: 'System metrics, telemetry, and memory profile' },
                  ].map((ep, idx) => (
                    <div key={idx} style={{ padding: '14px 18px', borderRadius: '8px', border: '1px solid #E4E1F1', display: 'flex', alignItems: 'center', gap: '14px', background: '#FAFAFF' }}>
                      <span style={{ fontSize: '11px', fontWeight: 800, padding: '3px 8px', borderRadius: '4px', background: ep.method === 'GET' ? '#DCFCE7' : '#EEE7FF', color: ep.method === 'GET' ? '#15803D' : '#713CEB' }}>
                        {ep.method}
                      </span>
                      <code style={{ fontSize: '13px', fontWeight: 700, color: '#17162F', fontFamily: 'monospace' }}>{ep.path}</code>
                      <span style={{ marginLeft: 'auto', fontSize: '12px', color: '#77758F' }}>{ep.desc}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {activeTab === 'grpc' && (
              <div>
                <span className="hero-kicker"><Radio size={13} /> HIGH-SPEED PROTOBUF</span>
                <h1 style={{ fontSize: '32px', fontWeight: 800, color: '#17162F', margin: '8px 0 16px' }}>
                  gRPC Streaming Protocol Guide
                </h1>
                <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.7, margin: '0 0 28px' }}>
                  For high-frequency stream workloads exceeding 50,000 events/sec, connect directly to StreamView's multiplexed gRPC service on port 50051.
                </p>

                <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', fontFamily: 'monospace' }}>
{`syntax = "proto3";

package streamview.v1;

service StreamViewService {
  rpc IngestEvent (IngestEventRequest) returns (IngestEventResponse);
  rpc IngestStream (stream IngestEventRequest) returns (stream IngestEventResponse);
  rpc QueryView (QueryViewRequest) returns (QueryViewResponse);
}

message IngestEventRequest {
  string stream_id = 1;
  bytes payload_json = 2;
  int64 event_time_unix_ms = 3;
}

message IngestEventResponse {
  string event_id = 1;
  string status = 2;
}`}
                </pre>
              </div>
            )}
          </article>
        </div>
      </main>
    </div>
  );
};
