import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openAs } from "./helpers";

// Members & access: the admin gives roles and flips capabilities per person and per graph. The gateway enforces them;
// these tests check the screen does what it says and sends the right changes.

async function openAccess(page: Page, theme: "light" | "dark" = "light") {
  await openAs(page, "/app/admin", "admin", theme);
  await expect(page.getByRole("heading", { name: "Members & access" })).toBeVisible();
}

const tableOrList = (page: Page, name: string) => page.getByRole("table", { name }).or(page.getByRole("list", { name })).first();

test.describe("members and access", () => {
  test("lists people with their role and whether they get the console or voice only", async ({ page }) => {
    await openAccess(page);
    const people = tableOrList(page, "People");
    await expect(people).toContainText("Lee");
    await expect(people).toContainText("Voice only");
    await expect(people).toContainText("Console");
    await expect(page.getByRole("combobox", { name: "Role for Lee" })).toHaveValue("r-worker");
  });

  test("changing a role is saved and shown", async ({ page }) => {
    await openAccess(page);
    const sent = page.waitForRequest((r) => r.url().includes("/v1/admin/users/usr-3/role") && r.method() === "PUT");
    await page.getByRole("combobox", { name: "Role for Lee" }).selectOption("r-manager");
    expect((await sent).postDataJSON()).toEqual({ role_id: "r-manager" });
    await expect(page.getByRole("combobox", { name: "Role for Lee" })).toHaveValue("r-manager");
  });

  test("a switch for one person is saved as an override, and only real differences are stored", async ({ page }) => {
    await openAccess(page);
    await tableOrList(page, "People").getByRole("button", { name: "Customize" }).nth(2).click();
    const d = page.getByRole("dialog", { name: "Access for Lee" });
    const sources = d.getByRole("switch", { name: "Manage sources" });
    await expect(sources).toHaveAttribute("aria-checked", "false");
    await sources.click();
    await expect(sources).toHaveAttribute("aria-checked", "true");
    await expect(d.getByText("Changed", { exact: true })).toBeVisible();
    const orders = d.getByRole("switch", { name: "Raise work orders" });
    await orders.click();
    await orders.click(); // back to the role's default: nothing to store for it
    const sent = page.waitForRequest((r) => r.url().includes("/v1/admin/users/usr-3/capabilities") && r.method() === "PUT");
    await d.getByRole("button", { name: "Save" }).click();
    expect((await sent).postDataJSON()).toEqual({ overrides: [{ capability: "sources_manage", granted: true }] });
    await expect(tableOrList(page, "People")).toContainText("1 changed");
  });

  test("a switch can apply to one graph only", async ({ page }) => {
    await openAccess(page);
    await tableOrList(page, "People").getByRole("button", { name: "Customize" }).nth(2).click();
    const d = page.getByRole("dialog", { name: "Access for Lee" });
    await d.getByRole("combobox", { name: "Applies to" }).selectOption({ label: "Only in Engineering" });
    await d.getByRole("switch", { name: "Explore knowledge" }).click();
    await expect(d.getByText("This graph", { exact: true })).toBeVisible();
    const sent = page.waitForRequest((r) => r.url().includes("/capabilities") && r.method() === "PUT");
    await d.getByRole("button", { name: "Save" }).click();
    const body = (await sent).postDataJSON();
    expect(body.overrides).toHaveLength(1);
    expect(body.overrides[0]).toMatchObject({ capability: "knowledge_explore", granted: true });
    expect(body.overrides[0].graph_id).toMatch(/^g[0-9a-f]{12}$/);
  });

  test("you cannot switch off your own right to manage people", async ({ page }) => {
    await openAccess(page);
    await tableOrList(page, "People").getByRole("button", { name: "Customize" }).first().click();
    const own = page.getByRole("dialog", { name: "Access for Demo Judge" }).getByRole("switch", { name: "Manage people" });
    await expect(own).toBeDisabled();
    await expect(own).toHaveAttribute("title", /cannot remove your own/);
  });

  test("an admin creates a custom role; the Admin role's switches are locked", async ({ page }) => {
    await openAccess(page);
    await page.getByRole("tab", { name: "Roles" }).click();
    await page.getByRole("button", { name: "New role" }).click();
    const d = page.getByRole("dialog", { name: "New role" });
    await d.getByRole("textbox", { name: "Name" }).fill("Planner");
    await d.getByRole("switch", { name: "Activity" }).click();
    const sent = page.waitForRequest((r) => r.url().endsWith("/v1/admin/roles") && r.method() === "POST");
    await d.getByRole("button", { name: "Create role" }).click();
    expect((await sent).postDataJSON()).toMatchObject({ name: "Planner", capabilities: expect.arrayContaining(["ask", "own_history", "activity_view"]) });
    await expect(tableOrList(page, "Roles")).toContainText("Planner");
    await tableOrList(page, "Roles").getByRole("button", { name: "Edit" }).first().click();
    await expect(page.getByRole("dialog", { name: "Role: Admin" }).getByRole("switch", { name: "Ask" })).toBeDisabled();
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility problems, page and panel (${theme})`, async ({ page }) => {
      await openAccess(page, theme);
      const scan = async () => {
        const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
        return r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => `${v.id}: ${v.nodes[0]?.target}`);
      };
      expect(await scan()).toEqual([]);
      await tableOrList(page, "People").getByRole("button", { name: "Customize" }).nth(2).click();
      expect(await scan()).toEqual([]);
    });
  }
});
