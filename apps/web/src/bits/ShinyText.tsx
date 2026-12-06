import { useReducedMotion } from "motion/react";
import RBShinyText from "./reactbits/ShinyText";

/** The React Bits Shiny Text, for live states only ("Thinking…"); plain text with reduced motion. */
export function ShinyText({ text, className = "" }: { text: string; className?: string }) {
  const reduce = useReducedMotion();
  if (reduce) return <span className={className}>{text}</span>;
  return <RBShinyText text={text} color="var(--subtle)" shineColor="var(--fg)" speed={2} className={className} />;
}
