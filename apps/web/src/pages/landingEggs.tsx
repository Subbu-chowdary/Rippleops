import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

export type EggId = "konami" | "logo" | "haan" | "relate" | "triple-click";

type EggReveal = {
  id: EggId;
  title: string;
  body: string;
};

export type EggFx =
  | "constellation"
  | "shockwave"
  | "confirm-pulse"
  | "ontology-orbit"
  | "graph-hop"
  | null;

const KONAMI = [
  "ArrowUp",
  "ArrowUp",
  "ArrowDown",
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "ArrowLeft",
  "ArrowRight",
  "b",
  "a",
];

const GRAPH_NODES = [
  { x: 18, y: 32, label: "Machine", delay: 0.05 },
  { x: 38, y: 18, label: "Fault", delay: 0.18 },
  { x: 58, y: 36, label: "Fix", delay: 0.32 },
  { x: 78, y: 22, label: "Part", delay: 0.44 },
  { x: 48, y: 52, label: "Chunk", delay: 0.56 },
  { x: 28, y: 58, label: "SOP", delay: 0.68 },
];

const GRAPH_EDGES: Array<[number, number]> = [
  [0, 1],
  [1, 2],
  [2, 3],
  [1, 4],
  [2, 4],
  [0, 5],
  [4, 5],
];

function isTypingTarget(el: EventTarget | null) {
  if (!(el instanceof HTMLElement)) return false;
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable;
}

function prefersReducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** Landing-only easter eggs — non-blocking, dismissible, brand-safe. */
export function useLandingEggs() {
  const [reveal, setReveal] = useState<EggReveal | null>(null);
  const [rayBoost, setRayBoost] = useState(false);
  const [fx, setFx] = useState<EggFx>(null);
  const [toastReady, setToastReady] = useState(false);
  const logoClicks = useRef(0);
  const logoTimer = useRef<number | null>(null);
  const konamiIdx = useRef(0);
  const typed = useRef("");
  const unlocked = useRef<Set<EggId>>(new Set());
  const toastDelay = useRef<number | null>(null);

  function clearToastDelay() {
    if (toastDelay.current) {
      window.clearTimeout(toastDelay.current);
      toastDelay.current = null;
    }
  }

  function unlock(
    egg: EggReveal,
    extras?: { rays?: boolean; effect?: Exclude<EggFx, null>; toastMs?: number },
  ) {
    if (unlocked.current.has(egg.id)) return;
    unlocked.current.add(egg.id);
    clearToastDelay();
    setReveal(egg);
    setToastReady(false);
    if (extras?.rays) setRayBoost(true);
    if (extras?.effect) setFx(extras.effect);

    const delay = prefersReducedMotion() ? 0 : (extras?.toastMs ?? 280);
    toastDelay.current = window.setTimeout(() => {
      setToastReady(true);
      toastDelay.current = null;
    }, delay);
  }

  function dismiss() {
    clearToastDelay();
    setReveal(null);
    setToastReady(false);
    setFx(null);
    setRayBoost(false);
  }

  function onLogoClick() {
    logoClicks.current += 1;
    if (logoTimer.current) window.clearTimeout(logoTimer.current);
    logoTimer.current = window.setTimeout(() => {
      logoClicks.current = 0;
    }, 1400);
    if (logoClicks.current >= 7) {
      logoClicks.current = 0;
      unlock(
        {
          id: "logo",
          title: "Ray overload",
          body: "Seven taps on the mark — Light Rays maxed. Plant floor energy.",
        },
        { rays: true, effect: "shockwave", toastMs: 420 },
      );
    }
  }

  function onHeroTripleClick() {
    unlock(
      {
        id: "triple-click",
        title: "Hidden hop",
        body: "Triple-click the hero void. Same energy as a graph hop: Machine → Fault → Fix.",
      },
      { effect: "graph-hop", toastMs: 520 },
    );
  }

  useEffect(() => {
    // Source-hunter / DevTools whisper (classic hide pattern).
    // eslint-disable-next-line no-console
    console.log(
      "%cRippleOps%c · whisper: ↑↑↓↓←→←→BA · or type haan · or tap the mark ×7",
      "color:#1736EF;font-weight:700",
      "color:#8b97a8",
    );

    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        dismiss();
        return;
      }
      if (isTypingTarget(e.target)) return;

      const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
      const expect = KONAMI[konamiIdx.current];
      const expectNorm = expect.length === 1 ? expect.toLowerCase() : expect;
      if (key === expectNorm) {
        konamiIdx.current += 1;
        if (konamiIdx.current === KONAMI.length) {
          konamiIdx.current = 0;
          unlock(
            {
              id: "konami",
              title: "Graph constellation",
              body: "Konami cleared. Knowledge paths light up — Relate remembers.",
            },
            { effect: "constellation", toastMs: 900 },
          );
        }
      } else {
        konamiIdx.current = key === KONAMI[0] ? 1 : 0;
      }

      if (/^[a-z]$/i.test(e.key)) {
        typed.current = (typed.current + e.key.toLowerCase()).slice(-12);
        if (typed.current.endsWith("haan")) {
          typed.current = "";
          unlock(
            {
              id: "haan",
              title: "Confirm overheard",
              body: "“Haan” is how writes happen here — propose first, confirm after.",
            },
            { effect: "confirm-pulse", toastMs: 360 },
          );
        }
        if (typed.current.endsWith("relate")) {
          typed.current = "";
          unlock(
            {
              id: "relate",
              title: "Store owner",
              body: "Go owns Relate. Python embeds. Vectors live in the graph — ADR-001 vibes.",
            },
            { effect: "ontology-orbit", toastMs: 480 },
          );
        }
      }
    };

    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      if (logoTimer.current) window.clearTimeout(logoTimer.current);
      clearToastDelay();
    };
  }, []);

  return {
    reveal,
    toastReady,
    dismiss,
    onLogoClick,
    onHeroTripleClick,
    rayBoost,
    fx,
  };
}

export function EggToast({
  reveal,
  onDismiss,
}: {
  reveal: EggReveal;
  onDismiss: () => void;
}) {
  const reduce = useReducedMotion();

  return (
    <motion.div
      role="dialog"
      aria-live="polite"
      aria-label={reveal.title}
      className="egg-toast"
      tabIndex={-1}
      initial={reduce ? { opacity: 1, y: 0 } : { opacity: 0, y: 28, filter: "blur(10px)" }}
      animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
      exit={reduce ? { opacity: 0 } : { opacity: 0, y: 16, filter: "blur(6px)" }}
      transition={
        reduce
          ? { duration: 0.12 }
          : { type: "spring", stiffness: 380, damping: 28, mass: 0.85 }
      }
    >
      <div className="egg-toast-glow" aria-hidden />
      <p className="egg-toast-kicker">Easter egg</p>
      <p className="egg-toast-title">{reveal.title}</p>
      <p className="egg-toast-body">{reveal.body}</p>
      <button type="button" className="egg-toast-close" onClick={onDismiss} autoFocus>
        Got it
      </button>
    </motion.div>
  );
}

/** Full-bleed animated knowledge graph for Konami. */
export function Constellation({ reduced }: { reduced?: boolean }) {
  const reduce = useReducedMotion() ?? reduced ?? false;

  return (
    <div className={`egg-constellation${reduce ? " egg-constellation--static" : ""}`} aria-hidden>
      <div className="egg-constellation-vignette" />
      <motion.div
        className="egg-constellation-stage"
        animate={
          reduce
            ? { x: 0, y: 0, scale: 1 }
            : {
                x: [0, 10, -8, 4, 0],
                y: [0, -6, 8, -4, 0],
                scale: [1, 1.02, 0.99, 1.015, 1],
              }
        }
        transition={
          reduce
            ? { duration: 0 }
            : { duration: 18, repeat: Infinity, ease: "easeInOut" }
        }
      >
        <svg viewBox="0 0 100 70" className="egg-constellation-svg" preserveAspectRatio="xMidYMid meet">
          <defs>
            <radialGradient id="egg-node-glow" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor="#4d6ef0" stopOpacity="0.9" />
              <stop offset="100%" stopColor="#1736EF" stopOpacity="0.15" />
            </radialGradient>
          </defs>

          {GRAPH_EDGES.map(([a, b], i) => {
            const from = GRAPH_NODES[a];
            const to = GRAPH_NODES[b];
            const d = `M${from.x} ${from.y} L${to.x} ${to.y}`;
            return (
              <motion.path
                key={`${a}-${b}`}
                d={d}
                className="egg-edge"
                initial={reduce ? { pathLength: 1, opacity: 0.7 } : { pathLength: 0, opacity: 0 }}
                animate={{ pathLength: 1, opacity: 0.75 }}
                transition={
                  reduce
                    ? { duration: 0 }
                    : { delay: 0.12 + i * 0.1, duration: 0.85, ease: [0.22, 1, 0.36, 1] }
                }
              />
            );
          })}

          {GRAPH_NODES.map((n) => (
            <motion.g
              key={n.label}
              transform={`translate(${n.x} ${n.y})`}
              initial={reduce ? { opacity: 1, scale: 1 } : { opacity: 0, scale: 0.2 }}
              animate={{ opacity: 1, scale: 1 }}
              transition={
                reduce
                  ? { duration: 0 }
                  : { delay: 0.35 + n.delay, type: "spring", stiffness: 260, damping: 18 }
              }
            >
              <circle r="4.2" fill="url(#egg-node-glow)" opacity={0.45} />
              <circle r="1.9" className="egg-node" />
              <text y="6.2" textAnchor="middle" className="egg-node-label">
                {n.label}
              </text>
            </motion.g>
          ))}
        </svg>
      </motion.div>
    </div>
  );
}

/** Logo ×7 — brand-blue shockwave from the mark. */
export function Shockwave({ reduced }: { reduced?: boolean }) {
  const reduce = useReducedMotion() ?? reduced ?? false;
  if (reduce) {
    return <div className="egg-shockwave egg-shockwave--static" aria-hidden />;
  }
  return (
    <div className="egg-shockwave" aria-hidden>
      {[0, 1, 2].map((i) => (
        <span key={i} className="egg-shockwave-ring" style={{ animationDelay: `${i * 0.14}s` }} />
      ))}
      <span className="egg-shockwave-flash" />
    </div>
  );
}

/** Type `haan` — confirm pulse ring. */
export function ConfirmPulse({ reduced }: { reduced?: boolean }) {
  const reduce = useReducedMotion() ?? reduced ?? false;
  return (
    <div className={`egg-confirm-pulse${reduce ? " egg-fx--static" : ""}`} aria-hidden>
      <span className="egg-confirm-core" />
      {!reduce && (
        <>
          <span className="egg-confirm-ring" />
          <span className="egg-confirm-ring egg-confirm-ring--late" />
        </>
      )}
      <p className="egg-confirm-label">haan</p>
    </div>
  );
}

/** Type `relate` — ontology glyphs orbit. */
export function OntologyOrbit({ reduced }: { reduced?: boolean }) {
  const reduce = useReducedMotion() ?? reduced ?? false;
  const glyphs = ["Machine", "Fault", "Fix", "Part", "Chunk"];
  return (
    <div className={`egg-orbit${reduce ? " egg-fx--static" : ""}`} aria-hidden>
      <div className="egg-orbit-core">Relate</div>
      {glyphs.map((g, i) => (
        <span
          key={g}
          className="egg-orbit-glyph"
          style={
            {
              ["--orbit-delay" as string]: `${i * 0.12}s`,
              ["--orbit-angle" as string]: `${i * 72}deg`,
              ...(reduce
                ? {
                    transform: `translate(-50%, -50%) rotate(${i * 72}deg) translateY(-68px) rotate(${-i * 72}deg)`,
                  }
                : {}),
            } as CSSProperties
          }
        >
          {g}
        </span>
      ))}
    </div>
  );
}

/** Triple-click — hop path Machine → Fault → Fix across the hero. */
export function GraphHop({ reduced }: { reduced?: boolean }) {
  const reduce = useReducedMotion() ?? reduced ?? false;
  const hops = [
    { label: "Machine", x: "18%", y: "42%" },
    { label: "Fault", x: "48%", y: "28%" },
    { label: "Fix", x: "78%", y: "46%" },
  ];

  return (
    <div className={`egg-hop${reduce ? " egg-fx--static" : ""}`} aria-hidden>
      <svg className="egg-hop-svg" viewBox="0 0 100 60" preserveAspectRatio="none">
        <motion.path
          d="M18 42 C 30 20, 40 18, 48 28 C 58 40, 68 52, 78 46"
          className="egg-hop-path"
          fill="none"
          initial={reduce ? { pathLength: 1, opacity: 0.7 } : { pathLength: 0, opacity: 0 }}
          animate={{ pathLength: 1, opacity: 0.85 }}
          transition={reduce ? { duration: 0 } : { duration: 1.1, ease: [0.22, 1, 0.36, 1] }}
        />
      </svg>
      {hops.map((h, i) => (
        <motion.span
          key={h.label}
          className="egg-hop-node"
          style={{ left: h.x, top: h.y }}
          initial={reduce ? { opacity: 1, scale: 1 } : { opacity: 0, scale: 0.4 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={
            reduce
              ? { duration: 0 }
              : { delay: 0.25 + i * 0.28, type: "spring", stiffness: 300, damping: 20 }
          }
        >
          {h.label}
        </motion.span>
      ))}
    </div>
  );
}

/** Renders the active spectacle overlay for the current egg. */
export function EggSpectacle({ fx }: { fx: EggFx }) {
  const reduce = useReducedMotion();
  return (
    <AnimatePresence>
      {fx === "constellation" && (
        <motion.div
          key="constellation"
          className="egg-spectacle"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0.1 : 0.35 }}
        >
          <Constellation reduced={!!reduce} />
        </motion.div>
      )}
      {fx === "shockwave" && (
        <motion.div
          key="shockwave"
          className="egg-spectacle"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0.1 : 0.25 }}
        >
          <Shockwave reduced={!!reduce} />
        </motion.div>
      )}
      {fx === "confirm-pulse" && (
        <motion.div
          key="confirm-pulse"
          className="egg-spectacle egg-spectacle--center"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0.1 : 0.25 }}
        >
          <ConfirmPulse reduced={!!reduce} />
        </motion.div>
      )}
      {fx === "ontology-orbit" && (
        <motion.div
          key="ontology-orbit"
          className="egg-spectacle egg-spectacle--center"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0.1 : 0.3 }}
        >
          <OntologyOrbit reduced={!!reduce} />
        </motion.div>
      )}
      {fx === "graph-hop" && (
        <motion.div
          key="graph-hop"
          className="egg-spectacle"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0.1 : 0.3 }}
        >
          <GraphHop reduced={!!reduce} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

export function EggHintFooter({ children }: { children?: ReactNode }) {
  return (
    <p className="egg-footer-hint" title="Some pages hide more than they show.">
      {children ?? "Curiosity is a feature."}
    </p>
  );
}
