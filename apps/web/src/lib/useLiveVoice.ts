import { useCallback, useEffect, useRef, useState } from "react";
import { API, getLiveStatus, liveCredentials, type LiveStatus } from "./api";
import { liveUnsupportedReason } from "./liveAudio";
import { currentGraphId } from "./graphs";
import { LiveSession, liveSocketUrl, type LiveUiState } from "./liveSession";
import type { LiveTurn } from "./liveTurns";

type Options = {
  language: string;
  agentId?: string; // a configured agent for this session; empty is the default assistant
  onTurn: (t: LiveTurn) => void;
  onConfirmRequired: (proposalId: string) => void;
};

/** Owns one Gemini Live session for the Ask page and exposes its state to React. */
export function useLiveVoice(o: Options) {
  const [status, setStatus] = useState<LiveStatus | null>(null);
  const [ui, setUi] = useState<LiveUiState>("idle");
  const [partial, setPartial] = useState({ query: "", answer: "" });
  const [error, setError] = useState<string | null>(null);
  const [level, setLevel] = useState(0);
  const session = useRef<LiveSession | null>(null);
  const opts = useRef(o);
  opts.current = o;

  const unsupported = liveUnsupportedReason();
  const configured = !!status?.live_ready;
  const available = configured && !unsupported;
  const active = ui !== "idle";

  useEffect(() => {
    getLiveStatus()
      .then(setStatus)
      .catch(() => setStatus(null));
  }, []);

  const stop = useCallback(() => {
    session.current?.stop();
    session.current = null;
    setPartial({ query: "", answer: "" });
    setLevel(0);
  }, []);

  useEffect(() => stop, [stop]);

  const start = useCallback(async () => {
    if (session.current) return;
    setError(null);
    const { token, apiKey } = liveCredentials();
    const s = new LiveSession({
      url: liveSocketUrl(API, opts.current.language, window.location, currentGraphId(), opts.current.agentId ?? ""),
      token,
      apiKey,
      language: opts.current.language,
      handlers: {
        onState: setUi,
        onPartial: setPartial,
        onTurn: (t) => {
          setPartial({ query: "", answer: "" });
          opts.current.onTurn(t);
        },
        onConfirmRequired: (id) => opts.current.onConfirmRequired(id),
        onError: (message, fatal) => {
          setError(message);
          if (fatal) {
            session.current = null;
            setPartial({ query: "", answer: "" });
            setLevel(0);
          }
        },
        onLevel: setLevel,
      },
    });
    session.current = s;
    await s.start();
  }, []);

  return {
    status,
    available,
    configured,
    unsupported,
    ui,
    active,
    partial,
    error,
    level,
    start,
    stop,
    sendText: (t: string) => session.current?.sendText(t),
    uiConfirm: (id: string) => session.current?.uiConfirm(id),
    uiDiscard: (id: string) => session.current?.uiDiscard(id),
    issued: (id: string) => session.current?.issued(id) ?? false,
    clearError: () => setError(null),
  };
}
