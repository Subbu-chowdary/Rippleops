import { describe, expect, it } from "vitest";
import { snippets, validateClient } from "./apiKeys";

describe("api key helpers", () => {
  it("validates the form", () => {
    expect(validateClient("  ", ["search"])).toMatch(/name/);
    expect(validateClient("x".repeat(81), ["search"])).toMatch(/80/);
    expect(validateClient("Dashboard", [])).toMatch(/at least one/);
    expect(validateClient("Dashboard", ["search"])).toBeNull();
  });
  it("shows an example only for what the key may do", () => {
    const s = snippets("https://ops.example.com/", "rop_abc", ["search"]);
    expect(s.map((x) => x.label)).toEqual(["Search"]);
    expect(s[0].code).toContain("https://ops.example.com/v1/public/search");
    expect(s[0].code).toContain("Bearer rop_abc");
    const m = snippets("https://ops.example.com", "rop_abc", ["mcp", "chat"]);
    expect(m.map((x) => x.label)).toEqual(["Chat", "MCP server (Claude Desktop, Cursor and others)"]);
    expect(JSON.parse(m[1].code).mcpServers.rippleops.url).toBe("https://ops.example.com/v1/public/mcp");
  });
});
