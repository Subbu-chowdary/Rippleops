// Fails when the first-load JavaScript (the entry chunk, gzipped) grows past the budget.
import { readdirSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";

const BUDGET_KB = Number(process.env.BUNDLE_BUDGET_KB || 150);
const dir = new URL("../dist/assets/", import.meta.url);
const entry = readdirSync(dir).find((f) => /^index-.*\.js$/.test(f));
if (!entry) {
  console.error("no entry chunk found: run `npm run build` first");
  process.exit(2);
}
const kb = gzipSync(readFileSync(new URL(entry, dir))).length / 1024;
console.log(`entry ${entry}: ${kb.toFixed(1)} KB gzipped (budget ${BUDGET_KB} KB)`);
if (kb > BUDGET_KB) {
  console.error("over budget");
  process.exit(1);
}
