import { useReducedMotion } from "motion/react";

/**
 * A light sweep across text while something is working (after React Bits' Shiny Text). Only for live states such as
 * "Thinking…"; never for text at rest. Plain text with reduced motion.
 */
export function ShinyText({ text, className = "" }: { text: string; className?: string }) {
  const reduce = useReducedMotion();
  if (reduce) return <span className={className}>{text}</span>;
  return (
    <span
      className={`inline-block bg-[linear-gradient(110deg,var(--subtle)_35%,var(--fg)_50%,var(--subtle)_65%)] bg-[length:200%_100%] bg-clip-text text-transparent [animation:shine_1.6s_linear_infinite] ${className}`}
    >
      {text}
    </span>
  );
}
