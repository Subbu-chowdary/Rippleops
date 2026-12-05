import { Search } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { findEntities, type GNode } from "../../lib/api";
import { KIND_COLOR, nodeCode, nodeKind, nodeName } from "../../lib/graphModel";
import { cx } from "../ui";

type Props = {
  label: string;
  placeholder?: string;
  value?: string;
  /** A suggestion was chosen: the entity's id. */
  onPick: (id: string, node: GNode) => void;
  /** Enter on text that matched no suggestion (for example a question). Without it, Enter picks the first match. */
  onSubmitText?: (text: string) => void;
  autoFocus?: boolean;
  className?: string;
};

/** A search box that suggests entities by name, code or id as you type (a combobox with a listbox). */
export function EntitySearch({ label, placeholder, value = "", onPick, onSubmitText, autoFocus, className }: Props) {
  const [text, setText] = useState(value);
  const [hits, setHits] = useState<GNode[]>([]);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const [loading, setLoading] = useState(false);
  const listId = useId();
  const typed = useRef(false);

  useEffect(() => setText(value), [value]);

  useEffect(() => {
    const q = text.trim();
    if (!typed.current || q.length < 2) {
      setHits([]);
      return;
    }
    let cancelled = false;
    setLoading(true);
    const t = setTimeout(() => {
      findEntities(q, [], 8)
        .then((h) => {
          if (cancelled) return;
          setHits(h);
          setActive(h.length ? 0 : -1);
          setOpen(true);
        })
        .catch(() => !cancelled && setHits([]))
        .finally(() => !cancelled && setLoading(false));
    }, 180);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
  }, [text]);

  function pick(n: GNode) {
    typed.current = false;
    setText(nodeName(n));
    setOpen(false);
    setHits([]);
    onPick(n.id, n);
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown" && hits.length) {
      e.preventDefault();
      setOpen(true);
      setActive((a) => (a + 1) % hits.length);
    } else if (e.key === "ArrowUp" && hits.length) {
      e.preventDefault();
      setActive((a) => (a <= 0 ? hits.length - 1 : a - 1));
    } else if (e.key === "Escape") {
      setOpen(false);
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (open && active >= 0 && hits[active]) pick(hits[active]);
      else if (onSubmitText && text.trim()) {
        setOpen(false);
        onSubmitText(text.trim());
      } else if (hits[0]) pick(hits[0]);
    }
  }

  const showList = open && text.trim().length >= 2;
  return (
    <div className={cx("relative min-w-0", className)}>
      <label className="relative block">
        <span className="sr-only">{label}</span>
        <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
        <input
          role="combobox"
          aria-expanded={showList}
          aria-controls={showList ? listId : undefined}
          aria-autocomplete="list"
          aria-activedescendant={showList && active >= 0 ? `${listId}-${active}` : undefined}
          autoFocus={autoFocus}
          value={text}
          onChange={(e) => {
            typed.current = true;
            setText(e.target.value);
          }}
          onKeyDown={onKeyDown}
          onFocus={() => hits.length && setOpen(true)}
          onBlur={() => setTimeout(() => setOpen(false), 120)}
          placeholder={placeholder}
          className="touch w-full rounded-full border border-line bg-surface pl-9 pr-4 text-sm text-fg placeholder:text-subtle focus:border-blue focus:shadow-[0_0_0_3px_rgba(52,60,237,0.18)] focus:outline-none"
        />
      </label>
      {showList && (
        <ul id={listId} role="listbox" aria-label={`${label} suggestions`} className="absolute left-0 right-0 top-full z-30 mt-1 max-h-80 overflow-y-auto rounded-xl border border-line bg-surface p-1 shadow-lg">
          {hits.length === 0 ? (
            <li role="option" aria-selected={false} aria-disabled className="px-3 py-2 text-sm text-muted">
              {loading ? "Searching…" : onSubmitText ? "No entity by that name. Press Enter to search the documents." : "No entity by that name."}
            </li>
          ) : (
            hits.map((n, i) => {
              const kind = nodeKind(n);
              const code = nodeCode(n);
              return (
                <li
                  key={n.id}
                  id={`${listId}-${i}`}
                  role="option"
                  aria-selected={i === active}
                  onPointerDown={(e) => e.preventDefault()}
                  onClick={() => pick(n)}
                  onPointerEnter={() => setActive(i)}
                  className={cx("flex min-h-11 cursor-pointer items-center gap-2.5 rounded-lg px-3 text-sm", i === active ? "bg-sunken" : "")}
                >
                  <span aria-hidden className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: KIND_COLOR[kind] }} />
                  <span className="min-w-0 flex-1 truncate text-fg">{nodeName(n)}</span>
                  {code && <span className="shrink-0 font-mono text-xs text-subtle">{code}</span>}
                  <span className="shrink-0 text-xs text-muted">{kind}</span>
                </li>
              );
            })
          )}
        </ul>
      )}
    </div>
  );
}
