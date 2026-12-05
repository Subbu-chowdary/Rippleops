import { ClipboardCheck, MessageSquare, Package, type LucideIcon } from "lucide-react";
import { SAMPLE_PROMPTS, localeLabel, type SampleKind } from "../../lib/askModel";
import type { FreeVoiceLang } from "../../freeVoice";
import { cx } from "../ui";

const ICONS: Record<SampleKind, LucideIcon> = { ask: MessageSquare, stock: Package, action: ClipboardCheck };

/**
 * The mark: three concentric rings read as a ripple. Static on purpose: this screen is the quiet one, and motion is kept
 * for the moments that carry meaning (listening, thinking, speaking).
 */
function RippleMark({ className }: { className?: string }) {
  return (
    <svg aria-hidden viewBox="0 0 64 64" className={cx("h-14 w-14 text-blue", className)} fill="none" stroke="currentColor">
      <circle cx="32" cy="32" r="29" strokeWidth="1.5" opacity="0.18" />
      <circle cx="32" cy="32" r="20" strokeWidth="1.5" opacity="0.38" />
      <circle cx="32" cy="32" r="11" strokeWidth="1.5" opacity="0.7" />
      <circle cx="32" cy="32" r="4" fill="currentColor" stroke="none" />
    </svg>
  );
}

type Props = {
  busy: boolean;
  onPick: (text: string, lang: FreeVoiceLang) => void;
};

/** First screen of Ask: one question, one place to start, a few examples. Nothing else competes for attention. */
const TAGS: Record<FreeVoiceLang, string> = { "en-IN": "EN", "en-US": "EN", "te-IN": "TE", "hi-IN": "HI" };

export function EmptyHero({ busy, onPick }: Props) {
  // mt-auto / mb-auto on the first and last child centre the block when there is room and let it scroll from the top when
  // there is not (justify-center would push the headline off the top of a short phone screen).
  return (
    <section aria-label="Sample questions" className="flex min-h-[min(60dvh,30rem)] flex-col items-center gap-6 py-6 text-center">
      <RippleMark className="mt-auto" />
      <div className="space-y-2">
        <h2 className="text-2xl font-semibold tracking-tight text-fg">What can I help you find?</h2>
        <p className="mx-auto max-w-[46ch] text-sm text-muted">Ask in the language you speak. Every answer names its source, and nothing is written until you confirm.</p>
      </div>
      <ul className="mb-auto w-full max-w-[34rem] space-y-2">
        {SAMPLE_PROMPTS.map((p) => {
          const Icon = ICONS[p.kind];
          return (
            <li key={p.text}>
              <button
                type="button"
                disabled={busy}
                onClick={() => onPick(p.text, p.lang)}
                title={p.hint}
                className="pressable touch flex w-full items-center gap-3 rounded-md border border-line bg-surface px-3 py-2 text-left text-sm text-fg hover:border-fg/30 hover:bg-sunken disabled:opacity-50"
              >
                <Icon aria-hidden size={16} className="shrink-0 text-subtle" />
                <span className="min-w-0 flex-1">{p.text}</span>
                <span className="shrink-0 rounded bg-fg/[0.06] px-1.5 text-xs font-medium text-subtle">
                  <span className="sr-only">{p.hint} · {localeLabel(p.lang)}. </span>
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
