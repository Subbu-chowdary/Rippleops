import { Link } from "react-router-dom";
import { FadeContent } from "../bits/FadeContent";
import { MarketingShell } from "../components/MarketingShell";

export function ProductLanding() {
  return (
    <MarketingShell>
      <main className="mx-auto max-w-6xl px-5 pb-24 pt-16 md:px-8 md:pt-24">
        <FadeContent>
          <p className="caption uppercase tracking-[0.2em] text-blue-soft/90">Product</p>
          <h1 className="font-display mt-4 max-w-3xl text-[clamp(2.2rem,5vw,3.6rem)] font-semibold leading-tight">
            One voice agent. A plant graph underneath.
          </h1>
          <p className="mt-5 max-w-xl text-[16px] leading-relaxed text-white/60">
            RippleOps is a universal enterprise knowledge &amp; decision agent specialized here for
            maintenance floors: multilingual ask, grounded citations, confirm-before-write.
          </p>
        </FadeContent>

        <div className="mt-14 grid gap-4 md:grid-cols-3">
          {[
            {
              t: "Propose → confirm",
              b: "Work orders never write without an explicit yes — voice or UI.",
            },
            {
              t: "Hybrid retrieval",
              b: "768-d embeddings + keyword + graph expansion in Relate.",
            },
            {
              t: "Free mic path",
              b: "Browser Web Speech for te/hi/en when Gemini Live isn’t configured.",
            },
          ].map((c) => (
            <div key={c.t} className="curve-xl material-elevated px-5 py-6">
              <h2 className="font-display text-lg font-semibold">{c.t}</h2>
              <p className="mt-2 text-[14px] text-white/55">{c.b}</p>
            </div>
          ))}
        </div>

        <div className="mt-12 flex flex-wrap gap-3">
          <Link to="/register" className="pressable curve-md bg-blue px-6 py-3 text-[15px] font-semibold text-white">
            Create account
          </Link>
          <Link to="/voice-story" className="pressable curve-md material px-6 py-3 text-[15px] font-semibold">
            See voice story →
          </Link>
        </div>
      </main>
    </MarketingShell>
  );
}
