import type { Citation, ConflictClaim, ConflictRef, Proposal, Turn } from "./api";
import type { FreeVoiceLang } from "../freeVoice";

export const LOCALES: { code: FreeVoiceLang; label: string }[] = [
  { code: "en-IN", label: "English (India)" },
  { code: "hi-IN", label: "Hindi" },
  { code: "te-IN", label: "Telugu" },
  { code: "en-US", label: "English (US)" },
];

export function localeLabel(code?: string): string {
  if (!code) return "Unknown";
  return LOCALES.find((l) => l.code.toLowerCase() === code.toLowerCase())?.label ?? code;
}

const INTENT_LABELS: Record<string, string> = {
  search_knowledge: "Knowledge search",
  check_inventory: "Stock check",
  propose_work_order: "Work order proposal",
  confirm_action: "Confirmation",
  capture_fix: "Fix captured",
  conversation: "Conversation",
};

export function intentLabel(intent: string): string {
  return INTENT_LABELS[intent] ?? intent.replace(/_/g, " ");
}

/** Spoken answers end with "[doc p.N]"; the console shows numbered source markers instead. */
export function stripInlineCite(text: string): string {
  return text
    .replace(/\s*\[[\w.\-]+ p\.[\w?]+\]\.?/g, ".")
    .replace(/(^|\s)#{1,6}\s+/g, "$1") // markdown heading marks from retrieved text ("## Step 4")
    .replace(/\*\*|__/g, "") // markdown bold marks ("**Machine:**")
    .replace(/\.\./g, ".")
    .trim();
}

/**
 * A readable name for a source: the document's first heading when the excerpt has one ("Compressor Maintenance SOP"),
 * otherwise its id without the "doc-" prefix and the hash a sync adds ("plant documents", "sop comp").
 */
export function sourceLabel(c: { id: string; text?: string; doc_id?: string }): string {
  const heading = c.text?.match(/^\s*#{1,6}\s+(.+?)\s*$/m)?.[1];
  if (heading) return heading.replace(/\s+[—-]\s+.*$/, "").slice(0, 40);
  const id = (c.doc_id ?? c.id).split("/").pop() ?? c.id;
  return id
    .replace(/^doc-/, "")
    .replace(/-[0-9a-f]{6,}$/i, "")
    .replace(/[-_]+/g, " ")
    .slice(0, 40);
}

export type LatencySegment = { key: string; label: string; ms: number };

/** Intent, retrieve and speak are measured; anything left over (network, tool calls) is "other". Segments always sum to the total. */
export function latencySegments(turn: Pick<Turn, "latency_ms" | "intent_ms" | "retrieve_ms" | "speak_ms" | "model_ms">): LatencySegment[] {
  const intent = Math.max(0, turn.intent_ms ?? 0);
  const retrieve = Math.max(0, turn.retrieve_ms ?? 0);
  const speak = Math.max(0, turn.speak_ms ?? 0);
  const model = Math.max(0, turn.model_ms ?? 0);
  const measured = intent + retrieve + speak + model;
  const total = Math.max(turn.latency_ms, measured);
  const segs: LatencySegment[] = [
    { key: "intent", label: "Understand", ms: intent },
    { key: "retrieve", label: "Retrieve", ms: retrieve },
    { key: "speak", label: "Compose", ms: speak },
    { key: "model", label: "Gemini", ms: model },
    { key: "other", label: "Other", ms: total - measured },
  ];
  return segs.filter((s) => s.ms > 0);
}

export function turnTotalMs(turn: Pick<Turn, "latency_ms" | "intent_ms" | "retrieve_ms" | "speak_ms" | "model_ms">): number {
  return latencySegments(turn).reduce((n, s) => n + s.ms, 0);
}

export type PendingAction = {
  proposal: Proposal;
  readBack: string;
  conflicts: ConflictRef[];
};

/** The proposal still awaiting confirmation after this turn, if any. */
export function pendingAction(turn: Turn): PendingAction | null {
  if (!turn.needs_confirm) return null;
  const proposal = turn.action?.proposal;
  if (!proposal?.id) return null;
  return {
    proposal,
    readBack: turn.action?.read_back ?? "",
    conflicts: turn.conflicts ?? [],
  };
}

/** A turn that finished the work: confirmed and not blocked. */
export function turnCompletedAction(turn: Turn): boolean {
  return turn.intent === "confirm_action" && !turn.needs_confirm && !turn.blocked;
}

export type ConflictSide = { value: string; source?: string };
export type ConflictView = {
  id: string;
  subject: string;
  predicate: string;
  headline: string;
  sides: ConflictSide[];
  escalated: boolean;
};

function valueText(v: unknown): string {
  if (v === null || v === undefined || v === "") return "(no value)";
  return typeof v === "object" ? JSON.stringify(v) : String(v);
}

function claimSource(c?: ConflictClaim): string | undefined {
  const doc = c?.properties?.doc_id;
  return typeof doc === "string" && doc ? doc : undefined;
}

/** Lead with what disagrees (value against value, each with its source); the id is only a reference. */
export function describeConflict(c: ConflictRef): ConflictView {
  const sides: ConflictSide[] = (c.values ?? []).map((v, i) => ({ value: valueText(v), source: claimSource(c.claims?.[i]) }));
  const subject = c.subject ? String(c.subject) : "this machine";
  const predicate = c.predicate ? String(c.predicate) : "";
  const vs = sides.length >= 2 ? `${sides[0].value} vs ${sides[1].value}` : sides[0]?.value ?? "";
  return {
    id: c.conflict_id,
    subject,
    predicate,
    headline: `Sources disagree on ${subject}${predicate ? ` (${predicate})` : ""}${vs ? `: ${vs}` : ""}`,
    sides,
    escalated: (c.claims ?? []).some((cl) => cl.properties?.verification_state === "escalated"),
  };
}

export function conflictIds(conflicts: ConflictRef[]): string[] {
  return conflicts.map((c) => c.conflict_id).filter(Boolean);
}

/** Confirm is only allowed while no unresolved conflict touches the subject. */
export function canConfirm(action: PendingAction | null): boolean {
  return !!action && action.conflicts.length === 0;
}

export function sourceLanguages(turn: Turn): string[] {
  const chunks: Citation[] = turn.citations ?? turn.evidence?.chunks ?? [];
  return [...new Set(chunks.map((c) => c.language).filter((l): l is string => !!l))];
}

/** "Kind:id" paths from the graph service, split for display. */
export function parsePathNode(entry: string): { kind: string; id: string } {
  const i = entry.indexOf(":");
  return i < 0 ? { kind: "", id: entry } : { kind: entry.slice(0, i), id: entry.slice(i + 1) };
}

/** Spoken or typed agreement. Anything else must never confirm a pending write. */
export function isConfirmUtterance(text: string): boolean {
  return /^(haan|haa|han|yes|yeah|yep|confirm|ok|okay|avunu|sare)\b[\s.!]*$/i.test(text.trim());
}

export type ThreadItem = {
  id: string;
  query: string;
  lang: string;
  at: number;
  turn?: Turn;
  error?: string;
};

export type SampleKind = "ask" | "stock" | "action";

export const SAMPLE_PROMPTS: { text: string; lang: FreeVoiceLang; hint: string; kind: SampleKind }[] = [
  { text: "Line 3 compressor pressure drop. What did we do last time?", lang: "en-IN", hint: "English", kind: "ask" },
  { text: "Line 3 compressor lo pressure drop vastundi, last time em chesaru?", lang: "te-IN", hint: "Telugu + English", kind: "ask" },
  { text: "Line 3 compressor mein pressure drop, pichli baar kya kiya tha?", lang: "hi-IN", hint: "Hindi + English", kind: "ask" },
  { text: "Seal stock unda?", lang: "te-IN", hint: "Check stock", kind: "stock" },
  { text: "Create a work order for Ravi to replace the seal", lang: "en-IN", hint: "Takes action after you confirm", kind: "action" },
];

/** Up to three next questions that follow from what the answer found. Only things the graph can answer. */
export function followUps(turn: Turn): string[] {
  if (turn.intent !== "search_knowledge" || !turn.graph_path?.length) return [];
  const find = (kind: string) => turn.graph_path?.map(parsePathNode).find((n) => n.kind === kind)?.id;
  const machine = find("Machine");
  const part = find("Part");
  const out: string[] = [];
  if (part) out.push(`Is ${part} in stock?`);
  if (machine) out.push(`Which tickets were reported on ${machine}?`);
  if (machine) out.push(`Create a work order for ${machine}`);
  return out.slice(0, 3);
}
