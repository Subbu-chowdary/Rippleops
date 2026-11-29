import { defineConfig } from "@playwright/test";

/** Seven viewports: phone, tablet portrait and landscape, laptop, desktop, full HD and QHD. */
export const VIEWPORTS = {
  phone: { width: 390, height: 844 },
  "tablet-portrait": { width: 768, height: 1024 },
  "tablet-landscape": { width: 1024, height: 768 },
  laptop: { width: 1280, height: 800 },
  desktop: { width: 1440, height: 900 },
  fhd: { width: 1920, height: 1080 },
  qhd: { width: 2560, height: 1440 },
} as const;

export default defineConfig({
  testDir: "./e2e",
  timeout: 30_000,
  fullyParallel: true,
  reporter: [["list"]],
  expect: { toHaveScreenshot: { maxDiffPixelRatio: 0.02 } },
  use: { baseURL: "http://127.0.0.1:5188", channel: process.env.PW_CHANNEL === "chromium" ? undefined : "chrome", colorScheme: "light" },
  projects: Object.entries(VIEWPORTS).map(([name, viewport]) => ({
    name,
    use: { viewport, hasTouch: viewport.width < 1024 },
  })),
  webServer: [
    { command: "node e2e/mock-api.mjs", url: "http://127.0.0.1:18180/healthz", reuseExistingServer: true },
    {
      command: "VITE_PROXY_TARGET=http://127.0.0.1:18180 npx vite --port 5188 --strictPort",
      url: "http://127.0.0.1:5188",
      reuseExistingServer: true,
    },
  ],
});
