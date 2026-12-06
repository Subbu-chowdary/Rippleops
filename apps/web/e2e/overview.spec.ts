import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openAs } from "./helpers";

const url = "/app/overview";

/** Pretend everything is healthy and empty. */
async function allClear(page: Page) {
  await page.route("**/api/claims/contradictions*", (r) => r.fulfill({ json: { conflicts: [] } }));
  await page.route("**/api/actions/proposals*", (r) => r.fulfill({ json: { proposals: [], total: 0, counts: { all: 0, awaiting: 0, done: 0, attention: 0 }, machines: [], assignees: [] } }));
  await page.route("**/api/connectors", (r) => r.fulfill({ json: { connectors: [{ id: "c1", name: "Plant SOP drive", kind: "gdrive", status: "ready", last_sync_at: "2026-12-04T10:00:00Z" }] } }));
  await page.route("**/v1/admin/dead-letters", (r) => r.fulfill({ json: { dead_letters: [] } }));
}

test.describe("overview", () => {
  test("puts what needs a person first, with the real counts, each linking where it is handled", async ({ page }) => {
    await openAs(page, url, "admin");
    await expect(page.getByRole("heading", { name: "Overview", level: 1 })).toBeVisible();
    const attn = page.getByRole("list", { name: "Needs attention" });
    await expect(attn.getByRole("listitem")).toHaveText(["A work order failed", "2 sources need attention", "Some ingest work failed", "Two sources disagree", "A work order awaits confirmation"]);
    await attn.getByRole("link", { name: "Two sources disagree" }).click();
    await expect(page).toHaveURL(/knowledge\/conflicts/);
    await page.goBack();
    await attn.getByRole("link", { name: "Some ingest work failed" }).click();
    await expect(page).toHaveURL(/knowledge\/runs/);
  });

  test("shows each source's health and recent work orders from the same data as their pages", async ({ page }) => {
    await openAs(page, url, "admin");
    const sources = page.getByRole("list", { name: "Sources" });
    await expect(sources).toContainText("Plant SOP drive");
    await expect(sources).toContainText("Needs reauth");
    const recent = page.getByRole("list", { name: "Recent work orders" });
    await expect(recent.getByRole("listitem")).toHaveCount(5);
    await expect(recent.first()).toContainText("LINE3-COMP");
    const knowledge = page.getByRole("region", { name: "Knowledge" });
    await expect(knowledge).toContainText("Things");
    await expect(knowledge.getByText("7", { exact: true })).toBeVisible();
  });

  test("says all clear only when everything was checked and found clear", async ({ page }) => {
    await allClear(page);
    await openAs(page, url, "admin");
    await expect(page.getByRole("status").filter({ hasText: "Nothing needs attention right now." })).toBeVisible();
    await expect(page.getByRole("list", { name: "Needs attention" })).toHaveCount(0);
  });

  test("a check that fails is named and never counted as zero or as good news", async ({ page }) => {
    await allClear(page);
    await page.route("**/api/claims/contradictions*", (r) => r.abort());
    await openAs(page, url, "admin");
    await expect(page.getByRole("alert").filter({ hasText: "Could not check conflicts" })).toBeVisible();
    await expect(page.getByText("Nothing needs attention right now.")).toHaveCount(0);
    await page.unroute("**/api/claims/contradictions*");
    await page.route("**/api/claims/contradictions*", (r) => r.fulfill({ json: { conflicts: [] } }));
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Nothing needs attention right now." })).toBeVisible();
  });

  test("someone who can only explore knowledge sees the knowledge section and nothing they cannot act on", async ({ page }) => {
    await openAs(page, url, "analyst");
    await expect(page.getByRole("region", { name: "Knowledge" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Needs attention" })).toHaveCount(0);
    await expect(page.getByRole("list", { name: "Sources" })).toHaveCount(0);
    await expect(page.getByRole("list", { name: "Recent work orders" })).toHaveCount(0);
  });

  test("is in the navigation: first on larger screens, under More on a phone", async ({ page }) => {
    await openAs(page, url, "admin");
    if (page.viewportSize()!.width >= 640) {
      await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link").first()).toHaveText(/Overview/);
    } else {
      await expect(page.getByRole("navigation", { name: "Primary tabs" }).getByRole("link", { name: /Overview/ })).toHaveCount(0);
      await page.getByRole("button", { name: /More/ }).click();
      await expect(page.getByRole("dialog", { name: "More" }).getByRole("link", { name: "Overview", exact: true })).toBeVisible();
    }
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility problems (${theme})`, async ({ page }) => {
      await openAs(page, url, "admin", theme);
      await expect(page.getByRole("list", { name: "Needs attention" })).toBeVisible();
      const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
      expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => v.id)).toEqual([]);
    });
  }

  test("fits the screen without sideways scrolling", async ({ page }) => {
    await openAs(page, url, "admin");
    await expect(page.getByRole("list", { name: "Needs attention" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  });
});
