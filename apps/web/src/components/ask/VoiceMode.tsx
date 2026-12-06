import { Mic, Square, X } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useEffect, useRef } from "react";
import { cx } from "../ui";
import type { ComposerProps } from "./Composer";
import { VoiceSettings } from "./Composer";
import type { OrbState } from "./VoiceOrb";

type Props = {
  state: OrbState;
  /** Microphone level, 0 to 1: the sphere breathes with it while listening. */
  level: number;
  /** What was heard, or what is being said back, in big type. */
  text: string;
  status: string;
  error: string | null;
  onClose: () => void;
  onMic: () => void;
  micLabel: string;
  micOn: boolean;
  micDisabled: boolean;
  settings: ComposerProps;
};

/**
 * Voice mode: nothing on the screen but a sphere, the words, one line of status and a small control pill. The sphere
 * is the same state as the small orb elsewhere (still, breathing with the mic, turning, rippling), drawn large. It
 * sits over the conversation, which is still there underneath and still saved; closing returns to it.
 */
export function VoiceMode({ state, level, text, status, error, onClose, onMic, micLabel, micOn, micDisabled, settings }: Props) {
  const reduce = useReducedMotion();
  const mic = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    mic.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  const scale = state === "listening" && !reduce ? Math.min(1.12, 1 + level * 1.4) : 1;
  const speaking = state === "speaking" && !reduce;
  const thinking = (state === "thinking" || state === "connecting") && !reduce;

  return (
    <div
      role="dialog"
      aria-label="Voice mode"
      className="absolute inset-0 z-20 flex flex-col items-center justify-between overflow-hidden bg-canvas px-6 pb-8 pt-10"
      style={{ backgroundImage: "radial-gradient(ellipse 60% 50% at 50% 38%, var(--voice-glow), transparent 70%), var(--grain)", backgroundSize: "auto, 160px 160px" }}
    >
      <div className="flex min-h-0 w-full flex-1 flex-col items-center justify-center gap-8">
        <motion.div
          aria-hidden
          data-testid="voice-sphere"
          data-state={state}
          animate={{ scale: speaking ? [1, 1.04, 1] : scale }}
          transition={speaking ? { duration: 1.6, repeat: Infinity, ease: "easeInOut" } : { type: "spring", stiffness: 160, damping: 18 }}
          className="relative shrink-0 rounded-full"
          style={{
            width: "clamp(160px, 32vmin, 300px)",
            height: "clamp(160px, 32vmin, 300px)",
            border: "2px solid color-mix(in srgb, var(--voice-ring) 85%, transparent)",
            background: "radial-gradient(circle at 50% 42%, transparent 52%, color-mix(in srgb, var(--voice-ring) 14%, transparent) 100%)",
            boxShadow: "0 0 48px color-mix(in srgb, var(--voice-ring) 30%, transparent), inset 0 0 56px color-mix(in srgb, var(--voice-ring) 16%, transparent)",
          }}
        >
          {thinking && (
            <motion.span
              className="absolute inset-[-2px] rounded-full"
              style={{ border: "2px solid transparent", borderTopColor: "var(--voice-ring)" }}
              animate={{ rotate: 360 }}
              transition={{ duration: 1.4, repeat: Infinity, ease: "linear" }}
            />
          )}
        </motion.div>

        {/* The last few lines, fading in from above, so a long answer reads as it arrives and never pushes the controls away. */}
        <div className="flex h-36 w-full max-w-xl items-end justify-center overflow-hidden" style={{ maskImage: "linear-gradient(to bottom, transparent 0, black 35%)", WebkitMaskImage: "linear-gradient(to bottom, transparent 0, black 35%)" }}>
          <p aria-live="polite" className="text-center text-2xl font-medium leading-snug text-fg">
            {text}
          </p>
        </div>
      </div>

      <div className="flex flex-col items-center gap-3">
        <p role="status" className="text-sm text-muted">
          {status}
        </p>
        {error && (
          <p role="alert" className="max-w-md text-center text-sm text-warn">
            {error}
          </p>
        )}
        <div className="flex items-center gap-1 rounded-2xl border border-line bg-surface p-1.5">
          <button type="button" onClick={onClose} aria-label="End voice mode" className="pressable touch inline-flex w-12 items-center justify-center rounded-xl text-muted hover:bg-fg/[0.06] hover:text-fg">
            <X aria-hidden size={20} />
          </button>
          <button
            ref={mic}
            type="button"
            onClick={onMic}
            disabled={micDisabled}
            aria-pressed={micOn}
            aria-label={micLabel}
            className={cx("pressable inline-flex h-12 w-16 items-center justify-center rounded-xl bg-surface-sunken text-fg ring-1 ring-line-control hover:bg-fg/[0.08] disabled:opacity-50", micOn && "ring-2 ring-[var(--voice-ring)]")}
          >
            {micOn && state !== "listening" ? <Square aria-hidden size={18} fill="currentColor" /> : <Mic aria-hidden size={22} />}
          </button>
          <VoiceSettings {...settings} compact />
        </div>
      </div>
    </div>
  );
}
