/**
 * What the signed-in person may do. The server decides and enforces this (the gateway refuses anything else); the app
 * only uses it to show the right screens. Keep the list in step with packages/go/authz/capabilities.go.
 */
export type Capability =
  | "ask"
  | "work_orders"
  | "own_history"
  | "activity_view"
  | "conflicts_review"
  | "knowledge_explore"
  | "sources_manage"
  | "agents_manage"
  | "runs_export"
  | "graphs_manage"
  | "members_manage"
  | "api_keys"
  | "audit_view";

export const ALL_CAPABILITIES: Capability[] = [
  "ask",
  "work_orders",
  "own_history",
  "activity_view",
  "conflicts_review",
  "knowledge_explore",
  "sources_manage",
  "agents_manage",
  "runs_export",
  "graphs_manage",
  "members_manage",
  "api_keys",
  "audit_view",
];

/** Plain-language names and descriptions, for the access screen. */
export const CAPABILITY_INFO: Record<Capability, { label: string; description: string; group: "Voice" | "Console" | "Administration" }> = {
  ask: { label: "Ask", description: "Ask questions by voice or text.", group: "Voice" },
  work_orders: { label: "Raise work orders", description: "Propose and confirm work orders (always read back first).", group: "Voice" },
  own_history: { label: "Own history", description: "See the work orders they raised.", group: "Voice" },
  activity_view: { label: "Activity", description: "See everyone's questions, proposals and agent runs.", group: "Console" },
  conflicts_review: { label: "Review conflicts", description: "See and settle contradictions between sources.", group: "Console" },
  knowledge_explore: { label: "Explore knowledge", description: "Browse the graph, where facts came from and their types.", group: "Console" },
  sources_manage: { label: "Manage sources", description: "Connect sources, push documents and run ingest.", group: "Console" },
  agents_manage: { label: "Manage agents", description: "Create, edit and publish assistants.", group: "Console" },
  runs_export: { label: "Export runs", description: "Download run history as CSV.", group: "Console" },
  graphs_manage: { label: "Manage graphs", description: "Create and delete graphs and manage their members.", group: "Administration" },
  members_manage: { label: "Manage people", description: "Invite people, give roles and change these switches.", group: "Administration" },
  api_keys: { label: "API keys", description: "Create and revoke keys for other tools.", group: "Administration" },
  audit_view: { label: "Audit trail", description: "Read and export who did what.", group: "Administration" },
};

/** Capabilities that need the console. Someone with none of them gets the voice-only app. */
export const CONSOLE_CAPABILITIES: Capability[] = [
  "activity_view",
  "conflicts_review",
  "knowledge_explore",
  "sources_manage",
  "agents_manage",
  "runs_export",
  "graphs_manage",
  "members_manage",
  "api_keys",
  "audit_view",
];

const KNOWN = new Set<string>(ALL_CAPABILITIES);

/** Keeps only known capabilities, so a bad or old value from storage cannot grant anything. */
export function parseCapabilities(input: unknown): Capability[] {
  if (!Array.isArray(input)) return [];
  return ALL_CAPABILITIES.filter((c) => input.includes(c)).filter((c) => KNOWN.has(c));
}

/** Before the server answers (a cached session), the legacy role gives a safe guess; the server's answer replaces it. */
export function legacyCapabilities(role: string | undefined): Capability[] {
  switch (role) {
    case "admin":
      return [...ALL_CAPABILITIES];
    case "operator":
      return ["ask", "work_orders", "own_history"];
    case "viewer":
      return ["ask", "own_history"];
    default:
      return [];
  }
}

export function needsConsole(caps: readonly Capability[]): boolean {
  return CONSOLE_CAPABILITIES.some((c) => caps.includes(c));
}
