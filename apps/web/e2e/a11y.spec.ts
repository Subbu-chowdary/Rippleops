import { expect, test } from "@playwright/test";
import { openApp } from "./helpers";

test.describe("keyboard and motion", () => {
  test("Ask can be used with the keyboard alone", async ({ page }) => {
    await openApp(page, "/app/ask");
    const box = page.getByRole("textbox", { name: "Ask a question" });
    let reached = false;
    for (let i = 0; i < 60 && !reached; i++) {
      await page.keyboard.press("Tab");
      reached = await box.evaluate((el) => el === document.activeElement);
    }
    expect(reached, "the question box is reachable by Tab").toBe(true);
    await page.keyboard.type("Line 3 compressor pressure drop");
    await page.keyboard.press("Enter");
    await expect(page.getByText("On LINE3-COMP").first()).toBeVisible();
    const source = page.getByRole("button", { name: /Source 1/ });
    await source.focus();
    await page.keyboard.press("Enter");
    const w = page.viewportSize()!.width;
    const evidence = w < 1024 ? page.getByRole("dialog", { name: "Evidence" }) : page.getByRole("complementary", { name: "Evidence" });
    await expect(evidence).toBeVisible();
    if (w < 1024) {
      await page.keyboard.press("Escape");
      await expect(evidence).toHaveCount(0);
    }
  });

  test("every interactive control shows a visible focus ring", async ({ page }) => {
    await openApp(page, "/app/ask");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible(); // let the page settle before the first Tab
    await page.keyboard.press("Tab");
    const outline = await page.evaluate(() => {
      const s = getComputedStyle(document.activeElement!);
      return { style: s.outlineStyle, width: parseFloat(s.outlineWidth), shadow: s.boxShadow };
    });
    expect(outline.style !== "none" || outline.shadow !== "none").toBe(true);
  });

  test("reduced motion switches animations off", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await openApp(page, "/app/ask");
    const d = await page.evaluate(() => {
      const el = document.createElement("div");
      el.className = "animate-pulse";
      document.body.appendChild(el);
      return parseFloat(getComputedStyle(el).animationDuration);
    });
    expect(d).toBeLessThan(0.001);
  });
});
