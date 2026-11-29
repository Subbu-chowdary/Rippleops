import { Link } from "react-router-dom";
import { useEffect, useState } from "react";
import { motion } from "motion/react";
import { getLiveStatus, getSchema, type Schema } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

const FLOW = [
  {
    step: "01",
    title: "Connect sources",
    body: "Add apps or a custom MCP server so answers cite your real knowledge.",
    to: "/app/knowledge/connectors",
    cta: "Open Connectors",
  },
  {
    step: "02",
    title: "Ask the assistant",
    body: "Speak or type. See citations and graph paths from your org data.",
    to: "/app/ask",
    cta: "Open Ask",
  },
  {
    step: "03",
    title: "Confirm writes",
    body: "Propose an action, read it back, confirm once — never silent.",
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

  const empty = (schema?.chunk_count ?? 0) === 0;

  return (
    <div>
      <PageHeader
        crumbs={[{ label: "Console" }, { label: "Overview" }]}
        title={empty ? "Set up your workspace" : "What should we do next?"}
        description={
          empty
            ? "Your graph is empty. Connect a source or upload docs, then ask grounded questions."
            : "Ground knowledge, ask the agent, confirm an action."
        }
        actions={
          <Link
            to={empty ? "/app/knowledge/connectors" : "/app/ask"}
            className="pressable rounded-xl bg-blue px-5 py-2.5 text-sm font-semibold text-on-accent shadow-[0_10px_28px_rgba(23,54,239,0.4)]"
          >
            {empty ? "Connect data" : "Ask assistant"}
          </Link>
        }
      />

      <section className="mb-6 grid gap-3 sm:grid-cols-3">
        <Stat label="Graph" value={schema?.backend ?? "…"} hint={`${schema?.chunk_count ?? "—"} chunks`} />
        <Stat label="Voice mode" value={String(live?.mode ?? "…")} hint={live?.live_ready ? "Live ready" : "text_turn / free mic"} />
        <Stat label="Safety" value="Confirm-first" hint="0 writes without yes" />
      </section>

      <section className="mb-8">
        <p className="text-xs text-subtle mb-3 uppercase tracking-[0.18em]">{empty ? "First-run checklist" : "Guided flow"}</p>
        <div className="grid gap-3 lg:grid-cols-3">
          {FLOW.map((item, i) => (
            <motion.div
              key={item.step}
              initial={{ opacity: 0, y: 12 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ delay: 0.05 * i, duration: 0.4, ease: [0.32, 0.72, 0, 1] }}
              className="rounded-xl border border-line bg-surface flex flex-col p-5"
            >
              <span className="font-mono text-xs text-blue-soft">{item.step}</span>
              <h2 className="font-display mt-2 text-lg font-semibold text-fg">{item.title}</h2>
              <p className="mt-2 flex-1 text-sm leading-relaxed text-subtle">{item.body}</p>
              <Link
                to={item.to}
                className="pressable rounded-md mt-5 inline-flex w-fit bg-fg/[0.08] px-3 py-2 text-sm font-semibold text-fg hover:bg-fg/[0.12]"
              >
                {item.cta} →
              </Link>
            </motion.div>
          ))}
        </div>
      </section>

      {empty && (
        <section className="rounded-xl border border-line bg-surface p-5 md:p-6">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <h2 className="font-display text-lg font-semibold text-fg">No sources yet</h2>
              <p className="mt-1 max-w-xl text-sm text-subtle">
                Connect Google Drive, Notion, GitHub, Filesystem, or a custom MCP server — then Sync into your graph.
              </p>
            </div>
            <Link
              to="/app/knowledge/connectors"
              className="pressable rounded-xl bg-blue px-4 py-2.5 text-sm font-semibold text-on-accent"
            >
              Open Connectors
            </Link>
          </div>
          <ol className="mt-4 grid gap-2 text-sm text-muted md:grid-cols-3">
            <li className="rounded-xl border border-line bg-sunken px-3 py-2">1. Add a connector from the catalog</li>
            <li className="rounded-xl border border-line bg-sunken px-3 py-2">2. Finish setup → Test → Sync now</li>
            <li className="rounded-xl border border-line bg-sunken px-3 py-2">3. Ask a real question in Ask</li>
          </ol>
        </section>
      )}
    </div>
  );
}

function Stat({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="rounded-xl border border-line bg-surface px-4 py-3.5">
      <p className="text-xs text-subtle uppercase tracking-wider">{label}</p>
      <p className="mt-1 font-display text-lg font-semibold text-fg">{value}</p>
      <p className="mt-0.5 text-xs text-subtle">{hint}</p>
    </div>
  );
}
