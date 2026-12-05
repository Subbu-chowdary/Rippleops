import { animate, useReducedMotion } from "motion/react";
import { useEffect, useRef } from "react";

/** A number that counts to its value instead of jumping (after React Bits' Count Up). Exact value with reduced motion. */
export function CountUp({ to, className = "" }: { to: number; className?: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const from = useRef(0);
  const reduce = useReducedMotion();
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (reduce) {
      el.textContent = String(to);
      from.current = to;
      return;
    }
    const c = animate(from.current, to, { duration: 0.6, ease: [0.2, 0, 0, 1], onUpdate: (v) => (el.textContent = String(Math.round(v))) });
    from.current = to;
    return () => c.stop();
  }, [to, reduce]);
  return (
    <span ref={ref} className={`tabular-nums ${className}`}>
      {to}
    </span>
  );
}
