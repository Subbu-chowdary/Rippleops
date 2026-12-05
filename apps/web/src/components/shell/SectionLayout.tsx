import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useAuth } from "../../lib/auth";
import { cx } from "../ui";
import { allowedTabs, sectionOf, type NavItem } from "./nav";
import { useConflictCount } from "./useConflictCount";

/** Pages of a destination render through this; the tabs themselves live in the top bar (SectionTabs). */
export function SectionLayout(_: { section: NavItem }) {
  return <Outlet />;
}

/**
 * The pages of the current destination, in the top bar so they never take height from full-screen pages (the graph
 * canvas). Larger screens get pill tabs, a phone a compact picker. Only pages the person may use are listed, and a
 * destination with one page shows nothing.
 */
export function SectionTabs() {
  const { can } = useAuth();
  const loc = useLocation();
  const nav = useNavigate();
  const conflicts = useConflictCount();
  const section = sectionOf(loc.pathname);
  const tabs = section ? allowedTabs(section, can) : [];
  if (!section || tabs.length < 2) return null;
  const current = tabs.find((t) => loc.pathname === t.to || loc.pathname.startsWith(t.to + "/"))?.to ?? tabs[0].to;
  return (
    <>
      <label className="min-w-0 sm:hidden">
        <span className="sr-only">{section.label} page</span>
        <select value={current} onChange={(e) => nav(e.target.value)} className="touch max-w-[11rem] rounded-md border border-line-control bg-surface px-2 text-sm font-medium text-fg">
          {tabs.map((t) => (
            <option key={t.to} value={t.to}>
              {t.label}
              {t.badge === "conflicts" && conflicts > 0 ? ` (${conflicts})` : ""}
            </option>
          ))}
        </select>
      </label>
      <nav aria-label={`${section.label} pages`} className="hidden min-w-0 items-center gap-1 overflow-x-auto sm:flex">
        {tabs.map((t) => (
          <NavLink
            key={t.to}
            to={t.to}
            end
            className={({ isActive }) =>
              cx("pressable touch inline-flex shrink-0 items-center gap-2 rounded-md px-3 text-sm font-medium", isActive ? "bg-fg/[0.07] text-fg" : "text-muted hover:bg-fg/[0.04] hover:text-fg")
            }
          >
            {t.label}
            {t.badge === "conflicts" && conflicts > 0 && (
              <span aria-label={`${conflicts} unresolved`} className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-warn/20 px-1 text-xs font-semibold text-warn">
                {conflicts}
              </span>
            )}
          </NavLink>
        ))}
      </nav>
    </>
  );
}
