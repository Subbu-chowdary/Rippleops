import { useRef, type ButtonHTMLAttributes, type ReactNode } from "react";

/**
 * A soft light that follows the pointer across a card (after React Bits' Spotlight Card), in the brand colour at low
 * strength. Pure CSS variables: no animation loop, nothing when the pointer is elsewhere.
 */
export function SpotlightCard({ children, className = "", ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { children: ReactNode }) {
  const ref = useRef<HTMLButtonElement>(null);
  return (
    <button
      ref={ref}
      type="button"
      {...rest}
      onPointerMove={(e) => {
        const el = ref.current;
        if (!el) return;
        const r = el.getBoundingClientRect();
        el.style.setProperty("--spot-x", `${e.clientX - r.left}px`);
        el.style.setProperty("--spot-y", `${e.clientY - r.top}px`);
      }}
      className={`relative overflow-hidden before:pointer-events-none before:absolute before:inset-0 before:opacity-0 before:transition-opacity before:duration-200 before:[background:radial-gradient(180px_circle_at_var(--spot-x,50%)_var(--spot-y,50%),color-mix(in_srgb,var(--blue)_10%,transparent),transparent_70%)] hover:before:opacity-100 ${className}`}
    >
      {children}
    </button>
  );
}
