import { Pin, PinOff, Plus, Search, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { filterConversations, groupByDay, type Conversation } from "../../lib/conversations";
import { Button, IconButton, cx } from "../ui";

type Props = { conversations: Conversation[]; currentId: string; onSelect: (id: string) => void; onNew: () => void; onDelete: (id: string) => void };

const PIN_KEY = "rippleops.pinned";
function loadPins(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(PIN_KEY) || "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string") : [];
  } catch {
    return [];
  }
}

/** Saved conversations in this browser: pinned ones first, then by day, with search. Pins are a per-browser convenience. */
export function HistoryRail({ conversations, currentId, onSelect, onNew, onDelete }: Props) {
  const [term, setTerm] = useState("");
  const [pins, setPins] = useState<string[]>(loadPins);
  const togglePin = (id: string) =>
    setPins((cur) => {
      const next = cur.includes(id) ? cur.filter((x) => x !== id) : [id, ...cur];
      try {
        localStorage.setItem(PIN_KEY, JSON.stringify(next));
      } catch {
        /* pins last only for this visit */
      }
      return next;
    });
  const visible = useMemo(() => filterConversations(conversations, term), [conversations, term]);
  const pinned = useMemo(() => pins.map((id) => visible.find((c) => c.id === id)).filter((c): c is Conversation => !!c), [pins, visible]);
  const groups = useMemo(() => groupByDay(visible.filter((c) => !pins.includes(c.id))), [visible, pins]);
  const row = (c: Conversation) => (
    <li key={c.id} className="group relative">
      <button
        type="button"
        onClick={() => onSelect(c.id)}
        aria-current={c.id === currentId ? "true" : undefined}
        className={cx("pressable touch w-full truncate rounded-md px-3 py-2 pr-20 text-left text-sm", c.id === currentId ? "bg-blue/10 font-medium text-fg" : "text-muted hover:bg-fg/[0.06] hover:text-fg")}
      >
        {c.title}
      </button>
      <span className="absolute right-0 top-0 flex h-full opacity-0 focus-within:opacity-100 group-hover:opacity-100 max-lg:opacity-100">
        <IconButton label={`${pins.includes(c.id) ? "Unpin" : "Pin"} conversation: ${c.title}`} onClick={() => togglePin(c.id)}>
          {pins.includes(c.id) ? <PinOff aria-hidden size={15} /> : <Pin aria-hidden size={15} />}
        </IconButton>
        <IconButton label={`Delete conversation: ${c.title}`} onClick={() => onDelete(c.id)}>
          <Trash2 aria-hidden size={15} />
        </IconButton>
      </span>
    </li>
  );
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="space-y-2 p-3">
        <Button variant="secondary" className="w-full" onClick={onNew}>
          <Plus aria-hidden size={16} /> New conversation
        </Button>
        <label className="relative block">
          <span className="sr-only">Search conversations</span>
          <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
          <input
            value={term}
            onChange={(e) => setTerm(e.target.value)}
            placeholder="Search conversations"
            className="touch w-full rounded-md border border-line bg-surface pl-9 pr-3 text-sm text-fg placeholder:text-subtle"
          />
        </label>
      </div>
      <nav aria-label="Conversations" className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
        {groups.length === 0 && pinned.length === 0 && <p className="px-3 py-6 text-center text-sm text-subtle">{term ? "No conversations match." : "Your conversations will appear here."}</p>}
        {pinned.length > 0 && (
          <section aria-label="Pinned">
            <h3 className="px-3 pb-1 pt-3 text-xs font-semibold uppercase tracking-wider text-subtle">Pinned</h3>
            <ul className="space-y-0.5">{pinned.map(row)}</ul>
          </section>
        )}
        {groups.map((g) => (
          <section key={g.label} aria-label={g.label}>
            <h3 className="px-3 pb-1 pt-3 text-xs font-semibold uppercase tracking-wider text-subtle">{g.label}</h3>
            <ul className="space-y-0.5">{g.items.map(row)}</ul>
          </section>
        ))}
      </nav>
    </div>
  );
}
