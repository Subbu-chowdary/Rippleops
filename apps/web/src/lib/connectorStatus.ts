import type { Connector } from "./api";

export type ConnectorState = "ready" | "syncing" | "indexing" | "connected" | "needs_attention" | "not_connected";
export type Tone = "neutral" | "ok" | "warn" | "danger" | "info";

/** One vocabulary for connector health, shared by Home and Sources. */
export function connectorState(c: Pick<Connector, "status" | "last_error">): { state: ConnectorState; label: string; tone: Tone } {
  const s = (c.status || "not_connected").toLowerCase();
  if (s === "needs_review") return { state: "needs_attention", label: "Review tools", tone: "warn" };
  if (c.last_error && s !== "syncing" && s !== "indexing")
    return { state: "needs_attention", label: "Needs attention", tone: "danger" };
  if (s === "ready") return { state: "ready", label: "Ready", tone: "ok" };
  if (s === "syncing") return { state: "syncing", label: "Syncing", tone: "info" };
  if (s === "indexing") return { state: "indexing", label: "Indexing", tone: "info" };
  if (s === "connected") return { state: "connected", label: "Connected", tone: "ok" };
  if (s === "error" || s === "needs_reauth" || s === "setup_incomplete" || c.last_error)
    return { state: "needs_attention", label: s === "needs_reauth" ? "Needs reauth" : s === "setup_incomplete" ? "Setup incomplete" : "Needs attention", tone: s === "error" ? "danger" : "warn" };
  return { state: "not_connected", label: "Not connected", tone: "neutral" };
}

export function needsAttention(c: Pick<Connector, "status" | "last_error">): boolean {
  return connectorState(c).state === "needs_attention";
}
