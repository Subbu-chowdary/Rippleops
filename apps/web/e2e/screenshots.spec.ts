import { test } from "@playwright/test";
import { openApp } from "./helpers";

// `npm run screenshots` renders the README images from fixture data. Skipped in normal runs.
test.skip(!process.env.SCREENSHOTS, "only when SCREENSHOTS=1");

test("README screenshots", async ({ page }, info) => {
  const size = info.project.name === "phone" ? "390" : "1440";
  const out = (name: string) => `../../docs/screenshots/${name}-${size}.png`;
  await openApp(page, "/app");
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
});
