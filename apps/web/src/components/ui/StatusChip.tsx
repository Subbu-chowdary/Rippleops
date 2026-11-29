import type { ReactNode } from "react";
import { cx } from "./cx";

type Tone = "neutral" | "ok" | "warn" | "danger" | "info";

const TONE: Record<Tone, { chip: string; dot: string }> = {
  neutral: { chip: "bg-fg/[0.06] text-muted", dot: "bg-subtle" },
  ok: { chip: "bg-ok/15 text-ok", dot: "bg-ok" },
  warn: { chip: "bg-warn/15 text-warn", dot: "bg-warn" },
  danger: { chip: "bg-danger/15 text-danger", dot: "bg-danger" },
  info: { chip: "bg-blue/15 text-blue-soft", dot: "bg-blue-soft" },
};

export function StatusChip({ tone = "neutral", dot = false, children }: { tone?: Tone; dot?: boolean; children: ReactNode }) {
  const t = TONE[tone];
  return (
    <span className={cx("inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-semibold", t.chip)}>
      {dot && <span aria-hidden className={cx("h-1.5 w-1.5 rounded-full", t.dot)} />}
      {children}
    </span>
  );
}
