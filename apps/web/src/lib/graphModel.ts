/** Ontology helpers for graph / lineage / semantics views (live data only — no plant demo injection). */

export type NodeKind = "Machine" | "Fault" | "Part" | "Bin" | "Person" | "Ticket" | "Fix" | "Chunk" | "ActionEvent" | "Document";

export type GraphNode = {
  id: string;
  label: string;
  kind: NodeKind;
  meta?: Record<string, string | number>;
};

export type GraphEdge = {
  id: string;
  source: string;
  target: string;
  type: string;
};

export const KIND_COLOR: Record<NodeKind, string> = {
  Machine: "var(--kind-machine)",
  Fault: "var(--kind-fault)",
  Part: "var(--kind-part)",
  Bin: "var(--subtle)",
  Person: "var(--kind-person)",
  Ticket: "var(--kind-ticket)",
  Fix: "var(--kind-fix)",
  Chunk: "var(--kind-doc)",
  ActionEvent: "var(--danger)",
  Document: "var(--kind-doc)",
};

const KNOWN_KINDS = new Set<string>(Object.keys(KIND_COLOR));

export function kindFromId(id: string): NodeKind {
  // Graph paths arrive as "Kind:id" with the stored label; trust it before guessing from the id text.
  const prefix = id.includes(":") ? id.split(":")[0] : "";
  if (KNOWN_KINDS.has(prefix)) return prefix as NodeKind;
  const raw = id.includes(":") ? id.split(":")[1] : id;
  const lower = raw.toLowerCase();
  if (lower.includes("fault")) return "Fault";
  if (lower.includes("bin") || /^b-\d+/i.test(raw)) return "Bin";
  if (lower.includes("seal") || lower.includes("part")) return "Part";
  if (lower.includes("chunk")) return "Chunk";
  if (lower.includes("doc")) return "Document";
  if (lower.includes("mt-") || lower.includes("ticket")) return "Ticket";
  if (lower.includes("fix")) return "Fix";
  if (lower.includes("wo") || lower.includes("action")) return "ActionEvent";
  if (lower.includes("connector")) return "Document";
  return "Machine";
}

export function displayLabel(id: string): string {
  return id.includes(":") ? id.split(":").slice(1).join(":") : id;
}

export function subgraphFromSearch(path: string[], chunks?: { id: string; doc_id?: string }[]): {
  nodes: GraphNode[];
  edges: GraphEdge[];
} {
  const ids = new Set<string>();
  path.forEach((p) => ids.add(p.includes(":") ? p.split(":")[1] || p : p));
  chunks?.forEach((c) => {
    ids.add(c.id);
    if (c.doc_id) ids.add(c.doc_id);
  });

  const nodes: GraphNode[] = [...ids].map((id) => ({
    id,
    label: displayLabel(id),
    kind: kindFromId(id),
  }));

  const edges: GraphEdge[] = [];
  for (let i = 0; i < path.length - 1; i++) {
    const a = path[i].includes(":") ? path[i].split(":")[1] : path[i];
    const b = path[i + 1].includes(":") ? path[i + 1].split(":")[1] : path[i + 1];
    edges.push({ id: `path-${i}`, source: a, target: b, type: "PATH" });
  }
  chunks?.forEach((c, i) => {
    if (c.doc_id) {
      edges.push({ id: `chunk-doc-${i}`, source: c.id, target: c.doc_id, type: "FROM" });
    }
  });

  return { nodes: nodes.slice(0, 40), edges };
}

export function layoutNodes(nodes: GraphNode[], width = 640, height = 420): Record<string, { x: number; y: number }> {
  const byKind: Record<string, GraphNode[]> = {};
  nodes.forEach((n) => {
    (byKind[n.kind] ||= []).push(n);
  });
  const layers = Object.keys(byKind);
  const pos: Record<string, { x: number; y: number }> = {};
  layers.forEach((kind, li) => {
    const row = byKind[kind];
    row.forEach((n, i) => {
      const x = ((i + 1) / (row.length + 1)) * width;
      const y = ((li + 1) / (layers.length + 1)) * height;
      pos[n.id] = { x, y };
    });
  });
  return pos;
}

export const ONTOLOGY: { kind: NodeKind; blurb: string }[] = [
  { kind: "Machine", blurb: "Assets / equipment / lines" },
  { kind: "Fault", blurb: "Symptom or failure mode" },
  { kind: "Fix", blurb: "Proven remediation" },
  { kind: "Part", blurb: "Spare / consumable" },
  { kind: "Bin", blurb: "Stores location + qty" },
  { kind: "Person", blurb: "Owner or handler" },
  { kind: "Ticket", blurb: "Past incident" },
  { kind: "Chunk", blurb: "Embedded evidence text" },
  { kind: "Document", blurb: "SOP / source document" },
  { kind: "ActionEvent", blurb: "Agent-authorized write" },
];
