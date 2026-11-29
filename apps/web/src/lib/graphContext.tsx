import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useAuth } from "./auth";
import { DEFAULT_GRAPH, canWrite, currentGraphId, listGraphs, pickGraph, setCurrentGraph, type GraphInfo } from "./graphs";

type Ctx = {
  graphs: GraphInfo[];
  current: GraphInfo;
  select: (id: string) => void;
  reload: () => Promise<void>;
  canWrite: boolean;
  loading: boolean;
};

const FALLBACK: GraphInfo = { id: DEFAULT_GRAPH, name: "Default", description: "", is_default: true, role: "viewer" };
const GraphCtx = createContext<Ctx>({ graphs: [FALLBACK], current: FALLBACK, select: () => {}, reload: async () => {}, canWrite: false, loading: false });

/** The graphs the signed-in user can open, and which one is selected. Changing it remounts the page, so data is re-read. */
export function GraphProvider({ children }: { children: ReactNode }) {
  const { token } = useAuth();
  const [graphs, setGraphs] = useState<GraphInfo[]>([FALLBACK]);
  const [id, setId] = useState(currentGraphId());
  const [loading, setLoading] = useState(false);

  const reload = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    try {
      const list = await listGraphs();
      setGraphs(list);
      const next = pickGraph(currentGraphId(), list);
      if (next !== currentGraphId()) setCurrentGraph(next);
      setId(next);
    } catch {
      // The graph list is a convenience: if it cannot load, keep working on the default graph rather than blocking the app.
      setGraphs([FALLBACK]);
      setCurrentGraph(DEFAULT_GRAPH);
      setId(DEFAULT_GRAPH);
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const select = useCallback((next: string) => {
    setCurrentGraph(next);
    setId(currentGraphId());
  }, []);

  const value = useMemo<Ctx>(() => {
    const current = graphs.find((g) => g.id === id) ?? graphs[0] ?? FALLBACK;
    return { graphs, current, select, reload, canWrite: canWrite(current.role), loading };
  }, [graphs, id, select, reload, loading]);

  return <GraphCtx.Provider value={value}>{children}</GraphCtx.Provider>;
}

export function useGraph(): Ctx {
  return useContext(GraphCtx);
}
