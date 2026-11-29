import { describeError } from "../lib/errors";

type Props = {
  error: unknown;
  onRetry?: () => void;
  className?: string;
};

export function ErrorNotice({ error, onRetry, className = "" }: Props) {
  const message = describeError(error);
  const raw = error instanceof Error ? error.message : typeof error === "string" ? error : "";
  const showDetails = raw.trim() !== "" && raw.trim() !== message;
  return (
    <div role="alert" className={`curve-lg border border-danger/40 bg-danger/10 px-4 py-3 text-[13px] ${className}`}>
      <p className="font-semibold text-danger">{message}</p>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="pressable touch mt-2 rounded-lg border border-danger/40 px-3 py-1 font-semibold text-danger hover:bg-danger/10"
        >
          Try again
        </button>
      )}
      {showDetails && (
        <details className="mt-2 text-muted">
          <summary className="cursor-pointer text-subtle">Details</summary>
          <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words font-mono text-[11px]">{raw}</pre>
        </details>
      )}
    </div>
  );
}
