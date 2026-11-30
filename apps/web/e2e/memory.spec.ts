import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

test.describe("personal memory", () => {
  test("is off until you turn it on, then saves, lists and deletes", async ({ page }) => {
    await openApp(page, "/app/memory");
    await expect(page.getByRole("heading", { name: "Memory", level: 1 })).toBeVisible();
    await expect(page.getByText("Off. Nothing is used or saved until you turn it on.")).toBeVisible();
    await expect(page.getByLabel("Remember this")).toHaveCount(0);

    await page.getByRole("switch", { name: "Use personal memory" }).check();
    await expect(page.getByText("On. The assistant uses what is listed below")).toBeVisible();
    await page.getByRole("button", { name: "Keep answers to one or two sentences" }).click();
    await page.getByRole("button", { name: "Save", exact: true }).click();
    const saved = page.getByRole("region", { name: "Saved memories" });
    await expect(saved.getByText("Keep answers to one or two sentences")).toBeVisible();

    await saved.getByRole("button", { name: /^Delete: Keep answers/ }).click();
    await expect(saved.getByText("Nothing saved")).toBeVisible();
  });

  test("explains refusals and the limit, and deleting everything asks first", async ({ page }) => {
    await openApp(page, "/app/memory");
    await page.getByRole("switch", { name: "Use personal memory" }).check();
    const input = page.getByLabel("Remember this");
    await input.fill("mail me at ravi@plant.example");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("personal data or secrets");

    for (const t of ["one", "two", "three"]) {
      await input.fill(`pref ${t}`);
      await page.getByRole("button", { name: "Save", exact: true }).click();
      await expect(page.getByRole("region", { name: "Saved memories" }).getByText(`pref ${t}`)).toBeVisible();
    }
    await expect(page.getByText(/saved the most allowed \(3\)/)).toBeVisible();
    await expect(input).toBeDisabled();

    await page.getByRole("button", { name: "Delete all", exact: true }).click();
    const confirm = page.getByRole("alertdialog", { name: "Delete all memory" });
    await confirm.getByRole("button", { name: "Keep them" }).click();
    await expect(page.getByRole("region", { name: "Saved memories" }).getByText("pref one")).toBeVisible();
    await page.getByRole("button", { name: "Delete all", exact: true }).click();
    await page.getByRole("alertdialog", { name: "Delete all memory" }).getByRole("button", { name: "Delete all" }).click();
    await expect(page.getByText("Nothing saved")).toBeVisible();
  });

  test("nothing overflows", async ({ page }) => {
    await openApp(page, "/app/memory");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`accessible (${scheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openApp(page, "/app/memory");
      await page.getByRole("switch", { name: "Use personal memory" }).check();
      await expect(page.getByLabel("Remember this")).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
    });
  }
});
