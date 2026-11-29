import { Check, ChevronsUpDown, Layers } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { useGraph } from "../../lib/graphContext";
import { cx } from "../ui";

/** Which graph of the organisation everything on screen is about. */
export function GraphSwitcher() {
  const { graphs, current, select } = useGraph();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`Graph: ${current.name}. Change graph`}
        onClick={() => setOpen((v) => !v)}
        className="pressable touch flex max-w-[11rem] items-center gap-2 rounded-md border border-line bg-surface px-2.5 text-sm text-fg hover:bg-fg/[0.04] sm:max-w-[14rem]"
      >
        <Layers aria-hidden size={16} className="shrink-0 text-muted" />
        <span className="hidden min-w-0 truncate sm:block">{current.name}</span>
        <ChevronsUpDown aria-hidden size={14} className="shrink-0 text-subtle" />
      </button>
      {open && (
        <div role="menu" aria-label="Graphs" className="absolute right-0 top-full z-40 mt-2 w-72 rounded-xl border border-line bg-surface p-1 shadow-[var(--shadow-pop)] sm:left-0 sm:right-auto">
          <ul role="none" className="max-h-72 overflow-y-auto">
            {graphs.map((g) => (
              <li key={g.id} role="none">
                <button
                  type="button"
                  role="menuitemradio"
                  aria-checked={g.id === current.id}
                  onClick={() => {
                    select(g.id);
                    setOpen(false);
                  }}
                  className={cx("pressable touch flex w-full items-center gap-2 rounded-md px-3 py-2 text-left text-sm hover:bg-fg/[0.06]", g.id === current.id && "bg-blue/10")}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium text-fg">{g.name}</span>
                    <span className="block text-xs text-subtle">{g.is_default ? "Whole organisation" : g.role}</span>
                  </span>
                  {g.id === current.id && <Check aria-hidden size={16} className="shrink-0 text-blue-soft" />}
                </button>
              </li>
            ))}
          </ul>
          <div role="none" className="border-t border-line p-1">
            <Link to="/app/graphs" role="menuitem" onClick={() => setOpen(false)} className="pressable touch flex w-full items-center rounded-md px-3 text-sm font-semibold text-blue-soft hover:bg-fg/[0.06]">
              Manage graphs
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}
