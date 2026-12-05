import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { PAGES, openApp } from "./helpers";

test.describe("shell layout", () => {
  for (const path of PAGES) {
    test(`no horizontal scroll on ${path}`, async ({ page }) => {
      await openApp(page, path);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    });
  }

  test("navigation matches the size class", async ({ page }) => {
    await openApp(page, "/app");
    const w = page.viewportSize()!.width;
    const rail = page.locator('aside[aria-label="Primary"]');
    const tabs = page.locator('nav[aria-label="Primary tabs"]');
    if (w < 640) {
      await expect(tabs).toBeVisible();
      await expect(rail).toBeHidden();
      for (const name of ["Home", "Ask", "Activity", "Conflicts", "Sources"]) await expect(tabs.getByRole("link", { name: new RegExp(name) })).toBeVisible();
      await expect(tabs.getByRole("button", { name: /More/ })).toBeVisible();
    } else {
      await expect(tabs).toBeHidden();
      await expect(rail).toBeVisible();
      const width = (await rail.boundingBox())!.width;
      expect(Math.round(width)).toBe(w >= 1440 ? 248 : 64);
    }
  });

  test("content uses the screen next to the navigation", async ({ page }) => {
    const w = page.viewportSize()!.width;
    test.skip(w < 1440, "checked at large and extra-large only");
    await openApp(page, "/app/knowledge/connectors");
    const main = (await page.locator("main").boundingBox())!;
    expect(Math.round(main.width)).toBe(w - 248);
  });

  test("collapsing the sidebar is remembered", async ({ page }) => {
    test.skip(page.viewportSize()!.width < 1440, "the collapse control shows at 1440 and up");
    await openApp(page, "/app");
    await page.getByRole("button", { name: "Collapse navigation" }).click();
    await expect.poll(async () => Math.round((await page.locator('aside[aria-label="Primary"]').boundingBox())!.width)).toBe(64);
    await page.reload();
    expect(Math.round((await page.locator('aside[aria-label="Primary"]').boundingBox())!.width)).toBe(64);
    await page.getByRole("button", { name: "Expand navigation" }).click();
    await expect.poll(async () => Math.round((await page.locator('aside[aria-label="Primary"]').boundingBox())!.width)).toBe(248);
  });

  test("conflict count shows on the Conflicts destination", async ({ page }) => {
    await openApp(page, "/app");
    await expect(page.getByLabel("1 unresolved").locator("visible=true").first()).toBeVisible();
  });

  test("phone More sheet lists the remaining destinations", async ({ page }) => {
    test.skip(page.viewportSize()!.width >= 640, "phone only");
    await openApp(page, "/app");
    await page.getByRole("button", { name: /More/ }).click();
    const sheet = page.getByRole("dialog", { name: "More" });
    for (const name of ["Graph", "Lineage", "Relationships", "Semantics", "Graphs", "Documents", "Ingest runs", "Members & access"]) await expect(sheet.getByRole("link", { name, exact: true })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(sheet).toBeHidden();
  });
});

test.describe("command palette and keyboard", () => {
  test("Ctrl-K opens, filters, navigates and closes", async ({ page }) => {
    test.skip(page.viewportSize()!.width < 640, "keyboard shortcut path is for larger screens");
    await openApp(page, "/app");
    await page.keyboard.press("Control+k");
    const dialog = page.getByRole("dialog", { name: "Command palette" });
    await expect(dialog).toBeVisible();
    await dialog.getByRole("combobox").or(dialog.getByRole("textbox")).first().fill("conflict");
    await expect(dialog.getByRole("option", { name: /Conflicts/ }).first()).toBeVisible();
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/conflicts/);
    await expect(dialog).toBeHidden();
  });

  test("typed text can be asked from the palette", async ({ page }) => {
    test.skip(page.viewportSize()!.width < 640, "keyboard shortcut path is for larger screens");
    await openApp(page, "/app");
    await page.keyboard.press("Control+k");
    const dialog = page.getByRole("dialog", { name: "Command palette" });
    await expect(dialog).toBeVisible();
    await dialog.getByRole("textbox").fill("seal stock unda?");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/app\/ask/);
    await expect(page.getByText("seal stock unda?").first()).toBeVisible();
  });

  test("skip link moves focus to the main content", async ({ page }) => {
    await openApp(page, "/app");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible(); // let the page settle before the first Tab
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", { name: "Skip to content" });
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.locator("main")).toBeFocused();
  });
});

test.describe("accessibility", () => {
  for (const theme of ["light", "dark"] as const) {
    for (const path of ["/app", "/app/knowledge/conflicts", "/app/admin"]) {
      test(`${path} (${theme}) has no serious violations`, async ({ page }) => {
        await openApp(page, path, theme);
        const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
        const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
        expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.target}`)).toEqual([]);
      });
    }
  }
});
