import { AlertTriangle, Bot, Brain, KeyRound, Layers, Share2, FileText, GitBranch, Home, ListChecks, MessageSquare, Network, Plug, Shapes, Shield, RefreshCw, type LucideIcon } from "lucide-react";

export type NavItem = {
  to: string;
  label: string; // equals the page title
  icon: LucideIcon;
  end?: boolean;
  badge?: "conflicts";
  adminOnly?: boolean;
};

/** Five primary destinations: always on the rail, sidebar and (four of them plus More) the phone tab bar. */
export const PRIMARY: NavItem[] = [
  { to: "/app", label: "Home", icon: Home, end: true },
  { to: "/app/ask", label: "Ask", icon: MessageSquare },
  { to: "/app/actions", label: "Activity", icon: ListChecks },
  { to: "/app/knowledge/conflicts", label: "Conflicts", icon: AlertTriangle, badge: "conflicts" },
  { to: "/app/knowledge/connectors", label: "Sources", icon: Plug },
];

export const EXPLORE: NavItem[] = [
  { to: "/app/knowledge/graph", label: "Graph", icon: Network },
  { to: "/app/knowledge/lineage", label: "Lineage", icon: GitBranch },
  { to: "/app/knowledge/relationships", label: "Relationships", icon: Share2 },
  { to: "/app/knowledge/semantics", label: "Semantics", icon: Shapes },
];

export const MANAGE: NavItem[] = [
  { to: "/app/agents", label: "Agents", icon: Bot },
  { to: "/app/graphs", label: "Graphs", icon: Layers },
  { to: "/app/memory", label: "Memory", icon: Brain },
  { to: "/app/knowledge/docs", label: "Documents", icon: FileText },
  { to: "/app/knowledge/workflows", label: "Ingest runs", icon: RefreshCw },
  { to: "/app/api-keys", label: "API keys", icon: KeyRound, adminOnly: true },
  { to: "/app/admin", label: "Admin", icon: Shield, adminOnly: true },
];

/** Phone tab bar: all five primary destinations in one tap, plus More for the rest. */
export const TABS: NavItem[] = PRIMARY;

export const ALL: NavItem[] = [...PRIMARY, ...EXPLORE, ...MANAGE];
