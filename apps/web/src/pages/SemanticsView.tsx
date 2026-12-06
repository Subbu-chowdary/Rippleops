import { Plus, Trash2 } from "lucide-react";
import { useEffect, useId, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { getSchema, getSemantics, getStoreStats, saveSemantics, type CustomEntityType, type Schema, type SemanticsConfig, type SemanticsInfo, type StoreStats } from "../lib/api";
import { useAuth } from "../lib/auth";
import { PageHeader } from "../components/PageHeader";
import { KIND_COLOR, ONTOLOGY, type NodeKind } from "../lib/graphModel";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, EmptyState, SkeletonText, StatusChip, cx } from "../components/ui";

type Tab = "types" | "rules" | "how";
const TABS: { id: Tab; label: string }[] = [
  { id: "types", label: "Types" },
  { id: "rules", label: "Your rules" },
  { id: "how", label: "How the graph is built" },
];
const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

/** What is in the graph, the rules this organisation adds to how it is read, and how the whole thing is built. */
export function SemanticsView() {
  const [tab, setTab] = useState<Tab>("types");
  const tabsId = useId();
  return (
    <div>
      <PageHeader title="Semantics" description="The kinds of things in your graph, the rules that find them in your documents, and how it all fits together." />
      <div role="tablist" aria-label="Semantics" className="mb-5 flex gap-5 border-b border-line">
        {TABS.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            id={`${tabsId}-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls={`${tabsId}-panel`}
            onClick={() => setTab(t.id)}
            className={cx("-mb-px inline-flex min-h-11 items-center border-b-2 text-sm font-medium", tab === t.id ? "border-blue text-fg" : "border-transparent text-muted hover:text-fg")}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-${tab}`}>
        {tab === "types" && <Types />}
        {tab === "rules" && <Rules />}
        {tab === "how" && <How />}
      </div>
    </div>
  );
}

function Types() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [stats, setStats] = useState<StoreStats | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setError(String(e)));
    getStoreStats().then(setStats).catch(() => setStats(null));
  }, []);

  const counts = schema?.node_counts || {};
  const empty = (schema?.chunk_count ?? 0) === 0 && Object.keys(counts).length === 0;

  return (
    <div>
      {error && <ErrorNotice error={error} />}
      {empty && <EmptyState title="No entities yet" description="Upload documents or add a connector, then types will appear here." />}

      <section aria-label="Store" className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-4">
        {[
          ["Backend", schema?.backend ?? "…"],
          ["Nodes", stats?.nodes ?? "…"],
          ["Edges", stats?.edges ?? "…"],
          ["Chunks", schema?.chunk_count ?? "…"],
        ].map(([label, value]) => (
          <Card key={label} className="min-h-24">
            <p className="text-xs font-semibold uppercase tracking-wider text-subtle">{label}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums text-fg">{value}</p>
          </Card>
        ))}
      </section>

      <section aria-label="Entity types" className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {ONTOLOGY.map((row) => (
          <Card key={row.kind} className="flex flex-col gap-3">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <span aria-hidden className="h-3 w-3 rounded-full" style={{ background: KIND_COLOR[row.kind as NodeKind] }} />
                <h2 className="text-base font-semibold text-fg">{row.kind}</h2>
              </div>
              <StatusChip>{counts[row.kind] ?? 0}</StatusChip>
            </div>
            <p className="flex-1 text-sm text-muted">{row.blurb}</p>
            <div className="flex gap-2">
              <Link to="/app/knowledge/graph" className="pressable touch inline-flex items-center rounded-full bg-primary px-3 text-sm font-semibold text-on-primary">
                Open in Graph
              </Link>
              <Link to="/app/ask" className="pressable touch inline-flex items-center rounded-full border border-line px-3 text-sm font-semibold text-fg hover:bg-fg/[0.06]">
                Ask about this
              </Link>
            </div>
          </Card>
        ))}
      </section>
    </div>
  );
}

const csv = (a: string[]) => a.join(", ");
const parseCsv = (s: string) => s.split(/[,\s]+/).map((x) => x.trim()).filter(Boolean);

/** The organisation's own code prefixes and entity types. Saved rules apply to the next document ingested. */
function Rules() {
  const { can } = useAuth();
  const editable = can("sources_manage");
  const [info, setInfo] = useState<SemanticsInfo | null>(null);
  const [parts, setParts] = useState("");
  const [machines, setMachines] = useState("");
  const [rows, setRows] = useState<CustomEntityType[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  function load(c: SemanticsConfig) {
    setParts(csv(c.part_prefixes));
    setMachines(csv(c.machine_prefixes));
    setRows(c.entities);
  }
  useEffect(() => {
    getSemantics()
      .then((i) => {
        setInfo(i);
        load(i.config);
      })
      .catch((e) => setError(String(e.message ?? e)));
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setSaved(false);
    try {
      load(await saveSemantics({ part_prefixes: parseCsv(parts), machine_prefixes: parseCsv(machines), entities: rows }));
      setSaved(true);
    } catch (err) {
      setError(String((err as Error).message ?? err));
    } finally {
      setBusy(false);
    }
  }
  const setRow = (i: number, patch: Partial<CustomEntityType>) => setRows((r) => r.map((x, j) => (j === i ? { ...x, ...patch } : x)));

  if (!info && !error) return <SkeletonText lines={5} label="Loading your rules" />;
  return (
    <form onSubmit={submit} className="max-w-3xl space-y-8">
      <p className="text-sm text-muted">
        RippleOps finds parts, machines, tickets, bins, lines, faults and people in your documents on its own. Teach it how <em>your</em> plant writes things. A saved rule applies to the next document it reads; earlier documents are not re-read.
      </p>
      {!editable && <p role="status" className="rounded-lg border border-line bg-sunken px-3 py-2 text-sm text-muted">You can read these rules. Changing them needs permission to manage sources.</p>}

      <fieldset className="space-y-4" disabled={!editable}>
        <legend className="text-base font-semibold text-fg">Code prefixes</legend>
        <label className="block text-sm text-muted">
          Part code prefixes
          <input value={parts} onChange={(e) => setParts(e.target.value)} placeholder="IMP, GSK, FLT" className={INPUT} />
          <span className="mt-1 block text-xs text-subtle">With IMP here, IMP-77 is read as a part.</span>
        </label>
        <label className="block text-sm text-muted">
          Machine code prefixes
          <input value={machines} onChange={(e) => setMachines(e.target.value)} placeholder="KILN, MILL" className={INPUT} />
          <span className="mt-1 block text-xs text-subtle">With KILN here, KILN-2 is read as a machine.</span>
        </label>
      </fieldset>

      <fieldset className="space-y-3" disabled={!editable}>
        <legend className="text-base font-semibold text-fg">Your own kinds of thing</legend>
        <p className="text-sm text-muted">A supplier, a permit, a vendor invoice: give the kind a name and say what its ids look like.</p>
        {rows.length === 0 && <p className="rounded-lg border border-dashed border-line p-4 text-sm text-muted">None yet.</p>}
        <ul className="space-y-3">
          {rows.map((r, i) => (
            <li key={i} className="grid gap-3 rounded-xl border border-line bg-surface p-4 sm:grid-cols-[1fr_1.4fr_1fr_auto] sm:items-end">
              <label className="block text-sm text-muted">
                Name
                <input required value={r.kind} onChange={(e) => setRow(i, { kind: e.target.value })} placeholder="Supplier" className={INPUT} />
              </label>
              <label className="block text-sm text-muted">
                What its ids look like
                <input required value={r.pattern} onChange={(e) => setRow(i, { pattern: e.target.value })} placeholder="SUP-[0-9]{3,6}" className={cx(INPUT, "font-mono")} />
              </label>
              <label className="block text-sm text-muted">
                Id prefix
                <input required value={r.id_prefix} onChange={(e) => setRow(i, { id_prefix: e.target.value })} placeholder="supplier" className={cx(INPUT, "font-mono")} />
              </label>
              <Button type="button" variant="ghost" aria-label={`Remove ${r.kind || "this kind"}`} onClick={() => setRows((x) => x.filter((_, j) => j !== i))} className="justify-self-start text-danger">
                <Trash2 aria-hidden size={16} />
              </Button>
            </li>
          ))}
        </ul>
        {editable && rows.length < (info?.limits.entities ?? 20) && (
          <Button type="button" onClick={() => setRows((r) => [...r, { kind: "", pattern: "", id_prefix: "" }])}>
            <Plus aria-hidden size={16} /> Add a kind
          </Button>
        )}
        <details className="text-sm text-muted">
          <summary className="cursor-pointer text-fg">How to write an id pattern</summary>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            <li>Letters and digits stand for themselves: <code className="font-mono">SUP-</code> matches SUP-.</li>
            <li><code className="font-mono">[0-9]</code> is one digit, <code className="font-mono">[A-Z]</code> one capital; <code className="font-mono">{"{3,6}"}</code> means three to six of them.</li>
            <li><code className="font-mono">+</code> means one or more and <code className="font-mono">*</code> none or more; use at most two open-ended repeats.</li>
            <li>Groups, alternation (<code className="font-mono">|</code>) and long patterns are refused so reading documents stays fast.</li>
          </ul>
        </details>
      </fieldset>

      {error && <ErrorNotice error={error} />}
      {saved && (
        <p role="status" className="text-sm text-ok">
          Saved. The next document RippleOps reads will use these rules.
        </p>
      )}
      {editable && (
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Saving…" : "Save rules"}
        </Button>
      )}
    </form>
  );
}

const STEPS: { title: string; body: string }[] = [
  { title: "Bring in", body: "A connected source, a folder or a push hands over a record. Each connection decides how much it takes: only what you chose, everything permitted, or links first." },
  { title: "Read", body: "PDF, Word, Excel, HTML, CSV, JSON and text become plain text. A file it cannot read is skipped, not guessed at." },
  { title: "Find things", body: "Rules (below, plus yours) pick out parts, machines, tickets, bins, lines, faults and people. No language model is involved unless an administrator turns one on." },
  { title: "Join to what exists", body: "Each code is looked up in the graph, so a new ticket about SEAL-DV-22 joins the seal that is already there instead of creating a second one." },
  { title: "Link, carefully", body: "Two things are linked only where the text says how they relate. Things that merely appear together are not linked." },
  { title: "Keep the evidence", body: "Every passage stays tied to the document it came from, with a sentence-level meaning vector so search finds meaning as well as words." },
];

/** A reference: the pipeline in plain words, and the exact rules the reader of documents follows. */
function How() {
  const [info, setInfo] = useState<SemanticsInfo | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    getSemantics().then(setInfo).catch((e) => setError(String(e.message ?? e)));
  }, []);

  return (
    <div className="max-w-4xl space-y-8">
      <section aria-labelledby="how-steps">
        <h2 id="how-steps" className="mb-3 text-base font-semibold text-fg">From a document to the graph</h2>
        <ol className="grid gap-3 sm:grid-cols-2">
          {STEPS.map((s, i) => (
            <li key={s.title} className="rounded-xl border border-line bg-surface p-4">
              <p className="text-xs font-semibold uppercase tracking-wide text-subtle">Step {i + 1}</p>
              <h3 className="mt-0.5 text-sm font-semibold text-fg">{s.title}</h3>
              <p className="mt-1 text-sm text-muted">{s.body}</p>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="how-evidence">
        <h2 id="how-evidence" className="mb-2 text-base font-semibold text-fg">Reports and records</h2>
        <p className="max-w-[68ch] text-sm text-muted">
          A chat message is a <strong className="text-fg">report</strong>: it shows that someone said something. A ticket or a document is a <strong className="text-fg">record</strong>. Links read from a report are marked as reported, so “Ravi wrote that the seal is replaced” is never mistaken for a completed work order. Only a confirmed work order is that.
        </p>
      </section>

      {error && <ErrorNotice error={error} />}
      {!info && !error && <SkeletonText lines={5} label="Loading the rules" />}
      {info && (
        <>
          <section aria-labelledby="how-kinds">
            <h2 id="how-kinds" className="mb-2 text-base font-semibold text-fg">What it recognises</h2>
            <div className="overflow-x-auto rounded-xl border border-line bg-surface">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-line text-left text-xs uppercase tracking-wide text-subtle">
                    <th scope="col" className="px-4 py-2 font-semibold">Kind</th>
                    <th scope="col" className="px-4 py-2 font-semibold">How it is found</th>
                  </tr>
                </thead>
                <tbody>
                  {info.builtin.entity_kinds.map((k) => (
                    <tr key={k.kind} className="border-b border-line last:border-0">
                      <th scope="row" className="whitespace-nowrap px-4 py-2 text-left font-medium text-fg">{k.kind}</th>
                      <td className="px-4 py-2 text-muted">
                        {k.how}
                        {k.prefixes.length > 0 && <span className="mt-0.5 block font-mono text-xs text-subtle">{k.prefixes.join(" · ")}</span>}
                      </td>
                    </tr>
                  ))}
                  {info.config.entities.map((e) => (
                    <tr key={e.kind} className="border-b border-line last:border-0">
                      <th scope="row" className="whitespace-nowrap px-4 py-2 text-left font-medium text-fg">
                        {e.kind} <StatusChip tone="info">yours</StatusChip>
                      </th>
                      <td className="px-4 py-2 font-mono text-xs text-muted">{e.pattern}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          <section aria-labelledby="how-links">
            <h2 id="how-links" className="mb-2 text-base font-semibold text-fg">What it links, and when</h2>
            <div className="overflow-x-auto rounded-xl border border-line bg-surface">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-line text-left text-xs uppercase tracking-wide text-subtle">
                    <th scope="col" className="px-4 py-2 font-semibold">Link</th>
                    <th scope="col" className="px-4 py-2 font-semibold">Between</th>
                    <th scope="col" className="px-4 py-2 font-semibold">When</th>
                  </tr>
                </thead>
                <tbody>
                  {info.builtin.relationships.map((r) => (
                    <tr key={r.type} className="border-b border-line last:border-0">
                      <th scope="row" className="whitespace-nowrap px-4 py-2 text-left font-mono text-xs font-medium text-fg">{r.type}</th>
                      <td className="whitespace-nowrap px-4 py-2 text-muted">{r.from} → {r.to}</td>
                      <td className="px-4 py-2 text-muted">{r.when}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="mt-2 max-w-[68ch] text-sm text-muted">{info.builtin.never_linked}</p>
          </section>
        </>
      )}
    </div>
  );
}
