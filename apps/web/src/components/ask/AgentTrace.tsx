import type { TraceStep } from "../../lib/api";

export function AgentTrace({ steps, defaultOpen = false }: { steps?: TraceStep[]; defaultOpen?: boolean }) {
  if (!steps?.length) return null;
  return (
    <details open={defaultOpen} className="group text-xs">
      <summary className="cursor-pointer select-none text-subtle hover:text-muted">
        Agent trace · {steps.length} steps
      </summary>
      <ol className="mt-2 space-y-1.5 border-l border-line pl-3">
        {steps.map((s, i) => (
          <li key={`${s.name}-${i}`} className="flex flex-wrap items-baseline gap-x-2">
            <code className="font-mono text-xs font-semibold text-fg">{s.name}</code>
            {s.ms > 0 && <span className="font-mono text-xs text-muted">{s.ms} ms</span>}
            {s.detail && <span className="text-muted">{s.detail}</span>}
          </li>
        ))}
      </ol>
    </details>
  );
}
