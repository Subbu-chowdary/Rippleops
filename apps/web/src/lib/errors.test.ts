import { describe, expect, it } from "vitest";
import { describeError } from "./errors";

describe("describeError", () => {
  it("explains an unreachable server", () => {
    expect(describeError(new TypeError("Failed to fetch"))).toMatch(/can't reach the server/i);
  });
  it("explains a graph timeout instead of leaking the Go error", () => {
    const raw = 'Error: Post "http://graph:8081/v1/search": context deadline exceeded';
    expect(describeError(new Error(raw))).toBe("The graph took too long to answer. Try again in a moment.");
  });
  it("maps session, permission and capacity failures to next steps", () => {
    expect(describeError("401 unauthorized")).toMatch(/sign in again/i);
    expect(describeError("403 forbidden")).toMatch(/permission/i);
    expect(describeError("507 capacity exceeded")).toMatch(/capacity/i);
  });
  it("points conflict errors at the Conflicts screen", () => {
    expect(describeError('{"error":"unresolved_contradictions"}')).toBe("Sources disagree on this. Resolve the conflict in Conflicts, then retry.");
  });
  it("unwraps a JSON error body and strips the Error: prefix", () => {
    expect(describeError(new Error('{"error":"proposal already confirmed"}'))).toBe("proposal already confirmed");
    expect(describeError("Error: Error: something specific")).toBe("something specific");
  });
  it("truncates very long unknown messages", () => {
    expect(describeError("x".repeat(500)).length).toBeLessThanOrEqual(200);
  });
  it("never returns an empty message", () => {
    expect(describeError(undefined)).not.toBe("");
  });
});
