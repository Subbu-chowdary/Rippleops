import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openApp } from "./helpers";

const ENG = "g0123456789ab";
const VIEW = "g0000000000a1";

// On a phone the table becomes a list with the same name.
const graphList = (page: Page) => page.getByRole("table", { name: "Graphs" }).or(page.getByRole("list", { name: "Graphs" }));

async function switchTo(page: Page, name: string) {
  await page.getByRole("button", { name: /Change graph/ }).click();
  await page.getByRole("menuitemradio", { name: new RegExp(name) }).click();
}

test.describe("graphs", () => {
  test("the switcher lists the user's graphs and changes what every page shows", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph");
    await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toBeVisible();
    await page.getByRole("button", { name: /Change graph/ }).click();
    const menu = page.getByRole("menu", { name: "Graphs" });
    await expect(menu.getByRole("menuitemradio")).toHaveCount(3);
    await menu.getByRole("menuitemradio", { name: /Engineering/ }).click();
    await expect(page.getByRole("button", { name: "ENG-SERVICE, Machine" })).toBeVisible();
    await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toHaveCount(0);
  });

  test("requests carry the selected graph, and the default graph sends no header", async ({ page }) => {
    const seen: string[] = [];
    page.on("request", (r) => {
      if (r.url().includes("/api/graph/overview")) seen.push(r.headers()["x-rippleops-graph"] ?? "");
    });
    await openApp(page, "/app/knowledge/graph");
    await expect.poll(() => seen.length).toBeGreaterThan(0);
    expect(seen.at(-1)).toBe("");
    await switchTo(page, "Engineering");
    await expect.poll(() => seen.at(-1)).toBe(ENG);
  });

  test("the choice is remembered after a reload", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph", "light", ENG);
    await expect(page.getByRole("button", { name: "ENG-SERVICE, Machine" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("button", { name: "ENG-SERVICE, Machine" })).toBeVisible();
    await expect(page.getByRole("button", { name: /Graph: Engineering/ })).toBeVisible();
  });

  test("a graph that no longer exists falls back to the default", async ({ page }) => {
    await openApp(page, "/app/knowledge/graph", "light", "g999999999999");
    await expect(page.getByRole("button", { name: /Graph: Default/ })).toBeVisible();
    await expect(page.getByRole("button", { name: "LINE3-COMP, Machine" })).toBeVisible();
  });

  test("conversation history is kept per graph", async ({ page }) => {
    await openApp(page, "/app/ask");
    await page.getByRole("textbox", { name: "Ask a question" }).fill("Line 3 compressor pressure drop");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
    await switchTo(page, "Engineering");
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    await expect(page.getByText("On LINE3-COMP")).toHaveCount(0);
    await switchTo(page, "Default");
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
  });

  test("a new graph can be created, is selected, and duplicates are refused", async ({ page }) => {
    await openApp(page, "/app/graphs");
    await page.getByRole("button", { name: "New graph" }).click();
    const dialog = page.getByRole("dialog", { name: "New graph" });
    await dialog.getByLabel("Name").fill("engineering");
    await dialog.getByRole("button", { name: "Create graph" }).click();
    await expect(dialog.getByText(/already exists/)).toBeVisible();
    await dialog.getByLabel("Name").fill("Support");
    await dialog.getByRole("button", { name: "Create graph" }).click();
    await expect(page.getByRole("button", { name: /Graph: Support/ })).toBeVisible();
    await expect(graphList(page).getByText("Support").first()).toBeVisible();
  });

  test("members can be added, changed and removed by a graph admin", async ({ page }) => {
    await openApp(page, "/app/graphs");
    await page.getByRole("button", { name: /Engineering/ }).first().click();
    const d = page.getByRole("dialog", { name: "Engineering" });
    await expect(d.getByText("sam@rippleops.dev", { exact: true })).toBeVisible();
    await d.getByRole("combobox", { name: /Add someone/ }).selectOption({ label: "Lee (lee@rippleops.dev)" });
    await d.getByRole("button", { name: "Add as reader" }).click();
    await expect(d.getByText("lee@rippleops.dev", { exact: true })).toBeVisible();
    await d.getByRole("combobox", { name: "Role for lee@rippleops.dev" }).selectOption("editor");
    await expect(d.getByRole("combobox", { name: "Role for lee@rippleops.dev" })).toHaveValue("editor");
    await d.getByRole("button", { name: "Remove lee@rippleops.dev" }).click();
    await expect(d.getByText("lee@rippleops.dev", { exact: true })).toHaveCount(0);
  });

  test("deleting a graph asks first, and the default graph cannot be deleted", async ({ page }) => {
    await openApp(page, "/app/graphs");
    await page.getByRole("button", { name: /^Default/ }).first().click();
    await expect(page.getByRole("dialog", { name: "Default" }).getByRole("button", { name: "Delete graph" })).toHaveCount(0);
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: /Engineering/ }).first().click();
    const d = page.getByRole("dialog", { name: "Engineering" });
    await d.getByRole("button", { name: "Delete graph" }).click();
    await expect(d.getByText("Hide this graph from everyone?")).toBeVisible();
    await d.getByRole("button", { name: "Yes, delete graph" }).click();
    await expect(graphList(page).getByText("Engineering")).toHaveCount(0);
  });

  test("a read-only graph turns writing off instead of failing later", async ({ page }) => {
    await openApp(page, "/app/knowledge/connectors", "light", VIEW);
    await expect(page.getByRole("status").filter({ hasText: "You can read" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Add source" })).toBeDisabled();
    await page.getByRole("button", { name: /Plant SOP drive/ }).filter({ visible: true }).first().click();
    await expect(page.getByRole("dialog").getByRole("button", { name: "Sync now" })).toBeDisabled();
  });

  test("nothing overflows with the switcher in the top bar", async ({ page }) => {
    await openApp(page, "/app/graphs");
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    const b = (await page.getByRole("button", { name: /Change graph/ }).boundingBox())!;
    const a = (await page.getByRole("button", { name: /account menu/ }).boundingBox())!;
    expect(b.x + b.width).toBeLessThanOrEqual(a.x + 1); // the two controls do not overlap
    expect(b.height).toBeGreaterThanOrEqual(44);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible with the switcher open (${theme})`, async ({ page }) => {
      await openApp(page, "/app/graphs", theme);
      await page.getByRole("button", { name: /Change graph/ }).click();
      await expect(page.getByRole("menu", { name: "Graphs" })).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
    });
  }
});
