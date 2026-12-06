import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openApp, openAs } from "./helpers";

// On a phone the table becomes a list with the same name.
const agentList = (page: Page) => page.getByRole("table", { name: "Agents", exact: true }).or(page.getByRole("list", { name: "Agents", exact: true }));
const ask = async (page: Page, text: string) => {
  await page.getByRole("textbox", { name: "Ask a question" }).fill(text);
  await page.getByRole("button", { name: "Send" }).click();
};

test.describe("agent history", () => {
  const openStores = async (page: Page, as = "admin") => {
    await openAs(page, "/app/agents", as);
    await page.getByRole("button", { name: /Stores and inventory/ }).first().click();
    return page.getByRole("dialog", { name: "Stores and inventory" });
  };

  test("lists every saved version with what changed and who changed it", async ({ page }) => {
    const d = await openStores(page);
    const versions = d.getByRole("list", { name: "Versions" });
    await expect(versions.getByRole("listitem")).toHaveCount(3);
    const [v3, v2, v1] = await versions.getByRole("listitem").all();
    await expect(v3).toContainText("v3");
    await expect(v3).toContainText("Published");
    await expect(v3).toContainText("current");
    await expect(v3).toContainText("You");
    await expect(v3).toContainText("changed instructions, status");
    await expect(v2).toContainText("A teammate");
    await expect(v2).toContainText("changed instructions, tools");
    await expect(v1).toContainText("Created");
    await expect(v3.getByRole("button", { name: /Restore/ })).toHaveCount(0); // the current version has nothing to restore
    await expect(v1.getByRole("button", { name: "Restore v1…" })).toBeVisible(); // any earlier one can be brought back
  });

  test("restoring asks first, says what stays, and saves the old definition as a new version with its reason", async ({ page }) => {
    const d = await openStores(page);
    const versions = d.getByRole("list", { name: "Versions" });
    await expect(versions.getByRole("button", { name: /Restore v3/ })).toHaveCount(0); // the current one has nothing to restore
    await versions.getByRole("button", { name: "Restore v2…" }).click();
    const ask = versions.getByRole("group", { name: "Restore v2" });
    await expect(ask).toContainText("The agent stays published");
    await ask.getByRole("button", { name: "Keep current" }).click();
    await expect(versions.getByRole("group", { name: "Restore v2" })).toHaveCount(0);
    await versions.getByRole("button", { name: "Restore v2…" }).click();
    await versions.getByRole("group", { name: "Restore v2" }).getByRole("button", { name: "Restore", exact: true }).click();
    await expect(versions.getByRole("listitem")).toHaveCount(4);
    await expect(versions.getByRole("listitem").first()).toContainText("v4");
    await expect(versions.getByRole("listitem").first()).toContainText("Restored from v2");
    await expect(d.getByText("Give the bin and the count.")).toBeVisible();
  });

  for (const theme of ["light", "dark"] as const) {
    test(`history is accessible (${theme})`, async ({ page }) => {
      await openAs(page, "/app/agents", "admin", theme);
      await page.getByRole("button", { name: /Stores and inventory/ }).first().click();
      await expect(page.getByRole("list", { name: "Versions" })).toBeVisible();
      const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
      expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => v.id)).toEqual([]);
    });
  }
});

test.describe("agents", () => {
  test("starts from a library template, saves a draft, then publishes it", async ({ page }) => {
    await openApp(page, "/app/agents");
    await page.getByRole("tab", { name: "Library" }).click();
    const lib = page.getByRole("list", { name: "Ready-made agents" });
    await expect(lib.getByRole("listitem")).toHaveCount(3);
    await lib.getByRole("listitem").filter({ hasText: "Maintenance advisor" }).getByRole("button", { name: "Use this template" }).click();
    const d = page.getByRole("dialog", { name: "New agent" });
    await expect(d.getByLabel("Name")).toHaveValue("Maintenance advisor");
    await expect(d.getByLabel("Create work orders")).toBeChecked();
    await expect(d.getByText("This agent can change data. Every change still needs a person to confirm it.")).toBeVisible();
    await d.getByLabel("Name").fill("Line 3 advisor");
    await d.getByRole("button", { name: "Save as draft" }).click();
    const details = page.getByRole("dialog", { name: "Line 3 advisor" });
    await expect(details.getByText("Draft", { exact: true }).first()).toBeVisible();
    await details.getByRole("button", { name: "Publish" }).click();
    await expect(details.getByText("Published", { exact: true }).first()).toBeVisible();
  });

  test("the builder explains mistakes instead of failing silently", async ({ page }) => {
    await openApp(page, "/app/agents");
    await page.getByRole("button", { name: "New agent" }).click();
    const d = page.getByRole("dialog", { name: "New agent" });
    await d.getByLabel("Name").fill("Bare");
    await d.getByLabel("Search knowledge").uncheck();
    await d.getByRole("button", { name: "Save as draft" }).click();
    await expect(d.getByRole("alert")).toContainText("Choose at least one tool");
    await d.getByLabel("Search knowledge").check();
    await d.getByLabel("Name").fill("Stores and inventory"); // already taken in this graph
    await d.getByRole("button", { name: "Save as draft" }).click();
    await expect(d.getByRole("alert")).toContainText("already exists");
  });

  test("an agent without the work-order tool refuses to create one, and says why", async ({ page }) => {
    await openApp(page, "/app/ask");
    await page.getByRole("combobox", { name: "Agent" }).selectOption({ label: "Stores and inventory" });
    await ask(page, "Create a work order for Ravi to replace the seal");
    const card = page.locator("article").filter({ hasText: "is not set up to create work orders" }).first();
    await expect(card).toBeVisible();
    await expect(card.getByText("Not allowed for this agent")).toBeVisible();
    await expect(card.getByText("Stores and inventory", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Create work order" })).toHaveCount(0); // no proposal card appears
  });

  test("an agent answers what it is allowed to, labelled with its name", async ({ page }) => {
    await openApp(page, "/app/ask");
    await page.getByRole("combobox", { name: "Agent" }).selectOption({ label: "Stores and inventory" });
    await ask(page, "Line 3 compressor pressure drop");
    const card = page.locator("article").filter({ hasText: "On LINE3-COMP" }).first();
    await expect(card).toBeVisible();
    await expect(card.getByText("Stores and inventory", { exact: true })).toBeVisible();
  });

  test("the choice of agent is remembered", async ({ page }) => {
    await openApp(page, "/app/ask");
    await page.getByRole("combobox", { name: "Agent" }).selectOption({ label: "Stores and inventory" });
    await page.reload();
    await expect(page.getByRole("combobox", { name: "Agent" })).toHaveValue("a00000000001");
  });

  test("admins can try a draft in Ask; members only see published agents", async ({ page }) => {
    await openApp(page, "/app/ask");
    const picker = page.getByRole("combobox", { name: "Agent" });
    await expect(picker.locator("option")).toHaveText(["Assistant", "Stores and inventory", "Shift handover (draft) (draft)"]);
    await openApp(page, "/app/ask", "light", "", "operator");
    await expect(page.getByRole("combobox", { name: "Agent" }).locator("option")).toHaveText(["Assistant", "Stores and inventory"]);
  });

  test("a worker never gets the agents page: the voice page opens instead", async ({ page }) => {
    await openAs(page, "/app/agents", "worker");
    await expect(page).toHaveURL(/\/app$/);
    await expect(page.getByRole("button", { name: "New agent" })).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
  });

  test("run history shows what an agent was asked and what it did", async ({ page }) => {
    await openApp(page, "/app/ask");
    await page.getByRole("combobox", { name: "Agent" }).selectOption({ label: "Stores and inventory" });
    await ask(page, "Create a work order for Ravi");
    await expect(page.getByText("Not allowed for this agent")).toBeVisible();
    await page.goto("/app/agents");
    await page.getByRole("button", { name: /Stores and inventory/ }).filter({ visible: true }).first().click();
    const runs = page.getByRole("dialog", { name: "Stores and inventory" }).getByRole("region", { name: "Runs", exact: true });
    const list = runs.getByRole("table", { name: "Agent runs" }).or(runs.getByRole("list", { name: "Agent runs" }));
    await expect(runs.getByRole("region", { name: "Run summary" }).getByText("Median time")).toBeVisible();
    const chart = runs.getByRole("region", { name: "Runs per day" });
    await expect(chart.getByRole("group", { name: /Runs per day, \d+ days/ })).toBeVisible();
    await expect(chart.getByRole("list", { name: "Legend" })).toContainText("Answered");
    await expect(chart.getByRole("list", { name: "Legend" })).toContainText("Errors");
    await chart.getByRole("img", { name: /Nov 2[78]:/ }).first().focus(); // keyboard reaches a column and shows its numbers
    await expect(chart.getByRole("status")).toContainText("answered");
    await chart.getByRole("button", { name: "Show as table" }).click();
    await expect(chart.getByRole("table", { name: "Runs per day by outcome" })).toBeVisible();
    await chart.getByRole("button", { name: "Show chart" }).click();
    await expect(list.getByText("Create a work order for Ravi")).toBeVisible();
    await expect(list.getByText("refused", { exact: true })).toBeVisible();
    await expect(list.getByText("Is SEAL-DV-22 in stock?")).toBeVisible();
    await list.getByText("Is SEAL-DV-22 in stock?").click();
    await expect(runs.getByRole("region", { name: "Run details" }).getByText("3 in bin B-14")).toBeVisible();
  });

  test("deleting an agent asks first", async ({ page }) => {
    await openApp(page, "/app/agents");
    await page.getByRole("button", { name: /Shift handover/ }).filter({ visible: true }).first().click();
    const d = page.getByRole("dialog", { name: "Shift handover (draft)" });
    await d.getByRole("button", { name: "Delete agent" }).click();
    await expect(d.getByText(/Delete this agent\?/)).toBeVisible();
    await d.getByRole("button", { name: "Yes, delete agent" }).click();
    await expect(agentList(page).getByText("Shift handover (draft)")).toHaveCount(0);
  });

  test("each graph shows its own agents", async ({ page }) => {
    await openApp(page, "/app/agents");
    await expect(agentList(page).getByText("Stores and inventory").first()).toBeVisible();
    await expect(agentList(page).getByText("Engineering advisor")).toHaveCount(0);
    await page.getByRole("button", { name: /Change graph/ }).click();
    await page.getByRole("menuitemradio", { name: /Engineering/ }).click();
    await expect(agentList(page).getByText("Engineering advisor").first()).toBeVisible();
    await expect(agentList(page).getByText("Stores and inventory")).toHaveCount(0);
  });

  test("nothing overflows", async ({ page }) => {
    await openApp(page, "/app/agents");
    await expect(agentList(page)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible: list, builder and details (${theme})`, async ({ page }) => {
      await openApp(page, "/app/agents", theme);
      await expect(agentList(page)).toBeVisible();
      const check = async () => {
        const r = await new AxeBuilder({ page }).analyze();
        const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
        expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
      };
      await check();
      await page.getByRole("button", { name: "New agent" }).click();
      await expect(page.getByRole("dialog", { name: "New agent" })).toBeVisible();
      await check();
      await page.keyboard.press("Escape");
      await page.getByRole("button", { name: /Stores and inventory/ }).filter({ visible: true }).first().click();
      await expect(page.getByRole("dialog", { name: "Stores and inventory" }).getByRole("region", { name: "Runs", exact: true })).toBeVisible();
      await check();
    });
  }
});
