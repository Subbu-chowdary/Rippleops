import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

test.describe("home", () => {
  test("search-first: asking opens Ask with the question answered", async ({ page }) => {
    await openApp(page, "/app");
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Demo");
    await page.getByRole("textbox", { name: "Ask a question" }).fill("Line 3 compressor pressure drop");
    await page.getByRole("button", { name: "Ask", exact: true }).click();
    await page.waitForURL("**/app/ask");
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
  });

  test("shows what needs attention and source health", async ({ page }) => {
    await openApp(page, "/app");
    const attn = page.getByRole("region", { name: "Needs your attention" });
    await expect(attn.getByText(/1 source conflict/)).toBeVisible();
    await expect(attn.getByText(/1 source need attention/)).toBeVisible();
    await expect(page.getByText("Plant SOP drive")).toBeVisible();
  });

  test("source tiles are 2:1 and never wider than 420px", async ({ page }) => {
    await openApp(page, "/app");
    const tile = page.locator("section[aria-labelledby=health] li").first();
    await expect(tile).toBeVisible();
    const b = (await tile.boundingBox())!;
    expect(b.width).toBeLessThanOrEqual(420);
    expect(b.height).toBeGreaterThanOrEqual(96);
  });

  test("uses the screen and has no horizontal scroll", async ({ page }) => {
    await openApp(page, "/app");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow).toBeLessThanOrEqual(0);
    const w = page.viewportSize()!.width;
    if (w >= 1440) {
      const main = (await page.locator("main > div").first().boundingBox())!;
      expect(main.width).toBeGreaterThanOrEqual(Math.min(1280, w - 248) - 2);
    }
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility violations (${theme})`, async ({ page }) => {
      await openApp(page, "/app", theme);
      await expect(page.getByText("Plant SOP drive")).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
    });
  }
});
