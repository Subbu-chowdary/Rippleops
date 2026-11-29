import { Plus, Search, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { filterConversations, groupByDay, type Conversation } from "../../lib/conversations";
import { Button, IconButton, cx } from "../ui";

type Props = { conversations: Conversation[]; currentId: string; onSelect: (id: string) => void; onNew: () => void; onDelete: (id: string) => void };

/** Saved conversations in this browser, grouped by day, with search. */
export function HistoryRail({ conversations, currentId, onSelect, onNew, onDelete }: Props) {
  const [term, setTerm] = useState("");
  const groups = useMemo(() => groupByDay(filterConversations(conversations, term)), [conversations, term]);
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
        {groups.length === 0 && <p className="px-3 py-6 text-center text-sm text-subtle">{term ? "No conversations match." : "Your conversations will appear here."}</p>}
        {groups.map((g) => (
          <section key={g.label} aria-label={g.label}>
            <h3 className="px-3 pb-1 pt-3 text-xs font-semibold uppercase tracking-wider text-subtle">{g.label}</h3>
            <ul className="space-y-0.5">
              {g.items.map((c) => (
                <li key={c.id} className="group relative">
                  <button
                    type="button"
                    onClick={() => onSelect(c.id)}
                    aria-current={c.id === currentId ? "true" : undefined}
                    className={cx("pressable touch w-full truncate rounded-md px-3 py-2 pr-11 text-left text-sm", c.id === currentId ? "bg-blue/10 font-medium text-fg" : "text-muted hover:bg-fg/[0.06] hover:text-fg")}
                  >
                    {c.title}
                  </button>
                  <IconButton label={`Delete conversation: ${c.title}`} onClick={() => onDelete(c.id)} className="absolute right-0 top-0 h-full opacity-0 focus:opacity-100 group-hover:opacity-100 max-lg:opacity-100">
                    <Trash2 aria-hidden size={15} />
                  </IconButton>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </nav>
    </div>
  );
}
