import { X } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { cx } from "./cx";
import { IconButton } from "./IconButton";
import { useFocusTrap } from "./useFocusTrap";

type Props = {
  open: boolean;
  onClose: () => void;
  title: string;
  side?: "bottom" | "right";
  children: ReactNode;
};

/** Modal panel: a bottom sheet (60dvh) on phones, a right drawer elsewhere. Escape and the backdrop close it. */
export function Sheet({ open, onClose, title, side = "bottom", children }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, open);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open || typeof document === "undefined") return null;
  // Rendered into <body>: an ancestor with a filter or transform (the page transition has one) would otherwise become
  // the "screen" for a fixed element, and the drawer would be as tall as the page content instead of the viewport.
  return createPortal(
    <div className="fixed inset-0 z-50">
      <button type="button" aria-label="Close" tabIndex={-1} className="absolute inset-0 bg-black/50" onClick={onClose} />
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        className={cx(
          "absolute flex flex-col border-line bg-surface shadow-[var(--shadow-pop)]",
          side === "bottom" ? "inset-x-0 bottom-0 max-h-[85dvh] min-h-[60dvh] rounded-t-xl border-t" : "inset-y-0 right-0 w-full max-w-md border-l",
        )}
      >
        <div className="flex items-center justify-between border-b border-line px-4 py-2">
          <h2 className="text-base font-semibold text-fg">{title}</h2>
          <IconButton label="Close" onClick={onClose}>
            <X aria-hidden size={20} />
          </IconButton>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
      </div>
    </div>,
    document.body,
  );
}
