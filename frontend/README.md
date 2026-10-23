# StreamView Frontend Dashboard

A modern, production-grade infrastructure dashboard for **StreamView** — a self-hosted streaming materialized view engine written in Go.

Built with **React 19**, **TypeScript**, **Vite**, **React Router v7**, **Axios**, **Apache ECharts**, and **Plain CSS** (with zero-dependency custom design tokens supporting clean light theme by default and dark mode).

---

## 🚀 Quick Start

### 1. Prerequisites
- **Node.js**: v18+ (verified on Node v24.20)
- **Go**: v1.22+ (to run the backend engine)

### 2. Start the Go Backend Server
From the root of the StreamView repository:
```bash
cd backend
go run cmd/server/main.go
```
The backend HTTP server will start listening at `http://localhost:8080`.

### 3. Start the Frontend Application
From the `frontend/` directory:
```bash
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173` in your browser.

### 4. Build for Production
To validate TypeScript types and generate the optimized production bundle:
```bash
npm run build
```

---

## ⚙️ Configuration

The frontend connects to the StreamView Go backend using the `VITE_API_BASE_URL` environment variable:

```env
# frontend/.env
VITE_API_BASE_URL=http://localhost:8080
```

You can also dynamically override and test backend connectivity at runtime directly from the **Settings** page in the dashboard.

---

## 📊 Pages & Feature Breakdown

| Page | Backend Data Status | Description |
| :--- | :--- | :--- |
| **Overview** (`/`) | **Live Backend Data + Explicit Notices** | Real-time connection status (`/api/v1/status`), registered streams count (`/api/v1/streams`), materialized views count (`/api/v1/views`), and total events processed. Throughput and latency metrics are explicitly labeled as pending backend telemetry export. |
| **Streams** (`/streams`) | **Live Backend Data & Interactive Ingestion** | Lists all registered streams (`GET /api/v1/streams`), provides interactive schema creation modal (`POST /api/v1/streams`), and opens the event inspector with live JSON event publishing (`POST /api/v1/streams/{id}/events`) and event log history (`GET /api/v1/streams/{id}/events`). |
| **Materialized Views** (`/views`) | **Live Backend Data & Continuous Projections** | Displays active views (`GET /api/v1/views`), lets you deploy new streaming views (`POST /api/v1/views`) with GroupBy and aggregation functions (`COUNT`, `SUM`, `AVG`, `MIN`, `MAX`), inspects computed rows (`GET /api/v1/views/{id}/data`), and visualizes aggregations using Apache ECharts. Includes an ANSI SQL DDL preview tab for future compiler integration. |
| **Query Explorer** (`/query`) | **Interface Preview (Honest Availability)** | An editor-styled SQL workbench for exploring continuous queries. Transparently alerts that ad-hoc distributed SQL query execution backend is planned for v0.2.0; does not simulate fake execution. Guides users to real-time Materialized Views instead. |
| **Monitoring** (`/monitoring`) | **Live Data + Prepared ECharts Placeholders** | Visualizes real cumulative events processed per view via Apache ECharts. Prepared charts for eps throughput, latency distribution (P50/P99), and consumer lag clearly note that internal engine telemetry exporters are in active development. |
| **Settings** (`/settings`) | **Live Backend Diagnostics** | Configures and tests API connectivity, shows safe runtime specifications (Go service, version, uptime, CORS policies), and toggles light/dark themes without exposing sensitive credentials. |

---

## 🛠 Tech Stack

- **Framework**: React 19 + TypeScript
- **Build Tool**: Vite 8
- **Navigation**: React Router v7
- **HTTP Client**: Axios
- **Data Visualization**: Apache ECharts 6
- **Icons**: Lucide React
- **Styling**: Plain CSS with CSS Custom Properties design system tokens
