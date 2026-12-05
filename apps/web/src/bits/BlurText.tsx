import { useReducedMotion } from "motion/react";
import type { ElementType } from "react";
import RBBlurText from "./reactbits/BlurText";

/**
 * The React Bits Blur Text, wrapped so screen readers hear the plain sentence and reduced motion shows it at once.
 */
export function BlurText({ text, as: Tag = "p", className = "" }: { text: string; as?: ElementType; className?: string; delay?: number }) {
  const reduce = useReducedMotion();
  return (
    <Tag className={className} aria-label={text}>
      {reduce ? text : <span aria-hidden><RBBlurText text={text} animateBy="words" delay={60} trigger="load" /></span>}
    </Tag>
  );
}
