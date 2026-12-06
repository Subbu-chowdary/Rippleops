import { useState } from "react";
import { startMcpSignIn, type Connector } from "../lib/api";
import { Button, StatusChip } from "./ui";

export const SIGN_IN_KEY = "rippleops.mcp_oauth";

/** Sign in to a remote MCP server that uses OAuth. The server's own page asks for consent; nothing typed here is kept. */
export function McpSignIn({ connector, canEdit }: { connector: Connector; canEdit: boolean }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const signedIn = (connector.metadata?.oauth as { signed_in?: boolean } | undefined)?.signed_in === true;
  const expired = connector.status === "needs_reauth";

  async function go() {
    setBusy(true);
    setError(null);
    try {
      const out = await startMcpSignIn(connector.id, `${window.location.origin}/app/knowledge/connectors`);
      if (out.signed_in) {
        setDone(true);
      } else if (out.authorize_url) {
        try {
          sessionStorage.setItem(SIGN_IN_KEY, connector.id);
        } catch {
          /* the return trip then cannot finish; the person starts again */
        }
        window.location.assign(out.authorize_url);
        return;
      }
    } catch (e) {
      setError(String((e as Error).message || e));
    }
    setBusy(false);
  }

  return (
    <section aria-labelledby={`signin-${connector.id}`} className="space-y-2">
      <h3 id={`signin-${connector.id}`} className="text-sm font-semibold text-fg">Sign-in</h3>
      <div className="flex flex-wrap items-center gap-2 text-sm">
        {signedIn && !expired ? <StatusChip tone="ok" dot>Signed in with OAuth</StatusChip> : expired ? <StatusChip tone="warn" dot>Sign in again</StatusChip> : <StatusChip tone="neutral">No OAuth sign-in</StatusChip>}
      </div>
      <p className="text-sm text-muted">
        {signedIn || expired
          ? "RippleOps keeps the access it was given on the server and refreshes it. It is never shown here."
          : "If this server uses OAuth instead of a header token, sign in on its own page. RippleOps never sees your password."}
      </p>
      <Button disabled={busy || !canEdit} onClick={() => void go()}>
        {busy ? "Opening…" : signedIn || expired ? "Sign in again" : "Sign in with OAuth"}
      </Button>
      {done && <p role="status" className="text-sm text-ok">Already signed in.</p>}
      {error && <p role="alert" className="break-words text-sm text-danger">{error}</p>}
    </section>
  );
}
