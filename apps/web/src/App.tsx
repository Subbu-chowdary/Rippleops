import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AuthProvider, useAuth } from "./lib/auth";
import { GraphProvider } from "./lib/graphContext";
import { ThemeProvider } from "./lib/theme";
import { AppShell } from "./components/AppShell";
import { WorkerApp } from "./components/worker/WorkerApp";
import { SectionLayout } from "./components/shell/SectionLayout";
import { SECTIONS } from "./components/shell/nav";
import type { Capability } from "./lib/capabilities";
import { lazy, Suspense, type ReactNode } from "react";

// Ask loads as its own chunk like every other page, so first load stays under budget with the React Bits pieces.
const VoiceConsole = lazy(() => import("./pages/VoiceConsole").then((m) => ({ default: m.VoiceConsole })));

const Overview = lazy(() => import("./pages/Overview").then((m) => ({ default: m.Overview })));
const Landing = lazy(() => import("./pages/Landing").then((m) => ({ default: m.Landing })));
const Login = lazy(() => import("./pages/Login").then((m) => ({ default: m.Login })));
const Register = lazy(() => import("./pages/Register").then((m) => ({ default: m.Register })));
const Admin = lazy(() => import("./pages/Admin").then((m) => ({ default: m.Admin })));
const GraphView = lazy(() => import("./pages/GraphView").then((m) => ({ default: m.GraphView })));
const LineageView = lazy(() => import("./pages/LineageView").then((m) => ({ default: m.LineageView })));
const Workflows = lazy(() => import("./pages/Workflows").then((m) => ({ default: m.Workflows })));
const Agents = lazy(() => import("./pages/Agents").then((m) => ({ default: m.Agents })));
const Graphs = lazy(() => import("./pages/Graphs").then((m) => ({ default: m.Graphs })));
const Memory = lazy(() => import("./pages/Memory").then((m) => ({ default: m.Memory })));
const ApiKeys = lazy(() => import("./pages/ApiKeys").then((m) => ({ default: m.ApiKeys })));
const Relationships = lazy(() => import("./pages/Relationships").then((m) => ({ default: m.Relationships })));
const SemanticsView = lazy(() => import("./pages/SemanticsView").then((m) => ({ default: m.SemanticsView })));
const DocsUpload = lazy(() => import("./pages/DocsUpload").then((m) => ({ default: m.DocsUpload })));
const Connectors = lazy(() => import("./pages/Connectors").then((m) => ({ default: m.Connectors })));
const IngestRuns = lazy(() => import("./pages/IngestRuns").then((m) => ({ default: m.IngestRuns })));
const Actions = lazy(() => import("./pages/Actions").then((m) => ({ default: m.Actions })));
const Conflicts = lazy(() => import("./pages/Conflicts").then((m) => ({ default: m.Conflicts })));
const AuditTrail = lazy(() => import("./pages/AuditTrail").then((m) => ({ default: m.AuditTrail })));
const UiKit = lazy(() => import("./pages/UiKit").then((m) => ({ default: m.UiKit })));

function RequireAuth({ children }: { children: ReactNode }) {
  const { token, loading } = useAuth();
  if (loading) return <div className="auth-screen">Loading…</div>;
  if (!token) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

/**
 * Someone with no console capability gets the voice-only app; everyone else the console. Decided from the
 * capabilities the server reports, never the role name. The server refuses each screen's data on its own.
 */
function AppRoot() {
  const { console } = useAuth();
  return console ? <ConsoleRoutes /> : <WorkerApp />;
}

/** A console page the person may not use sends them to Ask, instead of a page full of refusals. */
function Need({ cap, children }: { cap: Capability; children: ReactNode }) {
  const { can } = useAuth();
  return can(cap) ? <>{children}</> : <Navigate to="/app/ask" replace />;
}

const section = (label: string) => SECTIONS.find((s) => s.label === label)!;

function ConsoleRoutes() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<Navigate to="/app/ask" replace />} />
        <Route path="overview" element={<Overview />} />
        <Route path="ask" element={<VoiceConsole />} />
        <Route path="memory" element={<Memory />} />

        <Route element={<SectionLayout section={section("Activity")} />}>
          <Route path="actions" element={<Need cap="activity_view"><Actions /></Need>} />
          <Route path="knowledge/conflicts" element={<Need cap="conflicts_review"><Conflicts /></Need>} />
          <Route path="activity/audit" element={<Need cap="audit_view"><AuditTrail /></Need>} />
        </Route>
        <Route element={<SectionLayout section={section("Knowledge")} />}>
          <Route path="knowledge/graph" element={<Need cap="knowledge_explore"><GraphView /></Need>} />
          <Route path="knowledge/lineage" element={<Need cap="knowledge_explore"><LineageView /></Need>} />
          <Route path="knowledge/relationships" element={<Need cap="knowledge_explore"><Relationships /></Need>} />
          <Route path="knowledge/semantics" element={<Need cap="knowledge_explore"><SemanticsView /></Need>} />
        </Route>
        <Route element={<SectionLayout section={section("Sources")} />}>
          <Route path="knowledge/connectors" element={<Need cap="sources_manage"><Connectors /></Need>} />
          <Route path="knowledge/runs" element={<Need cap="sources_manage"><IngestRuns /></Need>} />
          <Route path="knowledge/docs" element={<Need cap="sources_manage"><DocsUpload /></Need>} />
        </Route>
        <Route element={<SectionLayout section={section("Studio")} />}>
          <Route path="agents" element={<Need cap="agents_manage"><Agents /></Need>} />
          <Route path="workflows" element={<Need cap="agents_manage"><Workflows /></Need>} />
        </Route>
        <Route element={<SectionLayout section={section("Settings")} />}>
          <Route path="admin" element={<Need cap="members_manage"><Admin /></Need>} />
          <Route path="graphs" element={<Need cap="graphs_manage"><Graphs /></Need>} />
          <Route path="api-keys" element={<Need cap="api_keys"><ApiKeys /></Need>} />
        </Route>

        <Route path="knowledge" element={<Navigate to="/app/knowledge/graph" replace />} />
        <Route path="knowledge/workflows" element={<Navigate to="/app/knowledge/runs" replace />} />
        <Route path="knowledge/workloads" element={<Navigate to="/app/knowledge/runs" replace />} />
        <Route path="voice" element={<Navigate to="/app/ask" replace />} />
        <Route path="graph" element={<Navigate to="/app/knowledge/graph" replace />} />
        <Route path="docs" element={<Navigate to="/app/knowledge/docs" replace />} />
        <Route path="connectors" element={<Navigate to="/app/knowledge/connectors" replace />} />
        <Route path="workloads" element={<Navigate to="/app/knowledge/runs" replace />} />
        <Route path="*" element={<Navigate to="/app/ask" replace />} />
      </Route>
    </Routes>
  );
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
            path="/app/*"
            element={
              <RequireAuth>
                <GraphProvider>
                  <AppRoot />
                </GraphProvider>
              </RequireAuth>
            }
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
        </Suspense>
      </BrowserRouter>
    </AuthProvider>
    </ThemeProvider>
  );
}
