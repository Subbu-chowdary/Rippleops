import { ChevronsLeft, ChevronsRight, MoreHorizontal, Search } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import { getSchema, healthGateway } from "../lib/api";
import { useAuth } from "../lib/auth";
import { ThemeControls } from "./ThemeControls";
import { PageTransition } from "./PageTransition";
import { AccountMenu } from "./shell/AccountMenu";
import { GraphSwitcher } from "./shell/GraphSwitcher";
import { useGraph } from "../lib/graphContext";
import { CommandPalette } from "./shell/CommandPalette";
import { PRIMARY, SETTINGS, TABS, allowedTabs, isVisible, sectionOf, targetOf, type NavItem } from "./shell/nav";
import { useConflictCount } from "./shell/useConflictCount";
import { SectionTabs } from "./shell/SectionLayout";
import { ShellSlotsContext } from "./shell/ShellSlots";
import { PageContainer, Sheet, cx } from "./ui";

const COLLAPSE_KEY = "rippleops.nav.collapsed";

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSE_KEY) === "1";
  } catch {
    return false;
  }
}

/**
 * Size classes: phone (<640) top bar + bottom tabs; 640-1439 a 64px icon rail; 1440+ a 248px sidebar that
 * can collapse to the rail (remembered). Pages that need the whole width (Ask, Graph) opt out of PageContainer.
 */
export function AppShell() {
  const loc = useLocation();
  const { can, logout } = useAuth();
  const { current: graph } = useGraph();
  const conflicts = useConflictCount();
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const [palette, setPalette] = useState(false);
  const [more, setMore] = useState(false);
  const [status, setStatus] = useState("");
  const [panelEl, setPanelEl] = useState<HTMLElement | null>(null);
  const [sideEl, setSideEl] = useState<HTMLElement | null>(null);
  const [wide, setWide] = useState(() => window.matchMedia("(min-width: 90rem)").matches);
  useEffect(() => {
    const m = window.matchMedia("(min-width: 90rem)");
    const on = () => setWide(m.matches);
    m.addEventListener("change", on);
    return () => m.removeEventListener("change", on);
  }, []);

  useEffect(() => {
    Promise.allSettled([getSchema(), healthGateway()]).then(([s, g]) => {
      const gw = g.status === "fulfilled" ? "up" : "down";
      setStatus(s.status === "fulfilled" ? `gateway ${gw} · ${s.value.backend} · ${s.value.chunk_count} chunks` : `gateway ${gw} · graph offline`);
    });
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalette((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => setMore(false), [loc.pathname]);

  const toggleCollapsed = useCallback(() => {
    setCollapsed((v) => {
      try {
        localStorage.setItem(COLLAPSE_KEY, v ? "0" : "1");
      } catch {
        /* the choice then lasts for this page view */
      }
      return !v;
    });
  }, []);

  const fullBleed = ["/app/ask", "/app/knowledge/graph", "/app/knowledge/lineage", "/app/knowledge/relationships"].includes(loc.pathname);
  const visible = (items: NavItem[]) => items.filter((n) => isVisible(n, can));
  const current = sectionOf(loc.pathname);

  const badge = (n: NavItem) =>
    n.badge === "conflicts" && conflicts > 0 ? (
      <span
        aria-label={`${conflicts} unresolved`}
        className={cx("absolute right-1 top-1 inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-warn/20 px-1 text-xs font-semibold text-warn", !collapsed && "xl:static xl:ml-auto")}
      >
        {conflicts}
      </span>
    ) : null;

  // A destination is current on any of its tabs, so it stays highlighted while you move between them.
  const link = (n: NavItem) => (
    <NavLink
      key={n.label}
      to={targetOf(n, can)}
      end={n.end}
      title={n.label}
      aria-current={current?.label === n.label ? "page" : undefined}
      className={() =>
        cx(
          "pressable relative flex min-h-11 items-center gap-3 rounded-md px-3 text-sm font-medium",
          collapsed ? "justify-center" : "justify-center xl:justify-start",
          current?.label === n.label ? "bg-surface text-fg ring-1 ring-line" : "text-muted hover:bg-fg/[0.05] hover:text-fg",
        )
      }
    >
      <n.icon aria-hidden size={20} className="shrink-0" />
      <span className={collapsed ? "sr-only" : "sr-only xl:not-sr-only"}>{n.label}</span>
      {badge(n)}
    </NavLink>
  );

  const group = (title: string, items: NavItem[]) => {
    const list = visible(items);
    if (list.length === 0) return null;
    return (
      <div className="space-y-1">
        <p className={cx("px-3 pb-1 pt-4 text-xs font-medium uppercase tracking-wider text-subtle", collapsed ? "hidden" : "hidden xl:block")}>{title}</p>
        {list.map(link)}
      </div>
    );
  };

  return (
    <ShellSlotsContext.Provider value={{ panel: panelEl, sidebar: wide && !collapsed ? sideEl : null }}>
    <div className="shell-root flex min-h-dvh text-fg">
      <a href="#main" className="sr-only z-50 rounded-md bg-surface px-3 py-2 text-sm font-semibold text-fg focus:not-sr-only focus:fixed focus:left-3 focus:top-3">
        Skip to content
      </a>

      <aside aria-label="Primary" className={cx("shell-side sticky top-0 hidden h-dvh shrink-0 flex-col border-r border-hairline sm:flex", collapsed ? "w-16" : "w-16 xl:w-[248px]")}>
        <NavLink to="/app/ask" title="RippleOps home" className={cx("flex h-14 items-center gap-2 px-4 text-base font-semibold tracking-tight text-fg", collapsed ? "justify-center" : "justify-center xl:justify-start")}>
          <span aria-hidden className="flex h-7 w-7 items-center justify-center rounded-md bg-blue text-sm font-bold text-on-accent">
            R
          </span>
          <span className={collapsed ? "sr-only" : "sr-only xl:not-sr-only"}>RippleOps</span>
        </NavLink>
        <nav aria-label="Main" className="max-h-[62%] flex-none space-y-1 overflow-y-auto p-2">
          {visible(PRIMARY).map(link)}
          {group("Settings", SETTINGS)}
        </nav>
        {/* A page may draw here (Ask: its conversations) when the sidebar is wide. Empty, it takes no room. */}
        <div ref={setSideEl} className="min-h-0 flex-1 overflow-hidden border-t border-hairline empty:hidden" />
        <button
          type="button"
          onClick={toggleCollapsed}
          aria-label={collapsed ? "Expand navigation" : "Collapse navigation"}
          className="pressable mx-2 mb-2 mt-auto hidden min-h-11 items-center justify-center gap-2 rounded-md text-sm text-subtle hover:bg-fg/[0.06] hover:text-fg xl:flex"
        >
          {collapsed ? <ChevronsRight aria-hidden size={18} /> : <ChevronsLeft aria-hidden size={18} />}
          {!collapsed && <span>Collapse</span>}
        </button>
      </aside>

      <div ref={setPanelEl} className="shell-panel flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-hairline bg-canvas px-4 md:px-6">
          <NavLink to="/app/ask" aria-label="RippleOps home" className="flex items-center gap-2 text-base font-semibold text-fg sm:hidden">
            <span aria-hidden className="flex h-7 w-7 items-center justify-center rounded-md bg-blue text-sm font-bold text-on-accent">
              R
            </span>
          </NavLink>
          <SectionTabs />
          <button
            type="button"
            onClick={() => setPalette(true)}
            className="pressable touch ml-auto flex min-w-0 shrink-0 items-center gap-2 rounded-md border border-line bg-surface px-3 text-sm text-subtle hover:text-muted sm:ml-0 sm:max-w-xs sm:flex-1"
          >
            <Search aria-hidden size={16} className="shrink-0" />
            <span className="sr-only min-w-0 flex-1 truncate text-left sm:not-sr-only">Search or ask</span>
            <kbd aria-hidden className="hidden rounded border border-line px-1.5 text-xs text-subtle md:block">⌘K</kbd>
          </button>
          <div className="flex items-center gap-2 sm:ml-auto">
            <GraphSwitcher />
            <AccountMenu status={status} />
          </div>
        </header>

        <main id="main" tabIndex={-1} className="min-w-0 flex-1 pb-16 outline-none sm:pb-0">
          {/* Keyed by graph: switching graphs remounts the page, so everything on it is read again from the new graph. */}
          {fullBleed ? (
            <Outlet key={graph.id} />
          ) : (
            <PageContainer>
              <PageTransition>
                <Outlet key={graph.id} />
              </PageTransition>
            </PageContainer>
          )}
        </main>
      </div>

      <nav aria-label="Primary tabs" style={{ gridTemplateColumns: `repeat(${visible(TABS).length + 1}, minmax(0, 1fr))` }} className="fixed inset-x-0 bottom-0 z-30 grid border-t border-line bg-canvas pb-[env(safe-area-inset-bottom)] sm:hidden">
        {visible(TABS).map((n) => (
          <NavLink
            key={n.label}
            to={targetOf(n, can)}
            aria-current={current?.label === n.label ? "page" : undefined}
            className={() => cx("pressable relative flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs font-medium", current?.label === n.label ? "text-fg" : "text-subtle")}
          >
            <n.icon aria-hidden size={22} />
            {n.label}
            {n.badge === "conflicts" && conflicts > 0 && <span aria-label={`${conflicts} unresolved`} className="absolute right-3 top-1.5 inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-warn/25 px-1 text-xs font-semibold text-warn">{conflicts}</span>}
          </NavLink>
        ))}
        <button type="button" onClick={() => setMore(true)} aria-haspopup="dialog" className="pressable relative flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs font-medium text-subtle">
          <MoreHorizontal aria-hidden size={22} />
          More
        </button>
      </nav>

      <Sheet open={more} onClose={() => setMore(false)} title="More">
        <div className="space-y-4 p-3">
          <ul className="space-y-1">
            <li>
              <NavLink to="/app/overview" onClick={() => setMore(false)} className="pressable flex min-h-12 items-center gap-3 rounded-md px-3 text-base font-medium text-fg hover:bg-fg/[0.06]">
                Overview
              </NavLink>
            </li>
            {visible(SETTINGS).flatMap((n) => allowedTabs(n, can)).map((t) => (
              <li key={t.to}>
                <NavLink to={t.to} onClick={() => setMore(false)} className="pressable flex min-h-12 items-center gap-3 rounded-md px-3 text-base font-medium text-fg hover:bg-fg/[0.06]">
                  {t.label}
                </NavLink>
              </li>
            ))}
            <li>
              <NavLink to="/app/memory" onClick={() => setMore(false)} className="pressable flex min-h-12 items-center gap-3 rounded-md px-3 text-base font-medium text-fg hover:bg-fg/[0.06]">
                Personal memory
              </NavLink>
            </li>
          </ul>
          <div className="border-t border-line pt-3">
            <ThemeControls />
          </div>
          <button type="button" onClick={logout} className="touch w-full rounded-md border border-line px-3 text-left text-sm font-semibold text-muted">
            Sign out
          </button>
        </div>
      </Sheet>

      <CommandPalette open={palette} onClose={() => setPalette(false)} />
    </div>
    </ShellSlotsContext.Provider>
  );
}
