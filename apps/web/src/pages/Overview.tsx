import { Link } from "react-router-dom";
import { useEffect, useState } from "react";
import { motion } from "motion/react";
import { getLiveStatus, getSchema, type Schema } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

const FLOW = [
  {
    step: "01",
    title: "Ground the graph",
    body: "Stage docs and run ingest so answers cite real SOPs and tickets.",
    to: "/app/knowledge/workflows",
    cta: "Run workflows",
  },
  {
    step: "02",
    title: "Ask on the floor",
    body: "Speak or type in Telugu-English. Interrupt for stock. See citations live.",
    to: "/app/ask",
    cta: "Open Ask",
  },
  {
    step: "03",
    title: "Confirm the write",
    body: "Propose a work order, read it back, confirm once — never silent.",
    to: "/app/actions",
    cta: "Open Actions",
  },
];

export function Overview() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [live, setLive] = useState<Record<string, unknown> | null>(null);

  useEffect(() => {
    getSchema().then(setSchema).catch(() => null);
    getLiveStatus().then(setLive).catch(() => null);
  }, []);

  return (
    <div>
      <PageHeader
        crumbs={[{ label: "Console" }, { label: "Overview" }]}
        title="What should we do next?"
        description="A short path to first value: ground knowledge, ask the agent, confirm an action."
        actions={
          <Link
            to="/app/ask"
            className="pressable curve-md bg-blue px-5 py-2.5 text-[14px] font-semibold text-white shadow-[0_10px_28px_rgba(23,54,239,0.4)]"
          >
            Try plant demo
          </Link>
        }
      />

      <section className="mb-6 grid gap-3 sm:grid-cols-3">
        <Stat label="Graph" value={schema?.backend ?? "…"} hint={`${schema?.chunk_count ?? "—"} chunks`} />
        <Stat label="Voice mode" value={String(live?.mode ?? "…")} hint={live?.live_ready ? "Live ready" : "text_turn / free mic"} />
        <Stat label="Safety" value="Confirm-first" hint="0 writes without yes" />
      </section>

      <section className="mb-8">
        <p className="caption mb-3 uppercase tracking-[0.18em]">Guided flow</p>
        <div className="grid gap-3 lg:grid-cols-3">
          {FLOW.map((item, i) => (
            <motion.div
              key={item.step}
              initial={{ opacity: 0, y: 12 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ delay: 0.05 * i, duration: 0.4, ease: [0.32, 0.72, 0, 1] }}
              className="curve-xl material-elevated flex flex-col p-5"
            >
              <span className="font-mono text-[12px] text-blue-soft">{item.step}</span>
              <h2 className="font-display mt-2 text-[18px] font-semibold text-white">{item.title}</h2>
              <p className="mt-2 flex-1 text-[13px] leading-relaxed text-white/55">{item.body}</p>
              <Link
                to={item.to}
                className="pressable curve-sm mt-5 inline-flex w-fit bg-white/[0.08] px-3 py-2 text-[13px] font-semibold text-white hover:bg-white/[0.12]"
              >
                {item.cta} →
              </Link>
            </motion.div>
          ))}
        </div>
      </section>

      <section className="curve-xl material p-5 md:p-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="font-display text-[18px] font-semibold text-white">Plant demo script</h2>
            <p className="mt-1 max-w-xl text-[13px] text-white/55">
              Pressure drop → interrupt for seal stock → propose WO → confirm. Same path as UC-01.
            </p>
          </div>
          <Link to="/app/ask?demo=1" className="pressable curve-md bg-blue px-4 py-2.5 text-[13px] font-semibold text-white">
            Run in Ask
          </Link>
        </div>
        <ol className="mt-4 grid gap-2 text-[13px] text-white/70 md:grid-cols-2">
          <li className="curve-md hairline bg-black/20 px-3 py-2">1. “Line 3 compressor lo pressure drop…”</li>
          <li className="curve-md hairline bg-black/20 px-3 py-2">2. “Wait — seal stock unda?”</li>
          <li className="curve-md hairline bg-black/20 px-3 py-2">3. “Work order create cheyyi, Ravi ki…”</li>
          <li className="curve-md hairline bg-black/20 px-3 py-2">4. “Haan” → WO + ActionEvent</li>
        </ol>
      </section>
    </div>
  );
}

function Stat({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="curve-lg material px-4 py-3.5">
      <p className="caption uppercase tracking-wider">{label}</p>
      <p className="mt-1 font-display text-[18px] font-semibold text-white">{value}</p>
      <p className="mt-0.5 text-[12px] text-white/40">{hint}</p>
    </div>
  );
}
