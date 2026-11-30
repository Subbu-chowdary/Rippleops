import { describe, expect, it } from "vitest";
import { validateMemoryText } from "./memory";

describe("memory text", () => {
  it("needs something to remember", () => {
    expect(validateMemoryText("   ", 300)).toMatch(/Write what/);
  });
  it("counts characters, not bytes, and ignores extra spaces", () => {
    expect(validateMemoryText("मशीन ".repeat(40), 300)).toBeNull();
    expect(validateMemoryText("x".repeat(301), 300)).toMatch(/under 300/);
    expect(validateMemoryText("a    b", 3)).toBeNull();
  });
});
