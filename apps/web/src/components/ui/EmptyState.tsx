import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

type Props = { icon?: LucideIcon; title: string; description?: ReactNode; action?: ReactNode };

/** The one empty-state pattern: icon, one sentence on what is missing, one primary action. */
export function EmptyState({ icon: Icon, title, description, action }: Props) {
  return (
    <div className="mx-auto flex max-w-md flex-col items-center gap-3 px-4 py-12 text-center">
      {Icon && (
        <span className="flex h-12 w-12 items-center justify-center rounded-full bg-fg/[0.06] text-muted">
          <Icon aria-hidden size={22} />
        </span>
      )}
      <h2 className="text-lg font-semibold text-fg">{title}</h2>
      {description && <p className="text-sm text-muted">{description}</p>}
      {action && <div className="mt-1">{action}</div>}
    </div>
  );
}
