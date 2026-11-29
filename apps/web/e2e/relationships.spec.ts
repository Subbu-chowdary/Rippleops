import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

test.describe("relationships", () => {
  const url = "/app/knowledge/relationships";

  test("shows the flow with kinds, bands and an accessible table of the same data", async ({ page }) => {
    await openApp(page, url);
    const canvas = page.getByTestId("relationship-canvas");
    await expect(canvas).toBeVisible();
    for (const kind of ["Ticket", "Machine", "Person"]) await expect(canvas.locator("svg text").filter({ hasText: kind }).first()).toBeVisible();
    expect(await canvas.locator("svg path").count()).toBe(7);
    const table = page.getByRole("table", { name: "Relationship groups and their counts" });
    await expect(table.getByRole("row")).toHaveCount(1 + 7 + 1); // header, groups, total
    await expect(table.getByRole("row", { name: /Total\s+50/ })).toBeVisible();
  });

  test("chord view draws one arc per kind and one chord per group", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("radio", { name: "chord" }).click();
    const canvas = page.getByTestId("relationship-canvas");
    // 7 chords (stroked, no fill) + 7 kind arcs (filled)
    await expect.poll(() => canvas.locator("svg path").count()).toBe(14);
  });

  test("hiding a relationship type removes its band and its row", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "MENTIONS" }).click();
    await expect(page.getByTestId("relationship-canvas").locator("svg path")).toHaveCount(6);
    await expect(page.getByRole("table").getByText("MENTIONS")).toHaveCount(0);
    await expect(page.getByRole("row", { name: /Total\s+41/ })).toBeVisible();
  });

  test("hovering a row highlights that band only", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("row", { name: /REPORTED_ON/ }).hover();
    const opacities = await page.getByTestId("relationship-canvas").locator("svg path").evaluateAll((els) => els.map((e) => Number(e.getAttribute("stroke-opacity"))));
    expect(opacities.filter((o) => o > 0.5)).toHaveLength(1);
    expect(opacities.filter((o) => o < 0.2).length).toBe(6);
  });

  test("labels are at least 12px and nothing overflows or leaves the screen", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByTestId("relationship-canvas")).toBeVisible();
    const sizes = await page.locator("[data-testid=relationship-canvas] svg text").evaluateAll((els) => els.map((e) => parseFloat(getComputedStyle(e).fontSize)));
    expect(Math.min(...sizes)).toBeGreaterThanOrEqual(12);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    const b = (await page.getByTestId("relationship-canvas").boundingBox())!;
    expect(b.width).toBeGreaterThan(200);
    expect(b.height).toBeGreaterThanOrEqual(300);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(page.getByTestId("relationship-canvas")).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
    });
  }
});
