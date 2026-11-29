# Voice-first industrial ops UX with HITL confirm and evidence grounding (2023–2026)

## What IA works when voice is primary but operators also need a console (graph, connectors, actions)?

### Takeaway
Treat voice as the **intent and narration channel** and the console as the **spatial / structured work surface**—one primary home (ops console) with a persistent, collapsible voice layer—not two competing apps. Progressive disclosure and conversation-vs-UI division of labor are the durable IA rules across Google Connected Apps, Gemini Live’s 2026 redesign, industrial field UX, and GraphRAG explorers.

### Cited Findings
- Google Connected Apps guidelines (last updated 2026-10-28) prescribe complementary layers: use UI for direct manipulation (maps, structured options, multi-field forms); use conversation for open-ended intent, synthesis, and exploratory queries. Progressive disclosure: start with the most compact display (inline card/carousel), reveal secondary details on demand (“Show more”), escalate to full screen only for deep exploration. — [Google Connected Apps design guidelines](https://developers.google.com/connected-apps/mcp/guidelines)
- Same guidelines: inline cards for status updates, confirmations, simple data, quick actions that continue the conversation; full screen for dense browsing, interactive maps/diagrams, dashboards and data-heavy workflows. Avoid replicating a full standalone web app inside the host, multi-layered drill-ins, nested scrolling, and automatic external redirects. — [Google Connected Apps design guidelines](https://developers.google.com/connected-apps/mcp/guidelines)
- Gemini Live’s older fullscreen voice UI “took up the entire screen and didn’t provide much visual value” (waveform only); the Neural Expressive redesign collapses voice into a floating pill/orb so spoken responses, images, and actions appear on screen while conversation stays live—enabling multitasking and export/copy without ending the session. — [Android Central, June 2026](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live); [9to5Google floating pill redesign](https://9to5google.com/2026/02/28/gemini-live-floating-redesign/)
- Industrial agent UX guidance argues chat and task cards should coexist by role: specialists use evidence pages paired with chat for follow-ups; frontline acceptance uses structured task cards with explicit buttons; “next action buried in a long chat” is the anti-pattern vs “confirm object first, then accept task.” — [BestHub Industrial Agent UX, Nov 2026](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)
- KNOWNET (IEEE TVCG 2024) separates Text Dialogue, Graphical Explorer, and Navigator: graph is not updated simultaneously with every token because size/latency and dual monitoring overwhelm users; entities in text highlight into the graph; relation quality labeled support / relevant / unsure. — [KNOWNET abstract & visual interface](https://doi.org/10.1109/tvcg.2024.3456364)
- NN/g progressive disclosure: show only the most important options first; secondary on request; >2 disclosure levels typically hurt usability; what appears on the initial display signals importance. — [NN/g Progressive Disclosure](https://www.nngroup.com/articles/progressive-disclosure/)
- Delfers industrial voice-copilot guidance: resolve site/line/shift/time context before answering; voice changes how the request is expressed, not who is authorized; actions must use the same role checks, approvals, and audit trails as other interfaces. — [Delfers, Aug 2026](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask)

### Inferences
- **RippleOps IA to copy:** Single home = **ops console** (graph + connectors + live plant context). Voice is a **persistent overlay / session rail** (pill → expanded transcript) that proposes into the console—not a second “home” chat app. Connectors/admin stay in a secondary disclosure or tenant settings, not competing with Ask.
- **Division of labor:** Voice = ask, narrate, propose, read-back. Console = inspect graph paths, bind evidence nodes, edit action payloads, confirm writes. Mirrors Google’s conversation vs direct-manipulation split.
- **Staged disclosure for ops flows:** Ask → context chip (site/line/asset) → spoken summary + evidence chips → action tray → confirm. Do not put connectors, graph explorer, and pending actions all as peer primary nav destinations.

### Gaps
- No public, peer-reviewed 2023–2026 study specifically A/B testing “voice-primary + industrial graph console” IA for multi-tenant plant ops products; industrial sources are vendor guidelines and practitioner synthesis rather than controlled plant trials.
- Limited primary documentation of how Siemens/Rockwell productize *AI copilots* inside HMI (Beckhoff TwinCAT CoAgent mentions voice + commands, but deep UX specs were not retrieved).


## How do products show evidence/citations without cluttering the first viewport?

### Takeaway
Lead with a **short spoken/visual answer** and **compact evidence affordances** (chips, count, support labels); put passage/PDF/graph detail in a secondary panel, “Show more,” or full-screen explorer. Never dump raw retrieval payloads into the first viewport.

### Cited Findings
- Google Connected Apps: progressive disclosure from compact card → Show more → full screen; clamp titles 1–2 lines, body 2–3 lines, max 1 primary + 1 secondary CTA; use `aria-live` for expanding rows; clamp long text 3–5 lines with accessible “Read more.” — [Google Connected Apps design guidelines](https://developers.google.com/connected-apps/mcp/guidelines)
- Delfers: “Make citations conversational”—user hears a concise summary while the UI also shows supporting alarms, trends, work orders, procedures, or images so voice is not a black box. — [Delfers, Aug 2026](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask)
- Kotaemon / GraphRAG UI pattern: chat panel + separate **Info Panel** for citations/evidence; PDF preview in a **modal** with relevance scores and text highlighting—not inline full documents in the answer. — [DeepWiki kotaemon UI](https://deepwiki.com/jingmingcn/graphrag-ui/4-user-interface); [BestHub Kotaemon overview](https://www.besthub.dev/articles/hot-open-source-rag-tool-for-document-chat-graphrag-multimodal-qa-complex-reasoning-4063a0aff189)
- KNOWNET: progressive graph visualization bridges past inquiries, current query, and next-step recommendations; relation credibility encoded as support / relevant / unsure (dashed lines for unsure)—validation without flooding the dialogue. — [KNOWNET](https://doi.org/10.1109/tvcg.2024.3456364)
- Industrial field UX: first screen must identify object/location/batch/time and responsibility; **critical constraints must not be hidden in collapsible sections**; candidate causes must be labeled unverified; evidence for accountability must remain visible even when other detail is layered. — [BestHub Industrial Agent UX](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)
- NN/g: presence on the initial display signals importance—so bury only rare detail, never the judgment-critical evidence. — [NN/g Progressive Disclosure](https://www.nngroup.com/articles/progressive-disclosure/)
- VSight Nova industrial copilot marketing: multimodal grounding via voice, photo of alarm/nameplate, typed follow-up, and machine QR so answers start from that machine’s sources. — [VSight Nova](https://vsight.io/nova/)

### Inferences
- **RippleOps evidence ladder (copy):** (1) Answer line + confidence/refusal; (2) 2–4 evidence chips (alarm ID, WO, procedure, sensor window) with support/relevant/stale labels; (3) side Evidence drawer or graph path highlight; (4) full document/trend only on demand.
- **Do not clutter first viewport with:** full GraphRAG community reports, raw JSON tool args, long citation dumps, or simultaneous live graph animation during speech.
- **Must stay first-viewport when judgment-critical:** ambiguous asset, stale data warning, missing procedure, unverified candidate cause—per industrial UX and Delfers refusal guidance.

### Gaps
- Few production industrial products publish screenshots/specs of citation density A/B results; Kotaemon and KNOWNET are research/open-source proxies, not plant-floor validated UIs.
- No strong public guidance on optimal chip count for glove/noisy environments beyond general “keep critical constraints visible.”


## Where should confirm / read-back live (inline banner vs modal vs dedicated Actions)?

### Takeaway
Calibrate friction to blast radius: **spoken read-back + inline confirm card** for most governed writes; **blocking modal / dedicated Actions queue** only for irreversible, hazardous, multi-tenant, or cross-role actions; never ask twice; never confirm with vague “Are you sure?”

### Cited Findings
- OpenAI Realtime voice prompting (gpt-realtime-2): define confirmation boundaries before write actions; high eagerness for read-only, low for writes/external effects; for write tools—summarize intended action, key consequence, ask confirmation, **do not call until user clearly confirms**; confirm high-precision identifiers digit-by-digit before tools; only claim completion after tool success; avoid raw errors. — [OpenAI Prompting Realtime models](https://developers.openai.com/api/docs/guides/voice-prompting)
- OpenAI Realtime cookbook: tool-call **preambles** mask latency (“I’ll check that…”); separately, unnecessary confirmation before *obvious* tool calls harms UX—prompt can say “do not ask for confirmation” for proactive safe reads. — [Realtime Prompting Guide](https://developers.openai.com/cookbook/examples/realtime_prompting_guide)
- Siemens Industrial Experience conversational design: industrial chatbots must confirm consequential changes; **ask for confirmation only once**, pairing warnings/consequences in the same step; don’t imply distrust via redundant confirms. — [Siemens IX Confirming requests](https://ix.siemens.io/docs/guidelines/conversational-design/designing-conversations/confirming-request)
- Siemens warning messages: heading (why) + description (consequences) + instructions (actions); **avoid “Are you sure?”**; reuse verbs on buttons; use for genuine risk only. — [Siemens IX Warning messages](https://ix.siemens.io/docs/guidelines/language/messaging/warning-messages)
- MUI X Chat Tool Approval: stream pauses at `approval-requested`; built-in approval can live **inside the collapsible tool widget**; `ChatConfirmation` is a **prominent inline, non-modal** group in the message flow (not `alertdialog`); wrap in a true modal only when blocking confirmation is required. — [MUI X Tool Approval](https://mui.com/x/react-chat/ai-and-agents/tool-approval/)
- Agentic UI pattern literature: action **trays** (structured preview of steps/targets/impact, editable) near work context; soft confirm for reversible; stronger friction for send/delete/charge/permissions; batch low-risk steps, isolate irreversible gates; avoid confirmation fatigue. — [Visual UIX Agentic UI Patterns](https://www.visualuix.com/en/blog/ai-uiux-design/agentic-ui-patterns-action-trays-confirmations-and-recovery-when-ai-acts-for-users)
- LangChain HITL frontend: interrupt payload can render inline in transcript, in a review queue, admin dashboard, or blocking modal; approve should be easiest path; durable pause across refresh. — [LangChain Human-in-the-Loop](https://docs.langchain.com/oss/python/langchain/frontend/human-in-the-loop)
- Rockwell FactoryTalk: alarm **Acknowledge with Comment** uses a dialog with Cancel (safer than irreversible double-click Acknowledge); alarm **banner** for awareness vs Summary for deep work—banner is not the place for complex side effects. — [Rockwell Alarm Banner properties](https://www.rockwellautomation.com/en-tr/docs/factorytalk-services-platform/17-00/factorytalk-services-platform-help-ditamap/factorytalk-alarms-and-events-help/alarm-and-event-banner/configure-the-alarm-banner/alarm-banner-prop-general.html)
- Siemens WinCC: alarm acknowledgment is logged operator processing of a state (ACK button / alarm view / keys)—distinct from command confirmation dialogs for process changes. — [Siemens WinCC acknowledging alarms](https://docs.tia.siemens.cloud/r/en-us/v21/working-with-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/principles-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledgement-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledging-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional)
- Industrial agent UX: voice can **record** but must not replace execution authorization; verify critical transcription (object, negation, numbers, units); “zero-click” must not turn ambient speech into an execution permit. — [BestHub Industrial Agent UX](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)
- Delfers: human approval for governed actions; separate information retrieval from authority to issue process commands. — [Delfers](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask)
- Google Connected Apps: inline cards for quick confirmations; **avoid modals** inside MCP apps—escalate to full screen instead; expose primary actions as explicit buttons, not buried menus. — [Google Connected Apps](https://developers.google.com/connected-apps/mcp/guidelines)

### Inferences
- **RippleOps confirm placement matrix (copy):**
  | Risk | Spoken | Visual | Where |
  |---|---|---|---|
  | Read / propose draft | Optional preamble | Evidence chips | Chat/rail |
  | Reversible tenant write (tag, draft WO) | Short summarize + “confirm?” | Inline action card (Approve / Edit / Deny) | In thread + Action tray |
  | Irreversible / hazardous / cross-tenant | Explicit consequence + digit/ID read-back | Blocking modal or dedicated **Actions** inbox | Actions surface + audit |
  | Alarm awareness | Optional | Banner | Banner ≠ authorize process change |
- Prefer **one** confirm that includes consequence (Siemens), with buttons named after the verb (“Create work order”, “Cancel”).
- Keep a durable **Actions** queue for multi-tenant plant ops so pending confirms survive navigation, refresh, and handoff—LangChain-style interrupt durability.
- Voice “yes” alone is insufficient server-side: mirror OpenAI’s “only say completed after tool success” and industrial role/audit requirements.

### Gaps
- No consensus industrial standard for whether plant-floor voice confirms must be dual-channel (voice + touch) under ISA/IEC 62443; Delfers cites 62443 as context only, not a UX mandate.
- OpenAI docs optimize consumer/enterprise voice agents, not SIL/safety-rated control; product must keep certified control paths out of the LLM.


## Patterns from Gemini Live, OpenAI Realtime, industrial copilots, and plant maintenance UX?

### Takeaway
Production voice agents converge on: **preamble for latency**, **risk-tiered tool eagerness**, **exact-entity read-back**, **visual transcript + compact chrome** (Gemini), and **task/object-first industrial cards** with evidence and explicit ownership—while HMI vendors keep alarm ack and process-command confirm as separate concepts.

### Cited Findings
- **OpenAI Realtime:** Preambles as short spoken updates before tool use/reasoning; skip preambles on simple answers and user confirm/correct turns; tool eagerness table (read vs write); exact identifier capture and confirmation; recovery without raw errors; don’t invent tools. — [OpenAI voice prompting](https://developers.openai.com/api/docs/guides/voice-prompting)
- **Gemini Live (2026):** Voice chrome shrinks to pill/orb; content (text/images) becomes the viewport; interrupt → transcript with like/dislike/copy/export; multitask while Live continues; older fullscreen waveform-only UI was low value. — [Android Central](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live); [9to5Google](https://9to5google.com/2026/02/28/gemini-live-floating-redesign/)
- **Google Connected Apps:** App UI vs conversation division of labor; progressive disclosure; visible primary controls; hand off regulated/security-sensitive flows with explicit external-link affordance. — [Google guidelines](https://developers.google.com/connected-apps/mcp/guidelines)
- **NN/g voice signifiers (classic, still cited in 2020s LLM VUI writing):** explicit cues for irreversible actions; guess-and-confirm; progressive disclosure of secondary voice options; sequential prompts over long lists. — [NN/g Audio Signifiers](https://www.nngroup.com/articles/audio-signifiers-voice-interaction/)
- **Industrial copilots:** Dovient Sitara—answers carry sources and pause for approval on critical items; VSight Nova—voice/photo/QR grounded answers; Delfers—context resolution, conversational citations, refusal on stale/ambiguous data; BestHub—task cards, microinteraction honesty, offline state honesty. — [Dovient](https://dovient.com/ai-copilot); [VSight Nova](https://vsight.io/nova/); [Delfers](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask); [BestHub](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)
- **Plant HMI:** Siemens conversational confirm-once + consequence warnings; Rockwell banner vs summary; WinCC alarm ACK as logged noticing, not a substitute for change-control confirmation. — [Siemens confirming requests](https://ix.siemens.io/docs/guidelines/conversational-design/designing-conversations/confirming-request); [Siemens warnings](https://ix.siemens.io/docs/guidelines/language/messaging/warning-messages); [Rockwell banner](https://www.rockwellautomation.com/en-tr/docs/factorytalk-services-platform/17-00/factorytalk-services-platform-help-ditamap/factorytalk-alarms-and-events-help/alarm-and-event-banner/configure-the-alarm-banner/alarm-banner-prop-general.html); [WinCC ACK](https://docs.tia.siemens.cloud/r/en-us/v21/working-with-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/principles-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledgement-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledging-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional)
- **Beckhoff TwinCAT CoAgent:** natural voice input plus direct TwinCAT command/visualization access for ops error analysis—vendor claim of voice-to-system path (implies strong need for HITL gating in any similar product). — [Beckhoff TF1700](https://www.beckhoff.com/en-us/products/automation/twincat/tfxxxx-twincat-3-functions/tf1xxx-system/tf1700.html)

### Inferences
- **Ask → evidence → propose → confirm flow for RippleOps:**
  1. **Ask** (voice): resolve tenant/site/line/asset context; preamble if lookup will take time.
  2. **Evidence**: spoken 1–2 sentence finding + chips; drawer/graph for inspect.
  3. **Propose**: action tray with editable fields, blast-radius label, links to affected objects.
  4. **Confirm**: once, with consequence; voice + explicit UI control; audit log; completion only after tool success.
- **Single vs dual surface:** Prefer **console-primary + voice overlay** (Gemini-like). Dual equal homes (Chat app vs Console app) recreate “two homes” confusion. Optional: dedicated Actions inbox as *subsurface*, not a third home.
- Copy Gemini’s “content over chrome,” OpenAI’s risk-tiered tools, Siemens’ confirm-once + consequence copy, industrial object-first cards.

### Gaps
- Gemini Live and OpenAI Realtime are consumer/general developer platforms; plant PPE/noise constraints come mainly from secondary industrial UX articles, not those vendors’ docs.
- TwinCAT CoAgent and similar vendor pages lack detailed HITL UX flows in public docs retrieved here.


## Anti-patterns: dual homes, buried confirm, raw JSON, fake progress — and what RippleOps should avoid

### Takeaway
Avoid competing primary destinations, confirmations lost in chat history, exposing tool JSON, and optimistic “done” states; industrial sources especially flag conflating local save / submit / accepted / cleared, and treating voice transcription as authorization.

### Cited Findings
- BestHub explicitly contrasts “next action buried in a long chat” vs object-first task acceptance; warns against premature success ticks when status is still pending verification; offline: don’t label “Saved locally” as “Submitted”; separate draft / server received / awaiting review. — [BestHub Industrial Agent UX](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)
- OpenAI: do not expose raw tool errors; do not claim action completed before tool success; don’t use filler preambles that fake progress; don’t call write tools without confirmation. — [OpenAI voice prompting](https://developers.openai.com/api/docs/guides/voice-prompting)
- Google Connected Apps avoid list: dropdowns/popovers that clip, nested scrolling, multi-layer drill-in, lengthy processes beyond display mode, standalone web apps in the host, under-delivering teaser cards, automatic redirects, burying actions in menus, modals in MCP cards. — [Google Connected Apps](https://developers.google.com/connected-apps/mcp/guidelines)
- Siemens: don’t ask confirmation more than once; don’t use vague “Are you sure?”; don’t shout with ALL CAPS warnings. — [Siemens confirming](https://ix.siemens.io/docs/guidelines/conversational-design/designing-conversations/confirming-request); [Siemens warnings](https://ix.siemens.io/docs/guidelines/language/messaging/warning-messages)
- Visual UIX: burying plan/scope/side effects only in chat history causes over-trust or refusal; confirmation fatigue from gating every micro-step. — [Visual UIX](https://www.visualuix.com/en/blog/ai-uiux-design/agentic-ui-patterns-action-trays-confirmations-and-recovery-when-ai-acts-for-users)
- MUI: raw streaming tool input exists as `input-streaming` state for developers—but product UX should present human-readable approval cards, not leave operators in JSON. — [MUI Tool Approval](https://mui.com/x/react-chat/ai-and-agents/tool-approval/)
- Delfers: confident answers on incomplete context are more dangerous than refusal; voice must not bypass permissions. — [Delfers](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask)
- Rockwell: irreversible Acknowledge-on-double-click without Cancel is a known hazard pattern; Acknowledge with Comment provides Cancel. — [Rockwell Alarm Summary behavior](https://www.rockwellautomation.com/en-ca/docs/factorytalk-services-platform/6-60/factorytalk-services-platform-help-ditamap/factorytalk-alarms-and-events-help/alarm-and-event-summary/set-alarm-and-event-summary/alarm-summary-prop-behavior.html)

### Inferences
- **RippleOps anti-pattern checklist (avoid):**
  - **Dual homes:** equal-weight Chat and Console as two “start here” destinations.
  - **Buried confirm:** Approve only as a chat bubble scrolled off-screen; no Actions queue / sticky tray.
  - **Raw JSON / tool dump:** showing function args, stack traces, or retrieval chunks as the primary answer.
  - **Fake progress:** skeleton forever, “Working…” with no cancel, or “Done” before server ACK.
  - **Confirm theater:** confirming every read; double-confirming the same write; “Are you sure?” with no consequence.
  - **Voice as permit:** executing on ASR without object/ID verification and role check.
  - **Evidence theater:** collapsible “sources” that hide stale/ambiguous warnings needed for the next judgment.
  - **Alarm/control conflation:** treating alarm ACK UX as sufficient for process command authorization.

### Gaps
- “Dual homes” is a synthesis label used for RippleOps mapping; sources describe the failure modes (fullscreen voice vs content; chat-buried next action; standalone web app in host) but rarely use that exact phrase.
- Limited published metrics (error rates, time-to-confirm) for these anti-patterns in multi-tenant plant SaaS specifically.


## RippleOps actionable flow recommendations (synthesis)

### Takeaway
Ship a **console-primary, voice-overlay** product with a strict **Ask → Evidence → Propose → Confirm** pipeline, risk-tiered HITL, and progressive evidence disclosure—copying OpenAI/Siemens confirm discipline and Gemini/Google compact chrome, while rejecting chat-as-HMI and raw agent internals.

### Cited Findings
- Findings above from OpenAI, Google, Siemens IX, NN/g, Delfers, BestHub, KNOWNET/Kotaemon, MUI, Rockwell, and Gemini Live coverage collectively support this synthesis (see URLs in prior sections).

### Inferences
1. **IA:** One home = Plant Ops Console (graph + live context). Voice rail always available; Connectors/Admin secondary. Actions = durable subsurface for pending HITL.
2. **First viewport:** Context chip (tenant/site/line/asset) + answer + 2–4 evidence chips + primary CTA. Graph detail and PDFs on demand.
3. **Confirm:** Inline card for routine governed writes; modal or Actions inbox for high blast-radius; spoken read-back of IDs/amounts; confirm once with consequence verbs; server-authoritative completion.
4. **Copy:** Gemini compact voice chrome; OpenAI preamble + tool eagerness; Siemens confirm-once + warning template; industrial object-first task cards; GraphRAG side evidence panel + support labels.
5. **Avoid:** Dual homes, buried confirms, raw JSON, fake Done, voice-as-authorization, hiding critical uncertainty.

### Gaps
- Final visual layout for RippleOps still needs product-specific validation with glove/noise/multi-tenant role tests; research here is pattern mapping, not a completed usability study.
