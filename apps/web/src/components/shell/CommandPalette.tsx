import { CornerDownLeft, MessageSquare, Moon, Search, Sun } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { SAMPLE_PROMPTS } from "../../lib/askModel";
import { useAuth } from "../../lib/auth";
import { useTheme } from "../../lib/theme";
import { cx } from "../ui";
import { useFocusTrap } from "../ui/useFocusTrap";
import { ALL } from "./nav";

type Command = { id: string; label: string; hint: string; icon: typeof Search; run: () => void };

/** Cmd/Ctrl-K: jump to a page, ask what you typed, run a sample question, switch theme. */
export function CommandPalette({ open, onClose }: { open: boolean; onClose: () => void }) {
  const nav = useNavigate();
  const { isAdmin } = useAuth();
  const { effective, setPref } = useTheme();
  const [q, setQ] = useState("");
  const [index, setIndex] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, open);

  useEffect(() => {
    if (open) {
      setQ("");
      setIndex(0);
    }
  }, [open]);

  const commands = useMemo<Command[]>(() => {
    const go = (to: string) => () => {
      onClose();
      nav(to);
    };
    const list: Command[] = ALL.filter((n) => !n.adminOnly || isAdmin).map((n) => ({ id: n.to, label: n.label, hint: "Go to", icon: n.icon, run: go(n.to) }));
    for (const p of SAMPLE_PROMPTS) list.push({ id: p.text, label: p.text, hint: `Ask · ${p.hint}`, icon: MessageSquare, run: go(`/app/ask?q=${encodeURIComponent(p.text)}`) });
    list.push({
      id: "theme",
      label: effective === "dark" ? "Switch to light theme" : "Switch to dark theme",
      hint: "Theme",
      icon: effective === "dark" ? Sun : Moon,
      run: () => {
        setPref(effective === "dark" ? "light" : "dark");
        onClose();
      },
    });
    return list;
  }, [nav, onClose, isAdmin, effective, setPref]);

  const term = q.trim().toLowerCase();
  const filtered = useMemo(() => {
    const matches = term ? commands.filter((c) => c.label.toLowerCase().includes(term)) : commands.filter((c) => c.hint === "Go to" || c.hint === "Theme");
    if (!term) return matches;
    return [{ id: "ask-typed", label: `Ask: ${q.trim()}`, hint: "Ask", icon: MessageSquare, run: () => { onClose(); nav(`/app/ask?q=${encodeURIComponent(q.trim())}`); } } as Command, ...matches];
  }, [commands, term, q, nav, onClose]);

  if (!open) return null;
  const active = Math.min(index, Math.max(filtered.length - 1, 0));

  function onKeyDown(e: React.KeyboardEvent) {
    if (e.key === "Escape") onClose();
    else if (e.key === "ArrowDown") {
      e.preventDefault();
      setIndex((i) => Math.min(i + 1, filtered.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setIndex((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter") {
      e.preventDefault();
      filtered[active]?.run();
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center px-4 pt-[12vh]">
      <button type="button" aria-label="Close" tabIndex={-1} className="absolute inset-0 bg-black/50" onClick={onClose} />
      <div ref={ref} role="dialog" aria-modal="true" aria-label="Command palette" onKeyDown={onKeyDown} className="relative w-full max-w-xl overflow-hidden rounded-xl border border-line bg-surface shadow-[var(--shadow-pop)]">
        <div className="flex items-center gap-3 border-b border-line px-4">
          <Search aria-hidden size={18} className="text-subtle" />
          <input
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setIndex(0);
            }}
            aria-label="Search pages or ask a question"
            aria-controls="palette-list"
            placeholder="Search pages, or type a question…"
            className="h-12 w-full bg-transparent text-base text-fg outline-none placeholder:text-subtle"
          />
        </div>
        <ul id="palette-list" role="listbox" aria-label="Results" className="max-h-[50dvh] overflow-y-auto p-2">
          {filtered.map((c, i) => (
            <li key={c.id} role="option" aria-selected={i === active}>
              <button
                type="button"
                tabIndex={-1}
                onMouseEnter={() => setIndex(i)}
                onClick={c.run}
                className={cx("flex w-full items-center gap-3 rounded-md px-3 py-2 text-left text-sm", i === active ? "bg-blue/10 text-fg" : "text-muted")}
              >
                <c.icon aria-hidden size={16} className="shrink-0" />
                <span className="min-w-0 flex-1 truncate">{c.label}</span>
                <span className="shrink-0 text-xs text-subtle">{c.hint}</span>
                {i === active && <CornerDownLeft aria-hidden size={14} className="shrink-0 text-subtle" />}
              </button>
            </li>
          ))}
          {filtered.length === 0 && <li className="px-3 py-6 text-center text-sm text-subtle">Nothing matches. Press Enter to ask it instead.</li>}
        </ul>
      </div>
    </div>
  );
}
