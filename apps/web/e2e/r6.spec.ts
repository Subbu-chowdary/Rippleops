import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

async function noSeriousViolations(page: import("@playwright/test").Page) {
  const r = await new AxeBuilder({ page }).analyze();
  const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
}
const vis = (l: import("@playwright/test").Locator) => l.filter({ visible: true }).first();
async function noHScroll(page: import("@playwright/test").Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
}

test.describe("sources", () => {
  const url = "/app/knowledge/connectors";
  test("lists sources with plain statuses and opens a drawer", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByRole("heading", { name: "Sources", level: 1 })).toBeVisible();
    await expect(vis(page.getByText("Ready", { exact: true }))).toBeVisible();
    await expect(vis(page.getByText("Syncing", { exact: true }))).toBeVisible();
    await expect(vis(page.getByText("Needs reauth", { exact: true }))).toBeVisible();
    await noHScroll(page);
    await vis(page.getByRole("button", { name: /Plant SOP drive/ })).click();
    const drawer = page.getByRole("dialog", { name: "Plant SOP drive" });
    await expect(drawer).toBeVisible();
    await drawer.getByRole("button", { name: "Sync now" }).click();
    await expect(drawer.getByText("Synced 12 documents, 40 chunks.")).toBeVisible();
  });

  test("opening a drawer does not move the page", async ({ page }) => {
    await openApp(page, url);
    const before = await page.evaluate(() => window.scrollY);
    await vis(page.getByRole("button", { name: /Maintenance tickets/ })).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    expect(await page.evaluate(() => window.scrollY)).toBe(before);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("adds a source through the catalog", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Folder/ }).click();
    await page.getByLabel("Folder path").fill("/data/docs");
    await page.getByRole("button", { name: "Connect" }).click();
    await expect(page.getByRole("dialog", { name: "Folder" })).toBeVisible();
    await expect(vis(page.getByText("Connected", { exact: true }))).toBeVisible();
  });

  test("a polled source asks how much to bring in, and masks its credential", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Slack \(MCP\)/ }).click();
    const scope = page.getByRole("group", { name: "What to bring in" });
    await expect(scope.getByRole("radio", { name: /Only what I choose/ })).toBeChecked();
    await expect(page.getByLabel(/Slack user token/)).toHaveAttribute("type", "password");
    await scope.getByRole("radio", { name: /Links first/ }).check();
    await page.getByLabel("Slack channels").fill("#maintenance");
    const sent = page.waitForRequest((r) => r.url().endsWith("/api/connectors") && r.method() === "POST");
    await page.getByRole("button", { name: "Connect" }).click();
    expect((await sent).postDataJSON()).toMatchObject({ template_id: "slack-mcp", ingest_scope: "references", channels: "#maintenance" });
  });

  test("a source without polling does not ask for a scope", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Folder/ }).click();
    await expect(page.getByRole("group", { name: "What to bring in" })).toHaveCount(0);
  });

  test("catalog cards keep a 3:2 shape", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    const card = page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Google Drive/ });
    const b = (await card.boundingBox())!;
    expect(b.width / b.height).toBeGreaterThan(1.2);
    expect(b.width / b.height).toBeLessThan(2.2);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(vis(page.getByText("Plant SOP drive"))).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("conflicts", () => {
  const url = "/app/knowledge/conflicts";
  test("compares the two sources side by side with their excerpts", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByText("torque 52 Nm")).toBeVisible();
    await expect(page.getByText("torque 45 Nm")).toBeVisible();
    await expect(page.getByText("doc-oem-bulletin-7")).toBeVisible();
    await expect(page.getByText(/tighten the discharge flange to 52 Nm/)).toBeVisible();
    const w = page.viewportSize()!.width;
    const a = (await page.getByText("torque 52 Nm").boundingBox())!;
    const b = (await page.getByText("torque 45 Nm").boundingBox())!;
    if (w >= 768) expect(Math.abs(a.y - b.y)).toBeLessThan(40); // side by side
    else expect(b.y).toBeGreaterThan(a.y); // stacked on a phone
    await noHScroll(page);
  });
  test("resolving clears the conflict", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Prefer this value" }).first().click();
    await expect(page.getByText("No unresolved conflicts")).toBeVisible();
  });
  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(page.getByText("torque 52 Nm")).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("activity", () => {
  const url = "/app/actions";
  test("filters work orders and opens details", async ({ page }) => {
    await openApp(page, url);
    await expect(vis(page.getByText("LINE3-COMP"))).toBeVisible();
    await page.getByRole("button", { name: /Needs attention/ }).click();
    await expect(vis(page.getByText("LINE1-CONV"))).toBeVisible();
    await expect(page.getByText("LINE3-COMP").filter({ visible: true })).toHaveCount(0);
    await page.getByRole("button", { name: /^All/ }).click();
    await page.getByRole("textbox", { name: "Search activity" }).fill("suresh");
    await expect(vis(page.getByText("PUMP-7"))).toBeVisible();
    await expect(page.getByText("LINE3-COMP").filter({ visible: true })).toHaveCount(0);
    await vis(page.getByText("PUMP-7")).click();
    await expect(page.getByRole("dialog", { name: "Work order" }).getByText("Awaiting confirmation")).toBeVisible();
    await noHScroll(page);
  });
  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(vis(page.getByText("LINE3-COMP"))).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("ingest runs", () => {
  test("is the one place that runs ingest", async ({ page }) => {
    await openApp(page, "/app/knowledge/workflows");
    await expect(page.getByRole("button", { name: "Run ingest" })).toHaveCount(1);
    await page.getByRole("button", { name: "Run ingest" }).click();
    await expect(page.getByText("Finished")).toBeVisible();
    await expect(page.getByText(/"chunks": 9/)).toBeVisible();
    for (const other of ["/app/knowledge/docs", "/app/knowledge/connectors", "/app/admin"]) {
      await openApp(page, other);
      await expect(page.getByRole("button", { name: /Run ingest/ })).toHaveCount(0);
    }
  });
  test("accessible", async ({ page }) => {
    await openApp(page, "/app/knowledge/workflows");
    await noSeriousViolations(page);
    await noHScroll(page);
  });
});
