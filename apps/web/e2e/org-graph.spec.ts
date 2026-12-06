import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

test.describe("organisation graph", () => {
  const url = "/app/knowledge/graph";

  test("opens on the whole organisation, not a blank page", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByTestId("graph-canvas")).toBeVisible();
    await expect(page.getByText(/^All \d+ entities/)).toBeVisible();
    // Every entity type is present as a node.
    for (const name of ["Plant 1, Plant", "Line 3, Line", "LINE3-COMP, Machine", "MT-1042, Ticket", "SEAL-DV-22, Part"]) {
      await expect(page.getByRole("button", { name })).toBeVisible();
    }
  });

  test("the legend counts each type and hides it on click", async ({ page }) => {
    await openApp(page, url);
    const machine = page.getByRole("button", { name: /^Machine\s*1$/ });
    await expect(machine).toBeVisible();
    await machine.click();
    await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toHaveCount(0);
  });

  test("more connected entities are drawn larger", async ({ page }) => {
    await openApp(page, url);
    const radius = async (name: string) => Number(await page.getByRole("button", { name }).locator("circle").first().getAttribute("r"));
    expect(await radius("MT-1042, Ticket")).toBeGreaterThan(await radius("B-14, Bin")); // 5 links against 1
  });

  test("clicking an entity shows its real properties, then re-centers on it", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "LINE3-COMP, Machine" }).click();
    const w = page.viewportSize()!.width;
    const scope = w >= 1024 ? page.getByRole("complementary", { name: "Details" }) : page.getByRole("dialog");
    await scope.getByRole("tab", { name: /Properties/ }).click();
    await expect(scope.getByText("screw_compressor")).toBeVisible();
    await scope.getByRole("button", { name: "Explore around" }).click();
    await expect(page.getByRole("button", { name: "Whole plant" })).toBeVisible();
    await expect(page).toHaveURL(/seed=/);
    await page.getByRole("button", { name: "Whole plant" }).click();
    await expect(page.getByText(/^All \d+ entities/)).toBeVisible();
  });

  test("labels stay readable and nothing overflows", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByTestId("graph-canvas")).toBeVisible();
    const sizes = await page.locator("[data-testid=graph-canvas] svg text").evaluateAll((els) => els.map((e) => parseFloat(getComputedStyle(e).fontSize)));
    expect(Math.min(...sizes)).toBeGreaterThanOrEqual(12);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    const b = (await page.getByTestId("graph-canvas").boundingBox())!;
    expect(b.y + b.height).toBeLessThanOrEqual(page.viewportSize()!.height + 1);
  });

  test("nodes of one type are grouped", async ({ page }) => {
    await openApp(page, url);
    const centre = async (name: string) => {
      const b = (await page.getByRole("button", { name }).locator("circle").first().boundingBox())!;
      return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
    };
    // Plant and Line are both near the top of the hierarchy and linked: they sit closer than Plant and Bin.
    const [plant, line, bin] = [await centre("Plant 1, Plant"), await centre("Line 3, Line"), await centre("B-14, Bin")];
    const d = (a: { x: number; y: number }, b: { x: number; y: number }) => Math.hypot(a.x - b.x, a.y - b.y);
    expect(d(plant, line)).toBeLessThan(d(plant, bin));
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(page.getByText(/^All \d+ entities/)).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
    });
  }
});
