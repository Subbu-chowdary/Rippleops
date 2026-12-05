import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

for (const route of ["graph", "lineage"] as const) {
  test.describe(`explore ${route}`, () => {
    const url = `/app/knowledge/${route}?seed=LINE3-COMP`;

    test("canvas fills the screen and never exceeds the viewport", async ({ page }) => {
      await openApp(page, url);
      const canvas = page.getByTestId("graph-canvas");
      await expect(canvas).toBeVisible();
      await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toBeVisible();
      const b = (await canvas.boundingBox())!;
      const vp = page.viewportSize()!;
      expect(b.y + b.height).toBeLessThanOrEqual(vp.height + 1);
      // The canvas takes everything the navigation rail and the docked inspector leave.
      const nav = vp.width >= 1440 ? 248 : vp.width >= 640 ? 64 : 0;
      const inspector = vp.width >= 1024 ? 360 : 0;
      expect(b.width).toBeGreaterThanOrEqual(vp.width - nav - inspector - 2);
      expect(b.height).toBeGreaterThanOrEqual(240);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    });

    test("labels are at least 12px", async ({ page }) => {
      await openApp(page, url);
      await expect(page.getByTestId("graph-canvas")).toBeVisible();
      const sizes = await page.locator("[data-testid=graph-canvas] svg text").evaluateAll((els) => els.map((e) => parseFloat(getComputedStyle(e).fontSize)));
      expect(sizes.length).toBeGreaterThan(0);
      expect(Math.min(...sizes)).toBeGreaterThanOrEqual(12);
    });

    test("selecting a node shows its details and connections", async ({ page }) => {
      await openApp(page, url);
      await page.getByRole("button", { name: "MT-1042, Ticket" }).click();
      const w = page.viewportSize()!.width;
      const scope = w >= 1024 ? page.getByRole("complementary", { name: "Details" }) : page.getByRole("dialog");
      await expect(scope.getByRole("heading", { name: "MT-1042" })).toBeVisible();
      await expect(scope.getByRole("tab", { name: /Relationships/ })).toHaveAttribute("aria-selected", "true");
      await expect(scope.getByRole("button", { name: /Line 3 compressor/ }).first()).toBeVisible();
    });

    test("a node can be reached and selected from the keyboard", async ({ page }) => {
      await openApp(page, url);
      const node = page.getByRole("button", { name: "SEAL-DV-22, Part" });
      await node.focus();
      await page.keyboard.press("Enter");
      await expect(node).toHaveAttribute("aria-pressed", "true");
    });

    test("zoom buttons change the view and fit restores it", async ({ page }) => {
      await openApp(page, url);
      const a = page.getByRole("button", { name: "LINE3-COMP, Machine" });
      const b = page.getByRole("button", { name: "B-14, Bin" });
      const gap = async () => {
        const [p, q] = [(await a.boundingBox())!, (await b.boundingBox())!];
        return Math.hypot(p.x - q.x, p.y - q.y);
      };
      const before = await gap();
      await page.getByRole("button", { name: "Zoom in" }).click();
      await expect.poll(gap).toBeGreaterThan(before + 1);
      await page.getByRole("button", { name: "Fit to screen" }).click();
      await expect.poll(async () => Math.abs((await gap()) - before)).toBeLessThan(2);
    });

    test("hiding a node type removes it from the canvas", async ({ page }) => {
      await openApp(page, url);
      await page.getByRole("button", { name: /^Part\s*\d+$/ }).click();
      await expect(page.getByRole("button", { name: "SEAL-DV-22, Part" })).toHaveCount(0);
    });

    test("an unknown entity says so", async ({ page }) => {
      await openApp(page, `/app/knowledge/${route}?seed=NOPE-999`);
      await expect(page.getByText("Nothing found")).toBeVisible();
    });

    for (const theme of ["light", "dark"] as const) {
      test(`no serious accessibility violations (${theme})`, async ({ page }) => {
        await openApp(page, url, theme);
        await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toBeVisible();
        const r = await new AxeBuilder({ page }).analyze();
        const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
        expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
      });
    }
  });
}

test("the store panel shows the graph store", async ({ page }) => {
  await openApp(page, "/app/knowledge/graph?seed=LINE3-COMP");
  await expect(page.getByText("7 nodes · 6 edges · 3 passages")).toBeVisible();
});

test.describe("focused exploration", () => {
  const scopeOf = (page: import("@playwright/test").Page) =>
    page.viewportSize()!.width >= 1024 ? page.getByRole("complementary", { name: "Details" }) : page.getByRole("dialog");

  test("typing suggests entities by name, and picking one explores around it", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph");
    const box = page.getByRole("combobox", { name: "Find an entity" });
    await box.fill("seal");
    const option = page.getByRole("option", { name: /Discharge valve seal/ });
    await expect(option).toBeVisible();
    await box.press("Enter");
    await expect(page).toHaveURL(/seed=SEAL-DV-22/);
    await expect(page.getByRole("button", { name: "SEAL-DV-22, Part" })).toBeVisible();
  });

  test("the inspector shows stock on the relationship and where the facts came from", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph?seed=LINE3-COMP");
    await page.getByRole("button", { name: "SEAL-DV-22, Part" }).click();
    const scope = scopeOf(page);
    await expect(scope.getByRole("heading", { name: "Discharge valve seal" })).toBeVisible();
    await expect(scope.getByText("qty 3")).toBeVisible();
    await scope.getByRole("tab", { name: /Sources/ }).click();
    await expect(scope.getByText("Compressor SOP")).toBeVisible();
  });

  test("Path shows the chain between a machine and a bin", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph?view=path&from=LINE3-COMP&to=B-14");
    const chain = page.getByRole("list", { name: "Path" });
    await expect(chain).toBeVisible();
    await expect(chain.getByRole("button")).toHaveText(["Line 3 compressor", "MT-1042", "Discharge valve seal", "B-14"]);
  });

  test("Tree places a machine in the plant and Back returns", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph?view=tree");
    await page.getByRole("region", { name: "Top level" }).getByRole("button", { name: /^Plant 1/ }).click();
    await page.getByRole("region", { name: "Inside Plant 1" }).getByRole("button", { name: /^Line 3/ }).click();
    await expect(page.getByRole("navigation", { name: "Where this sits" }).getByText("Line 3")).toBeVisible();
    await expect(page.getByRole("region", { name: "Inside Line 3" }).getByRole("button", { name: /^Line 3 compressor/ })).toBeVisible();
    await page.getByRole("button", { name: "Back" }).click();
    await expect(page).toHaveURL(/id=plant-1/);
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`path and tree have no serious accessibility problems (${scheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      for (const url of ["/app/knowledge/graph?view=path&from=LINE3-COMP&to=B-14", "/app/knowledge/graph?view=tree&id=line-3"]) {
        await openApp(page, url);
        await page.waitForTimeout(300);
        const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
        expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => v.id)).toEqual([]);
      }
    });
  }
});
