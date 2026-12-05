import type { Capability } from "../../lib/capabilities";
import { AlertTriangle, Bot, Brain, KeyRound, Layers, Share2, FileText, GitBranch, Home, ListChecks, MessageSquare, Network, Plug, Shapes, Shield, RefreshCw, type LucideIcon } from "lucide-react";

export type NavItem = {
  to: string;
  label: string; // equals the page title
  icon: LucideIcon;
  end?: boolean;
  badge?: "conflicts";
  /** The capability the page needs. The server refuses the page's data without it; the nav simply hides it. */
  cap?: Capability;
};

/** Five primary destinations: always on the rail, sidebar and (four of them plus More) the phone tab bar. */
export const PRIMARY: NavItem[] = [
  { to: "/app", label: "Home", icon: Home, end: true, cap: "ask" },
  { to: "/app/ask", label: "Ask", icon: MessageSquare, cap: "ask" },
  { to: "/app/actions", label: "Activity", icon: ListChecks, cap: "activity_view" },
  { to: "/app/knowledge/conflicts", label: "Conflicts", icon: AlertTriangle, badge: "conflicts", cap: "conflicts_review" },
  { to: "/app/knowledge/connectors", label: "Sources", icon: Plug, cap: "sources_manage" },
];

export const EXPLORE: NavItem[] = [
  { to: "/app/knowledge/graph", label: "Graph", icon: Network, cap: "knowledge_explore" },
  { to: "/app/knowledge/lineage", label: "Lineage", icon: GitBranch, cap: "knowledge_explore" },
  { to: "/app/knowledge/relationships", label: "Relationships", icon: Share2, cap: "knowledge_explore" },
  { to: "/app/knowledge/semantics", label: "Semantics", icon: Shapes, cap: "knowledge_explore" },
];

export const MANAGE: NavItem[] = [
  { to: "/app/agents", label: "Agents", icon: Bot, cap: "agents_manage" },
  { to: "/app/graphs", label: "Graphs", icon: Layers, cap: "graphs_manage" },
  { to: "/app/memory", label: "Memory", icon: Brain, cap: "ask" },
  { to: "/app/knowledge/docs", label: "Documents", icon: FileText, cap: "sources_manage" },
  { to: "/app/knowledge/workflows", label: "Ingest runs", icon: RefreshCw, cap: "sources_manage" },
  { to: "/app/api-keys", label: "API keys", icon: KeyRound, cap: "api_keys" },
  { to: "/app/admin", label: "Members & access", icon: Shield, cap: "members_manage" },
];

/** Phone tab bar: all five primary destinations in one tap, plus More for the rest. */
export const TABS: NavItem[] = PRIMARY;

export const ALL: NavItem[] = [...PRIMARY, ...EXPLORE, ...MANAGE];
