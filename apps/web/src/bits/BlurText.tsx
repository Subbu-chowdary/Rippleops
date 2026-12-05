import { motion, useReducedMotion } from "motion/react";
import type { ElementType } from "react";

/**
 * Words resolve from a soft blur, one after another (after React Bits' Blur Text, rebuilt on motion). It runs once
 * when the element mounts; screen readers get the plain sentence, and reduced motion shows it straight away.
 */
export function BlurText({ text, as: Tag = "p", className = "", delay = 0.05 }: { text: string; as?: ElementType; className?: string; delay?: number }) {
  const reduce = useReducedMotion();
  const words = text.split(" ");
  return (
    <Tag className={className} aria-label={text}>
      {words.map((w, i) => (
        <motion.span
          key={i}
          aria-hidden
          className="inline-block whitespace-pre"
          initial={reduce ? false : { opacity: 0, filter: "blur(8px)", y: 4 }}
          animate={{ opacity: 1, filter: "blur(0px)", y: 0 }}
          transition={{ duration: 0.35, delay: reduce ? 0 : i * delay, ease: [0.2, 0, 0, 1] }}
        >
          {w + (i < words.length - 1 ? " " : "")}
        </motion.span>
      ))}
    </Tag>
  );
}
