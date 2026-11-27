import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AppShell } from "./components/AppShell";
import { Landing } from "./pages/Landing";
import { Overview } from "./pages/Overview";
import { VoiceConsole } from "./pages/VoiceConsole";
import { GraphView } from "./pages/GraphView";
import { LineageView } from "./pages/LineageView";
import { SemanticsView } from "./pages/SemanticsView";
import { DocsUpload } from "./pages/DocsUpload";
import { Workflows } from "./pages/Workflows";
import { Actions } from "./pages/Actions";

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/app" element={<AppShell />}>
          <Route index element={<Overview />} />
          <Route path="ask" element={<VoiceConsole />} />
          <Route path="actions" element={<Actions />} />
          <Route path="knowledge">
            <Route index element={<Navigate to="graph" replace />} />
            <Route path="graph" element={<GraphView />} />
            <Route path="lineage" element={<LineageView />} />
            <Route path="semantics" element={<SemanticsView />} />
            <Route path="docs" element={<DocsUpload />} />
            <Route path="workflows" element={<Workflows />} />
            <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
          </Route>
          <Route path="voice" element={<Navigate to="/app/ask" replace />} />
          <Route path="graph" element={<Navigate to="/app/knowledge/graph" replace />} />
          <Route path="docs" element={<Navigate to="/app/knowledge/docs" replace />} />
          <Route path="workloads" element={<Navigate to="/app/knowledge/workflows" replace />} />
          <Route path="workflows" element={<Navigate to="/app/knowledge/workflows" replace />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
