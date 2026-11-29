import { describe, expect, it } from "vitest";
import { layoutPath } from "./evidenceLayout";
import { sizeClassFor } from "./useSizeClass";

describe("sizeClassFor", () => {
  it("matches the Tailwind screens at the boundaries", () => {
    expect(sizeClassFor(390)).toBe("compact");
    expect(sizeClassFor(639)).toBe("compact");
    expect(sizeClassFor(640)).toBe("medium");
    expect(sizeClassFor(1023)).toBe("medium");
    expect(sizeClassFor(1024)).toBe("expanded");
    expect(sizeClassFor(1439)).toBe("expanded");
    expect(sizeClassFor(1440)).toBe("large");
    expect(sizeClassFor(1919)).toBe("large");
    expect(sizeClassFor(1920)).toBe("xl");
    expect(sizeClassFor(2560)).toBe("xl");
  });
});

describe("layoutPath", () => {
  it("keeps every node inside the canvas with distinct, ordered positions", () => {
    for (const n of [1, 2, 3, 6, 12]) {
      const pts = layoutPath(n);
      expect(pts).toHaveLength(n);
      for (const p of pts) {
        expect(p.x).toBeGreaterThanOrEqual(5);
        expect(p.x).toBeLessThanOrEqual(95);
        expect(p.y).toBeGreaterThanOrEqual(20);
        expect(p.y).toBeLessThanOrEqual(80);
      }
      const xs = pts.map((p) => p.x);
      expect([...xs].sort((a, b) => a - b)).toEqual(xs);
    }
    expect(layoutPath(0)).toEqual([]);
  });
});
