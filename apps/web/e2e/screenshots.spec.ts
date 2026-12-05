import { test } from "@playwright/test";
import { openApp } from "./helpers";

// `npm run screenshots` renders the README images from fixture data. Skipped in normal runs.
test.skip(!process.env.SCREENSHOTS, "only when SCREENSHOTS=1");

test("README screenshots", async ({ page }, info) => {
  const size = info.project.name === "phone" ? "390" : "1440";
  const out = (name: string) => `../../docs/screenshots/${name}-${size}.png`;
  await openApp(page, "/app/ask");
  await page.getByText("Plant SOP drive").first().waitFor();
  await page.screenshot({ path: out("home") });
  await openApp(page, "/app/ask");
  await page.getByRole("textbox", { name: "Ask a question" }).fill("Line 3 compressor pressure drop. What did we do last time?");
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByText("On LINE3-COMP").first().waitFor();
  if (size === "1440") await page.getByRole("button", { name: /Source 1/ }).click();
  await page.waitForTimeout(400);
  await page.screenshot({ path: out("ask") });
  await openApp(page, "/app/knowledge/graph?seed=LINE3-COMP");
  await page.getByTestId("graph-canvas").waitFor();
  await page.waitForTimeout(400);
  await page.screenshot({ path: out("graph") });

  // Agents: run history with the per-day chart
  await openApp(page, "/app/agents");
  await page.getByRole("button", { name: /Stores and inventory/ }).filter({ visible: true }).first().click();
  const runs = page.getByRole("dialog", { name: "Stores and inventory" }).getByRole("region", { name: "Runs", exact: true });
  await runs.getByRole("region", { name: "Runs per day" }).scrollIntoViewIfNeeded();
  await runs.getByRole("img", { name: /Nov 27:/ }).first().focus();
  await page.waitForTimeout(300);
  await page.screenshot({ path: out("agent-runs") });

  // Personal memory
  await openApp(page, "/app/memory");
  await page.getByRole("switch", { name: "Use personal memory" }).check();
  for (const t of ["Keep answers to one or two sentences", "Use metric units"]) {
    await page.getByLabel("Remember this").fill(t);
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await page.getByRole("region", { name: "Saved memories" }).getByText(t).waitFor();
  }
  await page.waitForTimeout(300);
  await page.screenshot({ path: out("memory") });

  // API keys
  await openApp(page, "/app/api-keys");
  await page.getByText("Plant dashboard").filter({ visible: true }).first().waitFor();
  await page.screenshot({ path: out("api-keys") });
});
