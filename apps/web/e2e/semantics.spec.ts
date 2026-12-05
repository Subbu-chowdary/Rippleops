import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openAs } from "./helpers";

const url = "/app/knowledge/semantics";

test.describe("semantics", () => {
  test("shows the types, then lets an admin teach it their own", async ({ page }) => {
    await openAs(page, url, "admin");
    await expect(page.getByRole("heading", { name: "Semantics", level: 1 })).toBeVisible();
    await page.getByRole("tab", { name: "Your rules" }).click();
    await page.getByLabel("Part code prefixes").fill("IMP, GSK");
    await page.getByRole("button", { name: "Add a kind" }).click();
    await page.getByLabel("Name").fill("Supplier");
    await page.getByLabel("What its ids look like").fill("SUP-[0-9]{3,6}");
    await page.getByLabel("Id prefix").fill("supplier");
    await page.getByRole("button", { name: "Save rules" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Saved" })).toBeVisible();
    // The saved rules come back when the page is read again.
    await page.getByRole("tab", { name: "Types" }).click();
    await page.getByRole("tab", { name: "Your rules" }).click();
    await expect(page.getByLabel("Part code prefixes")).toHaveValue("IMP, GSK");
    await expect(page.getByLabel("Name")).toHaveValue("Supplier");
  });

  test("a refused rule says why and keeps what was typed", async ({ page }) => {
    await openAs(page, url, "admin");
    await page.getByRole("tab", { name: "Your rules" }).click();
    await page.getByRole("button", { name: "Add a kind" }).click();
    await page.getByLabel("Name").fill("Supplier");
    await page.getByLabel("What its ids look like").fill("(SUP)+");
    await page.getByLabel("Id prefix").fill("supplier");
    await page.getByRole("button", { name: "Save rules" }).click();
    await expect(page.getByRole("alert")).toContainText("groups and alternation are not allowed");
    await expect(page.getByLabel("What its ids look like")).toHaveValue("(SUP)+");
  });

  test("a kind can be removed before saving", async ({ page }) => {
    await openAs(page, url, "admin");
    await page.getByRole("tab", { name: "Your rules" }).click();
    await page.getByRole("button", { name: "Add a kind" }).click();
    await page.getByRole("button", { name: /^Remove/ }).click();
    await expect(page.getByText("None yet.")).toBeVisible();
  });

  test("someone who can explore but not manage sources can read the rules and not change them", async ({ page }) => {
    await openAs(page, url, "analyst");
    await page.getByRole("tab", { name: "Your rules" }).click();
    await expect(page.getByText("Changing them needs permission to manage sources.")).toBeVisible();
    await expect(page.getByLabel("Part code prefixes")).toBeDisabled();
    await expect(page.getByRole("button", { name: "Save rules" })).toHaveCount(0);
  });

  test("the reference explains the steps, what it recognises and what it links", async ({ page }) => {
    await openAs(page, url, "admin");
    await page.getByRole("tab", { name: "How the graph is built" }).click();
    await expect(page.getByText("Step 1")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Reports and records" })).toBeVisible();
    await expect(page.getByRole("rowheader", { name: "Machine" })).toBeVisible();
    await expect(page.getByRole("rowheader", { name: "STOCKED_IN" })).toBeVisible();
    await expect(page.getByText(/only appear together are not linked/i)).toBeVisible();
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility problems on every tab (${theme})`, async ({ page }) => {
      await openAs(page, url, "admin", theme);
      for (const tab of ["Types", "Your rules", "How the graph is built"]) {
        await page.getByRole("tab", { name: tab }).click();
        if (tab === "Your rules") await page.getByRole("button", { name: "Add a kind" }).click();
        await page.waitForTimeout(250);
        const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
        expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => `${tab}: ${v.id}`)).toEqual([]);
      }
    });
  }

  test("fits the screen without sideways scrolling", async ({ page }) => {
    await openAs(page, url, "admin");
    for (const tab of ["Your rules", "How the graph is built"]) {
      await page.getByRole("tab", { name: tab }).click();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    }
  });
});
