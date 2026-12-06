import { Search } from "lucide-react";
import { useMemo, useState } from "react";
import type { LucideIcon } from "lucide-react";
import type { CatalogItem, Connector } from "../lib/api";
import { StatusChip } from "./ui";
import { cx } from "./ui";

/** The few words that tell two sources apart at a glance, from what the catalog already says about each. */
export function tagsFor(item: CatalogItem): string[] {
  const tags: string[] = [];
  if (item.mode === "mcp_pull" || item.kind === "mcp") tags.push("MCP");
  if (item.transport === "stdio") tags.push("Runs on the server");
  else if (item.transport === "streamable-http" || item.transport === "sse") tags.push("Remote");
  else if (item.transport === "local") tags.push("Local folder");
  if (item.capabilities.indexing) tags.push("Indexes documents");
  if (item.capabilities.tools) tags.push("Tools");
  if (item.capabilities.poll) tags.push("Scheduled sync");
  return tags;
}

/** Every source RippleOps can connect, to search and narrow by type. Picking one opens its setup. */
export function SourceCatalog({ catalog, connectors, iconFor, onPick }: { catalog: CatalogItem[]; connectors: Connector[]; iconFor: (kind: string) => LucideIcon; onPick: (i: CatalogItem) => void }) {
  const [query, setQuery] = useState("");
  const [types, setTypes] = useState<Set<string>>(new Set());
  const isConnected = (item: CatalogItem) => connectors.some((c) => c.kind === item.kind || c.metadata?.template_id === item.id || c.id === item.id);

  const categories = useMemo(() => {
    const n = new Map<string, number>();
    for (const i of catalog) n.set(i.category, (n.get(i.category) ?? 0) + 1);
    return [...n.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  }, [catalog]);

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return catalog.filter((i) => {
      if (types.size > 0 && !types.has(i.category)) return false;
      if (!q) return true;
      return [i.name, i.description, i.category, i.kind, ...tagsFor(i)].some((t) => t.toLowerCase().includes(q));
    });
  }, [catalog, query, types]);

  function toggle(cat: string) {
    setTypes((cur) => {
      const n = new Set(cur);
      if (n.has(cat)) n.delete(cat);
      else n.add(cat);
      return n;
    });
  }

  return (
    <div className="space-y-4 p-4">
      <label className="relative block">
        <span className="sr-only">Search sources</span>
        <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
        <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search by name, type or what it does" className="touch w-full rounded-md border border-line-control bg-surface pl-9 pr-3 text-sm text-fg placeholder:text-subtle" />
      </label>

      <fieldset className="space-y-2">
        <legend className="text-sm font-medium text-fg">Type</legend>
        <div className="flex flex-wrap gap-2">
          {categories.map(([cat, n]) => (
            <label key={cat} className={cx("pressable touch inline-flex cursor-pointer items-center gap-2 rounded-full border px-3 text-sm", types.has(cat) ? "border-blue bg-blue/10 font-semibold text-fg" : "border-line text-muted")}>
              <input type="checkbox" checked={types.has(cat)} onChange={() => toggle(cat)} className="h-4 w-4 accent-[var(--primary)]" />
              {cat}
              <span className="text-subtle">{n}</span>
            </label>
          ))}
        </div>
      </fieldset>

      <p role="status" className="text-sm text-muted">
        {shown.length} of {catalog.length} {catalog.length === 1 ? "source" : "sources"}
        {(query || types.size > 0) && (
          <>
            {" · "}
            <button type="button" className="font-semibold text-blue-soft underline underline-offset-2" onClick={() => { setQuery(""); setTypes(new Set()); }}>
              Clear filters
            </button>
          </>
        )}
      </p>

      {shown.length === 0 ? (
        <p className="rounded-md border border-line p-4 text-sm text-muted">Nothing matches. Try a different word, or clear the filters.</p>
      ) : (
        <ul aria-label="Sources you can connect" className="grid gap-3">
          {shown.map((item) => {
            const Icon = iconFor(item.kind);
            return (
              <li key={item.id}>
                <button type="button" onClick={() => onPick(item)} className="pressable flex h-full min-h-36 w-full flex-col gap-2 rounded-xl border border-line bg-surface p-4 text-left hover:border-blue/60">
                  <span className="flex items-start gap-3">
                    <span aria-hidden className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-line bg-surface-sunken text-muted">
                      <Icon size={18} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block font-semibold text-fg">{item.name}</span>
                      <span className="block text-xs uppercase tracking-wider text-subtle">{item.category}</span>
                    </span>
                  </span>
                  <span className="line-clamp-3 flex-1 text-sm text-muted">{item.description}</span>
                  <span className="flex flex-wrap items-center gap-1.5">
                    {isConnected(item) && <StatusChip tone="ok">Connected</StatusChip>}
                    {tagsFor(item).map((t) => (
                      <span key={t} className="rounded-full bg-surface-sunken px-2 py-0.5 text-xs text-muted">{t}</span>
                    ))}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
