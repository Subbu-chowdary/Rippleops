import { Link } from "react-router-dom";
import { AnimatePresence, motion } from "motion/react";
import LightRays from "../bits/LightRays";
import { SplitText } from "../bits/SplitText";
import { FadeContent } from "../bits/FadeContent";
import { EggHintFooter, EggSpectacle, EggToast, useLandingEggs } from "./landingEggs";

/** Hero: free React Bits Light Rays — https://reactbits.dev/tools/background-studio?bg=light-rays&raysColor=1736ef */
export function Landing() {
  const { reveal, toastReady, dismiss, onLogoClick, onHeroTripleClick, rayBoost, fx } =
    useLandingEggs();

  return (
    <div data-theme="dark" className="bg-canvas text-white">
      {/* HTML-comment style hide for source hunters */}
      {/* egg:↑↑↓↓←→←→BA · mark×7 · type haan · type relate */}
      <section className="relative isolate min-h-[100svh] overflow-hidden">
        <div className="absolute inset-0 bg-[#070b12]" />
        <div className="absolute inset-0">
          <LightRays
            raysOrigin="top-center"
            raysColor={rayBoost ? "#4d6ef0" : "#1736EF"}
            raysSpeed={rayBoost ? 1.55 : 1}
            lightSpread={rayBoost ? 0.85 : 0.55}
            rayLength={rayBoost ? 3.4 : 2.8}
            rayDensity={rayBoost ? 1.45 : 1.1}
            glow={rayBoost ? 1 : 0.75}
            haze={0.3}
            atmosphere={0.85}
            intensity={rayBoost ? 1.25 : 1.05}
            followMouse
            mouseInfluence={0.14}
            cursorShadow
            clickPulse
            intro
            className="h-full w-full"
          />
        </div>
        <EggSpectacle fx={fx} />
        <div className="pointer-events-none absolute inset-0 bg-gradient-to-b from-transparent via-[#070b12]/20 to-[#070b12]" />

        <nav className="relative z-20 mx-auto flex max-w-6xl items-center justify-between px-5 pt-6 md:px-8">
          <button
            type="button"
            onClick={onLogoClick}
            className="font-display text-lg font-semibold tracking-tight text-white"
            aria-label="RippleOps"
          >
            RippleOps
          </button>
          <div className="flex items-center gap-2">
            <Link to="/login" className="pressable rounded-md border border-line bg-surface px-4 py-2 text-sm font-semibold text-white">
              Sign in
            </Link>
            <Link
              to="/register"
              className="pressable rounded-md bg-blue px-4 py-2 text-sm font-semibold text-white"
            >
              Register
            </Link>
          </div>
        </nav>

        <div
          className="relative z-10 mx-auto flex min-h-[calc(100svh-72px)] max-w-6xl flex-col justify-end px-5 pb-16 pt-20 md:justify-center md:px-8 md:pb-28"
          onClick={(e) => {
            if (e.detail === 3) onHeroTripleClick();
          }}
        >
          <motion.p
            initial={{ opacity: 0, filter: "blur(8px)" }}
            animate={{ opacity: 1, filter: "blur(0px)" }}
            transition={{ duration: 0.8, ease: [0.32, 0.72, 0, 1] }}
            className="font-display title-display text-[clamp(3.2rem,9vw,6.5rem)] text-white"
          >
            RippleOps
          </motion.p>

          <SplitText
            text="Voice that acts on your plant graph."
            className="font-display title-large mt-5 max-w-3xl text-[clamp(1.35rem,3.2vw,2.35rem)] text-white/92"
            delay={0.2}
            as="h1"
          />

          <motion.p
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ delay: 0.55, duration: 0.6, ease: [0.32, 0.72, 0, 1] }}
            className="mt-5 max-w-md text-base leading-relaxed text-white/65 md:text-lg"
          >
            Ask in your language. Ground answers in English SOPs. Confirm before every write.
          </motion.p>

          <motion.div
            initial={{ opacity: 0, y: 14 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ delay: 0.72, duration: 0.55, ease: [0.32, 0.72, 0, 1] }}
            className="mt-9 flex flex-wrap gap-3"
          >
            <Link
              to="/register"
              className="pressable rounded-xl bg-blue px-6 py-3.5 text-base font-semibold text-white shadow-[0_12px_40px_rgba(23,54,239,0.45)]"
            >
              Get started
            </Link>
            <Link to="/login" className="pressable rounded-xl border border-line bg-surface px-6 py-3.5 text-base font-semibold text-white/90">
              I have an account
            </Link>
          </motion.div>
        </div>
      </section>

      <section className="border-t border-white/[0.06] bg-[#0a0f16] px-5 py-24 md:px-8 md:py-32">
        <div className="mx-auto max-w-6xl">
          <FadeContent>
            <p className="text-xs text-subtle uppercase tracking-[0.22em] text-blue-soft/90">How operators move</p>
            <h2 className="font-display title-large mt-4 max-w-2xl text-3xl text-white md:text-5xl">
              Overview → Ask → Confirm.
            </h2>
            <p className="mt-5 max-w-lg text-base leading-relaxed text-white/60 md:text-lg">
              Ground knowledge once. Ask on the floor. Write only after a spoken yes.
            </p>
          </FadeContent>

          <FadeContent delay={0.08} className="mt-10 grid gap-3 md:grid-cols-3">
            {[
              { title: "1 · Ground", body: "Ingest docs into the Relate graph" },
              { title: "2 · Ask", body: "Voice or text with citations and barge-in" },
              { title: "3 · Confirm", body: "Stock check and safe work orders" },
            ].map((card) => (
              <div key={card.title} className="rounded-xl border border-line bg-surface block px-5 py-6">
                <h3 className="font-display text-lg font-semibold text-white">{card.title}</h3>
                <p className="mt-1.5 text-sm leading-snug text-white/55">{card.body}</p>
              </div>
            ))}
          </FadeContent>
        </div>
      </section>

      <footer className="border-t border-white/[0.06] px-5 py-8 text-center text-xs text-white/35">
        Light Rays by{" "}
        <a
          className="text-white/55 underline-offset-2 hover:text-white/80 hover:underline"
          href="https://reactbits.dev/backgrounds/light-rays"
          target="_blank"
          rel="noreferrer"
        >
          React Bits
        </a>
        {" · "}
        free · raysColor #1736EF
        <EggHintFooter />
      </footer>

      <AnimatePresence>
        {reveal && toastReady && <EggToast key={reveal.id} reveal={reveal} onDismiss={dismiss} />}
      </AnimatePresence>
    </div>
  );
}
