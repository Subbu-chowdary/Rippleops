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

/*
 * Every size here is a share of the panel the screen fills (cqw = 1% of its width, cqh = 1% of its height), taken from
 * measurements of the reference design, so the proportions hold at any window size:
 *   sphere   28.1cqw across, centred 37.2cqh down        words   47cqw wide, 1.96cqw type, 1.3 line height, from 59.2cqh
 *   status   1.22cqw type, centred at 85.7cqh            pill    19.65cqw by 6.35cqw, from 88.6cqh, radius 1.2cqw
 *   title    1.3cqw type, centred at 3.9cqh
 * The sphere's rim and glow are the reference's radial brightness profile (as a share of its radius).
 */
const SPHERE =
  "radial-gradient(circle closest-side, transparent 0 62%, rgb(255 255 255 / .02) 68%, rgb(255 255 255 / .056) 74%, rgb(255 255 255 / .11) 80%, rgb(255 255 255 / .19) 86.5%, rgb(255 255 255 / .3) 93%, rgb(255 255 255 / .36) 96%, rgb(255 255 255 / .55) 98.4%, rgb(255 255 255 / .8) 99.2%, rgb(255 255 255 / .55) 99.8%, transparent 100%)";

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
 * Voice mode: nothing on the screen but a sphere, the words, one line of status and a small control pill. It fills the
 * whole panel, over the conversation, which is still there underneath and still saved; closing returns to it.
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
    <div role="dialog" aria-label="Voice mode" data-testid="voice-mode" className="absolute inset-0 z-40 overflow-hidden bg-canvas" style={{ containerType: "size" }}>
      {/* Light from the top corners, falling in soft angled beams and leaving the middle dark; fading out by mid-height. */}
      <div aria-hidden className="voice-light pointer-events-none absolute inset-0" />
      <div aria-hidden className="voice-grain pointer-events-none absolute inset-0 z-30" />

      <p className="absolute left-1/2 z-10 -translate-x-1/2 -translate-y-1/2 whitespace-nowrap font-medium text-fg" style={{ top: "3.9cqh", fontSize: "max(13px, 1.3cqw)" }}>
        {title}
      </p>

      <motion.div
        aria-hidden
        data-testid="voice-sphere"
        data-state={state}
        animate={{ scale: speaking ? [1, 1.035, 1] : scale }}
        transition={speaking ? { duration: 1.6, repeat: Infinity, ease: "easeInOut" } : { type: "spring", stiffness: 160, damping: 18 }}
        className="absolute z-10 rounded-full"
        style={{
          left: "50%",
          top: "37.2cqh",
          // 28.1% of the panel's width, but never tiny on a narrow screen.
          ["--s" as string]: "max(28.1cqw, min(56cqw, 190px))",
          width: "var(--s)",
          height: "var(--s)",
          marginLeft: "calc(var(--s) / -2)",
          marginTop: "calc(var(--s) / -2)",
          backgroundImage: SPHERE,
          boxShadow: "0 0 0.5cqw rgb(255 255 255 / .09), 0 0 1.4cqw rgb(255 255 255 / .03)",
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

      <div className="absolute z-10 flex items-start justify-center overflow-hidden" style={{ ["--tw" as string]: "max(47cqw, min(88cqw, 520px))", left: "50%", marginLeft: "calc(var(--tw) / -2)", width: "var(--tw)", top: "58.2cqh", height: "calc(max(16px, 1.96cqw) * 1.3 * 4 + 1.6cqh)", maskImage: "linear-gradient(to bottom, transparent 0, black 14%)", WebkitMaskImage: "linear-gradient(to bottom, transparent 0, black 14%)" }}>
        <p aria-live="polite" className="w-full text-center font-normal text-fg" style={{ fontSize: "max(16px, 1.96cqw)", lineHeight: 1.3, letterSpacing: "-0.015em" }}>
          <Words text={text} streaming={streaming} />
        </p>
      </div>

      <p role="status" className="absolute left-1/2 z-10 -translate-x-1/2 -translate-y-1/2 whitespace-nowrap text-fg" style={{ top: "85.7cqh", fontSize: "max(12px, 1.22cqw)" }}>
        {status}
      </p>
      {error && (
        <p role="alert" className="absolute left-1/2 z-10 max-w-md -translate-x-1/2 text-center text-sm text-warn" style={{ top: "79cqh" }}>
          {error}
        </p>
      )}

      <div className="voice-pill absolute z-10 flex items-center justify-between" style={{ left: "50%", top: "88.6cqh", width: "max(224px, 19.65cqw)", height: "max(56px, 6.35cqw)", marginLeft: "calc(max(224px, 19.65cqw) / -2)", borderRadius: "1.2cqw", padding: "0.43cqw" }}>
        <button type="button" onClick={onClose} aria-label="End voice mode" className="pressable inline-flex h-full items-center justify-center rounded-[0.8cqw] text-fg hover:bg-fg/[0.08]" style={{ width: "7.4cqw", minWidth: 62 }}>
          <X aria-hidden size={22} strokeWidth={1.5} />
        </button>
        <button
          ref={mic}
          type="button"
          onClick={onMic}
          disabled={micDisabled}
          aria-pressed={micOn}
          aria-label={micLabel}
          className={cx("pressable inline-flex h-full items-center justify-center rounded-[0.6cqw] bg-canvas/70 text-fg hover:bg-canvas disabled:opacity-50", micOn && "ring-1 ring-line-control")}
          style={{ width: "5.2cqw", minWidth: 50 }}
        >
          {micOn && state !== "listening" ? <Square aria-hidden size={18} fill="currentColor" /> : <Mic aria-hidden size={22} strokeWidth={1.5} />}
        </button>
        <VoiceSettings {...settings} compact />
      </div>
    </div>
  );
}

/** Marker so the component can be asserted without a text label. */
export const VOICE_MODE_TEST_ID = "voice-mode";
