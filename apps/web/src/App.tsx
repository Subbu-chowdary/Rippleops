import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AuthProvider, useAuth } from "./lib/auth";
import { ThemeProvider } from "./lib/theme";
import { AppShell } from "./components/AppShell";
import { Landing } from "./pages/Landing";
import { Login } from "./pages/Login";
import { Register } from "./pages/Register";
import { Admin } from "./pages/Admin";
import { Overview } from "./pages/Overview";
import { VoiceConsole } from "./pages/VoiceConsole";
import { GraphView } from "./pages/GraphView";
import { LineageView } from "./pages/LineageView";
import { SemanticsView } from "./pages/SemanticsView";
import { DocsUpload } from "./pages/DocsUpload";
import { Connectors } from "./pages/Connectors";
import { Workflows } from "./pages/Workflows";
import { Actions } from "./pages/Actions";
import { Conflicts } from "./pages/Conflicts";
import { UiKit } from "./pages/UiKit";
import type { ReactNode } from "react";

function RequireAuth({ children }: { children: ReactNode }) {
  const { token, loading } = useAuth();
  if (loading) return <div className="auth-screen">Loading…</div>;
  if (!token) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

export function App() {
  return (
    <ThemeProvider>
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Landing />} />
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
          <Route path="/ui-kit" element={<UiKit />} />
          <Route path="/home" element={<Navigate to="/app/ask" replace />} />
          <Route
            path="/admin"
            element={
              <RequireAuth>
                <Admin />
              </RequireAuth>
            }
          />
          <Route
            path="/app"
            element={
              <RequireAuth>
                <AppShell />
              </RequireAuth>
            }
          >
            <Route index element={<Overview />} />
            <Route path="ask" element={<VoiceConsole />} />
            <Route path="actions" element={<Actions />} />
            <Route path="knowledge">
              <Route index element={<Navigate to="graph" replace />} />
              <Route path="graph" element={<GraphView />} />
              <Route path="lineage" element={<LineageView />} />
              <Route path="semantics" element={<SemanticsView />} />
              <Route path="conflicts" element={<Conflicts />} />
              <Route path="docs" element={<DocsUpload />} />
              <Route path="connectors" element={<Connectors />} />
              <Route path="workflows" element={<Workflows />} />
              <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
            </Route>
            <Route path="voice" element={<Navigate to="/app/ask" replace />} />
            <Route path="graph" element={<Navigate to="/app/knowledge/graph" replace />} />
            <Route path="docs" element={<Navigate to="/app/knowledge/docs" replace />} />
            <Route path="connectors" element={<Navigate to="/app/knowledge/connectors" replace />} />
            <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
            <Route path="workflows" element={<Navigate to="/app/knowledge/workflows" replace />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
    </ThemeProvider>
  );
}
