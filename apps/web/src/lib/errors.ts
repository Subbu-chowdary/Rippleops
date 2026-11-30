/** Turn a thrown value or raw API body into a short, actionable message for operators. */
export function describeError(e: unknown): string {
  let raw = e instanceof Error ? e.message : typeof e === "string" ? e : "";
  raw = raw.replace(/^(Error:\s*)+/i, "").trim();
  try {
    const j = JSON.parse(raw) as { error?: unknown; message?: unknown };
    const m = j?.error ?? j?.message;
    if (typeof m === "string" && m) raw = m;
  } catch {
    /* body was plain text */
  }
  const l = raw.toLowerCase();
  if (!raw || /failed to fetch|networkerror|load failed|network request failed/.test(l)) {
    return "Can't reach the server. Check your connection and try again.";
  }
  if (/\b401\b|unauthori[sz]ed|invalid token|token (is )?expired|jwt/.test(l)) {
    return "Your session expired. Sign in again.";
  }
  if (/\b403\b|forbidden|not allowed|insufficient role/.test(l)) {
    return "You don't have permission to do that. Ask an admin for access.";
  }
  if (/\b429\b|too many (requests|failed)|rate limit/.test(l)) {
    const m = l.match(/try again in (\d+) seconds?/);
    return m ? `Too many requests. Wait ${m[1]} seconds and try again.` : "Too many requests. Wait a moment and try again.";
  }
  if (/\b507\b|capacity|storage limit/.test(l)) {
    return "The workspace is at capacity. Ask an admin to free space or raise the limit, then retry.";
  }
  if (/unresolved conflict|contradict/.test(l)) {
    return "Sources disagree on this. Resolve the conflict in Conflicts, then retry.";
  }
  if (/invalid (email|credentials)|wrong password|invalid password/.test(l)) {
    return "Email or password is incorrect.";
  }
  if (/deadline exceeded|timed out|timeout|context canceled/.test(l)) {
    return "The graph took too long to answer. Try again in a moment.";
  }
  if (/relate\.open|internal error/.test(l)) {
    return "The graph store could not be opened. Check the graph service logs.";
  }
  return raw.length > 200 ? `${raw.slice(0, 197)}…` : raw;
}
