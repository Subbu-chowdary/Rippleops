import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openApp } from "./helpers";

// A recognizer that "hears" a sentence a moment after it starts and never finishes on its own, so the screen stays in Listening.
async function hearing(page: Page) {
  await page.addInitScript(() => {
    class Rec {
      lang = "";
      continuous = false;
      interimResults = false;
      maxAlternatives = 1;
      onresult: ((e: unknown) => void) | undefined;
      start() {
        setTimeout(() => this.onresult?.({ resultIndex: 0, results: [Object.assign([{ transcript: "Line 3 compressor pressure drop" }], { isFinal: false })] }), 100);
      }
      stop() {}
      abort() {}
    }
    (window as unknown as { SpeechRecognition: unknown }).SpeechRecognition = Rec;
  });
}

for (const theme of ["light", "dark"] as const) {
  test.describe(`voice mode (${theme})`, () => {
    test("tapping the mic fills the screen with the sphere, the words heard and a small control pill", async ({ page }) => {
      await hearing(page);
      await openApp(page, "/app/ask", theme);
      await page.getByRole("button", { name: "Speak" }).click();
      const mode = page.getByRole("dialog", { name: "Voice mode" });
      await expect(mode).toBeVisible();
      await expect(mode.getByTestId("voice-sphere")).toHaveAttribute("data-state", "listening");
      await expect(mode.getByText("Line 3 compressor pressure drop")).toBeVisible();
      await expect(mode.getByRole("status")).toContainText("Listening");
      await expect(mode.getByRole("button", { name: "End voice mode" })).toBeVisible();
      await expect(mode.getByRole("button", { name: /Voice settings/ })).toBeVisible();
      const r = await new AxeBuilder({ page }).analyze();
      expect(r.violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    });
  });
}

test("the X and Escape both end voice mode and leave the conversation as it was", async ({ page }) => {
  await hearing(page);
  await openApp(page, "/app/ask");
  for (const how of ["button", "escape"]) {
    await page.getByRole("button", { name: "Speak" }).click();
    const mode = page.getByRole("dialog", { name: "Voice mode" });
    await expect(mode).toBeVisible();
    if (how === "button") await mode.getByRole("button", { name: "End voice mode" }).click();
    else await page.keyboard.press("Escape");
    await expect(mode).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Speak" })).toBeEnabled();
  }
});

test("without a microphone the mic says so and does not open voice mode", async ({ page }) => {
  await page.addInitScript(() => {
    const w = window as unknown as Record<string, unknown>;
    w.SpeechRecognition = undefined;
    w.webkitSpeechRecognition = undefined;
  });
  await openApp(page, "/app/ask");
  await page.getByRole("button", { name: "Speak" }).click();
  await expect(page.getByRole("dialog", { name: "Voice mode" })).toHaveCount(0);
  await expect(page.getByRole("alert").filter({ hasText: /type|microphone|mic/i })).toBeVisible();
});

test.describe("the frame", () => {
  test("in dark on a laptop the page is a rounded panel in a darker frame, in light and on a phone it is full-bleed", async ({ page }, info) => {
    const radius = async () => page.evaluate(() => parseFloat(getComputedStyle(document.querySelector(".shell-panel")!).borderRadius));
    await openApp(page, "/app/overview", "dark");
    // Measured from the reference: 0.97% of the window width, kept between 12 and 18px.
    if (info.project.name === "phone") expect(await radius()).toBe(0);
    else expect(Math.abs((await radius()) - Math.min(18, Math.max(12, page.viewportSize()!.width * 0.0097)))).toBeLessThan(0.6);
    await openApp(page, "/app/overview", "light");
    expect(await radius()).toBe(0);
  });
});
