import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";

function walk(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else if (/\.(tsx|css)$/.test(name)) out.push(p);
  }
  return out;
}

const files = walk("src").map((p) => ({ path: relative("src", p), text: readFileSync(p, "utf8") }));
// The landing page and its effects are a self-contained dark marketing surface.
const marketing = /^(pages\/Landing\.tsx|pages\/landingEggs\.tsx|bits\/|styles\/landing-eggs\.css)/;

function offenders(re: RegExp, only?: RegExp): string[] {
  return files.filter((f) => (!only || only.test(f.path)) && re.test(f.text)).map((f) => f.path);
}

describe("design system rules", () => {
  it("uses the type scale, never arbitrary pixel font sizes", () => {
    expect(offenders(/text-\[\d+(\.\d+)?px\]/)).toEqual([]);
  });

  it("has one radius system: no squircle (curve-*) classes", () => {
    expect(offenders(/\bcurve-(sm|md|lg|xl)\b/)).toEqual([]);
  });

  it("uses flat surfaces: no glass (material) classes or backdrop blur outside marketing", () => {
    const hits = files.filter((f) => !marketing.test(f.path) && (/(?<![\w-])material(-elevated)?(?![\w-])/.test(f.text) || /backdrop-(blur|filter)/.test(f.text)));
    expect(hits.map((f) => f.path)).toEqual([]);
  });

  it("takes colours from tokens, not hex literals, in app pages and components", () => {
    const hits = files.filter((f) => /^(pages|components)\//.test(f.path) && !marketing.test(f.path) && /#[0-9a-fA-F]{6}\b/.test(f.text));
    expect(hits.map((f) => f.path)).toEqual([]);
  });

  it("does not load fonts from a third party", () => {
    expect(offenders(/fonts\.googleapis\.com|fonts\.gstatic\.com/)).toEqual([]);
    expect(readFileSync("index.html", "utf8")).not.toMatch(/fonts\.g/);
  });
});
