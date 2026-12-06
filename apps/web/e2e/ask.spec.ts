import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

async function ask(page: import("@playwright/test").Page, text: string) {
  await page.getByRole("textbox", { name: "Ask a question" }).fill(text);
  await page.getByRole("button", { name: "Send" }).click();
}

test.describe("ask workspace", () => {
  test("the composer has one primary action; Send appears with text, language sits in voice settings", async ({ page }) => {
    await openApp(page, "/app/ask");
    await expect(page.getByRole("button", { name: "Send" })).toHaveCount(0);
    await page.getByRole("textbox", { name: "Ask a question" }).fill("pump 7 bearing");
    await expect(page.getByRole("button", { name: "Send" })).toBeVisible();
    const settings = page.getByRole("button", { name: /^Voice settings/ });
    await settings.click();
    await expect(settings).toHaveAttribute("aria-expanded", "true");
    await page.getByLabel("Language").selectOption({ index: 1 });
    await page.keyboard.press("Escape");
    await expect(settings).toHaveAttribute("aria-expanded", "false");
    await expect(settings).toBeFocused();
  });

  test("empty state offers sample questions and fits the screen", async ({ page }) => {
    await openApp(page, "/app/ask");
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow).toBeLessThanOrEqual(0);
    const ws = (await page.getByTestId("ask-workspace").boundingBox())!;
    const vh = page.viewportSize()!.height;
    expect(ws.y + ws.height).toBeLessThanOrEqual(vh + 1);
  });

  test("answer text keeps a readable line length", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Line 3 compressor pressure drop");
    const p = page.locator("article p").filter({ hasText: "On LINE3-COMP" }).first();
    await expect(p).toBeVisible();
    // Count the characters that fit on the first rendered line.
    const chars = await p.evaluate((el) => {
      const node = el.firstChild as Text;
      const r = document.createRange();
      r.setStart(node, 0);
      r.setEnd(node, 1);
      const top = r.getBoundingClientRect().top;
      let n = 1;
      while (n < node.length) {
        r.setEnd(node, n + 1);
        const rects = r.getClientRects();
        if (rects[rects.length - 1].top > top + 4) break;
        n++;
      }
      return n;
    });
    expect(chars).toBeLessThanOrEqual(75);
  });

  test("a source opens the evidence without moving the composer", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Line 3 compressor pressure drop");
    const source = page.getByRole("button", { name: /Source 1/ });
    await expect(source).toBeVisible();
    const composer = page.getByTestId("composer");
    const before = (await composer.boundingBox())!;
    await source.click();
    const w = page.viewportSize()!.width;
    const dialog = page.getByRole("dialog", { name: "Evidence" });
    const panel = w < 1024 ? dialog : page.getByRole("complementary", { name: "Evidence" });
    await expect(panel).toBeVisible();
    await expect(panel.getByText("Ticket MT-1042").first()).toBeVisible();
    if (w >= 1024) {
      const after = (await composer.boundingBox())!;
      expect(Math.abs(after.y - before.y)).toBeLessThanOrEqual(1);
    }
    if (w < 640) {
      const sheet = (await dialog.boundingBox())!;
      const vh = page.viewportSize()!.height;
      expect(sheet.height).toBeGreaterThanOrEqual(vh * 0.6 - 2);
      const close = (await dialog.getByRole("button", { name: "Close" }).first().boundingBox())!;
      expect(close.width).toBeGreaterThanOrEqual(44);
      expect(close.height).toBeGreaterThanOrEqual(44);
    }
  });

  test("evidence graph and trace tabs work", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Line 3 compressor pressure drop");
    await page.getByRole("button", { name: "Graph", exact: true }).click();
    const w = page.viewportSize()!.width;
    const scope = w < 1024 ? page.getByRole("dialog", { name: "Evidence" }) : page.getByRole("complementary", { name: "Evidence" });
    await expect(scope.getByText("LINE3-COMP").first()).toBeVisible();
    await scope.getByRole("tab", { name: "Trace" }).click();
    await expect(scope.getByText("graph.search").first()).toBeVisible();
  });

  test("large screens keep history in the sidebar and the xl screen docks evidence", async ({ page }) => {
    const w = page.viewportSize()!.width;
    test.skip(w < 1440, "pane layout is checked at large and xl");
    await openApp(page, "/app/ask");
    // The conversations sit in the wide sidebar, under the navigation, not in a column of their own.
    const side = page.getByRole("complementary", { name: "Primary" });
    await expect(side.getByRole("complementary", { name: "History" })).toBeVisible();
    expect(Math.round((await side.boundingBox())!.width)).toBe(248);
    if (w >= 1920) {
      const ev = (await page.getByRole("complementary", { name: "Evidence" }).boundingBox())!;
      expect(Math.round(ev.width)).toBe(480);
    } else {
      await expect(page.getByRole("complementary", { name: "Evidence" })).toHaveCount(0);
    }
  });

  test("history keeps conversations and starts new ones", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Line 3 compressor pressure drop");
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
    const w = page.viewportSize()!.width;
    if (w < 1440) await page.getByRole("button", { name: "History" }).click();
    const nav = page.getByRole("navigation", { name: "Conversations" });
    await expect(nav.getByRole("button", { name: "Line 3 compressor pressure drop", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "New conversation" }).click();
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("heading", { name: "What can I help you find?" })).toBeVisible();
    if (w < 1440) await page.getByRole("button", { name: "History" }).click();
    await page.getByRole("navigation", { name: "Conversations" }).getByRole("button", { name: "Line 3 compressor pressure drop", exact: true }).click();
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
  });

  test("a conversation can be pinned to the top of the history, and unpinned", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Line 3 compressor pressure drop");
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
    if (page.viewportSize()!.width < 1440) await page.getByRole("button", { name: "History" }).click();
    const title = "Line 3 compressor pressure drop";
    await page.getByRole("button", { name: `Pin conversation: ${title}` }).first().click({ force: true });
    const pinned = page.getByRole("region", { name: "Pinned" });
    await expect(pinned.getByRole("button", { name: title, exact: true })).toBeVisible();
    await page.reload();
    if (page.viewportSize()!.width < 1440) await page.getByRole("button", { name: "History" }).click();
    await expect(page.getByRole("region", { name: "Pinned" })).toBeVisible();
    await page.getByRole("button", { name: `Unpin conversation: ${title}` }).first().click({ force: true });
    await expect(page.getByRole("region", { name: "Pinned" })).toHaveCount(0);
  });

  test("a work order proposal needs confirm and is confirmed once", async ({ page }) => {
    await openApp(page, "/app/ask");
    await ask(page, "Create a work order for Ravi");
    await page.getByRole("button", { name: "Create work order" }).click();
    const confirm = page.getByRole("button", { name: "Yes, create it" });
    await expect(confirm).toBeVisible();
    const box = (await confirm.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(56);
    await confirm.click();
    await expect(page.getByText("Work order wo-1 created").first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Yes, create it" })).toHaveCount(0);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`no serious accessibility violations (${theme})`, async ({ page }) => {
      await openApp(page, "/app/ask", theme);
      await ask(page, "Line 3 compressor pressure drop");
      await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
      // New answers fade in over 0.2 s; scan the settled page, not a frame where text is still half transparent.
      await page.waitForTimeout(400);
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(bad.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
    });
  }
});
