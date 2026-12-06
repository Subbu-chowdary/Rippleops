import { BlurText } from "../../bits/BlurText";
import { lazy, Suspense, type ReactNode } from "react";
import { useReducedMotion } from "motion/react";
import { ClipboardCheck, MessageSquare, Package, type LucideIcon } from "lucide-react";
import { SAMPLE_PROMPTS, localeLabel, type SampleKind } from "../../lib/askModel";
import type { FreeVoiceLang } from "../../freeVoice";
import { cx } from "../ui";

// The WebGL orb loads on its own, after the page; it is not part of first load.
const HeroOrb = lazy(() => import("../../bits/HeroOrb"));

const ICONS: Record<SampleKind, LucideIcon> = { ask: MessageSquare, stock: Package, action: ClipboardCheck };
const TAGS: Record<FreeVoiceLang, string> = { "en-IN": "EN", "en-US": "EN", "te-IN": "TE", "hi-IN": "HI" };

/**
 * The mark: three concentric rings read as a ripple. Static on purpose: this screen is the quiet one, and motion is kept
 * for the moments that carry meaning (listening, thinking, speaking).
 */
function RippleMark({ className }: { className?: string }) {
  return (
    <svg aria-hidden viewBox="0 0 64 64" className={cx("h-14 w-14 text-blue-soft", className)} fill="none" stroke="currentColor">
      <circle cx="32" cy="32" r="29" strokeWidth="1.5" opacity="0.18" />
      <circle cx="32" cy="32" r="20" strokeWidth="1.5" opacity="0.38" />
      <circle cx="32" cy="32" r="11" strokeWidth="1.5" opacity="0.7" />
      <circle cx="32" cy="32" r="4" fill="currentColor" stroke="none" />
    </svg>
  );
}

type Props = {
  /** The composer, placed under the headline: on an empty page the first thing to do is ask. */
  composer: ReactNode;
  busy: boolean;
  onPick: (text: string, lang: FreeVoiceLang) => void;
  greeting?: string;
  /** The assistant is live (listening, thinking or speaking): the orb brightens. */
  live?: boolean;
};

/**
 * First screen of Ask: the mark, one question, the composer, and a few examples underneath. Nothing else competes for
 * attention. mt-auto and mb-auto centre the block when there is room and let it scroll from the top when there is not.
 */
/** "Good afternoon, Demo": the time of day and the first name, quietly above the question. */
export function greetingFor(name: string | undefined, hour: number): string {
  const part = hour < 12 ? "Good morning" : hour < 17 ? "Good afternoon" : "Good evening";
  const first = (name ?? "").trim().split(/\s+/)[0];
  return first ? `${part}, ${first}` : part;
}

export function EmptyHero({ composer, busy, onPick, greeting, live = false }: Props) {
  const reduce = useReducedMotion();
  return (
    <section aria-label="Sample questions" className="flex min-h-[min(70dvh,36rem)] flex-col items-center gap-6 py-6 text-center">
      <div className="mt-auto">
        <Suspense fallback={<RippleMark />}>{reduce ? <RippleMark /> : <HeroOrb live={live} />}</Suspense>
      </div>
      <div className="space-y-2">
        {greeting && <p className="text-sm font-medium text-subtle">{greeting}</p>}
        <BlurText as="h2" text="What can I help you find?" className="text-2xl font-semibold tracking-tight text-fg" />
        <p className="mx-auto max-w-[46ch] text-sm text-muted">Ask in the language you speak. Every answer names its source, and nothing is written until you confirm.</p>
      </div>
      <div className="w-full max-w-[40rem] rounded-xl text-left shadow-[0_8px_30px_rgba(0,0,0,0.06)]">{composer}</div>
      <ul className="mb-auto flex max-w-[40rem] flex-wrap justify-center gap-2">
        {SAMPLE_PROMPTS.map((p) => {
          const Icon = ICONS[p.kind];
          return (
            <li key={p.text}>
              <button
                type="button"
                disabled={busy}
                onClick={() => onPick(p.text, p.lang)}
                title={`${p.text} (${p.hint}, ${localeLabel(p.lang)})`}
                className="pressable touch inline-flex max-w-[19rem] items-center gap-2 rounded-md border border-line bg-surface px-3 text-sm text-fg hover:border-fg/30 hover:bg-sunken disabled:opacity-50"
              >
                <Icon aria-hidden size={16} className="shrink-0 text-subtle" />
                <span className="truncate">{p.text}</span>
                <span className="shrink-0 rounded bg-fg/[0.06] px-1.5 text-xs font-medium text-subtle">
                  <span className="sr-only">
                    {p.hint}, {localeLabel(p.lang)}
                  </span>
                  <span aria-hidden>{TAGS[p.lang]}</span>
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
