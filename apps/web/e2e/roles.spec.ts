import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openAs } from "./helpers";

// What each kind of person sees. The server refuses everything else on its own (the gateway's capability gate); these
// tests check that the app shows each person the right product and never a screen full of refusals.

test.describe("worker: the voice-only app", () => {
  test("one page to ask, no sidebar, no console navigation", async ({ page }) => {
    await openAs(page, "/app", "worker");
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Main" })).toHaveCount(0);
    await expect(page.getByRole("navigation", { name: "Primary tabs" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Sources" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: /Speak|Start Gemini Live/ })).toBeVisible();
  });

  for (const path of ["/app/knowledge/graph", "/app/knowledge/connectors", "/app/admin", "/app/actions", "/app/agents", "/app/api-keys", "/app/knowledge/workflows"]) {
    test(`a console address (${path}) brings a worker back to the voice page`, async ({ page }) => {
      await openAs(page, path, "worker");
      await expect(page).toHaveURL(/\/app$/);
      await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    });
  }

  test("the account menu has no admin entry", async ({ page }) => {
    await openAs(page, "/app", "worker");
    await page.getByRole("button", { name: /account menu/ }).click();
    await expect(page.getByRole("menuitem", { name: "Sign out" })).toBeVisible();
    await expect(page.getByRole("menuitem", { name: "Members & access" })).toHaveCount(0);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility problems (${theme})`, async ({ page }) => {
      await openAs(page, "/app", "worker", theme);
      const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.target}`)).toEqual([]);
    });
  }

  test("fits the screen without sideways scrolling", async ({ page }) => {
    await openAs(page, "/app", "worker");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow).toBeLessThanOrEqual(0);
  });
});

test.describe("manager: the console without people, keys and audit", () => {
  test("sees the console, but not Admin or API keys", async ({ page }) => {
    await openAs(page, "/app/ask", "manager");
    const nav = page.viewportSize()!.width >= 640 ? page.getByRole("navigation", { name: "Main" }) : page.getByRole("navigation", { name: "Primary tabs" });
    await expect(nav).toBeVisible();
    await expect(page.getByRole("link", { name: "Members & access", exact: true })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "API keys", exact: true })).toHaveCount(0);
  });

  test("an admin-only address sends a manager to Ask", async ({ page }) => {
    await openAs(page, "/app/admin", "manager");
    await expect(page).toHaveURL(/\/app\/ask$/);
  });
});

test.describe("admin: everything", () => {
  test("sees Settings in the navigation, opening Members & access", async ({ page }) => {
    test.skip(page.viewportSize()!.width < 640, "on a phone it is under More");
    await openAs(page, "/app/ask", "admin");
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Settings" }).click();
    await expect(page).toHaveURL(/\/app\/admin$/);
    await expect(page.getByRole("heading", { name: "Members & access" })).toBeVisible();
  });
});

test.describe("audit trail", () => {
  test("shows who did what by name, grouped by day", async ({ page }) => {
    await openAs(page, "/app/activity/audit", "admin");
    await expect(page.getByRole("heading", { name: "Audit trail" })).toBeVisible();
    await expect(page.getByText("Demo Judge changed someone's access")).toBeVisible();
    await expect(page.getByText("Lee", { exact: true })).toBeVisible(); // the target, by name
  });

  test("a manager cannot open it", async ({ page }) => {
    await openAs(page, "/app/activity/audit", "manager");
    await expect(page).toHaveURL(/\/app\/ask$/);
  });
});
