import { Bot, LayoutDashboard, ListChecks, MessageSquare, Network, Plug, Settings, type LucideIcon } from "lucide-react";
import type { Capability } from "../../lib/capabilities";

/** One tab inside a section. Its label equals the page title. */
export type SectionTab = { to: string; label: string; cap: Capability; badge?: "conflicts" };

export type NavItem = {
  to: string;
  label: string;
  icon: LucideIcon;
  end?: boolean;
  badge?: "conflicts";
  /** A single page: the capability it needs. The server refuses the page's data without it; the nav hides it. */
  cap?: Capability;
  /** A section: shown when any tab is allowed, and opens the first allowed tab. */
  tabs?: SectionTab[];
};

/**
 * Five destinations, named for what a person wants rather than how the system is built. Related pages are tabs of
 * one destination instead of separate entries, so nothing is listed twice and no destination is a near-empty page.
 */
export const PRIMARY: NavItem[] = [
  // For anyone in the console; each section on the page appears only if the person holds what feeds it.
  { to: "/app/overview", label: "Overview", icon: LayoutDashboard },
  { to: "/app/ask", label: "Ask", icon: MessageSquare, cap: "ask" },
  {
    to: "/app/actions",
    label: "Activity",
    icon: ListChecks,
    badge: "conflicts",
    tabs: [
      { to: "/app/actions", label: "Activity", cap: "activity_view" },
      { to: "/app/knowledge/conflicts", label: "Conflicts", cap: "conflicts_review", badge: "conflicts" },
      { to: "/app/activity/audit", label: "Audit trail", cap: "audit_view" },
    ],
  },
  {
    to: "/app/knowledge/graph",
    label: "Knowledge",
    icon: Network,
    tabs: [
      { to: "/app/knowledge/graph", label: "Graph", cap: "knowledge_explore" },
      { to: "/app/knowledge/lineage", label: "Lineage", cap: "knowledge_explore" },
      { to: "/app/knowledge/relationships", label: "Relationships", cap: "knowledge_explore" },
      { to: "/app/knowledge/semantics", label: "Types", cap: "knowledge_explore" },
    ],
  },
  {
    to: "/app/knowledge/connectors",
    label: "Sources",
    icon: Plug,
    tabs: [
      { to: "/app/knowledge/connectors", label: "Connections", cap: "sources_manage" },
      { to: "/app/knowledge/runs", label: "Ingest runs", cap: "sources_manage" },
      { to: "/app/knowledge/docs", label: "How documents arrive", cap: "sources_manage" },
    ],
  },
  {
    to: "/app/agents",
    label: "Studio",
    icon: Bot,
    tabs: [
      { to: "/app/agents", label: "Agents", cap: "agents_manage" },
      { to: "/app/workflows", label: "Workflows", cap: "agents_manage" },
    ],
  },
];

/** Settings sit apart from the daily work: people and access, graphs, keys for other tools. */
export const SETTINGS: NavItem[] = [
  {
    to: "/app/admin",
    label: "Settings",
    icon: Settings,
    tabs: [
      { to: "/app/admin", label: "Members & access", cap: "members_manage" },
      { to: "/app/graphs", label: "Graphs", cap: "graphs_manage" },
      { to: "/app/api-keys", label: "API keys", cap: "api_keys" },
    ],
  },
];

/** Phone tab bar: the five working destinations. Overview and Settings are under More. */
export const TABS: NavItem[] = PRIMARY.filter((n) => n.label !== "Overview");

export const SECTIONS: NavItem[] = [...PRIMARY, ...SETTINGS];

type Can = (c: Capability) => boolean;

export function allowedTabs(item: NavItem, can: Can): SectionTab[] {
  return (item.tabs ?? []).filter((t) => can(t.cap));
}

export function isVisible(item: NavItem, can: Can): boolean {
  return item.tabs ? allowedTabs(item, can).length > 0 : !item.cap || can(item.cap);
}

/** Where a destination opens: its first tab the person may use. */
export function targetOf(item: NavItem, can: Can): string {
  return allowedTabs(item, can)[0]?.to ?? item.to;
}

/** The destination a path belongs to (for highlighting it in the navigation). */
export function sectionOf(pathname: string): NavItem | undefined {
  return SECTIONS.find((s) => (s.tabs ?? [{ to: s.to }]).some((t) => pathname === t.to || pathname.startsWith(t.to + "/")));
}

/** Every page a person may open, for the command palette. */
export function pagesFor(can: Can): { to: string; label: string; icon: LucideIcon }[] {
  const out: { to: string; label: string; icon: LucideIcon }[] = [];
  for (const s of SECTIONS) {
    if (!s.tabs) {
      if (!s.cap || can(s.cap)) out.push({ to: s.to, label: s.label, icon: s.icon });
      continue;
    }
    for (const t of allowedTabs(s, can)) out.push({ to: t.to, label: t.label === s.label ? s.label : `${s.label}: ${t.label}`, icon: s.icon });
  }
  return out;
}
