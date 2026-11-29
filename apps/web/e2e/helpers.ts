import type { Page } from "@playwright/test";

export async function openApp(page: Page, to: string, theme: "light" | "dark" = "light") {
  await page.goto(`/api/seed?theme=${theme}&to=${encodeURIComponent(to)}`);
  await page.waitForURL((u) => u.pathname + u.search === to || u.pathname === to.split("?")[0]);
  await page.waitForLoadState("networkidle");
}

export const PAGES = [
  "/app",
  "/app/ask",
  "/app/actions",
  "/app/knowledge/conflicts",
  "/app/knowledge/connectors",
  "/app/knowledge/graph",
  "/app/knowledge/lineage",
  "/app/knowledge/semantics",
  "/app/knowledge/docs",
  "/app/knowledge/workflows",
  "/app/admin",
];
