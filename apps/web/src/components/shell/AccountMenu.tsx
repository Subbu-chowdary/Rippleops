import { Brain, LogOut, Shield } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "../../lib/auth";
import { ThemeControls } from "../ThemeControls";

export function initials(name?: string): string {
  const parts = (name ?? "").trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  return ((parts[0][0] ?? "") + (parts.length > 1 ? (parts[parts.length - 1][0] ?? "") : "")).toUpperCase();
}

/** Avatar button with a popover: who you are, theme and display options, Admin and sign out. */
export function AccountMenu({ status }: { status?: string }) {
  const { user, org, isAdmin, logout } = useAuth();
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
        aria-label={`${initials(user?.name)} account menu for ${user?.name ?? "you"}`}
        onClick={() => setOpen((v) => !v)}
        className="pressable touch flex h-11 w-11 items-center justify-center rounded-full bg-blue/15 text-sm font-semibold text-blue-soft hover:bg-blue/25"
      >
        {initials(user?.name)}
      </button>
      {open && (
        <div role="menu" className="absolute right-0 top-full z-40 mt-2 w-72 space-y-3 rounded-xl border border-line bg-surface p-3 shadow-[var(--shadow-pop)]">
          <div className="px-1">
            <p className="truncate text-sm font-semibold text-fg">{user?.name}</p>
            <p className="truncate text-xs text-subtle">
              {org?.name} · {user?.role}
            </p>
          </div>
          <ThemeControls />
          {status && <p className="px-1 font-mono text-xs text-subtle">{status}</p>}
          <div className="space-y-1 border-t border-line pt-2">
            <Link role="menuitem" to="/app/memory" onClick={() => setOpen(false)} className="touch flex items-center gap-2 rounded-md px-2 text-sm font-medium text-muted hover:bg-fg/[0.06] hover:text-fg">
              <Brain aria-hidden size={16} /> Personal memory
            </Link>
            {isAdmin && (
              <Link role="menuitem" to="/app/admin" onClick={() => setOpen(false)} className="touch flex items-center gap-2 rounded-md px-2 text-sm font-medium text-muted hover:bg-fg/[0.06] hover:text-fg">
                <Shield aria-hidden size={16} /> Members & access
              </Link>
            )}
            <button type="button" role="menuitem" onClick={logout} className="touch flex w-full items-center gap-2 rounded-md px-2 text-left text-sm font-medium text-muted hover:bg-fg/[0.06] hover:text-fg">
              <LogOut aria-hidden size={16} /> Sign out
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
