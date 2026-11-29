import type { ReactNode } from "react";

export type InspectorTab = { id: string; label: string; content: ReactNode };

export function Inspector({
  open,
  title,
  subtitle,
  chips,
  tabs,
  activeTab,
  onTabChange,
  onClose,
  footer,
}: {
  open: boolean;
  title: string;
  subtitle?: string;
  chips?: string[];
  tabs: InspectorTab[];
  activeTab: string;
  onTabChange: (id: string) => void;
  onClose: () => void;
  footer?: ReactNode;
}) {
  if (!open) return null;
  const current = tabs.find((t) => t.id === activeTab) || tabs[0];

  return (
    <aside className="curve-xl material-elevated flex w-full flex-col md:w-[340px] md:shrink-0">
      <div className="flex items-start justify-between gap-3 border-b border-fg/[0.08] px-4 py-3">
        <div className="min-w-0">
          <p className="truncate font-display text-[15px] font-semibold text-fg">{title}</p>
          {subtitle && <p className="mt-0.5 truncate text-[12px] text-subtle">{subtitle}</p>}
          {!!chips?.length && (
            <div className="mt-2 flex flex-wrap gap-1.5">
              {chips.map((c) => (
                <span key={c} className="curve-sm bg-blue/20 px-2 py-0.5 text-[10px] font-semibold text-blue-soft">
                  {c}
                </span>
              ))}
            </div>
          )}
        </div>
        <button type="button" onClick={onClose} className="pressable curve-sm px-2 py-1 text-[12px] text-subtle hover:bg-fg/10 hover:text-fg">
          Close
        </button>
      </div>

      {tabs.length > 1 && (
        <div className="flex gap-1 border-b border-fg/[0.06] px-2 py-2">
          {tabs.map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => onTabChange(t.id)}
              className={`pressable curve-sm px-2.5 py-1 text-[11px] font-semibold ${
                (current?.id || "") === t.id ? "bg-fg/12 text-fg" : "text-subtle hover:text-muted"
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      )}

      <div className="min-h-0 flex-1 overflow-auto px-4 py-3 text-[13px] text-muted">{current?.content}</div>
      {footer && <div className="border-t border-fg/[0.08] px-4 py-3">{footer}</div>}
    </aside>
  );
}
