import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { PageHeader } from "../components/PageHeader";

type DocItem = {
  id: string;
  name: string;
  size: number;
  status: "queued" | "ready" | "error";
};

export function DocsUpload() {
  const [docs, setDocs] = useState<DocItem[]>([]);
  const [dragOver, setDragOver] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const totalBytes = useMemo(() => docs.reduce((s, d) => s + d.size, 0), [docs]);

  function addFiles(files: FileList | File[]) {
    const list = Array.from(files);
    if (!list.length) return;
    const next: DocItem[] = list.map((f, i) => ({
      id: `${Date.now()}-${i}-${f.name}`,
      name: f.name,
      size: f.size,
      status: "queued",
    }));
    setDocs((d) => [...next, ...d]);
    setNote(`${list.length} file(s) staged. Next: run the ingest workflow so chunks land in the graph.`);
    window.setTimeout(() => {
      setDocs((d) => d.map((x) => (next.find((n) => n.id === x.id) ? { ...x, status: "ready" } : x)));
    }, 500);
  }

  return (
    <div className="space-y-5">
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Docs" },
        ]}
        title="Docs"
        description="Stage SOPs, tickets, and OEM bulletins for ingest. Demo keeps files local; production posts to object storage."
        actions={
          docs.length > 0 ? (
            <Link to="/app/knowledge/workflows" className="pressable curve-md bg-blue px-4 py-2.5 text-[13px] font-semibold text-white">
              Next: run workflow →
            </Link>
          ) : undefined
        }
      />

      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragOver(true);
        }}
        onDragLeave={() => setDragOver(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragOver(false);
          addFiles(e.dataTransfer.files);
        }}
        className={`curve-xl border-2 border-dashed p-10 text-center transition ${
          dragOver ? "border-blue bg-blue/10" : "border-white/15 bg-white/[0.02]"
        }`}
      >
        <p className="font-display text-xl text-white">Drop documents here</p>
        <p className="mt-2 text-sm text-steel-300">PDF, Markdown, CSV, TXT</p>
        <label className="pressable curve-md mt-5 inline-flex cursor-pointer bg-blue px-4 py-2 text-sm font-semibold text-white hover:bg-blue-soft">
          Browse files
          <input
            type="file"
            multiple
            className="hidden"
            accept=".md,.txt,.csv,.pdf,.json"
            onChange={(e) => e.target.files && addFiles(e.target.files)}
          />
        </label>
      </div>

      {note && <p className="curve-lg border border-blue/30 bg-blue/10 px-3 py-2 text-sm text-steel-100">{note}</p>}

      {!docs.length && (
        <div className="curve-xl material p-5 text-[13px] text-white/55">
          No staged docs yet. You can still run ingest against the seeded{" "}
          <code className="text-white/80">data/corpus</code> via{" "}
          <Link to="/app/knowledge/workflows" className="text-blue-soft underline underline-offset-2">
            Workflows
          </Link>
          .
        </div>
      )}

      <div className="flex gap-4 text-sm text-steel-300">
        <span>
          Files <strong className="text-white">{docs.length}</strong>
        </span>
        <span>
          Size <strong className="text-white">{(totalBytes / 1024).toFixed(1)} KB</strong>
        </span>
      </div>

      <section className="grid gap-2">
        {docs.map((d) => (
          <div key={d.id} className="curve-lg material flex items-center justify-between gap-3 px-3 py-2.5">
            <div>
              <p className="text-sm text-white">{d.name}</p>
              <p className="font-mono text-xs text-steel-400">
                {(d.size / 1024).toFixed(1)} KB · {d.status}
              </p>
            </div>
            <span
              className={`curve-sm px-2 py-0.5 text-xs font-semibold ${
                d.status === "ready" ? "bg-emerald-500/20 text-emerald-300" : "bg-amber-500/20 text-amber-200"
              }`}
            >
              {d.status}
            </span>
          </div>
        ))}
      </section>
    </div>
  );
}
