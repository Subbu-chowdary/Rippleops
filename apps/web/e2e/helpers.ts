import type { Page } from "@playwright/test";

export async function openApp(page: Page, to: string, theme: "light" | "dark" = "light", graph = "", role = "") {
  // Each test gets its own mock-API state, so tests that change data never affect each other.
  await page.context().setExtraHTTPHeaders({ "x-test-id": `${Date.now()}-${Math.random().toString(36).slice(2)}` });
  await page.goto(`/api/seed?theme=${theme}&to=${encodeURIComponent(to)}${graph ? `&graph=${graph}` : ""}${role ? `&role=${role}` : ""}`);
  await page.waitForURL((u) => u.pathname + u.search === to || u.pathname === to.split("?")[0]);
  await page.waitForLoadState("networkidle");
}

/** Like openApp for a role that may be sent elsewhere (a worker opening a console page lands on the voice page). */
export async function openAs(page: Page, to: string, role: string, theme: "light" | "dark" = "light") {
  await page.context().setExtraHTTPHeaders({ "x-test-id": `${Date.now()}-${Math.random().toString(36).slice(2)}` });
  await page.goto(`/api/seed?theme=${theme}&to=${encodeURIComponent(to)}&role=${role}`);
  await page.waitForURL((u) => u.pathname.startsWith("/app"));
  await page.waitForLoadState("networkidle");
}

export const PAGES = [
  "/app/overview",
  "/app/ask",
  "/app/activity/audit",
  "/app/api-keys",
  "/app/memory",
  "/app/actions",
  "/app/knowledge/conflicts",
  "/app/knowledge/connectors",
  "/app/knowledge/graph",
  "/app/knowledge/lineage",
  "/app/knowledge/relationships",
  "/app/graphs",
  "/app/agents",
  "/app/workflows",
  "/app/knowledge/semantics",
  "/app/knowledge/docs",
  "/app/knowledge/runs",
  "/app/admin",
];
