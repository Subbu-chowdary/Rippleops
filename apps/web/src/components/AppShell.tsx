import { NavLink, Outlet, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import { getSchema, healthGateway } from "../lib/api";
import { PageTransition } from "./PageTransition";

type NavItem = { to: string; label: string; hint?: string };
type NavGroup = { id: string; label: string; items: NavItem[] };

const PRIMARY: NavItem[] = [
  { to: "/home", label: "Assistant", hint: "Chat-first home" },
  { to: "/app", label: "Overview", hint: "Next actions" },
  { to: "/app/ask", label: "Ask", hint: "Voice & turns" },
  { to: "/app/actions", label: "Actions", hint: "Stock & WOs" },
];

const KNOWLEDGE: NavGroup = {
  id: "knowledge",
  label: "Knowledge",
  items: [
    { to: "/app/knowledge/graph", label: "Graph", hint: "Explore & evidence" },
    { to: "/app/knowledge/lineage", label: "Lineage", hint: "Upstream / down" },
    { to: "/app/knowledge/semantics", label: "Semantics", hint: "Types & schema" },
    { to: "/app/knowledge/conflicts", label: "Conflicts", hint: "Claim contradictions" },
    { to: "/app/knowledge/docs", label: "Docs", hint: "Stage corpus" },
    { to: "/app/knowledge/connectors", label: "Connectors", hint: "MCP / apps" },
    { to: "/app/knowledge/workflows", label: "Workflows", hint: "Ingest pipeline" },
  ],
};

export function AppShell() {
  const loc = useLocation();
  const [backend, setBackend] = useState("…");
  const [chunks, setChunks] = useState<number | string>("—");
  const [gw, setGw] = useState<"up" | "down" | "…">("…");
  const [knowledgeOpen, setKnowledgeOpen] = useState(true);
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    getSchema()
      .then((s) => {
        setBackend(s.backend);
        setChunks(s.chunk_count);
      })
      .catch(() => setBackend("offline"));
    healthGateway()
      .then(() => setGw("up"))
      .catch(() => setGw("down"));
  }, []);

  useEffect(() => {
    if (loc.pathname.startsWith("/app/knowledge")) setKnowledgeOpen(true);
    setMobileOpen(false);
  }, [loc.pathname]);

  const linkClass = ({ isActive }: { isActive: boolean }) =>
    `pressable curve-sm block px-3 py-2 text-[13px] font-medium transition ${
      isActive
        ? "bg-blue text-white shadow-[0_8px_22px_rgba(23,54,239,0.35)]"
        : "text-white/60 hover:bg-white/[0.06] hover:text-white"
    }`;

  const Sidebar = (
    <aside className="flex h-full w-[240px] flex-col border-r border-white/[0.06] bg-[#0a0f16]/80 px-3 py-4 backdrop-blur-[28px] backdrop-saturate-150">
      <NavLink to="/home" className="mb-6 px-2 font-display text-[17px] font-semibold tracking-tight text-white">
        RippleOps
      </NavLink>

      <p className="caption mb-2 px-2 uppercase tracking-[0.16em]">Operate</p>
      <nav className="grid gap-1">
        {PRIMARY.map((item) => (
          <NavLink key={item.to} to={item.to} end={item.to === "/app"} className={linkClass}>
            <span className="block">{item.label}</span>
            {item.hint && <span className="mt-0.5 block text-[11px] font-normal opacity-60">{item.hint}</span>}
          </NavLink>
        ))}
      </nav>

      <div className="mt-5">
        <button
          type="button"
          onClick={() => setKnowledgeOpen((v) => !v)}
          className="caption flex w-full items-center justify-between px-2 py-1 uppercase tracking-[0.16em] text-white/45 hover:text-white/70"
        >
          {KNOWLEDGE.label}
          <span className="text-[10px]">{knowledgeOpen ? "▾" : "▸"}</span>
        </button>
        {knowledgeOpen && (
          <nav className="mt-1 grid gap-1">
            {KNOWLEDGE.items.map((item) => (
              <NavLink key={item.to} to={item.to} className={linkClass}>
                <span className="block">{item.label}</span>
                {item.hint && <span className="mt-0.5 block text-[11px] font-normal opacity-60">{item.hint}</span>}
              </NavLink>
            ))}
          </nav>
        )}
      </div>

      <div className="mt-auto space-y-1 px-2 pt-6 font-mono text-[10px] text-white/35">
        <p>gateway {gw}</p>
        <p>
          {backend} · {chunks} chunks
        </p>
      </div>
    </aside>
  );

  return (
    <div className="min-h-screen bg-[#070b12] text-steel-100">
      <div className="sticky top-0 z-40 flex items-center justify-between border-b border-white/[0.06] bg-[#070b12]/80 px-4 py-3 backdrop-blur-xl md:hidden">
        <NavLink to="/home" className="font-display text-[16px] font-semibold text-white">
          RippleOps
        </NavLink>
        <button
          type="button"
          className="pressable curve-sm material px-3 py-1.5 text-[13px] font-semibold"
          onClick={() => setMobileOpen((v) => !v)}
        >
          {mobileOpen ? "Close" : "Menu"}
        </button>
      </div>

      <div className="md:flex md:min-h-screen">
        <div className="hidden md:sticky md:top-0 md:block md:h-screen md:shrink-0">{Sidebar}</div>

        {mobileOpen && (
          <div className="fixed inset-0 z-50 md:hidden">
            <button type="button" className="absolute inset-0 bg-black/55" aria-label="Close menu" onClick={() => setMobileOpen(false)} />
            <div className="absolute inset-y-0 left-0 shadow-2xl">{Sidebar}</div>
          </div>
        )}

        <main className="min-w-0 flex-1 px-4 py-6 md:px-8 md:py-8">
          <PageTransition>
            <Outlet />
          </PageTransition>
        </main>
      </div>

      <nav className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 gap-1 border-t border-white/[0.08] bg-[#070b12]/90 px-2 py-2 backdrop-blur-xl md:hidden">
        {[
          { to: "/home", label: "Ask", end: false },
          { to: "/app", label: "Home", end: true },
          { to: "/app/knowledge/graph", label: "Graph" },
          { to: "/app/actions", label: "Actions" },
        ].map((t) => (
          <NavLink
            key={t.to}
            to={t.to}
            end={t.end}
            className={({ isActive }) =>
              `curve-sm py-2 text-center text-[11px] font-semibold ${isActive ? "bg-blue text-white" : "text-white/50"}`
            }
          >
            {t.label}
          </NavLink>
        ))}
      </nav>
      <div className="h-16 md:hidden" />
    </div>
  );
}
