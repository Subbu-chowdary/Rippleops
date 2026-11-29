import type { ThreadItem } from "./askModel";

/** A saved Ask conversation. History is stored in this browser only; server-side history is future work. */
export type Conversation = {
  id: string;
  title: string;
  createdAt: number;
  updatedAt: number;
  items: ThreadItem[];
  proposalId: string;
};

// Answers depend on the graph they were asked of, so each graph keeps its own history. The default graph keeps the
// original keys, so history from before graphs existed is still there.
let scope = "";
export function setConversationScope(graphId: string): void {
  scope = graphId && graphId !== "default" ? `.${graphId}` : "";
}
const LIST_KEY = () => `rippleops.ask.conversations${scope}`;
const CURRENT_KEY = () => `rippleops.ask.current${scope}`;
const MAX_CONVERSATIONS = 30;
const MAX_ITEMS = 40;

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage unavailable or full: history then lasts for this page view only */
  }
}

export function newId(): string {
  return `c-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

export function newConversation(now = Date.now()): Conversation {
  return { id: newId(), title: "New conversation", createdAt: now, updatedAt: now, items: [], proposalId: "" };
}

export function titleFrom(items: ThreadItem[]): string {
  const first = items.find((i) => i.query.trim())?.query.trim();
  if (!first) return "New conversation";
  return first.length > 60 ? `${first.slice(0, 57).trimEnd()}…` : first;
}

export function loadAll(): Conversation[] {
  try {
    const raw = read(LIST_KEY());
    const list = raw ? (JSON.parse(raw) as Conversation[]) : [];
    return Array.isArray(list) ? list.filter((c) => c && typeof c.id === "string" && Array.isArray(c.items)) : [];
  } catch {
    return [];
  }
}

export function saveAll(list: Conversation[]) {
  const trimmed = [...list]
    .sort((a, b) => b.updatedAt - a.updatedAt)
    .slice(0, MAX_CONVERSATIONS)
    .map((c) => ({ ...c, items: c.items.slice(-MAX_ITEMS) }));
  write(LIST_KEY(), JSON.stringify(trimmed));
}

/** Insert or replace one conversation (conversations with no messages are never stored). */
export function upsert(list: Conversation[], conv: Conversation): Conversation[] {
  const rest = list.filter((c) => c.id !== conv.id);
  return conv.items.length === 0 ? rest : [conv, ...rest];
}

export function remove(list: Conversation[], id: string): Conversation[] {
  return list.filter((c) => c.id !== id);
}

export function getCurrentId(): string {
  return read(CURRENT_KEY()) ?? "";
}

export function setCurrentId(id: string) {
  write(CURRENT_KEY(), id);
}

export function filterConversations(list: Conversation[], term: string): Conversation[] {
  const t = term.trim().toLowerCase();
  if (!t) return list;
  return list.filter((c) => c.title.toLowerCase().includes(t) || c.items.some((i) => i.query.toLowerCase().includes(t) || i.turn?.spoken_text.toLowerCase().includes(t)));
}

export type ConversationGroup = { label: string; items: Conversation[] };

export function groupByDay(list: Conversation[], now = Date.now()): ConversationGroup[] {
  const startOfToday = new Date(now);
  startOfToday.setHours(0, 0, 0, 0);
  const day = 24 * 60 * 60 * 1000;
  const buckets: ConversationGroup[] = [
    { label: "Today", items: [] },
    { label: "Yesterday", items: [] },
    { label: "Previous 7 days", items: [] },
    { label: "Older", items: [] },
  ];
  for (const c of [...list].sort((a, b) => b.updatedAt - a.updatedAt)) {
    const age = startOfToday.getTime() - c.updatedAt;
    const i = c.updatedAt >= startOfToday.getTime() ? 0 : age <= day ? 1 : age <= 7 * day ? 2 : 3;
    buckets[i].items.push(c);
  }
  return buckets.filter((b) => b.items.length > 0);
}
