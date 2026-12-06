import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

async function noSeriousViolations(page: import("@playwright/test").Page) {
  const r = await new AxeBuilder({ page }).analyze();
  const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
}
const vis = (l: import("@playwright/test").Locator) => l.filter({ visible: true }).first();
async function noHScroll(page: import("@playwright/test").Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
}

test.describe("sources", () => {
  const url = "/app/knowledge/connectors";
  test("lists sources with plain statuses and opens a drawer", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByRole("heading", { name: "Sources", level: 1 })).toBeVisible();
    await expect(vis(page.getByText("Ready", { exact: true }))).toBeVisible();
    await expect(vis(page.getByText("Syncing", { exact: true }))).toBeVisible();
    await expect(vis(page.getByText("Needs reauth", { exact: true }))).toBeVisible();
    await noHScroll(page);
    await vis(page.getByRole("button", { name: /Plant SOP drive/ })).click();
    const drawer = page.getByRole("dialog", { name: "Plant SOP drive" });
    await expect(drawer).toBeVisible();
    await drawer.getByRole("button", { name: "Sync now" }).click();
    await expect(drawer.getByText("Synced 12 documents, 40 chunks.")).toBeVisible();
  });

  test("opening a drawer does not move the page", async ({ page }) => {
    await openApp(page, url);
    const before = await page.evaluate(() => window.scrollY);
    await vis(page.getByRole("button", { name: /Maintenance tickets/ })).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    expect(await page.evaluate(() => window.scrollY)).toBe(before);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("adds a source through the catalog", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Folder/ }).click();
    await page.getByLabel("Folder path").fill("/data/docs");
    await page.getByRole("button", { name: "Connect" }).click();
    await expect(page.getByRole("dialog", { name: "Folder" })).toBeVisible();
    await expect(vis(page.getByText("Connected", { exact: true }))).toBeVisible();
  });

  test("a polled source asks how much to bring in, and masks its credential", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Slack \(MCP\)/ }).click();
    const scope = page.getByRole("group", { name: "What to bring in" });
    await expect(scope.getByRole("radio", { name: /Only what I choose/ })).toBeChecked();
    await expect(page.getByLabel(/Slack user token/)).toHaveAttribute("type", "password");
    await scope.getByRole("radio", { name: /Links first/ }).check();
    await page.getByLabel("Slack channels").fill("#maintenance");
    const sent = page.waitForRequest((r) => r.url().endsWith("/api/connectors") && r.method() === "POST");
    await page.getByRole("button", { name: "Connect" }).click();
    expect((await sent).postDataJSON()).toMatchObject({ template_id: "slack-mcp", ingest_scope: "references", channels: "#maintenance" });
  });

  test("a source without polling does not ask for a scope", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Folder/ }).click();
    await expect(page.getByRole("group", { name: "What to bring in" })).toHaveCount(0);
  });

  test("the drawer shows what comes next and what happened before, with a failure's reason", async ({ page }) => {
    await openApp(page, url);
    await vis(page.getByRole("button", { name: /Plant SOP drive/ })).click();
    const drawer = page.getByRole("dialog", { name: "Plant SOP drive" });
    await expect(drawer.getByText("Next sync")).toBeVisible();
    await expect(drawer.getByText("Only what was chosen")).toBeVisible();
    const history = drawer.getByRole("list", { name: "Sync history" });
    await expect(history.getByRole("listitem")).toHaveCount(2);
    await expect(history.getByText("Synced")).toBeVisible();
    await expect(history.getByText("channel not found: #old-line")).toBeVisible();
    await drawer.getByRole("button", { name: "Sync now" }).click();
    await expect(history.getByRole("listitem")).toHaveCount(3);
  });

  test("a source whose tools changed is paused until a person reviews and approves them", async ({ page }) => {
    await openApp(page, url);
    await expect(vis(page.getByText("Review tools", { exact: true }))).toBeVisible();
    await vis(page.getByRole("button", { name: /Plant chat/ })).click();
    const drawer = page.getByRole("dialog", { name: "Plant chat" });
    await expect(drawer.getByText("Paused: the server changed tools you approved.")).toBeVisible();
    await drawer.getByRole("button", { name: "Review changes" }).click();
    const list = drawer.getByRole("list", { name: "Tools the server offers" });
    await expect(list.getByText("Changed since approved")).toBeVisible();
    await expect(list.getByText("Says it changes data")).toBeVisible();
    // A tool that says it writes cannot be chosen; the changed one starts unchosen until it is read again.
    await expect(drawer.getByRole("checkbox", { name: "conversations_add_message" })).toBeDisabled();
    await expect(drawer.getByRole("checkbox", { name: "conversations_history" })).not.toBeChecked();
    await expect(drawer.getByRole("button", { name: "Save approval" })).toBeDisabled();
    await noSeriousViolations(page);
    await drawer.getByRole("checkbox", { name: "conversations_history" }).check();
    await drawer.getByRole("button", { name: "Save approval" }).click();
    await expect(drawer.getByText("Approval saved.")).toBeVisible();
    await expect(drawer.getByText(/1 approved: conversations_history/)).toBeVisible();
    await expect(drawer.getByText("Paused: the server changed tools you approved.")).toHaveCount(0);
    await noHScroll(page);
  });

  test("checking a custom server shows its tools before anything is saved, and refuses a private address", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    await page.getByRole("button", { name: /Any MCP server/ }).click();
    const form = page.getByRole("dialog", { name: "Add a source" });
    await form.getByLabel("MCP endpoint URL").fill("https://localhost:8080/mcp");
    await form.getByRole("button", { name: "Check the server" }).click();
    await expect(form.getByText(/points inside a private network/)).toBeVisible();
    await form.getByLabel("MCP endpoint URL").fill("https://mcp.example.com/mcp");
    await form.getByRole("button", { name: "Check the server" }).click();
    const found = form.getByRole("list", { name: "Tools found" });
    await expect(found.getByRole("listitem")).toHaveCount(3);
    await expect(found.getByText("Says it changes data")).toBeVisible();
    await expect(found.getByRole("button", { name: "delete_document" })).toHaveCount(0);
    await found.getByRole("button", { name: "list_documents" }).click();
    await expect(form.getByLabel("Read tool to call")).toHaveValue("list_documents");
    await noSeriousViolations(page);
    await noHScroll(page);
  });

  test("signing in to a remote server goes out to its page and comes back signed in", async ({ page }) => {
    await openApp(page, url);
    await vis(page.getByRole("button", { name: /Remote tools/ })).click();
    const drawer = page.getByRole("dialog", { name: "Remote tools" });
    await expect(drawer.getByRole("button", { name: "Sign in again" })).toBeVisible();
    await noSeriousViolations(page);
    // The mock's sign-in page is this page again, with a code, as the real server's redirect would be.
    await drawer.getByRole("button", { name: "Sign in again" }).click();
    await expect(page.getByText("Signed in. RippleOps can read from this server now.")).toBeVisible();
    await expect(page).toHaveURL(/\/app\/knowledge\/connectors$/);
    const again = page.getByRole("dialog", { name: "Remote tools" });
    await expect(again.getByText("Signed in with OAuth")).toBeVisible();
    await noHScroll(page);
  });

  test("a refused sign-in says so and changes nothing", async ({ page }) => {
    await openApp(page, `${url}?error=access_denied&state=st-1`);
    await page.evaluate(() => sessionStorage.setItem("rippleops.mcp_oauth", "c5"));
    await page.goto(`${url}?error=access_denied&state=st-1`);
    await expect(page.getByRole("alert").filter({ hasText: "cancelled or refused" })).toBeVisible();
  });

  test("the catalog searches, narrows by type, and shows what each source is", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    const dialog = page.getByRole("dialog", { name: "Add a source" });
    const cards = dialog.getByRole("list", { name: "Sources you can connect" }).getByRole("listitem");
    await expect(cards).toHaveCount(5);
    await expect(dialog.getByText("Runs on the server")).toBeVisible();
    await dialog.getByRole("searchbox", { name: "Search sources" }).fill("slack");
    await expect(cards).toHaveCount(1);
    await expect(dialog.getByRole("status")).toContainText("1 of 5 sources");
    await dialog.getByRole("searchbox", { name: "Search sources" }).fill("zzz");
    await expect(dialog.getByText(/Nothing matches/)).toBeVisible();
    await dialog.getByRole("button", { name: "Clear filters" }).click();
    await expect(cards).toHaveCount(5);
    await dialog.getByRole("checkbox", { name: /Files/ }).check();
    await expect(cards).toHaveCount(2);
    await dialog.getByRole("checkbox", { name: /Chat/ }).check();
    await expect(cards).toHaveCount(3);
    await noSeriousViolations(page);
    await noHScroll(page);
    await dialog.getByRole("button", { name: "Clear filters" }).click();
    await dialog.getByRole("button", { name: /Folder/ }).click();
    await expect(page.getByLabel("Folder path")).toBeVisible();
  });

  test("a source without history says how to get the first documents", async ({ page }) => {
    await openApp(page, url);
    await vis(page.getByRole("button", { name: /Maintenance tickets/ })).click();
    await expect(page.getByRole("dialog", { name: "Maintenance tickets" }).getByText(/No sync yet/)).toBeVisible();
  });

  test("disconnecting asks first, says what stays, and removes the source", async ({ page }) => {
    await openApp(page, url);
    await vis(page.getByRole("button", { name: /Plant SOP drive/ })).click();
    const drawer = page.getByRole("dialog", { name: "Plant SOP drive" });
    await drawer.getByRole("button", { name: "Disconnect…" }).click();
    await expect(drawer.getByText(/What it has already added to the graph stays/)).toBeVisible();
    await drawer.getByRole("button", { name: "Keep it" }).click();
    await expect(drawer.getByRole("button", { name: "Disconnect…" })).toBeVisible();
    await drawer.getByRole("button", { name: "Disconnect…" }).click();
    await drawer.getByRole("button", { name: "Disconnect", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(vis(page.getByRole("button", { name: /Plant SOP drive/ }))).toHaveCount(0);
    await expect(vis(page.getByRole("button", { name: /Maintenance tickets/ }))).toBeVisible();
  });

  test("catalog cards stay compact, neither a strip nor a tower", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Add source" }).click();
    const card = page.getByRole("dialog", { name: "Add a source" }).getByRole("button", { name: /Google Drive/ });
    const b = (await card.boundingBox())!;
    expect(b.width / b.height).toBeGreaterThan(1.5);
    expect(b.width / b.height).toBeLessThan(3);
    expect(b.height).toBeLessThan(260);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(vis(page.getByText("Plant SOP drive"))).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("conflicts", () => {
  const url = "/app/knowledge/conflicts";
  test("compares the two sources side by side with their excerpts", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByText("torque 52 Nm")).toBeVisible();
    await expect(page.getByText("torque 45 Nm")).toBeVisible();
    await expect(page.getByText("doc-oem-bulletin-7")).toBeVisible();
    await expect(page.getByText(/tighten the discharge flange to 52 Nm/)).toBeVisible();
    const w = page.viewportSize()!.width;
    const a = (await page.getByText("torque 52 Nm").boundingBox())!;
    const b = (await page.getByText("torque 45 Nm").boundingBox())!;
    if (w >= 768) expect(Math.abs(a.y - b.y)).toBeLessThan(40); // side by side
    else expect(b.y).toBeGreaterThan(a.y); // stacked on a phone
    await noHScroll(page);
  });
  test("resolving clears the conflict", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Prefer this value" }).first().click();
    await expect(page.getByText("No unresolved conflicts")).toBeVisible();
  });

  test("each side names its document, state and when it was seen", async ({ page }) => {
    await openApp(page, url);
    const card = page.getByRole("region", { name: "Open conflicts" });
    const oem = card.locator("p", { hasText: "doc-oem-bulletin-7" });
    await expect(oem).toContainText("OEM bulletin 7");
    await expect(card.locator("p", { hasText: "doc-sop-comp" })).toContainText("Compressor SOP");
    await expect(card.getByText(/Stated by the source · seen Nov 20, 2026/)).toBeVisible();
  });

  test("a decision keeps the reason, and shows up in Resolved with who, when and what stands", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByRole("tab", { name: /Open/ })).toContainText("1");
    await expect(page.getByRole("tab", { name: /Resolved/ })).toContainText("1");
    await page.getByLabel("Why (kept in the record)").fill("The OEM bulletin replaces the SOP");
    const sent = page.waitForRequest((r) => r.url().endsWith("/api/claims/conflicts/resolve"));
    await page.getByRole("button", { name: "Prefer this value" }).first().click();
    expect((await sent).postDataJSON()).toMatchObject({ resolution: "prefer_a", note: "The OEM bulletin replaces the SOP" });
    await expect(page.getByText("No unresolved conflicts")).toBeVisible();
    await page.getByRole("tab", { name: /Resolved/ }).click();
    const mine = page.getByRole("region", { name: "Resolved conflicts" }).getByRole("article").or(page.getByRole("region", { name: "Resolved conflicts" }).locator("> *")).filter({ hasText: "LINE3-COMP" });
    await expect(mine).toContainText("Preferred torque 52 Nm");
    await expect(mine).toContainText("You");
    await expect(mine).toContainText("The OEM bulletin replaces the SOP");
    await expect(mine.getByText("Stands")).toBeVisible();
    await expect(mine.getByText("Set aside")).toBeVisible();
  });

  test("Resolved lists earlier decisions by someone else, with their reason", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("tab", { name: /Resolved/ }).click();
    const old = page.getByRole("region", { name: "Resolved conflicts" });
    await expect(old).toContainText("Preferred ISO VG 46");
    await expect(old).toContainText("A teammate");
    await expect(old).toContainText("The OEM manual names ISO VG 46");
    await expect(old).toContainText("Pump 7 manual");
    await expect(old.getByText("Last updated")).toBeVisible();
  });

  test("escalating keeps it open and still blocking, and says so", async ({ page }) => {
    await openApp(page, url);
    await page.getByRole("button", { name: "Escalate to owner" }).click();
    await expect(page.getByRole("status").filter({ hasText: "still unresolved" })).toBeVisible();
    await expect(page.getByText("Escalated, still blocking work orders")).toBeVisible();
    await expect(page.getByRole("region", { name: "Open conflicts" }).getByText("Escalated to the owner")).toBeVisible();
    await expect(page.getByRole("tab", { name: /Open/ })).toContainText("1");
  });
  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(page.getByText("torque 52 Nm")).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("activity", () => {
  const url = "/app/actions";
  test("filters work orders and opens details", async ({ page }) => {
    await openApp(page, url);
    await expect(vis(page.getByText("LINE3-COMP"))).toBeVisible();
    await page.getByRole("button", { name: /Needs attention/ }).click();
    await expect(vis(page.getByText("LINE1-CONV"))).toBeVisible();
    await expect(page.getByText("LINE3-COMP").filter({ visible: true })).toHaveCount(0);
    await page.getByRole("button", { name: /^All/ }).click();
    await page.getByRole("textbox", { name: "Search activity" }).fill("suresh");
    await expect(vis(page.getByText("PUMP-7"))).toBeVisible();
    await expect(page.getByText("LINE3-COMP").filter({ visible: true })).toHaveCount(0);
    await vis(page.getByText("PUMP-7")).click();
    await expect(page.getByRole("dialog", { name: "Work order" }).getByText("Awaiting confirmation")).toBeVisible();
    await noHScroll(page);
  });
  test("search, machine, person and dates narrow the list on the server, and clearing brings it back", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByRole("status").filter({ hasText: "Showing 25 of 33" })).toBeVisible();
    await page.getByLabel("Machine").selectOption("PUMP-7");
    await expect(page.getByRole("status").filter({ hasText: "Showing 1 of 1" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^All/ })).toContainText("1");
    await page.getByRole("button", { name: "Clear filters" }).click();
    await page.getByLabel("Assigned to").selectOption("Meena");
    await expect(vis(page.getByText("LINE1-CONV"))).toBeVisible();
    await expect(page.getByText("PUMP-7").filter({ visible: true })).toHaveCount(0);
    await page.getByRole("button", { name: "Clear filters" }).click();
    await page.getByLabel("From").fill("2026-11-29");
    await expect(page.getByRole("status").filter({ hasText: "Showing 2 of 2" })).toBeVisible();
    await page.getByLabel("To", { exact: true }).fill("2026-11-29");
    await page.getByRole("textbox", { name: "Search activity" }).fill("bearing");
    await expect(page.getByRole("status").filter({ hasText: "Showing 1 of 1" })).toBeVisible();
    await page.getByRole("textbox", { name: "Search activity" }).fill("nothing like this");
    await expect(page.getByText("Nothing matches")).toBeVisible();
    await page.getByRole("button", { name: "Clear filters" }).click();
    await expect(page.getByRole("status").filter({ hasText: "of 33" })).toBeVisible();
  });

  test("older work orders load a page at a time, each shown once", async ({ page }) => {
    await openApp(page, url);
    await expect(page.getByRole("status").filter({ hasText: "Showing 25 of 33" })).toBeVisible();
    await page.getByRole("button", { name: "Show older" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Showing 33 of 33" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Show older" })).toHaveCount(0);
    const ids = await page.getByRole("button", { name: /Routine check/ }).count();
    expect(ids).toBe(30);
  });

  test("the status tabs count what the other filters leave", async ({ page }) => {
    await openApp(page, url);
    await page.getByLabel("Machine").selectOption("LINE1-CONV");
    await expect(page.getByRole("button", { name: /^Needs attention/ })).toContainText("1");
    await expect(page.getByRole("button", { name: /^Created/ })).toContainText("0");
  });

  for (const theme of ["light", "dark"] as const) {
    test(`accessible (${theme})`, async ({ page }) => {
      await openApp(page, url, theme);
      await expect(vis(page.getByText("LINE3-COMP"))).toBeVisible();
      await noSeriousViolations(page);
    });
  }
});

test.describe("ingest runs", () => {
  test("is the one place that runs ingest, and says what the run did in plain numbers", async ({ page }) => {
    await openApp(page, "/app/knowledge/runs");
    await expect(page.getByRole("button", { name: "Run ingest" })).toHaveCount(1);
    await page.getByRole("button", { name: "Run ingest" }).click();
    const done = page.getByRole("status", { name: "Latest result" });
    await expect(done.getByText("Finished")).toBeVisible();
    await expect(done.getByText("Passages kept")).toBeVisible();
    await expect(done.getByText("9", { exact: true })).toBeVisible();
    await expect(done.getByText("Passages skipped as off-topic")).toBeVisible();
    await expect(page.getByRole("list", { name: "Recent runs" }).getByRole("button")).toHaveCount(3);
    for (const other of ["/app/knowledge/docs", "/app/knowledge/connectors", "/app/admin"]) {
      await openApp(page, other);
      await expect(page.getByRole("button", { name: /Run ingest/ })).toHaveCount(0);
    }
  });

  test("lists recent runs with plain states, and the old address still arrives", async ({ page }) => {
    await openApp(page, "/app/knowledge/workflows");
    await expect(page).toHaveURL(/\/app\/knowledge\/runs/);
    const list = page.getByRole("list", { name: "Recent runs" });
    await expect(list.getByRole("button")).toHaveCount(2);
    await expect(list.getByText("Finished")).toBeVisible();
    await expect(list.getByText("Failed")).toBeVisible();
  });

  test("a run opens stage by stage, with the reason a stage failed", async ({ page }) => {
    await openApp(page, "/app/knowledge/runs");
    await page.getByRole("button", { name: /Run job-bad0/ }).click();
    const drawer = page.getByRole("dialog", { name: /Run job-bad0/ });
    const stages = drawer.getByRole("list", { name: "Stages" });
    await expect(stages.getByRole("listitem")).toHaveCount(2);
    await expect(stages.getByText("embedding service returned 503")).toBeVisible();
    await expect(stages.getByText("attempt 3")).toBeVisible();
  });

  test("a run with no stages recorded says why instead of showing nothing", async ({ page }) => {
    await openApp(page, "/app/knowledge/runs");
    await page.getByRole("button", { name: "Run ingest" }).click();
    await expect(page.getByRole("status", { name: "Latest result" })).toBeVisible();
    await page.getByRole("button", { name: /Run job-new0/ }).click();
    await expect(page.getByRole("dialog").getByText(/No stage was recorded for this run/)).toBeVisible();
    await page.getByRole("dialog").getByRole("button", { name: "Run ingest again" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("failed work waits under Needs attention and Retry puts it back", async ({ page }) => {
    await openApp(page, "/app/knowledge/runs");
    const failed = page.getByRole("list", { name: "Failed work" });
    await expect(failed).toContainText("embed failed after 3 tries");
    await expect(failed).toContainText("embedding service returned 503");
    await failed.getByRole("button", { name: /Retry embed/ }).click();
    await expect(page.getByRole("list", { name: "Failed work" })).toHaveCount(0);
    await expect(page.getByRole("heading", { name: /Needs attention/ })).toHaveCount(0);
  });

  test("accessible", async ({ page }) => {
    await openApp(page, "/app/knowledge/runs");
    await noSeriousViolations(page);
    await noHScroll(page);
  });
});
