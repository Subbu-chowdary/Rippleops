import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

for (const theme of ["light", "dark"] as const) {
  test.describe(`ui-kit (${theme})`, () => {
    test.beforeEach(async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem("rippleops.theme", t), theme);
      await page.goto("/ui-kit");
      await expect(page.getByRole("heading", { name: "Design system" })).toBeVisible();
    });

    test("never scrolls horizontally", async ({ page }) => {
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    });

    test("has no serious accessibility violations", async ({ page }) => {
      const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
      const bad = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.target}`)).toEqual([]);
    });

    test("uses the bundled fonts and the type scale", async ({ page }) => {
      const info = await page.evaluate(async () => {
        await Promise.all([document.fonts.load('16px "Inter Variable"'), document.fonts.load('14px "IBM Plex Mono"')]);
        await document.fonts.ready;
        const sizes = [...document.querySelectorAll("section p")].slice(0, 7).map((p) => getComputedStyle(p).fontSize);
        return { inter: document.fonts.check('16px "Inter Variable"'), mono: document.fonts.check('14px "IBM Plex Mono"'), sizes };
      });
      expect(info.inter).toBe(true);
      expect(info.mono).toBe(true);
      expect(info.sizes).toEqual(["12px", "14px", "16px", "18px", "22px", "28px", "36px"]);
    });

    test("meets touch-target sizes for buttons", async ({ page }) => {
      const smallest = await page.evaluate(() =>
        Math.min(...[...document.querySelectorAll("button")].map((b) => Math.min(b.getBoundingClientRect().width, b.getBoundingClientRect().height))),
      );
      expect(smallest).toBeGreaterThanOrEqual(44);
    });
  });
}
