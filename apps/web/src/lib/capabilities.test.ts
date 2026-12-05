import { describe, expect, it } from "vitest";
import { ALL_CAPABILITIES, CAPABILITY_INFO, legacyCapabilities, needsConsole, parseCapabilities } from "./capabilities";

describe("capabilities", () => {
  it("drops unknown or malformed values so stored data cannot grant anything", () => {
    expect(parseCapabilities(["ask", "superuser", 3, "audit_view"])).toEqual(["ask", "audit_view"]);
    expect(parseCapabilities("ask")).toEqual([]);
    expect(parseCapabilities(undefined)).toEqual([]);
  });

  it("decides between the voice app and the console", () => {
    expect(needsConsole(["ask", "work_orders", "own_history"])).toBe(false);
    expect(needsConsole(["ask", "knowledge_explore"])).toBe(true);
    expect(needsConsole([])).toBe(false);
  });

  it("guesses safely from the legacy role until the server answers", () => {
    expect(legacyCapabilities("admin")).toEqual(ALL_CAPABILITIES);
    expect(legacyCapabilities("operator")).toEqual(["ask", "work_orders", "own_history"]);
    expect(legacyCapabilities("viewer")).toEqual(["ask", "own_history"]);
    expect(legacyCapabilities(undefined)).toEqual([]);
    expect(needsConsole(legacyCapabilities("operator"))).toBe(false);
  });

  it("names every capability in plain language", () => {
    for (const c of ALL_CAPABILITIES) {
      expect(CAPABILITY_INFO[c].label.length).toBeGreaterThan(2);
      expect(CAPABILITY_INFO[c].description).toMatch(/\.$/);
    }
  });
});
