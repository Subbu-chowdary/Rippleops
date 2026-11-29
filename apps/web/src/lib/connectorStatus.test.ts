import { describe, expect, it } from "vitest";
import { connectorState, needsAttention } from "./connectorStatus";

describe("connectorState", () => {
  it("maps known statuses to one label and tone", () => {
    expect(connectorState({ status: "ready" })).toMatchObject({ label: "Ready", tone: "ok" });
    expect(connectorState({ status: "syncing" })).toMatchObject({ label: "Syncing", tone: "info" });
    expect(connectorState({ status: "needs_reauth" })).toMatchObject({ label: "Needs reauth", tone: "warn" });
    expect(connectorState({ status: "error" })).toMatchObject({ tone: "danger" });
  });
  it("treats a recorded error as needing attention", () => {
    expect(needsAttention({ status: "ready", last_error: "401" })).toBe(true);
    expect(needsAttention({ status: "ready" })).toBe(false);
  });
  it("defaults to not connected", () => {
    expect(connectorState({}).label).toBe("Not connected");
  });
});
