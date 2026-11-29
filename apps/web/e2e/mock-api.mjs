// Minimal gateway stand-in for layout, accessibility and screenshot tests. Data is fixed and realistic.
import http from "node:http";

const user = { id: "usr-1", org_id: "demo", email: "demo@rippleops.dev", name: "Demo Judge", role: "admin" };
const org = { id: "demo", name: "Workspace", slug: "workspace" };
const chunks = [
  { id: "chunk-ticket", doc_id: "doc-ticket-log", page: 1, language: "en", text: "Ticket MT-1042: Line 3 compressor pressure drop. Resolved by replacing discharge valve seal. Part SEAL-DV-22 used. Handled by Ravi." },
  { id: "chunk-sop", doc_id: "doc-sop-comp", page: 4, language: "en", text: "Step 4: Isolate the compressor and replace the discharge valve seal. Verify pressure recovers above 6 bar before returning to service." },
  { id: "chunk-inv", doc_id: "inventory-seals", page: 1, language: "en", text: "SEAL-DV-22 discharge valve seal. Bin B-14, Stores aisle 2. Quantity 3." },
];
const path = ["Part:SEAL-DV-22", "Fault:F-PRESS-DROP", "Machine:LINE3-COMP", "Ticket:MT-1042", "Fix:fix-seal-replace", "Bin:B-14"];
const turn = {
  spoken_text: "On LINE3-COMP: Ticket MT-1042 was resolved by replacing the discharge valve seal. Part SEAL-DV-22, 3 in bin B-14. Owner Suresh.",
  latency_ms: 108, intent_ms: 4, retrieve_ms: 37, speak_ms: 2, intent: "search_knowledge", language: "en-IN",
  graph_path: path, citations: chunks, evidence: { chunks, ranker: "rust" },
  trace: [{ name: "intent", ms: 4, detail: "search_knowledge via rules" }, { name: "graph.search", ms: 37, detail: "3 chunks, 6 graph nodes, ranker=rust" }, { name: "speak", ms: 2, detail: "template" }],
};
const connectors = [
  { id: "c1", name: "Plant SOP drive", kind: "gdrive", status: "ready", docs_ingested: 128, last_sync_at: "2026-11-29T05:40:00Z" },
  { id: "c2", name: "Maintenance tickets", kind: "jira", status: "syncing", docs_ingested: 412, last_sync_at: "2026-11-29T06:10:00Z" },
  { id: "c3", name: "Shift chat", kind: "slack", status: "needs_reauth", docs_ingested: 0, last_sync_at: null },
];
let conflicts = [{ conflict_id: "conflict:claim-oem-torque:claim-sop-torque", status: "unresolved", subject: "LINE3-COMP", predicate: "REQUIRES", values: ["torque 52 Nm", "torque 45 Nm"],
  claims: [{ id: "claim-oem-torque", properties: { doc_id: "doc-oem-bulletin-7" } }, { id: "claim-sop-torque", properties: { doc_id: "doc-sop-comp" } }] }];

const proposal = { id: "wo-1", machine_code: "LINE3-COMP", assignee: "Ravi", description: "Replace the discharge valve seal" };
function turnFor(b) {
  const text = String(b.text || "").toLowerCase();
  if (b.confirm) return { spoken_text: "Work order wo-1 created for Ravi.", latency_ms: 40, intent: "confirm_action", language: "en-IN", action: { proposal } };
  if (/work order/.test(text)) return { spoken_text: "I can create this work order. Say yes to confirm.", latency_ms: 60, intent: "create_work_order", language: "en-IN", needs_confirm: true, blocked: /torque/.test(text), conflicts: /torque/.test(text) ? conflicts : [], action: { proposal, read_back: "Replace the discharge valve seal on LINE3-COMP, assigned to Ravi, high priority." } };
  if (/slow/.test(text)) return new Promise((r) => setTimeout(() => r(turn), 800));
  return turn;
}
function readBody(req) { return new Promise((r) => { let d = ""; req.on("data", (c) => (d += c)); req.on("end", () => { try { r(JSON.parse(d || "{}")); } catch { r({}); } }); }); }
const json = (res, body, code = 200) => { res.writeHead(code, { "content-type": "application/json" }); res.end(JSON.stringify(body)); };

http.createServer((req, res) => {
  const u = new URL(req.url, "http://x");
  const p = u.pathname;
  if (p === "/healthz") return json(res, { ok: true });
  if (p === "/api/seed") {
    const theme = u.searchParams.get("theme") || "light", to = u.searchParams.get("to") || "/app/ask";
    res.writeHead(200, { "content-type": "text/html" });
    return res.end(`<script>localStorage.setItem("rippleops.theme","${theme}");localStorage.setItem("rippleops.auth",JSON.stringify({token:"t",user:${JSON.stringify(user)},org:${JSON.stringify(org)}}));sessionStorage.clear();location.replace("${to}")</script>`);
  }
  if (p === "/api/auth/me") return json(res, { user, org });
  if (p === "/api/schema") return json(res, { backend: "relate", chunk_count: 3, node_counts: { Machine: 1, Ticket: 1, Part: 1, Fix: 1, Person: 2, Bin: 1, Chunk: 3 }, edge_counts: { REPORTED_ON: 1, RESOLVED_BY: 1, USES_PART: 1 } });
  if (p === "/api/live/status") return json(res, { live_ready: false, missing: ["GEMINI_API_KEY"], mode: "text_turn" });
  if (p === "/api/claims/contradictions") return json(res, { conflicts });
  if (p === "/api/claims/conflicts/resolve") { conflicts = []; return json(res, { status: "resolved" }); }
  if (p === "/api/turn") return readBody(req).then((b) => json(res, turnFor(b)));
  if (p === "/api/search") return json(res, { chunks, graph_path: path, latency_ms: 3 });
  if (p === "/api/connectors" || p === "/v1/connectors") return json(res, { connectors });
  if (p.startsWith("/api/inventory/")) return json(res, { part_code: "SEAL-DV-22", qty: 3, bin: "B-14" });
  res.writeHead(404, { "content-type": "text/plain" }); res.end("not found: " + p);
}).listen(18180, "127.0.0.1", () => console.log("mock api on 18180"));
