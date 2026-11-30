import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openApp } from "./helpers";

const keyList = (page: Page) => page.getByRole("table", { name: "API keys", exact: true }).or(page.getByRole("list", { name: "API keys", exact: true }));

test.describe("api keys", () => {
  test("creates a key, shows it once with examples, then revokes it", async ({ page }) => {
    await openApp(page, "/app/api-keys");
    await expect(page.getByRole("heading", { name: "API keys", level: 1 })).toBeVisible();
    await expect(keyList(page).getByText("Plant dashboard")).toBeVisible();

    await page.getByRole("button", { name: "New key" }).click();
    const form = page.getByRole("dialog", { name: "New API key" });
    await form.getByRole("button", { name: "Create key" }).click();
    await expect(form.getByRole("alert")).toContainText("Give the key a name");
    await form.getByLabel("Name").fill("Maintenance bot");
    await form.getByLabel("Chat").check();
    await form.getByLabel("MCP").check();
    await form.getByRole("button", { name: "Create key" }).click();

    const reveal = page.getByRole("dialog", { name: "Your new key" });
    await expect(reveal.getByRole("status")).toContainText("shown once");
    await expect(reveal.getByLabel("API key")).toContainText(/^rop_7d41e0/);
    await expect(reveal.getByRole("region", { name: "Search" })).toContainText("/v1/public/search");
    await expect(reveal.getByRole("region", { name: "Chat" })).toContainText("/v1/public/chat");
    await expect(reveal.getByRole("region", { name: /MCP server/ })).toContainText("mcpServers");
    await page.keyboard.press("Escape");

    // the list shows the prefix only, never the key
    await expect(keyList(page).getByText("Maintenance bot")).toBeVisible();
    await expect(page.getByText("a1b2c3d4a1b2c3d4")).toHaveCount(0);

    await page.getByRole("button", { name: "Revoke Maintenance bot" }).click();
    const confirm = page.getByRole("dialog", { name: "Revoke key" });
    await expect(confirm).toContainText("stops working within seconds");
    await confirm.getByRole("button", { name: "Revoke key" }).click();
    await expect(keyList(page).getByText("Revoked")).toBeVisible();
  });

  test("agents are only offered for the default graph", async ({ page }) => {
    await openApp(page, "/app/api-keys");
    await page.getByRole("button", { name: "New key" }).click();
    const form = page.getByRole("dialog", { name: "New API key" });
    await expect(form.getByLabel("Agent (optional)")).toBeEnabled();
    await form.getByLabel("Graph").selectOption({ label: "Engineering" });
    await expect(form.getByLabel("Agent (optional)")).toBeDisabled();
  });

  test("nothing overflows", async ({ page }) => {
    await openApp(page, "/app/api-keys");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`accessible (${scheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openApp(page, "/app/api-keys");
      await expect(keyList(page).getByText("Plant dashboard")).toBeVisible();
      await page.getByRole("button", { name: "New key" }).click();
      await expect(page.getByRole("dialog", { name: "New API key" })).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
    });
  }
});
