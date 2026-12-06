import { motion, useReducedMotion } from "motion/react";
import { cx } from "../ui";

export type OrbState = "idle" | "connecting" | "listening" | "thinking" | "speaking";

const LABEL: Record<OrbState, string> = {
  idle: "Voice is ready",
  connecting: "Connecting",
  listening: "Listening",
  thinking: "Thinking",
  speaking: "Speaking",
};

/**
 * The voice state at a glance, so nobody has to rely on sound on a noisy floor: still when idle, breathing with the
 * microphone level while listening, a turning arc while thinking, rings moving outwards while speaking. Motion means
 * a state, never decoration, and reduced-motion users get the same states as colour and shape alone.
 */
export function VoiceOrb({ state, level = 0, size = 40, className }: { state: OrbState; level?: number; size?: number; className?: string }) {
  const reduce = useReducedMotion();
  const live = state !== "idle";
  const tone = state === "speaking" ? "text-ok" : live ? "text-blue-soft" : "text-subtle";
  const breathe = Math.min(1.25, 1 + level * 2.5);
  return (
    <span role="img" aria-label={LABEL[state]} className={cx("relative inline-flex shrink-0 items-center justify-center", tone, className)} style={{ width: size, height: size }}>
      <svg viewBox="0 0 40 40" className="absolute inset-0" fill="none" stroke="currentColor" aria-hidden>
        <motion.circle
          cx="20"
          cy="20"
          r="18"
          strokeWidth="1.5"
          initial={false}
          animate={reduce || state !== "speaking" ? { opacity: 0.25, scale: 1 } : { opacity: [0.35, 0], scale: [0.8, 1.15] }}
          transition={state === "speaking" && !reduce ? { duration: 1.4, repeat: Infinity, ease: "easeOut" } : { duration: 0.2 }}
          style={{ originX: "50%", originY: "50%" }}
        />
        {state === "thinking" || state === "connecting" ? (
          <motion.circle
            cx="20"
            cy="20"
            r="12"
            strokeWidth="2"
            strokeDasharray="20 56"
            strokeLinecap="round"
            animate={reduce ? { rotate: 0 } : { rotate: 360 }}
            transition={reduce ? { duration: 0 } : { duration: 1.1, repeat: Infinity, ease: "linear" }}
            style={{ originX: "50%", originY: "50%" }}
          />
        ) : (
          <motion.circle
            cx="20"
            cy="20"
            r="12"
            strokeWidth="1.5"
            opacity={0.6}
            animate={{ scale: state === "listening" && !reduce ? breathe : 1 }}
            transition={{ type: "spring", stiffness: 300, damping: 20 }}
            style={{ originX: "50%", originY: "50%" }}
          />
        )}
        <circle cx="20" cy="20" r="4" fill="currentColor" stroke="none" />
      </svg>
    </span>
  );
}
