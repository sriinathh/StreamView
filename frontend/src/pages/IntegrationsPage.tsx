import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, Copy, Database, ExternalLink } from 'lucide-react';
import './landing.css';

interface Integration {
  id: string;
  name: string;
  category: 'Storage' | 'Cache' | 'Streaming' | 'Protocol' | 'Upcoming';
  status: 'supported' | 'planned';
  description: string;
  details: string;
  envSnippet: string;
  codeSnippet: string;
}

const integrations: Integration[] = [
  {
    id: 'postgres',
    name: 'PostgreSQL',
    category: 'Storage',
    status: 'supported',
    description: 'Durable relational persistence for stream metadata, view schemas, and recovered aggregate states.',
    details: 'Supports PostgreSQL 14+, AWS RDS, Supabase, and Google Cloud SQL. Automatic migrations run on boot.',
    envSnippet: `POSTGRES_HOST=localhost
POSTGRES_PORT=5432
POSTGRES_USER=streamview_user
POSTGRES_PASSWORD=your_secure_password
POSTGRES_DB=streamview_dev
POSTGRES_SSLMODE=disable`,
    codeSnippet: `// Connect PostgreSQL via pgx connection pool
db, err := sql.Open("pgx", cfg.Database.DSN())
if err != nil {
    log.Fatal("PostgreSQL connection error: ", err)
}`,
  },
  {
    id: 'redis',
    name: 'Redis',
    category: 'Cache',
    status: 'supported',
    description: 'Low-latency distributed cache coordination and sub-millisecond query response caching.',
    details: 'Compatible with standalone Redis, Redis Cluster, Upstash, and AWS ElastiCache.',
    envSnippet: `REDIS_HOST=localhost
REDIS_PORT=6380
REDIS_PASSWORD=
REDIS_DB=0
REDIS_ENABLED=true`,
    codeSnippet: `// Redis client initialization with ping verification
rdb := redis.NewClient(&redis.Options{
    Addr: "localhost:6380",
})
err := rdb.Ping(ctx).Err()`,
  },
  {
    id: 'redpanda',
    name: 'Redpanda / Apache Kafka',
    category: 'Streaming',
    status: 'supported',
    description: 'High-throughput, durable distributed event log for horizontal multi-partition consumer groups.',
    details: 'Drop-in compatible with Redpanda, Apache Kafka 2.8+, Confluent Cloud, and AWS MSK.',
    envSnippet: `KAFKA_BROKERS=localhost:9092
KAFKA_TOPIC=streamview.events
KAFKA_GROUP_ID=streamview-engine-group
BROKER_ENABLED=true`,
    codeSnippet: `// Publishing events to Redpanda / Kafka
writer := &kafka.Writer{
    Addr:     kafka.TCP("localhost:9092"),
    Topic:    "streamview.events",
    Balancer: &kafka.LeastBytes{},
}`,
  },
  {
    id: 'rest',
    name: 'REST API',
    category: 'Protocol',
    status: 'supported',
    description: 'RESTful HTTP JSON endpoints for stream creation, event ingestion, and query execution.',
    details: 'Standard HTTP/1.1 and HTTP/2 endpoints with workspace authorization cookies or Bearer tokens.',
    envSnippet: `SERVER_HOST=0.0.0.0
PORT=8080
CORS_ALLOWED_ORIGINS=http://localhost:5173`,
    codeSnippet: `curl -X POST http://localhost:8080/api/v1/streams/sensor-events/events \\
  -H "Content-Type: application/json" \\
  -d '{"payload": {"device_id": "sensor-104", "temp": 28.4}}'`,
  },
  {
    id: 'grpc',
    name: 'gRPC',
    category: 'Protocol',
    status: 'supported',
    description: 'High-performance bidirectional protobuf streaming for high-frequency low-overhead ingestion.',
    details: 'Standard Protocol Buffers v3 contract with multiplexed HTTP/2 streaming on port 50051.',
    envSnippet: `GRPC_PORT=50051`,
    codeSnippet: `// Connect gRPC Ingestion Client
conn, err := grpc.Dial("localhost:50051", grpc.WithInsecure())
client := pb.NewStreamViewServiceClient(conn)
stream, err := client.IngestStream(context.Background())`,
  },
  {
    id: 'mysql',
    name: 'MySQL (Change Data Capture)',
    category: 'Upcoming',
    status: 'planned',
    description: 'Binlog CDC streaming to mirror MySQL row updates into real-time materialized views.',
    details: 'Planned support for MySQL 8.0+ Debezium CDC and AWS Aurora MySQL.',
    envSnippet: `# Planned for Q1
MYSQL_CDC_ENABLED=false
MYSQL_HOST=localhost`,
    codeSnippet: `// Planned CDC Connector
// Automatically registers stream from MySQL binlog changes`,
  },
  {
    id: 'snowflake',
    name: 'Snowflake Sink',
    category: 'Upcoming',
    status: 'planned',
    description: 'Continuous batch and streaming export of precomputed views into Snowflake tables.',
    details: 'Planned support for Snowpipe Streaming API.',
    envSnippet: `# Planned for Q2
SNOWFLAKE_ACCOUNT=xy12345
SNOWFLAKE_WAREHOUSE=COMPUTE_WH`,
    codeSnippet: `// Planned Snowflake Pipe Sink`,
  },
];

export const IntegrationsPage: React.FC = () => {
  const [selectedIntegration, setSelectedIntegration] = useState<Integration>(integrations[0]);
  const [filter, setFilter] = useState<'all' | 'supported' | 'planned'>('all');
  const [copied, setCopied] = useState(false);

  const filtered = integrations.filter((item) => {
    if (filter === 'all') return true;
    return item.status === filter;
  });

  const copyText = (text: string) => {
    navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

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
          <Link to="/security" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Security</Link>
          <Link to="/docs" style={{ color: '#66637C', fontSize: '13px', fontWeight: 600 }}>Docs</Link>
          <Link to="/app" className="landing-button landing-button-small">
            Open Dashboard <ArrowRight size={14} />
          </Link>
        </div>
      </header>

      <main style={{ padding: '60px clamp(20px, 8vw, 120px) 100px', maxWidth: '1320px', margin: '0 auto' }}>
        <div style={{ textAlign: 'center', maxWidth: '750px', margin: '0 auto 50px' }}>
          <div className="hero-kicker" style={{ justifyContent: 'center' }}>
            <Database size={14} /> ECOSYSTEM & INFRASTRUCTURE
          </div>
          <h1 style={{ fontSize: 'clamp(36px, 5vw, 52px)', fontWeight: 800, color: '#17162F', letterSpacing: '-0.04em', margin: '12px 0' }}>
            Integrate With Your Existing Event Architecture
          </h1>
          <p style={{ color: '#77758F', fontSize: '15px', lineHeight: 1.7 }}>
            StreamView adds a fast, queryable read layer on top of your current databases and message brokers—without replacing your tech stack.
          </p>

          {/* Filter pills */}
          <div style={{ display: 'flex', justifyContent: 'center', gap: '10px', marginTop: '24px' }}>
            {(['all', 'supported', 'planned'] as const).map((tab) => (
              <button
                key={tab}
                onClick={() => setFilter(tab)}
                style={{
                  border: '1px solid',
                  borderColor: filter === tab ? '#713CEB' : '#E4E1F1',
                  background: filter === tab ? '#713CEB' : '#FFFFFF',
                  color: filter === tab ? '#FFFFFF' : '#77758F',
                  padding: '6px 16px',
                  borderRadius: '20px',
                  fontSize: '12px',
                  fontWeight: 700,
                  cursor: 'pointer',
                  textTransform: 'capitalize',
                  transition: 'all 0.15s',
                }}
              >
                {tab === 'all' ? 'All Integrations' : tab === 'supported' ? 'Verified & Supported' : 'Planned / Roadmap'}
              </button>
            ))}
          </div>
        </div>

        {/* Master-Detail Integrations View */}
        <div style={{ display: 'grid', gridTemplateColumns: 'minmax(280px, 1fr) 1.5fr', gap: '28px', alignItems: 'start' }}>
          {/* List column */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
            {filtered.map((item) => {
              const active = selectedIntegration.id === item.id;
              return (
                <div
                  key={item.id}
                  onClick={() => setSelectedIntegration(item)}
                  style={{
                    background: '#FFFFFF',
                    borderRadius: '12px',
                    padding: '18px 20px',
                    border: active ? '2px solid #713CEB' : '1px solid #E4E1F1',
                    cursor: 'pointer',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    boxShadow: active ? '0 8px 20px rgba(113, 60, 235, 0.1)' : '0 2px 6px rgba(0,0,0,0.02)',
                    transition: 'all 0.15s',
                  }}
                >
                  <div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '4px' }}>
                      <strong style={{ fontSize: '16px', color: '#17162F' }}>{item.name}</strong>
                      <span
                        style={{
                          fontSize: '10px',
                          fontWeight: 800,
                          padding: '2px 8px',
                          borderRadius: '12px',
                          background: item.status === 'supported' ? '#DCFCE7' : '#FEF3C7',
                          color: item.status === 'supported' ? '#15803D' : '#B45309',
                          textTransform: 'uppercase',
                        }}
                      >
                        {item.status}
                      </span>
                    </div>
                    <span style={{ fontSize: '12px', color: '#77758F' }}>{item.category}</span>
                  </div>
                  <ArrowRight size={16} color={active ? '#713CEB' : '#9E9BB3'} />
                </div>
              );
            })}
          </div>

          {/* Details & Code Guide Column */}
          <div style={{ background: '#FFFFFF', borderRadius: '16px', padding: '32px', border: '1px solid #E4E1F1', boxShadow: '0 8px 30px rgba(0,0,0,0.03)' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', borderBottom: '1px solid #ECEAF5', paddingBottom: '20px', marginBottom: '24px' }}>
              <div>
                <span style={{ fontSize: '11px', fontWeight: 800, color: '#713CEB', textTransform: 'uppercase', letterSpacing: '0.08em' }}>
                  {selectedIntegration.category} CONNECTOR
                </span>
                <h2 style={{ fontSize: '26px', fontWeight: 800, color: '#17162F', margin: '4px 0 8px' }}>
                  {selectedIntegration.name}
                </h2>
                <p style={{ fontSize: '14px', color: '#55516C', lineHeight: 1.6, margin: 0 }}>
                  {selectedIntegration.description}
                </p>
              </div>
            </div>

            <div style={{ marginBottom: '24px' }}>
              <h4 style={{ fontSize: '13px', fontWeight: 800, color: '#17162F', textTransform: 'uppercase', letterSpacing: '0.05em', marginBottom: '8px' }}>
                Compatibility & Architecture Details
              </h4>
              <p style={{ fontSize: '13px', color: '#77758F', lineHeight: 1.6 }}>
                {selectedIntegration.details}
              </p>
            </div>

            {/* Environment Config Snippet */}
            <div style={{ marginBottom: '24px' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
                <span style={{ fontSize: '12px', fontWeight: 700, color: '#17162F' }}>Configuration (.env)</span>
                <button
                  onClick={() => copyText(selectedIntegration.envSnippet)}
                  style={{ background: 'none', border: 'none', color: '#713CEB', cursor: 'pointer', fontSize: '11px', display: 'flex', alignItems: 'center', gap: '4px' }}
                >
                  <Copy size={12} /> {copied ? 'Copied!' : 'Copy Config'}
                </button>
              </div>
              <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', margin: 0, fontFamily: 'monospace' }}>
                {selectedIntegration.envSnippet}
              </pre>
            </div>

            {/* Code / Command Usage Snippet */}
            <div>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
                <span style={{ fontSize: '12px', fontWeight: 700, color: '#17162F' }}>Ingestion / Connection Snippet</span>
                <button
                  onClick={() => copyText(selectedIntegration.codeSnippet)}
                  style={{ background: 'none', border: 'none', color: '#713CEB', cursor: 'pointer', fontSize: '11px', display: 'flex', alignItems: 'center', gap: '4px' }}
                >
                  <Copy size={12} /> Copy Code
                </button>
              </div>
              <pre style={{ background: '#141029', color: '#F3F1FD', padding: '16px', borderRadius: '8px', fontSize: '12px', overflowX: 'auto', margin: 0, fontFamily: 'monospace' }}>
                {selectedIntegration.codeSnippet}
              </pre>
            </div>

            <div style={{ marginTop: '30px', display: 'flex', gap: '14px' }}>
              <Link to="/docs" className="landing-button landing-button-small">
                Open Documentation <ExternalLink size={13} />
              </Link>
            </div>
          </div>
        </div>
      </main>
    </div>
  );
};
