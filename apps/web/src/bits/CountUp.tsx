import { useReducedMotion } from "motion/react";
import RBCountUp from "./reactbits/CountUp";

/** The React Bits Count Up; the exact number with reduced motion. */
export function CountUp({ to, className = "" }: { to: number; className?: string }) {
  const reduce = useReducedMotion();
  if (reduce) return <span className={`tabular-nums ${className}`}>{to}</span>;
  return <RBCountUp key={to} to={to} duration={0.6} trigger="load" className={`tabular-nums ${className}`} />;
}
