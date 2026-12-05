/** Ontology helpers for graph / lineage / semantics views (live data only — no plant demo injection). */

export type NodeKind = "Plant" | "Line" | "Machine" | "Component" | "Fault" | "Part" | "Bin" | "Person" | "Ticket" | "Fix" | "Step" | "WorkOrder" | "Chunk" | "ActionEvent" | "Document";

export type GraphNode = {
  id: string;
  label: string;
  kind: NodeKind;
  meta?: Record<string, string | number>;
  /** Number of relationships in the current view; the canvas sizes nodes by it. */
  degree?: number;
};

export type GraphEdge = {
  id: string;
  source: string;
  target: string;
  type: string;
};

export const KIND_COLOR: Record<NodeKind, string> = {
  Plant: "var(--kind-plant)",
  Line: "var(--kind-line)",
  Component: "var(--kind-component)",
  Step: "var(--kind-step)",
  WorkOrder: "var(--kind-workorder)",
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
  { kind: "Plant", blurb: "A site" },
  { kind: "Line", blurb: "A production line in a plant" },
  { kind: "Machine", blurb: "Assets / equipment / lines" },
  { kind: "Component", blurb: "A part of a machine" },
  { kind: "Fault", blurb: "Symptom or failure mode" },
  { kind: "Step", blurb: "A step in a procedure" },
  { kind: "WorkOrder", blurb: "A confirmed maintenance job" },
  { kind: "Fix", blurb: "Proven remediation" },
  { kind: "Part", blurb: "Spare / consumable" },
  { kind: "Bin", blurb: "Stores location + qty" },
  { kind: "Person", blurb: "Owner or handler" },
  { kind: "Ticket", blurb: "Past incident" },
  { kind: "Chunk", blurb: "Embedded evidence text" },
  { kind: "Document", blurb: "SOP / source document" },
  { kind: "ActionEvent", blurb: "Agent-authorized write" },
];

type RawNode = { id: string; labels?: string[]; properties?: Record<string, unknown> };
type RawEdge = { id?: string; type: string; from: string; to: string };

function asKind(label: string | undefined): NodeKind {
  return label && label in KIND_COLOR ? (label as NodeKind) : "Document";
}

/** Map an API bundle (neighborhood or lineage) to the nodes and edges the explorer draws. */
export function fromBundle(bundle: { nodes?: RawNode[]; edges?: RawEdge[] }): { nodes: GraphNode[]; edges: GraphEdge[] } {
  const nodes: GraphNode[] = (bundle.nodes ?? []).map((n) => {
    const p = n.properties ?? {};
    const label = String(p.code ?? p.name ?? p.title ?? n.id);
    const meta: Record<string, string | number> = {};
    for (const [k, v] of Object.entries(p)) if (typeof v === "string" || typeof v === "number") meta[k] = v;
    return { id: n.id, label, kind: asKind(n.labels?.[0]), meta };
  });
  const known = new Set(nodes.map((n) => n.id));
  const edges: GraphEdge[] = (bundle.edges ?? [])
    .filter((e) => known.has(e.from) && known.has(e.to))
    .map((e, i) => ({ id: e.id || `e-${i}`, source: e.from, target: e.to, type: e.type }));
  const degree = new Map<string, number>();
  for (const e of edges) {
    degree.set(e.source, (degree.get(e.source) ?? 0) + 1);
    degree.set(e.target, (degree.get(e.target) ?? 0) + 1);
  }
  for (const n of nodes) n.degree = degree.get(n.id) ?? 0;
  return { nodes, edges };
}

/** Ids touching `id` by one edge, plus the connections themselves (for the inspector list). */
export function connectionsOf(id: string, nodes: GraphNode[], edges: GraphEdge[]): { edge: GraphEdge; other: GraphNode; outgoing: boolean }[] {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const out: { edge: GraphEdge; other: GraphNode; outgoing: boolean }[] = [];
  for (const e of edges) {
    if (e.source !== id && e.target !== id) continue;
    const other = byId.get(e.source === id ? e.target : e.source);
    if (other) out.push({ edge: e, other, outgoing: e.source === id });
  }
  return out;
}

/** Keep only nodes of visible kinds, and edges whose two ends both remain. */
export function filterKinds(nodes: GraphNode[], edges: GraphEdge[], hidden: Set<string>): { nodes: GraphNode[]; edges: GraphEdge[] } {
  const keep = nodes.filter((n) => !hidden.has(n.kind));
  const ids = new Set(keep.map((n) => n.id));
  return { nodes: keep, edges: edges.filter((e) => ids.has(e.source) && ids.has(e.target)) };
}

type AnyNode = { id: string; labels?: string[]; properties?: Record<string, unknown> };

/** The name a person knows a thing by: its name, then title, then code, then the id. */
export function nodeName(n: AnyNode): string {
  const p = n.properties ?? {};
  return String(p.name ?? p.title ?? p.code ?? n.id);
}

/** The code shown beside a name when it adds something (SEAL-DV-22 beside "Discharge valve seal"). */
export function nodeCode(n: AnyNode): string | null {
  const code = n.properties?.code;
  return typeof code === "string" && code && code !== nodeName(n) ? code : null;
}

export function nodeKind(n: AnyNode): NodeKind {
  return asKind(n.labels?.[0]);
}

/** USES_PART -> "Uses part". */
export function relationName(type: string): string {
  const words = type.toLowerCase().split("_").filter(Boolean);
  if (words.length === 0) return type;
  return words[0][0].toUpperCase() + words[0].slice(1) + (words.length > 1 ? " " + words.slice(1).join(" ") : "");
}

export type RelationGroup<R> = { key: string; type: string; direction: "out" | "in"; title: string; items: R[] };

/** Relationships grouped by type and direction, outgoing first. Incoming groups are titled "<Type> (from)". */
export function groupRelations<R extends { type: string; direction: "out" | "in" }>(rels: R[]): RelationGroup<R>[] {
  const groups = new Map<string, RelationGroup<R>>();
  for (const r of rels) {
    const key = `${r.direction}:${r.type}`;
    if (!groups.has(key)) groups.set(key, { key, type: r.type, direction: r.direction, title: relationName(r.type) + (r.direction === "in" ? " (from)" : ""), items: [] });
    groups.get(key)!.items.push(r);
  }
  return [...groups.values()].sort((a, b) => (a.direction === b.direction ? a.type.localeCompare(b.type) : a.direction === "out" ? -1 : 1));
}

/** Keep only edges of the chosen relationship types (all when none chosen), and the nodes they still join. */
export function filterRelations(nodes: GraphNode[], edges: GraphEdge[], types: Set<string>, keepId?: string | null): { nodes: GraphNode[]; edges: GraphEdge[] } {
  if (types.size === 0) return { nodes, edges };
  const kept = edges.filter((e) => types.has(e.type));
  const ids = new Set<string>(keepId ? [keepId] : []);
  for (const e of kept) {
    ids.add(e.source);
    ids.add(e.target);
  }
  return { nodes: nodes.filter((n) => ids.has(n.id)), edges: kept };
}
