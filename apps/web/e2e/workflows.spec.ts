import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openAs } from "./helpers";

const url = "/app/workflows";

async function startExample(page: Page) {
  await openAs(page, url, "admin");
  await page.getByRole("button", { name: "Start from the example" }).click();
  return page.getByRole("dialog", { name: "New workflow" });
}

async function saveExample(page: Page) {
  const editor = await startExample(page);
  await editor.getByRole("button", { name: "Save workflow" }).click();
  await expect(page.getByRole("dialog", { name: "Reorder low stock" })).toBeVisible();
  await page.keyboard.press("Escape");
}

async function runExample(page: Page, part: string, machine = "LINE3-COMP") {
  await page.getByRole("button", { name: "Run Reorder low stock" }).click();
  const run = page.getByRole("dialog", { name: "Run: Reorder low stock" });
  await run.getByLabel(/Part code/).fill(part);
  await run.getByLabel(/Machine/).fill(machine);
  await run.getByRole("button", { name: "Run", exact: true }).click();
  return run;
}

test.describe("workflows", () => {
  test("is a tab of Studio, and starts with an example rather than a blank page", async ({ page }) => {
    await openAs(page, url, "admin");
    await expect(page.getByRole("heading", { name: "Workflows", level: 1 })).toBeVisible();
    await expect(page.getByText("No workflows yet")).toBeVisible();
    await expect(page.getByText(/It never creates a work order/)).toBeVisible();
    // Larger screens show the Studio tabs as links; a phone shows them as a picker.
    if (page.viewportSize()!.width >= 640) await page.getByRole("navigation", { name: "Studio pages" }).getByRole("link", { name: "Agents", exact: true }).click();
    else await page.locator("select").filter({ has: page.locator("option", { hasText: "Workflows" }) }).selectOption({ label: "Agents" });
    await expect(page).toHaveURL(/\/app\/agents/);
    await expect(page.getByRole("heading", { name: "Agents", level: 1 })).toBeVisible();
  });

  test("the example opens filled in, with the flow drawn from top to bottom", async ({ page }) => {
    const editor = await startExample(page);
    await expect(editor.getByLabel("Name", { exact: true })).toHaveValue("Reorder low stock");
    await expect(editor.getByText("A workflow can look things up and propose a work order. It cannot create one")).toBeVisible();
    const flow = editor.getByRole("list", { name: "Flow" });
    await expect(flow.getByRole("listitem")).toHaveCount(4);
    await expect(flow.getByRole("listitem").first()).toContainText("Check stock");
    await expect(flow.getByRole("listitem").last()).toContainText("Result");
    await expect(editor.getByText(/only people who may raise work orders can run this/)).toBeVisible();
  });

  test("saves the workflow and lists it, marked as one that proposes", async ({ page }) => {
    await saveExample(page);
    const list = page.getByRole("list", { name: "Workflows" });
    await expect(list.getByRole("listitem")).toHaveCount(1);
    await expect(list).toContainText("Reorder low stock");
    await expect(list).toContainText("Proposes");
  });

  test("a step can only use what comes before it, and the builder says so", async ({ page }) => {
    const editor = await startExample(page);
    await editor.getByRole("button", { name: "Move step 1 down" }).click();
    await expect(editor.getByRole("alert").first()).toContainText("does not come before it");
    await expect(editor.getByRole("button", { name: "Save workflow" })).toBeDisabled();
    await editor.getByRole("button", { name: "Move step 2 up" }).click();
    await expect(editor.getByRole("alert")).toHaveCount(0);
    await expect(editor.getByRole("button", { name: "Save workflow" })).toBeEnabled();
  });

  test("builds a workflow from nothing, inserting values rather than typing braces", async ({ page }) => {
    await openAs(page, url, "admin");
    await page.getByRole("button", { name: "New workflow" }).click();
    const editor = page.getByRole("dialog", { name: "New workflow" });
    await editor.getByLabel("Name", { exact: true }).fill("Stock check");
    await editor.getByRole("button", { name: "Add an input" }).click();
    await editor.getByLabel("Name used in steps").fill("part");
    await editor.getByLabel("Label", { exact: true }).fill("Part code");
    await editor.getByRole("group", { name: "Add a step" }).getByRole("button", { name: "Check stock" }).click();
    await editor.getByLabel("Insert a value into Part code").selectOption("input.part");
    await expect(editor.locator("input[id$=-part_code]")).toHaveValue("{{input.part}}");
    await editor.getByRole("button", { name: "Save workflow" }).click();
    await expect(page.getByRole("dialog", { name: "Stock check" })).toBeVisible();
  });

  test("offers only the five kinds of step, and none that could confirm", async ({ page }) => {
    await openAs(page, url, "admin");
    await page.getByRole("button", { name: "New workflow" }).click();
    const buttons = page.getByRole("dialog", { name: "New workflow" }).getByRole("group", { name: "Add a step" }).getByRole("button");
    await expect(buttons).toHaveText(["Search knowledge", "Check stock", "Stop unless", "Propose a work order", "Say the result"]);
  });

  test("a refused save keeps what was typed and says why", async ({ page }) => {
    await saveExample(page);
    const editor = await (async () => {
      await page.getByRole("button", { name: "New workflow" }).click();
      return page.getByRole("dialog", { name: "New workflow" });
    })();
    await editor.getByLabel("Name", { exact: true }).fill("reorder low stock");
    await editor.getByRole("group", { name: "Add a step" }).getByRole("button", { name: "Say the result" }).click();
    await editor.getByRole("button", { name: "Save workflow" }).click();
    await expect(editor.getByText(/already exists in this graph/)).toBeVisible();
    await expect(editor.getByLabel("Name", { exact: true })).toHaveValue("reorder low stock");
  });

  test("running a low-stock part proposes a work order, and says a person confirms it", async ({ page }) => {
    await saveExample(page);
    const run = await runExample(page, "SEAL-DV-22");
    const result = run.getByRole("region", { name: "Result" });
    await expect(result.getByText("Finished")).toBeVisible();
    await expect(result).toContainText("Proposed p-demo");
    await expect(result).toContainText("A work order is waiting for someone to confirm it");
    await expect(result.getByRole("link", { name: "Confirm in Activity" })).toBeVisible();
    const trace = result.getByRole("list", { name: "Run" });
    await expect(trace.getByRole("listitem")).toHaveCount(4);
    await expect(trace.getByText("Done")).toHaveCount(4);
    const detail = result.getByRole("list", { name: "What each step did" });
    await expect(detail).toContainText("qty 1");
    await expect(detail).toContainText("bin B-14");
  });

  test("enough stock stops the run on purpose and the proposal step is never reached", async ({ page }) => {
    await saveExample(page);
    const run = await runExample(page, "BRG-6205");
    const result = run.getByRole("region", { name: "Result" });
    await expect(result.getByText("Stopped on purpose")).toBeVisible();
    await expect(result).toContainText("6 of BRG-6205 in bin B-03: enough, nothing to do.");
    await expect(result.getByRole("link", { name: "Confirm in Activity" })).toHaveCount(0);
    const trace = result.getByRole("list", { name: "Run" });
    await expect(trace.getByText("Stopped here")).toHaveCount(1);
    await expect(trace.getByText("Not reached")).toHaveCount(2);
  });

  test("earlier runs are listed and open to their own trace", async ({ page }) => {
    await saveExample(page);
    await runExample(page, "SEAL-DV-22");
    const run = page.getByRole("dialog", { name: "Run: Reorder low stock" });
    await run.getByLabel(/Part code/).fill("BRG-6205");
    await run.getByRole("button", { name: "Run", exact: true }).click();
    const past = run.getByRole("list", { name: "Earlier runs" });
    await expect(past.getByRole("listitem")).toHaveCount(2);
    await expect(past.getByRole("listitem").first()).toContainText("You");
    await past.getByRole("listitem").last().getByRole("button").click();
    await expect(run.getByRole("region", { name: "Result" })).toContainText("Finished");
  });

  test("deleting asks first", async ({ page }) => {
    await saveExample(page);
    await page.getByRole("button", { name: /Reorder low stock/ }).first().click();
    const d = page.getByRole("dialog", { name: "Reorder low stock" });
    await d.getByRole("button", { name: "Delete workflow" }).click();
    await expect(d.getByText("Its run history is kept")).toBeVisible();
    await d.getByRole("button", { name: "Cancel" }).click();
    await d.getByRole("button", { name: "Delete workflow" }).click();
    await d.getByRole("button", { name: "Yes, delete workflow" }).click();
    await expect(page.getByText("No workflows yet")).toBeVisible();
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility problems on the list, builder and run (${theme})`, async ({ page }) => {
      test.slow(); // four screens in one test
      await openAs(page, url, "admin", theme);
      const check = async (label: string) => {
        await page.waitForTimeout(250);
        const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
        expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => `${label}: ${v.id}`)).toEqual([]);
      };
      await check("empty");
      await page.getByRole("button", { name: "Start from the example" }).click();
      await check("builder");
      await page.getByRole("dialog", { name: "New workflow" }).getByRole("button", { name: "Save workflow" }).click();
      await expect(page.getByRole("dialog", { name: "Reorder low stock" })).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await check("list");
      await runExample(page, "SEAL-DV-22");
      await expect(page.getByRole("region", { name: "Result" })).toBeVisible();
      await check("run");
    });
  }

  test("fits the screen without sideways scrolling", async ({ page }) => {
    await saveExample(page);
    await runExample(page, "SEAL-DV-22");
    await expect(page.getByRole("region", { name: "Result" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  });
});
