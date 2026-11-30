import { Trash2 } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { ErrorNotice } from "../components/ErrorNotice";
import { PageHeader } from "../components/PageHeader";
import { Button, Card, EmptyState, IconButton, Skeleton, StatusChip } from "../components/ui";
import { addMemory, deleteAllMemory, deleteMemory, EXAMPLES, getMemory, KIND_LABEL, setMemoryEnabled, validateMemoryText, type MemoryState } from "../lib/memory";

const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

/** What the assistant remembers about you. Off until you turn it on; only you can see or change it. */
export function Memory() {
  const [state, setState] = useState<MemoryState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmAll, setConfirmAll] = useState(false);

  const load = useCallback(async () => {
    try {
      setState(await getMemory());
      setError(null);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
      await load();
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!state) return;
    const bad = validateMemoryText(text, state.max_chars);
    if (bad) return setError(bad);
    void act(async () => {
      await addMemory(text);
      setText("");
    });
  };

  if (!state) return error ? <ErrorNotice error={error} /> : <Skeleton className="h-40 w-full" />;
  const full = state.items.length >= state.max_items;

  return (
    <div className="mx-auto max-w-2xl space-y-5">
      <PageHeader title="Memory" description="Things you want the assistant to remember about how you like to work. They shape tone, length, language and units. They are never treated as facts about the plant." />
      {error && <ErrorNotice error={error} />}

      <Card className="space-y-3">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-base font-semibold text-fg">Personal memory</h2>
            <p className="text-sm text-muted">
              {state.enabled
                ? "On. The assistant uses what is listed below in your conversations."
                : "Off. Nothing is used or saved until you turn it on."}
            </p>
          </div>
          <label className="touch flex shrink-0 cursor-pointer items-center gap-2 text-sm font-medium text-fg">
            <input type="checkbox" role="switch" className="h-5 w-5" checked={state.enabled} disabled={busy} onChange={(e) => {
                const on = e.target.checked;
                setState({ ...state, enabled: on }); // show the change at once; load() puts it right if the server refuses
                void act(() => setMemoryEnabled(on));
              }} />
            Use personal memory
          </label>
        </div>
        <ul className="list-disc space-y-1 pl-5 text-sm text-muted">
          <li>Only you can see, change or delete this. Organisation admins cannot read it.</li>
          <li>Do not save personal data or secrets. Emails, card and ID numbers, phone numbers and keys are refused.</li>
          <li>Turning it off stops it being used and keeps the list. Delete all removes it for good.</li>
        </ul>
        {state.consented_at && state.enabled && <p className="text-xs text-subtle">You turned this on {new Date(state.consented_at).toLocaleDateString()}.</p>}
      </Card>

      {state.enabled && (
        <Card className="space-y-3">
          <form onSubmit={submit} className="space-y-2">
            <label className="block text-sm font-medium text-fg">
              Remember this
              <input className={INPUT} value={text} onChange={(e) => setText(e.target.value)} placeholder="For example: keep answers to one sentence" disabled={busy || full} maxLength={state.max_chars * 2} />
            </label>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" variant="primary" disabled={busy || full || !text.trim()}>
                Save
              </Button>
              {full && <span className="text-xs text-subtle">You have saved the most allowed ({state.max_items}). Delete one to add another.</span>}
            </div>
          </form>
          {state.items.length === 0 && (
            <div className="space-y-2">
              <p className="text-xs text-subtle">Ideas</p>
              <ul className="flex flex-wrap gap-2">
                {EXAMPLES.map((ex) => (
                  <li key={ex}>
                    <button type="button" className="touch rounded-full border border-line px-3 text-sm text-muted hover:text-fg" onClick={() => setText(ex)}>
                      {ex}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </Card>
      )}

      <section aria-label="Saved memories" className="space-y-2">
        <h2 className="text-sm font-semibold text-fg">Saved ({state.items.length})</h2>
        {state.items.length === 0 ? (
          <EmptyState title="Nothing saved" description={state.enabled ? "Add a preference above." : "Turn on personal memory to start."} />
        ) : (
          <ul className="divide-y divide-line rounded-md border border-line">
            {state.items.map((m) => (
              <li key={m.id} className="flex items-center gap-3 p-3">
                <div className="min-w-0 flex-1">
                  <p className="break-words text-sm text-fg">{m.text}</p>
                  <StatusChip>{KIND_LABEL[m.kind]}</StatusChip>
                </div>
                <IconButton label={`Delete: ${m.text}`} disabled={busy} onClick={() => void act(() => deleteMemory(m.id))}>
                  <Trash2 aria-hidden size={16} />
                </IconButton>
              </li>
            ))}
          </ul>
        )}
        {state.items.length > 0 &&
          (confirmAll ? (
            <div role="alertdialog" aria-label="Delete all memory" className="flex flex-wrap items-center gap-2 rounded-md border border-line p-3 text-sm">
              <span className="text-fg">Delete all {state.items.length} saved items? This cannot be undone.</span>
              <Button variant="danger" disabled={busy} onClick={() => void act(async () => { await deleteAllMemory(); setConfirmAll(false); })}>
                Delete all
              </Button>
              <Button variant="secondary" onClick={() => setConfirmAll(false)}>
                Keep them
              </Button>
            </div>
          ) : (
            <Button variant="secondary" onClick={() => setConfirmAll(true)}>
              Delete all
            </Button>
          ))}
      </section>
    </div>
  );
}
