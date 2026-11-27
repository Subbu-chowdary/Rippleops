import { Link, NavLink } from "react-router-dom";
import type { ReactNode } from "react";

const LINKS = [
  { to: "/", label: "Home", end: true },
  { to: "/product", label: "Product" },
  { to: "/voice-story", label: "Voice" },
  { to: "/knowledge-story", label: "Knowledge" },
];

export function MarketingShell({
  children,
  dark = true,
}: {
  children: ReactNode;
  dark?: boolean;
}) {
  return (
    <div className={dark ? "bg-bg-deep text-white min-h-screen" : "bg-bg text-ink min-h-screen"}>
      <nav className="relative z-30 mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 pt-6 md:px-8">
        <Link to="/" className="font-display text-[17px] font-semibold tracking-tight">
          RippleOps
        </Link>
        <div className="flex flex-wrap items-center gap-1 md:gap-2">
          {LINKS.map((l) => (
            <NavLink
              key={l.to}
              to={l.to}
              end={l.end}
              className={({ isActive }) =>
                `curve-sm px-3 py-1.5 text-[13px] font-medium ${
                  isActive ? "bg-white/10 text-white" : "text-white/55 hover:text-white/90"
                }`
              }
            >
              {l.label}
            </NavLink>
          ))}
          <Link to="/login" className="pressable curve-sm material ml-1 px-3 py-1.5 text-[13px] font-semibold">
            Sign in
          </Link>
          <Link to="/register" className="pressable curve-sm bg-blue px-3 py-1.5 text-[13px] font-semibold text-white">
            Register
          </Link>
        </div>
      </nav>
      {children}
    </div>
  );
}
