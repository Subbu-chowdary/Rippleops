import { NavLink, Outlet, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import { getSchema, healthGateway } from "../lib/api";
import { PageTransition } from "./PageTransition";
import { ThemeControls } from "./ThemeControls";
import { useAuth } from "../lib/auth";

type NavItem = { to: string; label: string; hint?: string };
type NavGroup = { id: string; label: string; items: NavItem[] };

const PRIMARY: NavItem[] = [
  { to: "/app/ask", label: "Ask", hint: "Voice & turns" },
  { to: "/app", label: "Plant", hint: "Overview & status" },
  { to: "/app/actions", label: "Activity", hint: "Stock & WOs" },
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
  const { user, org, isAdmin, logout } = useAuth();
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
    if (!mobileOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMobileOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mobileOpen]);

  useEffect(() => {
    if (loc.pathname.startsWith("/app/knowledge")) setKnowledgeOpen(true);
    setMobileOpen(false);
  }, [loc.pathname]);

  const linkClass = ({ isActive }: { isActive: boolean }) =>
    `pressable curve-sm block px-3 py-2 text-[13px] font-medium transition ${
      isActive
        ? "bg-blue text-on-accent shadow-[0_8px_22px_rgba(23,54,239,0.35)]"
        : "text-muted hover:bg-fg/[0.06] hover:text-fg"
    }`;

  const Sidebar = (
    <aside className="flex h-full w-[240px] flex-col overflow-y-auto border-r border-fg/[0.06] bg-sunken/80 px-3 py-4 backdrop-blur-[28px] backdrop-saturate-150">
      <NavLink to="/app/ask" className="mb-6 px-2 font-display text-[17px] font-semibold tracking-tight text-fg">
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
          aria-expanded={knowledgeOpen}
          className="caption flex w-full items-center justify-between px-2 py-1 uppercase tracking-[0.16em] text-subtle hover:text-muted"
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

      <div className="mt-auto space-y-3 pt-6">
        <details className="relative rounded-xl border border-line bg-fg/[0.03]">
          <summary className="touch flex cursor-pointer list-none items-center justify-between gap-2 px-3 py-2">
            <span className="min-w-0">
              <span className="block truncate text-[13px] font-semibold text-fg">{user?.name ?? "Account"}</span>
              <span className="block truncate text-[11px] text-subtle">
                {org?.name ?? "—"} · {user?.role ?? "—"}
              </span>
            </span>
            <span aria-hidden className="text-subtle">
              ▾
            </span>
          </summary>
          <div className="absolute inset-x-0 bottom-full z-20 mb-2 space-y-3 rounded-xl border border-line bg-surface p-3 shadow-xl">
            <ThemeControls />
            {isAdmin && (
              <NavLink to="/admin" className="pressable touch block rounded-lg px-2 py-2 text-[13px] font-semibold text-muted hover:bg-fg/[0.06] hover:text-fg">
                Admin
              </NavLink>
            )}
            <button
              type="button"
              onClick={logout}
              className="pressable touch w-full rounded-lg border border-line px-3 py-2 text-left text-[13px] font-semibold text-muted hover:bg-fg/[0.06] hover:text-fg"
            >
              Sign out
            </button>
          </div>
        </details>
        <p className="px-1 font-mono text-[11px] text-subtle">
          gateway {gw} · {backend} · {chunks} chunks
        </p>
      </div>
    </aside>
  );

  return (
    <div className="min-h-screen bg-canvas text-fg">
      <div className="sticky top-0 z-40 flex items-center justify-between border-b border-fg/[0.06] bg-canvas/80 px-4 py-3 backdrop-blur-xl md:hidden">
        <NavLink to="/app/ask" className="font-display text-[16px] font-semibold text-fg">
          RippleOps
        </NavLink>
        <button
          type="button"
          className="pressable curve-sm material px-3 py-1.5 text-[13px] font-semibold"
          onClick={() => setMobileOpen((v) => !v)}
          aria-expanded={mobileOpen}
        >
          {mobileOpen ? "Close" : "Menu"}
        </button>
      </div>

      <div className="md:flex md:min-h-screen">
        <div className="hidden md:sticky md:top-0 md:block md:h-screen md:shrink-0">{Sidebar}</div>

        {mobileOpen && (
          <div className="fixed inset-0 z-50 md:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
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

      <nav className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 gap-1 border-t border-fg/[0.08] bg-canvas/90 px-2 py-2 backdrop-blur-xl md:hidden">
        {[
          { to: "/app/ask", label: "Ask", end: false },
          { to: "/app/actions", label: "Activity", end: false },
          { to: "/app", label: "Plant", end: true },
          { to: "/app/knowledge/graph", label: "Graph" },
        ].map((t) => (
          <NavLink
            key={t.to}
            to={t.to}
            end={t.end}
            className={({ isActive }) =>
              `curve-sm py-2 text-center text-[11px] font-semibold ${isActive ? "bg-blue text-on-accent" : "text-subtle"}`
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
