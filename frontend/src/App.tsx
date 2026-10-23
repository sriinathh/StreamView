import React from 'react';
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { ThemeProvider } from './context/ThemeContext';
import { EngineProvider } from './context/EngineContext';
import { AppLayout } from './components/layout/AppLayout';
import { Overview } from './pages/Overview';
import { Streams } from './pages/Streams';
import { MaterializedViews } from './pages/MaterializedViews';
import { QueryExplorer } from './pages/QueryExplorer';
import { Monitoring } from './pages/Monitoring';
import { Settings } from './pages/Settings';

export const App: React.FC = () => {
  return (
    <ThemeProvider>
      <EngineProvider>
        <BrowserRouter>
          <Routes>
            <Route element={<AppLayout />}>
              <Route path="/" element={<Overview />} />
              <Route path="/streams" element={<Streams />} />
              <Route path="/views" element={<MaterializedViews />} />
              <Route path="/query" element={<QueryExplorer />} />
              <Route path="/monitoring" element={<Monitoring />} />
              <Route path="/settings" element={<Settings />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </BrowserRouter>
      </EngineProvider>
    </ThemeProvider>
  );
};

export default App;
