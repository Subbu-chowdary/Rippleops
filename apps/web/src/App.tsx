import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AuthProvider, useAuth } from "./lib/auth";
import { GraphProvider } from "./lib/graphContext";
import { ThemeProvider } from "./lib/theme";
import { AppShell } from "./components/AppShell";
import { Home } from "./pages/Home";
import { VoiceConsole } from "./pages/VoiceConsole";
import { lazy, Suspense, type ReactNode } from "react";

const Landing = lazy(() => import("./pages/Landing").then((m) => ({ default: m.Landing })));
const Login = lazy(() => import("./pages/Login").then((m) => ({ default: m.Login })));
const Register = lazy(() => import("./pages/Register").then((m) => ({ default: m.Register })));
const Admin = lazy(() => import("./pages/Admin").then((m) => ({ default: m.Admin })));
const GraphView = lazy(() => import("./pages/GraphView").then((m) => ({ default: m.GraphView })));
const LineageView = lazy(() => import("./pages/LineageView").then((m) => ({ default: m.LineageView })));
const Agents = lazy(() => import("./pages/Agents").then((m) => ({ default: m.Agents })));
const Graphs = lazy(() => import("./pages/Graphs").then((m) => ({ default: m.Graphs })));
const Memory = lazy(() => import("./pages/Memory").then((m) => ({ default: m.Memory })));
const ApiKeys = lazy(() => import("./pages/ApiKeys").then((m) => ({ default: m.ApiKeys })));
const Relationships = lazy(() => import("./pages/Relationships").then((m) => ({ default: m.Relationships })));
const SemanticsView = lazy(() => import("./pages/SemanticsView").then((m) => ({ default: m.SemanticsView })));
const DocsUpload = lazy(() => import("./pages/DocsUpload").then((m) => ({ default: m.DocsUpload })));
const Connectors = lazy(() => import("./pages/Connectors").then((m) => ({ default: m.Connectors })));
const Workflows = lazy(() => import("./pages/Workflows").then((m) => ({ default: m.Workflows })));
const Actions = lazy(() => import("./pages/Actions").then((m) => ({ default: m.Actions })));
const Conflicts = lazy(() => import("./pages/Conflicts").then((m) => ({ default: m.Conflicts })));
const UiKit = lazy(() => import("./pages/UiKit").then((m) => ({ default: m.UiKit })));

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
        <Suspense fallback={<div className="auth-screen">Loading…</div>}>
        <Routes>
          <Route path="/" element={<Landing />} />
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
          <Route path="/ui-kit" element={<UiKit />} />
          <Route path="/home" element={<Navigate to="/app/ask" replace />} />
          <Route path="/admin" element={<Navigate to="/app/admin" replace />} />
          <Route
            path="/app"
            element={
              <RequireAuth>
                <GraphProvider>
                  <AppShell />
                </GraphProvider>
              </RequireAuth>
            }
          >
            <Route index element={<Home />} />
            <Route path="ask" element={<VoiceConsole />} />
            <Route path="actions" element={<Actions />} />
            <Route path="knowledge">
              <Route index element={<Navigate to="graph" replace />} />
              <Route path="graph" element={<GraphView />} />
              <Route path="lineage" element={<LineageView />} />
              <Route path="relationships" element={<Relationships />} />
              <Route path="semantics" element={<SemanticsView />} />
              <Route path="conflicts" element={<Conflicts />} />
              <Route path="docs" element={<DocsUpload />} />
              <Route path="connectors" element={<Connectors />} />
              <Route path="workflows" element={<Workflows />} />
              <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
            </Route>
            <Route path="agents" element={<Agents />} />
            <Route path="graphs" element={<Graphs />} />
            <Route path="memory" element={<Memory />} />
            <Route path="api-keys" element={<ApiKeys />} />
            <Route path="admin" element={<Admin />} />
            <Route path="voice" element={<Navigate to="/app/ask" replace />} />
            <Route path="graph" element={<Navigate to="/app/knowledge/graph" replace />} />
            <Route path="docs" element={<Navigate to="/app/knowledge/docs" replace />} />
            <Route path="connectors" element={<Navigate to="/app/knowledge/connectors" replace />} />
            <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
            <Route path="workflows" element={<Navigate to="/app/knowledge/workflows" replace />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
        </Suspense>
      </BrowserRouter>
    </AuthProvider>
    </ThemeProvider>
  );
}
