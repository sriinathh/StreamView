import React from 'react';
import { BrowserRouter, Routes, Route, Navigate, Outlet, useLocation } from 'react-router-dom';
import { ThemeProvider } from './context/ThemeContext';
import { EngineProvider } from './context/EngineContext';
import { AuthProvider, useAuth } from './context/AuthContext';
import { AppLayout } from './components/layout/AppLayout';
import { Overview } from './pages/Overview';
import { Streams } from './pages/Streams';
import { MaterializedViews } from './pages/MaterializedViews';
import { QueryExplorer } from './pages/QueryExplorer';
import { ContinuousSql } from './pages/ContinuousSql';
import { StreamInsights } from './pages/StreamInsights';
import { DeadLetterQueue } from './pages/DeadLetterQueue';
import { EventExplorer } from './pages/EventExplorer';
import { Monitoring } from './pages/Monitoring';
import { Settings } from './pages/Settings';
import { AdvancedObservability, EventReplay, PipelineBuilder, QueryProfiler, SchemaRegistry } from './pages/AdvancedModules';
import { LandingPage } from './pages/LandingPage';
import { AuthPage } from './pages/AuthPage';
import { PricingPage } from './pages/PricingPage';
import { SecurityPage } from './pages/SecurityPage';
import { IntegrationsPage } from './pages/IntegrationsPage';
import { DocsPage } from './pages/DocsPage';
import { SuperAdminPage } from './pages/SuperAdminPage';
import { SAAS_ENABLED } from './services/api';

const ProtectedRoutes: React.FC = () => {
  const { account, loading, error, hasActiveSubscription, refreshAccount } = useAuth();
  const location = useLocation();

  if (!SAAS_ENABLED) {
    return <Outlet />;
  }
  if (loading) {
    return <div className="auth-route-state" role="status">Loading your workspace…</div>;
  }
  if (error && !account) {
    return (
      <div className="auth-route-state auth-route-error" role="alert">
        <p>We could not verify your session: {error}</p>
        <button onClick={() => void refreshAccount().catch(() => undefined)}>Try again</button>
      </div>
    );
  }
  if (!account) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  // If SaaS mode is active and user does not have an active subscription, redirect to pricing
  if (!hasActiveSubscription) {
    return <Navigate to="/pricing" replace state={{ from: location.pathname }} />;
  }
  return <Outlet />;
};

const AdminRoute: React.FC = () => {
  const { account, loading, isSuperAdmin } = useAuth();
  const location = useLocation();

  if (!SAAS_ENABLED) {
    return <SuperAdminPage />;
  }
  if (loading) {
    return <div className="auth-route-state" role="status">Verifying administrative access…</div>;
  }
  if (!account) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  if (!isSuperAdmin) {
    return <Navigate to="/app" replace />;
  }
  return <SuperAdminPage />;
};

export const App: React.FC = () => {
  return (
    <ThemeProvider>
      <AuthProvider>
        <BrowserRouter>
          <Routes>
            {/* Public Marketing & Informational Routes */}
            <Route path="/" element={<LandingPage />} />
            <Route path="/pricing" element={<PricingPage />} />
            <Route path="/security" element={<SecurityPage />} />
            <Route path="/integrations" element={<IntegrationsPage />} />
            <Route path="/docs" element={<DocsPage />} />

            {/* Authentication Routes */}
            <Route path="/login" element={<AuthPage mode="login" />} />
            <Route path="/register" element={<AuthPage mode="register" />} />
            <Route path="/verify-email" element={<AuthPage mode="verify" />} />
            <Route path="/forgot-password" element={<AuthPage mode="forgot" />} />
            <Route path="/reset-password" element={<AuthPage mode="reset" />} />

            {/* Super Admin Route */}
            <Route path="/admin" element={<AdminRoute />} />

            {/* Protected SaaS & Dashboard Routes */}
            <Route element={<ProtectedRoutes />}>
              <Route element={<EngineProvider><AppLayout /></EngineProvider>}>
                <Route path="/app" element={<Overview />} />
                <Route path="/streams" element={<Streams />} />
                <Route path="/views" element={<MaterializedViews />} />
                <Route path="/sql-workbench" element={<QueryExplorer />} />
                <Route path="/query" element={<Navigate to="/sql-workbench" replace />} />
                <Route path="/continuous-sql" element={<ContinuousSql />} />
                <Route path="/stream-insights" element={<StreamInsights />} />
                <Route path="/dlq" element={<DeadLetterQueue />} />
                <Route path="/events" element={<EventExplorer />} />
                <Route path="/monitoring" element={<Monitoring />} />
                <Route path="/settings" element={<Settings />} />
                <Route path="/pipeline-builder" element={<PipelineBuilder />} />
                <Route path="/event-replay" element={<EventReplay />} />
                <Route path="/schema-registry" element={<SchemaRegistry />} />
                <Route path="/observability" element={<AdvancedObservability />} />
                <Route path="/query-profiler" element={<QueryProfiler />} />
              </Route>
            </Route>

            {/* Catch-all redirect */}
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </BrowserRouter>
      </AuthProvider>
    </ThemeProvider>
  );
};

export default App;
