import { History, PanelRight } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { VoiceOrb, type OrbState } from "../components/ask/VoiceOrb";
import GradualBlur from "../bits/reactbits/GradualBlur";
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { cancelListening, freeVoiceSupported, listenOnce, speak, stopSpeaking, type FreeVoiceLang } from "../freeVoice";
import { getClaimConflicts, getSchema, postTurn, type Schema } from "../lib/api";
import { useLiveVoice } from "../lib/useLiveVoice";
import type { LiveTurn } from "../lib/liveTurns";
import { isConfirmUtterance, pendingAction, turnCompletedAction, type ThreadItem } from "../lib/askModel";
import {
  getCurrentId,
  loadAll,
  newConversation,
  remove as removeConversation,
  saveAll,
  setCurrentId,
  titleFrom,
  upsert,
  type Conversation,
} from "../lib/conversations";
import { useSizeClass } from "../lib/useSizeClass";
import { listAgents, pickableAgents, selectAgent, selectedAgentId, type Agent } from "../lib/agents";
import { useAuth } from "../lib/auth";
import { useGraph } from "../lib/graphContext";
import { ActionCard } from "../components/ask/ActionCard";
import { AnswerCard, type Feedback } from "../components/ask/AnswerCard";
import { Composer, type ComposerProps } from "../components/ask/Composer";
import { createPortal } from "react-dom";
import { useShellSlots } from "../components/shell/ShellSlots";
import { VoiceMode } from "../components/ask/VoiceMode";
import { EvidencePanel, type EvidenceTab } from "../components/ask/EvidencePanel";
import { EmptyHero, greetingFor } from "../components/ask/EmptyHero";
import { HistoryRail } from "../components/ask/HistoryRail";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, EmptyState, IconButton, Sheet, cx } from "../components/ui";

const MIC_UNAVAILABLE = "Speech recognition isn't available in this browser. Type your question instead, or use Chrome or Edge.";

function micErrorMessage(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err);
  if (/network|not-allowed|service-not-allowed|speech_error|not available/i.test(raw) || !freeVoiceSupported()) return MIC_UNAVAILABLE;
  return raw;
}

function useInitialConversation(): Conversation {
  return useMemo(() => {
    const all = loadAll();
    return all.find((c) => c.id === getCurrentId()) ?? newConversation();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
}

/** `bare` is the worker app: no console tab bar on phones, so the page uses the full height under the top bar. */
// The React Bits Orb (WebGL) as the title-row voice indicator, loaded on its own.
const TitleOrb = lazy(() => import("../bits/HeroOrb"));

export function VoiceConsole({ bare = false }: { bare?: boolean } = {}) {
  const [params, setParams] = useSearchParams();
  const size = useSizeClass();
  const initial = useInitialConversation();
  const [conversations, setConversations] = useState<Conversation[]>(() => loadAll());
  const [conv, setConv] = useState<Conversation>(initial);
  const [items, setItems] = useState<ThreadItem[]>(initial.items);
  const [proposalId, setProposalId] = useState(initial.proposalId);
  const [feedback, setFeedback] = useState<Record<string, Feedback>>({});
  const [evidenceOpen, setEvidenceOpen] = useState(false);
  const [evidenceTab, setEvidenceTab] = useState<EvidenceTab>("sources");
  const [evidenceItem, setEvidenceItem] = useState<string>("");
  const [evidenceSource, setEvidenceSource] = useState<number | undefined>();
  const [historyOpen, setHistoryOpen] = useState(false);
  const [voiceOpen, setVoiceOpen] = useState(false);
  const [voiceFrom, setVoiceFrom] = useState(0);
  const { current: graph } = useGraph();
  const { can, user } = useAuth();
  const isAdmin = can("agents_manage"); // may see draft agents in the picker
  const [agents, setAgents] = useState<Agent[]>([]);
  const [agentId, setAgentId] = useState(() => selectedAgentId(graph.id));
  const [schema, setSchema] = useState<Schema | null>(null);
  const [engine, setEngine] = useState<"live" | "browser">("live");
  const [waitingConfirm, setWaitingConfirm] = useState("");
  // A confirm that has been sent but whose result has not arrived yet: the card must not offer the buttons again.
  const [confirmingId, setConfirmingId] = useState("");
  const [query, setQuery] = useState("");
  const [lang, setLang] = useState<FreeVoiceLang>("en-IN");
  const [ttsOn, setTtsOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [listening, setListening] = useState(false);
  const [speaking, setSpeaking] = useState(false);
  const [micError, setMicError] = useState<string | null>(null);
  const [schemaError, setSchemaError] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const qHandled = useRef(false);
  const micOk = freeVoiceSupported();

  const slots = useShellSlots();
  const showHistoryRail = size === "large" || size === "xl";
  // With a wide sidebar the conversations live in it, below the navigation; otherwise they are a column of their own.
  const railColumn = showHistoryRail && !slots.sidebar;
  const dockedEvidence = size === "xl";
  const inlineEvidence = size === "expanded" || size === "large";
  const sheetEvidence = size === "compact" || size === "medium";

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setSchemaError(String(e)));
    // Agents are optional: if the list cannot load, Ask still works with the default assistant.
    listAgents().then(setAgents).catch(() => setAgents([]));
  }, []);

  const choices = useMemo(() => pickableAgents(agents, graph.id, isAdmin), [agents, graph.id, isAdmin]);
  // A remembered agent that was unpublished or deleted quietly falls back to the default assistant.
  const activeAgent = choices.find((a) => a.id === agentId);
  const activeAgentId = activeAgent?.id ?? "";

  /** A turn finished by Gemini Live joins the same thread and action flow as a typed turn. */
  function onLiveTurn(lt: LiveTurn) {
    const id = newItemId();
    setItems((prev) => [...prev, { id, query: lt.query, lang, at: Date.now(), turn: activeAgent ? { ...lt.turn, agent_id: activeAgent.id, agent_name: activeAgent.name } : lt.turn }]);
    const pending = pendingAction(lt.turn);
    if (pending) setProposalId(pending.proposal.id);
    else if (turnCompletedAction(lt.turn)) {
      setProposalId("");
      setWaitingConfirm("");
      setConfirmingId("");
    }
  }

  const live = useLiveVoice({ language: lang, agentId: activeAgentId, onTurn: onLiveTurn, onConfirmRequired: setWaitingConfirm });
  const liveMode = live.available && engine === "live";

  useEffect(() => {
    if (live.error) setMicError(live.error + (live.active ? "" : " Using browser speech."));
    if (live.error && !live.active) setEngine("browser");
  }, [live.error, live.active]);

  // Persist the current conversation whenever it changes, and keep the history list in step.
  useEffect(() => {
    const next: Conversation = { ...conv, items, proposalId, title: titleFrom(items), updatedAt: items.length ? Date.now() : conv.updatedAt };
    setConversations((prev) => {
      const list = upsert(prev, next);
      saveAll(list);
      return list;
    });
    setCurrentId(conv.id);
    // Follow the conversation as it grows; an empty page stays at the top so its headline is never scrolled away.
    if (items.length > 0) {
      const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      endRef.current?.scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "end" });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [items, proposalId, conv.id]);

  useEffect(() => {
    const q = params.get("q");
    if (!q || qHandled.current) return;
    qHandled.current = true;
    setParams({}, { replace: true });
    void send(q);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function send(text: string, opts: { display?: string; interrupted?: boolean; lang?: FreeVoiceLang; forceText?: boolean } = {}) {
    const trimmed = text.trim();
    if (!trimmed) return;
    const useLang = opts.lang ?? lang;
    if (liveMode && live.active && !opts.forceText) {
      setQuery("");
      live.sendText(trimmed);
      return;
    }
    // Only an explicit "yes" may touch a pending proposal; any other request must leave it pending.
    const confirm = !!proposalId && isConfirmUtterance(trimmed);
    const id = newItemId();
    setItems((prev) => [...prev, { id, query: opts.display ?? trimmed, lang: useLang, at: Date.now() }]);
    setQuery("");
    setBusy(true);
    try {
      const turn = await postTurn({
        text: trimmed,
        language: useLang,
        interrupted: !!opts.interrupted,
        confirm,
        proposal_id: confirm ? proposalId : undefined,
        agent_id: activeAgentId || undefined,
      });
      setItems((prev) => prev.map((it) => (it.id === id ? { ...it, turn } : it)));
      const pending = pendingAction(turn);
      if (pending) setProposalId(pending.proposal.id);
      else if (turnCompletedAction(turn)) setProposalId("");
      if (ttsOn && turn.spoken_text) {
        setSpeaking(true);
        try {
          await speak(turn.spoken_text, useLang);
        } finally {
          setSpeaking(false);
        }
      }
    } catch (e) {
      setItems((prev) => prev.map((it) => (it.id === id ? { ...it, error: String(e) } : it)));
    } finally {
      setBusy(false);
    }
  }

  async function micTurn() {
    if (liveMode) {
      // One tap starts a hands-free Gemini Live conversation; tapping again ends it.
      if (live.active) {
        live.stop();
        setWaitingConfirm("");
      } else {
        setMicError(null);
        live.clearError();
        await live.start();
      }
      return;
    }
    if (!micOk) {
      setMicError(MIC_UNAVAILABLE);
      return;
    }
    const interrupting = speaking;
    stopSpeaking();
    setSpeaking(false);
    setMicError(null);
    setListening(true);
    try {
      // Show the words as they are recognised so the speaker can see they were heard correctly.
      const heard = await listenOnce(lang, { onInterim: (t) => setQuery(t) });
      setListening(false);
      await send(heard, { interrupted: interrupting });
    } catch (e) {
      setListening(false);
      if ((e as Error)?.message !== "cancelled") setMicError(micErrorMessage(e));
    }
  }

  // Closing voice mode ends whatever it was doing: listening, a Live session, or speaking.
  function closeVoice() {
    cancelListening();
    stop();
    if (live.active) live.stop();
    setVoiceOpen(false);
  }

  function stop() {
    stopSpeaking();
    setSpeaking(false);
  }

  function resetTo(next: Conversation) {
    stop();
    live.stop();
    setConv(next);
    setItems(next.items);
    setProposalId(next.proposalId);
    setWaitingConfirm("");
    setMicError(null);
    setEvidenceOpen(false);
    setEvidenceItem("");
    setHistoryOpen(false);
  }

  function startNew() {
    // An empty conversation is already "new"; do not stack blank ones.
    if (items.length === 0) return;
    resetTo(newConversation());
  }

  function openConversation(id: string) {
    if (id === conv.id) return setHistoryOpen(false);
    const found = conversations.find((c) => c.id === id);
    if (found) resetTo(found);
  }

  function deleteConversation(id: string) {
    setConversations((prev) => {
      const list = removeConversation(prev, id);
      saveAll(list);
      return list;
    });
    if (id === conv.id) resetTo(newConversation());
  }

  const openEvidence = useCallback((itemId: string, tab: EvidenceTab, index?: number) => {
    setEvidenceItem(itemId);
    setEvidenceTab(tab);
    setEvidenceSource(index);
    setEvidenceOpen(true);
  }, []);

  /** Re-read conflicts after the operator resolved them elsewhere. Confirm is still re-checked by the server. */
  async function recheckConflicts() {
    const machine = pending?.proposal.machine_code;
    const target = pendingItem;
    if (!machine || !target?.turn) return;
    try {
      const r = await getClaimConflicts(machine);
      setItems((prev) =>
        prev.map((it) => (it.id === target.id && it.turn ? { ...it, turn: { ...it.turn, conflicts: r.conflicts, blocked: r.conflicts.length > 0 } } : it)),
      );
    } catch (e) {
      setMicError(null);
      setItems((prev) => prev.map((it) => (it.id === target.id ? { ...it, error: String(e) } : it)));
    }
  }

  // The proposal stays on screen until it is confirmed or discarded, even after other questions.
  const pendingItem = proposalId
    ? [...items].reverse().find((it) => it.turn && pendingAction(it.turn)?.proposal.id === proposalId)
    : undefined;
  const pending = pendingItem?.turn ? pendingAction(pendingItem.turn) : null;
  const empty = items.length === 0;
  const noKnowledge = schema !== null && schema.chunk_count === 0;

  // Evidence shows the answer the user picked, or else the latest answer that has one.
  const lastAnswered = [...items].reverse().find((it) => it.turn);
  const evidenceTurnItem = items.find((it) => it.id === evidenceItem && it.turn) ?? lastAnswered;
  const evidencePanelOpen = dockedEvidence || evidenceOpen;

  const reduceMotion = useReducedMotion();
  // One state for the orb whichever engine is in use.
  const orbState: OrbState = liveMode ? (live.ui as OrbState) : listening ? "listening" : busy ? "thinking" : speaking ? "speaking" : "idle";
  const liveLabels = { idle: "Tap the mic to start Gemini Live", connecting: "Connecting…", listening: "Listening. Just talk.", thinking: "Thinking…", speaking: "Speaking. Talk to interrupt." } as const;
  const statusText = liveMode
    ? liveLabels[live.ui]
    : listening
      ? "Listening…"
      : busy
        ? "Thinking…"
        : speaking
          ? "Speaking. Tap the mic to interrupt."
          : micOk
            ? "Tap the mic to speak"
            : "Mic unavailable, type instead";

  // What voice mode shows in big type: the words as they are heard, then the question while it is worked on, then the
  // reply. Only this session's: opening voice mode does not read out an old answer.
  const lastItem = items.length > voiceFrom ? items[items.length - 1] : undefined;
  const voiceText =
    liveMode && live.active
      ? live.partial.answer || live.partial.query
      : listening
        ? query
        : busy
          ? (lastItem?.query ?? "")
          : (lastItem?.turn?.spoken_text ?? "");


  const evidencePanel = (onClose?: () => void) => (
    <EvidencePanel turn={evidenceTurnItem?.turn} tab={evidenceTab} onTab={setEvidenceTab} selected={evidenceSource} onClose={onClose} />
  );
  const historyRail = (
    <HistoryRail conversations={conversations} currentId={conv.id} onSelect={openConversation} onNew={startNew} onDelete={deleteConversation} />
  );

  const cols = railColumn
    ? dockedEvidence
      ? "grid-cols-[320px_minmax(0,1fr)_480px]"
      : evidencePanelOpen
        ? "grid-cols-[280px_minmax(0,1fr)_400px]"
        : "grid-cols-[280px_minmax(0,1fr)]"
    : showHistoryRail
      ? dockedEvidence
        ? "grid-cols-[minmax(0,1fr)_480px]"
        : evidencePanelOpen
          ? "grid-cols-[minmax(0,1fr)_400px]"
          : "grid-cols-[minmax(0,1fr)]"
      : inlineEvidence && evidencePanelOpen
        ? "grid-cols-[minmax(0,1fr)_380px]"
        : "grid-cols-[minmax(0,1fr)]";

  // One composer: in the middle of an empty page (the first thing to do is ask), docked at the bottom once a
  // conversation has started.
  const heroMode = empty && !noKnowledge;
  const composerProps: ComposerProps = {
    query,
    onQuery: setQuery,
    onSend: () => void send(query),
    lang,
    onLang: setLang,
    liveAvailable: live.available,
    liveMode,
    liveActive: live.active,
    liveConnecting: live.ui === "connecting",
    liveSpeaking: live.ui === "speaking",
    engine: engine,
    onEngine: setEngine,
    listening: listening,
    busy,
    speaking,
    ttsOn,
    onTts: setTtsOn,
    statusText,
    micError,
    micLevel: live.level,
    // Tapping the mic opens voice mode (when there is a mic to use), which carries on from there.
    onMic: () => {
      if (micOk || liveMode) {
        setVoiceFrom(items.length);
        setVoiceOpen(true);
      }
      void micTurn();
    },
    onStop: stop,
  };
  const composerEl = <Composer {...composerProps} />;

  const voiceModeEl = voiceOpen ? (
    <VoiceMode
            state={orbState}
            level={live.level}
            text={voiceText}
            title={choices.find((a) => a.id === activeAgentId)?.name ?? "Assistant"}
            status={statusText}
            error={micError}
            onClose={closeVoice}
            onMic={() => void micTurn()}
            micLabel={liveMode ? (live.active ? "End Gemini Live" : "Start Gemini Live") : listening ? "Listening" : speaking ? "Interrupt and speak" : "Speak"}
            micOn={liveMode ? live.active : listening}
            micDisabled={liveMode ? live.ui === "connecting" : listening || (busy && !speaking)}
            settings={composerProps}
          />
  ) : null;


  return (
    <div className={cx("grid min-h-0", bare ? "shell-fill-bare" : "shell-fill", cols)} data-testid="ask-workspace" data-size={size}>
      {railColumn && <aside aria-label="History" className="min-h-0 border-r border-line bg-sunken">{historyRail}</aside>}
      {showHistoryRail && slots.sidebar && createPortal(<aside aria-label="History" className="h-full min-h-0">{historyRail}</aside>, slots.sidebar)}

      {voiceModeEl && (slots.panel ? createPortal(voiceModeEl, slots.panel) : null)}
      <section aria-label="Conversation" className="relative flex min-h-0 min-w-0 flex-col">
        {voiceModeEl && !slots.panel ? voiceModeEl : null}
        <div className="flex items-center gap-3 border-b border-line px-4 py-2 md:px-6">
          <span className="hidden sm:inline-flex" title={orbState === "idle" ? "Voice is ready" : orbState}>
            <Suspense fallback={<VoiceOrb state={orbState} level={live.level} size={32} />}>
              {reduceMotion ? <VoiceOrb state={orbState} level={live.level} size={32} /> : <TitleOrb live={orbState !== "idle"} size="h-8 w-8" />}
            </Suspense>
          </span>
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-lg font-semibold text-fg">{items.length ? titleFrom(items) : "Ask"}</h1>
            {/* Plain words for everyone; the technical detail (store, model, what Live is missing) is in the tooltip. */}
            <p
              className="truncate text-xs text-subtle"
              title={[
                schema ? `${schema.backend} · ${schema.chunk_count} indexed chunks` : "",
                liveMode ? `Gemini Live${live.status?.model ? ` (${live.status.model})` : ""}` : live.unsupported || (live.status?.missing?.length ? `Gemini Live needs: ${live.status.missing.join(", ")}` : ""),
              ]
                .filter(Boolean)
                .join(" · ")}
            >
              {schema === null ? "Connecting…" : liveMode ? "Live voice is ready" : "Voice works in this browser; you can also type"}
            </p>
          </div>
          {choices.length > 0 && (
            <label className="flex items-center gap-2 text-sm text-muted">
              <span className="sr-only sm:not-sr-only">Agent</span>
              <select
                aria-label="Agent"
                value={activeAgentId}
                disabled={live.active}
                title={live.active ? "End the voice session to switch agent" : undefined}
                onChange={(e) => {
                  setAgentId(e.target.value);
                  selectAgent(graph.id, e.target.value);
                }}
                className="touch max-w-[6.5rem] rounded-md border border-line bg-surface px-2 text-sm text-fg disabled:opacity-60 sm:max-w-[14rem]"
              >
                <option value="">Assistant</option>
                {choices.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                    {a.status === "draft" ? " (draft)" : ""}
                  </option>
                ))}
              </select>
            </label>
          )}
          {!showHistoryRail && (
            <IconButton label="History" onClick={() => setHistoryOpen(true)}>
              <History aria-hidden size={18} />
            </IconButton>
          )}
          {!dockedEvidence && (
            <IconButton label={evidenceOpen ? "Hide evidence" : "Show evidence"} active={evidenceOpen} onClick={() => setEvidenceOpen((o) => !o)}>
              <PanelRight aria-hidden size={18} />
            </IconButton>
          )}
        </div>

        {/* Older messages soften under the top edge instead of being cut off (React Bits Gradual Blur). */}
        <div className="relative min-h-0 flex-1">
        {!empty && !reduceMotion && (
          <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 z-10 h-10">
            <GradualBlur position="top" target="parent" height="2.5rem" strength={1.5} layers={4} curve="bezier" opacity={1} />
          </div>
        )}
        <div className="h-full overflow-y-auto">
          <div className="mx-auto w-full max-w-[760px] space-y-5 px-4 py-6 md:px-6">
            {schemaError && <ErrorNotice error={schemaError} />}

            {empty && noKnowledge && (
              <EmptyState
                title="No knowledge indexed yet"
                description="Answers need connected sources. Connect your first data source to start asking questions."
                action={
                  <Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-md bg-primary px-5 text-sm font-semibold text-on-primary">
                    Connect a source
                  </Link>
                }
              />
            )}

            {empty && !noKnowledge && (
              <EmptyHero
                greeting={greetingFor(user?.name, new Date().getHours())}
                live={orbState !== "idle"}
                composer={composerEl}
                busy={busy}
                onPick={(text, l) => {
                  setLang(l);
                  void send(text, { lang: l });
                }}
              />
            )}

            <div role="log" aria-live="polite" aria-label="Conversation" className="space-y-5">
              {items.map((item, idx) => (
                <motion.section
                  key={item.id}
                  className="space-y-3"
                  initial={reduceMotion ? false : { opacity: 0, y: 8 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ duration: 0.2, ease: "easeOut" }}
                >
                  <p className="ml-auto w-fit max-w-[85%] rounded-2xl bg-fg/[0.06] px-4 py-2.5 text-base text-fg">{item.query}</p>
                  {item.error ? (
                    <ErrorNotice
                      error={item.error}
                      onRetry={idx === items.length - 1 ? () => void send(item.query, { lang: item.lang as FreeVoiceLang }) : undefined}
                    />
                  ) : item.turn ? (
                    <AnswerCard
                      turn={item.turn}
                      lang={item.lang}
                      isLast={idx === items.length - 1}
                      feedback={feedback[item.id]}
                      selectedSource={evidencePanelOpen && evidenceTurnItem?.id === item.id && evidenceTab === "sources" ? evidenceSource : undefined}
                      onFeedback={(f) => setFeedback((prev) => ({ ...prev, [item.id]: f }))}
                      onOpenEvidence={(tab, i) => openEvidence(item.id, tab, i)}
                      onFollowUp={(t) => void send(t)}
                    />
                  ) : (
                    <div aria-busy="true" className="animate-pulse space-y-2 py-2 sm:pl-8">
                      <div className="h-3 w-2/3 rounded-md bg-fg/10" />
                      <div className="h-3 w-1/2 rounded-md bg-fg/10" />
                      <p className="sr-only">Thinking</p>
                    </div>
                  )}
                </motion.section>
              ))}
              {liveMode && live.active && (live.partial.query || live.partial.answer) && (
                <section aria-label="Live conversation in progress" className="space-y-2">
                  {live.partial.query && <p className="ml-auto w-fit max-w-[85%] rounded-2xl bg-fg/[0.06] px-4 py-2.5 text-base text-muted">{live.partial.query}</p>}
                  {live.partial.answer && <p className="max-w-[60ch] text-base leading-relaxed text-fg sm:pl-8">{live.partial.answer}</p>}
                </section>
              )}
              {pending && (
                <ActionCard
                  action={pending}
                  busy={busy || confirmingId === pending.proposal.id}
                  waitingForYou={waitingConfirm === pending.proposal.id}
                  onConfirm={() => {
                    // Only the Live session that issued a proposal can confirm it; any other proposal (typed earlier,
                    // restored after a reload, or made before Live started) goes through the regular confirm path.
                    if (liveMode && live.active && live.issued(pending.proposal.id)) {
                      setConfirmingId(pending.proposal.id);
                      live.uiConfirm(pending.proposal.id);
                    } else void send("yes", { display: "Yes, create the work order", forceText: true });
                  }}
                  onDiscard={() => {
                    if (liveMode && live.active && live.issued(pending.proposal.id)) live.uiDiscard(pending.proposal.id);
                    setProposalId("");
                    setWaitingConfirm("");
                  }}
                  onRecheck={recheckConflicts}
                />
              )}
            </div>
            <div ref={endRef} className="h-px" />
          </div>
        </div>
        </div>

        {!heroMode && <div className="border-t border-line bg-canvas px-4 py-3 md:px-6">{composerEl}</div>}
      </section>

      {!sheetEvidence && evidencePanelOpen && (
        <aside aria-label="Evidence" className="min-h-0 border-l border-line">
          {evidencePanel(dockedEvidence ? undefined : () => setEvidenceOpen(false))}
        </aside>
      )}

      <Sheet open={sheetEvidence && evidenceOpen} onClose={() => setEvidenceOpen(false)} title="Evidence" side={size === "compact" ? "bottom" : "right"}>
        {evidencePanel()}
      </Sheet>
      <Sheet open={!showHistoryRail && historyOpen} onClose={() => setHistoryOpen(false)} title="History" side={size === "compact" ? "bottom" : "right"}>
        {historyRail}
      </Sheet>
    </div>
  );
}

function newItemId(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
}
