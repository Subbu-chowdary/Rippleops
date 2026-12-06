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
  /** Who is answering: the assistant or the chosen agent. */
  title: string;
  status: string;
  error: string | null;
  onClose: () => void;
  onMic: () => void;
  micLabel: string;
  micOn: boolean;
  micDisabled: boolean;
  settings: ComposerProps;
};

// Soft beams of light falling from the top right, as in the reference: a few long angled gradients that fade down the page.
const RAYS = [
  "linear-gradient(104deg, transparent 56%, var(--voice-ray) 60%, transparent 66%)",
  "linear-gradient(101deg, transparent 66%, var(--voice-ray) 71%, transparent 78%)",
  "linear-gradient(107deg, transparent 38%, var(--voice-ray) 41%, transparent 45%)",
  "linear-gradient(103deg, transparent 80%, var(--voice-ray) 84%, transparent 91%)",
].join(", ");

/** The last words of a reply that is still arriving are softened, so the eye follows the newest word. */
function Words({ text, streaming }: { text: string; streaming: boolean }) {
  const words = text.split(/\s+/).filter(Boolean);
  const tail = streaming ? 3 : 0;
  return (
    <>
      {words.map((w, i) => {
        const fromEnd = words.length - 1 - i;
        const blur = fromEnd < tail ? [5, 3, 1.5][fromEnd] : 0;
        return (
          <span key={`${i}-${w}`} style={blur ? { filter: `blur(${blur}px)` } : undefined}>
            {w}{" "}
          </span>
        );
      })}
    </>
  );
}

/**
 * Voice mode: nothing on the screen but a sphere, the words, one line of status and a small control pill. The sphere
 * is a dark disc lit at its rim, and it shows the same states as the small orb elsewhere (still, breathing with the
 * mic, turning, rippling). It sits over the conversation, which is still there underneath and still saved; closing
 * returns to it.
 */
export function VoiceMode({ state, level, text, title, status, error, onClose, onMic, micLabel, micOn, micDisabled, settings }: Props) {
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

  const scale = state === "listening" && !reduce ? Math.min(1.1, 1 + level * 1.4) : 1;
  const speaking = state === "speaking" && !reduce;
  const thinking = (state === "thinking" || state === "connecting") && !reduce;
  const streaming = state === "listening" || state === "speaking";

  return (
    <div
      role="dialog"
      aria-label="Voice mode"
      className="absolute inset-0 z-40 flex flex-col items-center justify-between overflow-hidden bg-canvas px-6 pb-8 pt-4"
      style={{ backgroundImage: "var(--grain-strong)", backgroundSize: "160px 160px" }}
    >
      <div aria-hidden className="pointer-events-none absolute inset-0" style={{ backgroundImage: RAYS, maskImage: "linear-gradient(to bottom, black 0, black 40%, transparent 85%)", WebkitMaskImage: "linear-gradient(to bottom, black 0, black 40%, transparent 85%)" }} />
      <p className="relative z-10 text-sm font-medium text-fg">{title}</p>

      <div className="relative z-10 flex min-h-0 w-full flex-1 flex-col items-center justify-center gap-10">
        <motion.div
          aria-hidden
          data-testid="voice-sphere"
          data-state={state}
          animate={{ scale: speaking ? [1, 1.04, 1] : scale }}
          transition={speaking ? { duration: 1.6, repeat: Infinity, ease: "easeInOut" } : { type: "spring", stiffness: 160, damping: 18 }}
          className="relative shrink-0 rounded-full"
          style={{
            width: "clamp(170px, 34vmin, 320px)",
            height: "clamp(170px, 34vmin, 320px)",
            backgroundColor: "var(--voice-core)",
            backgroundImage: "var(--grain-strong), radial-gradient(circle at 50% 45%, transparent 56%, color-mix(in srgb, var(--voice-ring) 22%, transparent) 100%)",
            backgroundSize: "160px 160px, auto",
            boxShadow:
              "inset 0 0 0 1.5px color-mix(in srgb, var(--voice-ring) 90%, transparent), inset 0 0 34px color-mix(in srgb, var(--voice-ring) 38%, transparent), 0 0 44px color-mix(in srgb, var(--voice-ring) 22%, transparent)",
          }}
        >
          {thinking && (
            <motion.span
              className="absolute inset-0 rounded-full"
              style={{ border: "2px solid transparent", borderTopColor: "var(--voice-ring)" }}
              animate={{ rotate: 360 }}
              transition={{ duration: 1.4, repeat: Infinity, ease: "linear" }}
            />
          )}
        </motion.div>

        <div className="flex h-36 w-full max-w-xl items-end justify-center overflow-hidden" style={{ maskImage: "linear-gradient(to bottom, transparent 0, black 22%)", WebkitMaskImage: "linear-gradient(to bottom, transparent 0, black 22%)" }}>
          <p aria-live="polite" className="text-center text-[1.65rem] font-normal leading-[1.3] tracking-[-0.01em] text-fg">
            <Words text={text} streaming={streaming} />
          </p>
        </div>
      </div>

      <div className="relative z-10 flex flex-col items-center gap-3">
        <p role="status" className="text-sm text-fg">
          {status}
        </p>
        {error && (
          <p role="alert" className="max-w-md text-center text-sm text-warn">
            {error}
          </p>
        )}
        <div className="flex items-center gap-1 rounded-xl border border-line bg-fg/[0.05] p-1">
          <button type="button" onClick={onClose} aria-label="End voice mode" className="pressable touch inline-flex h-14 w-16 items-center justify-center rounded-lg text-fg hover:bg-fg/[0.08]">
            <X aria-hidden size={22} strokeWidth={1.5} />
          </button>
          <button
            ref={mic}
            type="button"
            onClick={onMic}
            disabled={micDisabled}
            aria-pressed={micOn}
            aria-label={micLabel}
            className={cx("pressable inline-flex h-14 w-16 items-center justify-center rounded-lg bg-black/60 text-fg hover:bg-black/80 disabled:opacity-50", micOn && "ring-1 ring-line-control")}
          >
            {micOn && state !== "listening" ? <Square aria-hidden size={18} fill="currentColor" /> : <Mic aria-hidden size={22} strokeWidth={1.5} />}
          </button>
          <VoiceSettings {...settings} compact />
        </div>
      </div>
    </div>
  );
}
