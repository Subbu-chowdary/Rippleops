/** Demo plant ontology + helpers for graph / lineage / semantics views. */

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
  Machine: "#1736EF",
  Fault: "#c47a22",
  Part: "#2f8f6b",
  Bin: "#667384",
  Person: "#4d6ef0",
  Ticket: "#8b97a8",
  Fix: "#2f8f6b",
  Chunk: "#b7c2d0",
  ActionEvent: "#c23b3b",
  Document: "#8b97a8",
};

/** Seed plant graph used for lineage when search path is thin. */
export const PLANT_NODES: GraphNode[] = [
  { id: "LINE3-COMP", label: "LINE3-COMP", kind: "Machine" },
  { id: "fault-pressure-drop", label: "pressure drop", kind: "Fault" },
  { id: "fix-seal-replace", label: "Replace discharge seal", kind: "Fix" },
  { id: "SEAL-DV-22", label: "SEAL-DV-22", kind: "Part" },
  { id: "B-14", label: "Bin B-14", kind: "Bin", meta: { qty: 3 } },
  { id: "Ravi", label: "Ravi", kind: "Person" },
  { id: "Suresh", label: "Suresh", kind: "Person" },
  { id: "MT-1042", label: "MT-1042", kind: "Ticket" },
  { id: "chunk-sop-4", label: "SOP step 4", kind: "Chunk" },
  { id: "doc-sop-comp", label: "Compressor SOP", kind: "Document" },
];

export const PLANT_EDGES: GraphEdge[] = [
  { id: "e1", source: "MT-1042", target: "LINE3-COMP", type: "REPORTED_ON" },
  { id: "e2", source: "MT-1042", target: "fault-pressure-drop", type: "OF_TYPE" },
  { id: "e3", source: "MT-1042", target: "fix-seal-replace", type: "RESOLVED_BY" },
  { id: "e4", source: "fix-seal-replace", target: "SEAL-DV-22", type: "USES_PART" },
  { id: "e5", source: "SEAL-DV-22", target: "B-14", type: "STOCKED_IN" },
  { id: "e6", source: "LINE3-COMP", target: "Suresh", type: "OWNED_BY" },
  { id: "e7", source: "MT-1042", target: "Ravi", type: "HANDLED_BY" },
  { id: "e8", source: "chunk-sop-4", target: "doc-sop-comp", type: "FROM" },
  { id: "e9", source: "chunk-sop-4", target: "LINE3-COMP", type: "MENTIONS" },
  { id: "e10", source: "chunk-sop-4", target: "SEAL-DV-22", type: "MENTIONS" },
  { id: "e11", source: "fix-seal-replace", target: "fault-pressure-drop", type: "FOR_FAULT" },
];

export function kindFromId(id: string): NodeKind {
  const raw = id.includes(":") ? id.split(":")[1] : id;
  const lower = raw.toLowerCase();
  if (lower.includes("fault")) return "Fault";
  if (lower.includes("bin") || lower === "b-14") return "Bin";
  if (lower.includes("seal") || lower.includes("part")) return "Part";
  if (lower.includes("chunk")) return "Chunk";
  if (lower.includes("doc")) return "Document";
  if (lower.includes("mt-") || lower.includes("ticket")) return "Ticket";
  if (lower.includes("fix")) return "Fix";
  if (["ravi", "suresh"].includes(lower)) return "Person";
  if (lower.includes("wo") || lower.includes("action")) return "ActionEvent";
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

  // Always enrich with plant neighbors for path endpoints
  const seed = [...ids];
  for (const id of seed) {
    PLANT_EDGES.forEach((e) => {
      if (e.source === id || e.target === id) {
        ids.add(e.source);
        ids.add(e.target);
      }
    });
  }

  const nodes: GraphNode[] = [...ids].map((id) => {
    const known = PLANT_NODES.find((n) => n.id === id);
    return known || { id, label: displayLabel(id), kind: kindFromId(id) };
  });

  const edges = PLANT_EDGES.filter((e) => ids.has(e.source) && ids.has(e.target));
  // Chain graph_path as soft edges if missing
  for (let i = 0; i < path.length - 1; i++) {
    const a = path[i].includes(":") ? path[i].split(":")[1] : path[i];
    const b = path[i + 1].includes(":") ? path[i + 1].split(":")[1] : path[i + 1];
    if (!edges.some((e) => (e.source === a && e.target === b) || (e.source === b && e.target === a))) {
      edges.push({ id: `path-${i}`, source: a, target: b, type: "PATH" });
    }
  }

  return { nodes: nodes.slice(0, 40), edges };
}

export function lineageHops(
  seed: string,
  direction: "up" | "down" | "both",
  hops: number,
): { nodes: GraphNode[]; edges: GraphEdge[] } {
  const ids = new Set<string>([seed]);
  let frontier = new Set<string>([seed]);
  const used: GraphEdge[] = [];

  for (let h = 0; h < hops; h++) {
    const next = new Set<string>();
    for (const id of frontier) {
      for (const e of PLANT_EDGES) {
        const up = e.target === id;
        const down = e.source === id;
        if (direction === "up" && !up) continue;
        if (direction === "down" && !down) continue;
        if (direction === "both" && !up && !down) continue;
        const other = up ? e.source : e.target;
        if (!ids.has(other)) {
          ids.add(other);
          next.add(other);
        }
        if (!used.find((x) => x.id === e.id)) used.push(e);
      }
    }
    frontier = next;
  }

  const nodes = [...ids].map((id) => PLANT_NODES.find((n) => n.id === id) || { id, label: displayLabel(id), kind: kindFromId(id) });
  return { nodes, edges: used };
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
  { kind: "Machine", blurb: "Assets / compressors / lines" },
  { kind: "Fault", blurb: "Symptom or failure mode" },
  { kind: "Fix", blurb: "Proven remediation" },
  { kind: "Part", blurb: "Spare / consumable" },
  { kind: "Bin", blurb: "Stores location + qty" },
  { kind: "Person", blurb: "Owner or handler" },
  { kind: "Ticket", blurb: "Past CMMS incident" },
  { kind: "Chunk", blurb: "Embedded evidence text" },
  { kind: "Document", blurb: "SOP / bulletin source" },
  { kind: "ActionEvent", blurb: "Agent-authorized write" },
];
