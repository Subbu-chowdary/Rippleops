import type { ReactNode } from "react";
import { cx } from "./cx";

export type Column<T> = { key: string; label: string; render?: (row: T) => ReactNode; className?: string };

type Props<T> = {
  rows: T[];
  columns: Column<T>[];
  rowKey: (row: T, index: number) => string;
  empty?: ReactNode;
  onRowClick?: (row: T) => void;
  caption: string;
};

function cell<T>(row: T, c: Column<T>): ReactNode {
  if (c.render) return c.render(row);
  const v = (row as Record<string, unknown>)[c.key];
  return v === undefined || v === null || v === "" ? <span className="text-subtle">—</span> : String(v);
}

/** A table from medium screens up; stacked label/value cards on phones, so the page never scrolls sideways. */
export function DataTable<T>({ rows, columns, rowKey, empty, onRowClick, caption }: Props<T>) {
  if (rows.length === 0) return <>{empty ?? <p className="px-4 py-6 text-sm text-subtle">Nothing to show.</p>}</>;
  return (
    <>
      <table className="hidden w-full border-collapse text-left text-sm md:table">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr className="border-b border-line text-xs uppercase tracking-wide text-subtle">
            {columns.map((c) => (
              <th key={c.key} scope="col" className={cx("px-4 py-2 font-semibold", c.className)}>
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr
              key={rowKey(r, i)}
              onClick={onRowClick ? () => onRowClick(r) : undefined}
              className={cx("border-b border-line last:border-0", onRowClick && "cursor-pointer hover:bg-fg/[0.04]")}
            >
              {columns.map((c) => (
                <td key={c.key} className={cx("px-4 py-3 align-top text-fg", c.className)}>
                  {cell(r, c)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <ul aria-label={caption} className="divide-y divide-line md:hidden">
        {rows.map((r, i) => (
          <li key={rowKey(r, i)} className="space-y-1 px-4 py-3 text-sm" onClick={onRowClick ? () => onRowClick(r) : undefined}>
            {columns.map((c) => (
              <div key={c.key} className="flex justify-between gap-4">
                <span className="text-subtle">{c.label}</span>
                <span className="min-w-0 break-words text-right text-fg">{cell(r, c)}</span>
              </div>
            ))}
          </li>
        ))}
      </ul>
    </>
  );
}
