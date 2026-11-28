# Voice agents and conversational tool-calling architectures (2025–2026)

## What are current patterns for voice agents (Web Speech, Gemini Live, OpenAI Realtime, Amazon Nova Sonic, etc.)?

### Takeaway
Production stacks cluster into three patterns: (1) free/cascaded browser Web Speech + text LLM, (2) paid speech-to-speech realtime models (OpenAI Realtime, Gemini Live, Amazon Nova Sonic) with native barge-in and tool events, and (3) cascaded STT→LLM→TTS pipelines optimized for modularity. Realtime models win on turn-taking latency and interruption; cascaded/Web Speech win on cost control, auditability of text intermediates, and vendor lock-in avoidance.

### Cited Findings
- The Web Speech API has two parts: `SpeechRecognition` (ASR) and `SpeechSynthesis` (TTS); recognition may run on-device or via a remote browser service, and on-device packs can be checked/installed via `SpeechRecognition.available()` / `install()`. — [MDN Web Speech API](https://developer.mozilla.org/en-US/docs/Web/API/Web_Speech_API)
- Browser SpeechRecognition/SpeechSynthesis are free (no API key); cloud speech (e.g., Azure Speech) is more powerful/flexible but paid; Microsoft’s Azure Samples RAG chat offers both paths so teams can choose. — [Microsoft Tech Community, Jan 14 2025](https://techcommunity.microsoft.com/blog/azuredevcommunityblog/add-speech-input--output-to-your-app-with-the-free-browser-apis/4358834)
- Speech Recognition API support is partial in Chrome/Safari (~88.8% global with partial), disabled by default in Firefox, and not supported in many Edge builds per caniuse. — [Can I use: Speech Recognition API](https://caniuse.com/speech-recognition)
- OpenAI recommends Realtime API for conversational voice needing barge-in, low first-audio latency, natural turn-taking, and realtime tool use; browser flow uses ephemeral client secrets + WebRTC (or WebSocket server-side). — [OpenAI Realtime getting started](https://developers.openai.com/api/docs/guides/realtime)
- OpenAI made Realtime API generally available Aug 28, 2025 with `gpt-realtime`, remote MCP servers, image input, and SIP phone calling; ComplexFuncBench audio function-calling score improved to 66.5% from 49.7% (Dec 2024 model). — [OpenAI: Introducing gpt-realtime](https://openai.com/index/introducing-gpt-realtime/)
- OpenAI Realtime pricing for `gpt-realtime` audio: $32 / 1M audio input tokens ($0.40 cached) and $64 / 1M audio output tokens (20% cheaper than prior preview rates of $40/$80). — [OpenAI gpt-realtime announcement](https://openai.com/index/introducing-gpt-realtime/); [OpenAI pricing](https://developers.openai.com/api/docs/pricing); [gpt-realtime model card](https://developers.openai.com/api/docs/models/gpt-realtime)
- Current OpenAI pricing tables also list `gpt-realtime-2.1` / `gpt-realtime-2` at same $32/$64 audio rates, and mini variants at $10/$20 audio. — [OpenAI pricing](https://developers.openai.com/api/docs/pricing)
- Gemini Live supports function calling and Google Search as tools; Live API does **not** auto-execute tools—client must `send_tool_response`. Async/non-blocking function calling is supported on `gemini-3.8-live` (required on extended-thinking); `gemini-3.1-flash-live-preview` is synchronous-only. — [Gemini Live tool use](https://aistudio.google.com/docs/live-api/tools)
- Amazon Nova Sonic is a speech-to-speech foundation model via Bedrock `InvokeModelWithBidirectionalStream`; continuous bidirectional audio, concurrent ASR transcripts, tool-use events, text, and audio chunks. — [Amazon Nova Sonic (v1 userguide)](https://docs.aws.amazon.com/nova/latest/userguide/speech.html)
- Nova 2 Sonic model ID `amazon.nova-2-sonic-v1:0` launched Dec 2, 2025; input 16 kHz PCM, output 24 kHz PCM in getting-started samples; supports turnDetectionConfiguration endpointingSensitivity. — [Bedrock model card Nova 2 Sonic](https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-amazon-nova-2-sonic.html); [Nova 2 Sonic getting started](https://docs.aws.amazon.com/nova/latest/nova2-userguide/sonic-getting-started.html)
- Nova 2 Sonic supports async tool calling, RAG grounding, graceful interruption, noise robustness, and multilingual voices including English (US/UK/India/Australia), Hindi, French, Italian, German, Spanish, Portuguese; polyglot Tiffany/Matthew can code-switch across supported languages. — [Nova 2 conversational speech](https://docs.aws.amazon.com/nova/latest/nova2-userguide/using-conversational-speech.html); [Nova 2 language support](https://docs.aws.amazon.com/nova/latest/nova2-userguide/sonic-language-support.html)
- Twilio describes the still-common **cascaded** architecture as STT → LLM → TTS (“Cascaded Voice Agent Architecture”), contrasting it with speech-to-speech models that stay in one latent space with no intermediate text. — [Twilio: Core Latency in AI Voice Agents, Nov 17 2025](https://www.twilio.com/en-us/blog/developers/best-practices/guide-core-latency-ai-voice-agents)

### Inferences
- For industrial operator assistants: free Web Speech is a viable prototype/offline-ish path but weak on noisy plant floors, Firefox/Edge coverage, and low-latency barge-in; paid S2S (Realtime / Live / Nova Sonic) is the production pattern when hands-busy operators interrupt mid-instruction.
- Cascaded pipelines remain preferable when you must log exact transcripts for SOP compliance, inject typed retrieval context before generation, or swap STT/TTS vendors independently—at the cost of higher mouth-to-ear latency.
- Free vs paid: Web Speech = $0 API cost but variable quality/privacy (may hit remote browser ASR); OpenAI Realtime audio tokens are explicitly metered; Bedrock Nova Sonic is AWS-metered (usage-based, not free).

### Gaps
- No primary-source published $/minute or token pricing for Gemini Live or Nova Sonic captured in this pass (OpenAI pricing was explicit; AWS/Google rate cards not fetched in full).
- Limited independent head-to-head latency benchmarks across Realtime vs Live vs Nova Sonic under identical network/noise conditions—vendor claims dominate.

---

## How do tool calls map to retrieval and actions; what latency budgets are cited for turn-taking?

### Takeaway
Tools split into **retrieval** (read-only, preferably non-blocking/async with spoken progress) vs **actions/mutations** (blocking or approval-gated). Human conversational median turn gap is ~200 ms; production cascaded agents commonly target ~0.9–1.4 s mouth-to-ear; speech-to-speech + streaming overlap aims closer to human rhythm. Tool turns need explicit acknowledgment policies because tool latency sits outside the core budget.

### Cited Findings
- OpenAI Realtime: attach `function` tools (app executes, returns `function_call_output`) or `mcp` tools (API executes remote MCP); tools via `session.tools` or per-response `response.tools`; MCP supports optional `require_approval` with `mcp_approval_request` / `mcp_approval_response`. — [OpenAI Realtime with tools](https://developers.openai.com/api/docs/guides/realtime-mcp)
- OpenAI GA Realtime adds async function calling so long-running tools do not disrupt the session; model can continue while awaiting results (placeholder responses like “I'm still waiting on that”). — [OpenAI developer notes on Realtime API](https://developers.openai.com/blog/realtime-api); [OpenAI gpt-realtime announcement](https://openai.com/index/introducing-gpt-realtime/)
- Gemini Live: `NON_BLOCKING` (default when unset on Agent Platform) for read-only/background; `BLOCKING` for irreversible ops (payments, bookings); response scheduling `SILENT` | `WHEN_IDLE` | `INTERRUPT`. Client must not block the receive loop on slow tools. — [Google Cloud: Live API async function calling](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/live-api/asynchronous-function-calling); [Gemini Live tools](https://aistudio.google.com/docs/live-api/tools)
- **Source conflict:** Google AI Studio Live tools page states function calling “executes sequentially by default” (pauses until results), while Cloud Agent Platform docs state “all function calls are non-blocking by default.” Teams should treat `behavior` as explicit config and verify what their SDK/framework sends. — [Gemini Live tools](https://aistudio.google.com/docs/live-api/tools); [Cloud async function calling](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/live-api/asynchronous-function-calling)
- Nova 2 Sonic: define tools in `promptStart` via `toolConfiguration`; model emits `toolUse` events; app returns results; supports async tool calling and `toolChoice` of auto/any/specific tool; can force a knowledge-base tool before responding. — [Nova 2 Sonic tool configuration](https://docs.aws.amazon.com/nova/latest/nova2-userguide/sonic-tool-configuration.html)
- Human median question–answer transition ~200 ms across 10 languages (Stivers et al., 2009); Picovoice frames this as the conversational bar users subconsciously expect. — [Picovoice: Voice UX latency, turn-taking, barge-in](https://picovoice.ai/guide/voice-agents/voice-ux-latency-turn-taking/)
- Twilio (Nov 2025) launch benchmarks for cascaded agents: Mouth-to-Ear Turn Gap target **1,115 ms** (upper **1,400 ms**); Platform Turn Gap **885 / 1,100 ms**; component targets STT 350/500, LLM TTFT 375/750, TTS TTFB 100/250 ms. — [Twilio Core Latency guide](https://www.twilio.com/en-us/blog/developers/best-practices/guide-core-latency-ai-voice-agents)
- Latency budget should measure caller-visible response time = first audible agent audio − end of caller utterance; stages overlap (streaming ASR, speculative LLM, streaming TTS)—do not naively sum serial stage times. — [NextLevel.ai: Measuring Voice AI Latency](https://nextlevel.ai/blog/voice-ai-latency/); [Picovoice latency chapter](https://picovoice.ai/guide/voice-agents/voice-ux-latency-turn-taking/)
- NextLevel.ai explicitly warns against universal vendor “0.8 s” style targets; budgets must be use-case specific (scheduling confirm vs complex tool turn). — [NextLevel.ai latency](https://nextlevel.ai/blog/voice-ai-latency/)
- For slow tools: emit short truthful acknowledgments (“I'm checking that now”) tied to real system state after a fixed orchestrator threshold; cancel pending generation/tools on barge-in. — [Picovoice](https://picovoice.ai/guide/voice-agents/voice-ux-latency-turn-taking/); [Gemini async FC progress prompts](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/live-api/asynchronous-function-calling)
- Enterprise voice RAG pipeline: query formulation → hybrid retrieval (dense + BM25) → rerank small top-k → provenance-tagged grounding → short speakable answer with streaming TTS; retrieval confidence below threshold → refusal/handover. — [Dilr: Voice AI RAG architecture](https://www.dilr.ai/blog/voice-ai-knowledge-base-rag-architecture-enterprise)
- Account/dynamic facts should come from live function calls (typed JSON), not vector RAG; model may only speak field values present in the tool response. — [Finn: RAG for production voice agents](https://www.hirefinn.ai/blog/rag-for-production-voice-agents-grounding-that-stops-hallucination-on-live-calls-93b4cd68)

### Inferences
- Map tools explicitly: `lookup_*` / `search_kb` / `get_machine_status` = NON_BLOCKING + WHEN_IDLE; `create_work_order` / `set_setpoint` / `acknowledge_alarm` = BLOCKING or out-of-band human confirm.
- Industrial budgets: quiet control-room headset may approach Twilio platform gaps; noisy plant floor will inflate VAD/endpointing—budget endpointing separately and expect acknowledgments on MES/SCADA round-trips.
- Retrieval should be a first-class tool with latency ceilings; force-tool / `toolChoice: any` patterns (Nova) help prevent ungrounded SOP answers.

### Gaps
- Few public industrial (OT/MES) voice-agent latency traces; telephony-centric numbers (Twilio) may understate plant Wi-Fi / radio latency.
- No reliable cited figure for speech-to-speech first-audio latency under tool-call turns across vendors in this pass.

---

## What UX states matter (listening, thinking, speaking, interrupted, awaiting confirm)?

### Takeaway
Trustworthy voice UX is a state machine, not an animation. Core states are idle → connecting → listening → thinking → speaking → (interrupted → listening) / awaiting confirm / error; barge-in must stop media and invalidate in-flight work immediately; confirmation is a distinct, high-signal state for irreversible actions only.

### Cited Findings
- orb-ui models lifecycle: `idle`, `connecting`, `listening`, `thinking`, `speaking`, `error`—maps to Vapi, ElevenLabs, LiveKit, Pipecat, OpenAI Realtime, Gemini Live; keep semantic state separate from volume/motion. — [orb-ui Voice Agent UI](https://orb-ui.com/docs/guides/voice-agent-ui)
- Support UX: keep orb on core states; show tool activity (“looking up an order”), muted, interrupted, human-handoff as **status labels**, not extra animation states; show visible confirmation before destructive/account-changing actions. — [orb-ui Voice AI Customer Support UI](https://orb-ui.com/docs/guides/voice-ai-customer-support)
- Voqal phase machine: idle, listening, transcribing, thinking, speaking; interrupt edge speaking→listening cancels speak task, stops player, sets listening **before** new transcript arrives; guard playback so abandoned turns never speak later. — [Voqal: voice UX design](https://www.voqal.ai/blog/voice-ux-design-best-practices)
- Barge-in spans media layer (stop/mute outbound, flush buffer) and logic layer (cancel LLM/TTS/unexecuted function calls); keep interrupted partial turn in history. Measure barge-in latency: first interrupting syllable → agent silence. — [Picovoice](https://picovoice.ai/guide/voice-agents/voice-ux-latency-turn-taking/)
- Eval metrics: talk-over (>300 ms overlap), early jump-in/false cutoff, missed barge-in (agent talks >500 ms or keeps old plan after caller cut-in). — [AI Evals: Turn-taking and barge-in](https://www.aievals.co/learn/voice-ai-evals/turn-taking-and-barge-in)
- Staged interruption: possible interruption (duck playback) → confirmed takeover (abort synthesis) → false alarm (restore); show listening/speaking/thinking/interrupted/reconnecting. — [JP Casabianca: Voice AI interruptions](https://jpcasabianca.com/journal/voice-ai-interruptions-feel-natural/)
- Confirmation tiering: reversible → act then brief spoken confirm + undo; irreversible → explicit approve first, gate outside the model; increase no-speech timeout when user must read a confirm card. — [Voqal](https://www.voqal.ai/blog/voice-ux-design-best-practices); [Violet: barge-in & confirmation](https://heyviolet.io/learn/voice-ux-barge-in)
- Endpointing ≠ VAD: combine acoustic + linguistic completeness + dialogue context; do not launch irreversible tools from unstable partial transcripts. — [Shivam Negi: latency/turn-taking](https://shivamnegi92.github.io/writing/voice-agent-latency/); [NextLevel.ai](https://nextlevel.ai/blog/voice-ai-latency/)

### Inferences
- For plant-floor HMIs: mandatory states are **listening**, **thinking/tooling** (with status: “querying historian”), **speaking**, **interrupted**, **awaiting confirm** (visual + verbal for write actions), **error/offline**.
- “Awaiting confirm” should extend endpointing timeouts and prefer tap/biometric over noisy verbal yes-only when PPE/noise is high.
- Never show `speaking` after barge-in cancel while queued audio drains—this is a common trust failure.

### Gaps
- Limited peer-reviewed HCI studies specific to industrial PPE / high-noise voice UX state design (most sources are consumer/contact-center product blogs).
- No standardized industry taxonomy for “awaiting confirm” vs “thinking” across major SDKs.

---

## How do teams keep answers grounded with citations while speaking?

### Takeaway
Spoken grounding uses **natural provenance phrases** plus **server-side citation audits**—not bracketed footnote IDs read aloud. Retrieval metadata rides with chunks; the model answers only from labeled context; confidence gates trigger refusal; dynamic facts come from tools, not the vector store.

### Cited Findings
- Voice-friendly citation patterns: “According to our return policy…”, “In section 3 of the employee handbook…”, temporal (“pricing update from January”), confidence qualifiers, explicit “I could not find…”; cite once at answer start; never over-cite. — [LiveKit Academy: Citation in spoken conversation](https://www.livekit-academy.com/courses/rag-external-data/citation-voice)
- Attach source metadata at ingestion; format context as `[Source N: doc, section, page]`; instruct LLM to cite naturally; store sources on turn metadata for audit; on empty retrieval, forbid answering from general knowledge as if from docs. — [LiveKit Academy](https://www.livekit-academy.com/courses/rag-external-data/citation-voice)
- Production voice RAG: hybrid retrieval + rerank tight top-k; if best candidate below threshold → grounded refusal/handover; chunks carry product/region/effective date for “as of your current tariff”-style speech and regulator audit. — [Dilr RAG architecture](https://www.dilr.ai/blog/voice-ai-knowledge-base-rag-architecture-enterprise)
- Static KB chunks ~200–400 tokens; rerank ~20→top 3; feed 2–3 chunks; “citation” for voice is often internal provenance + logging which chunk produced the spoken answer—not something the caller clicks. — [Finn grounding blog](https://www.hirefinn.ai/blog/rag-for-production-voice-agents-grounding-that-stops-hallucination-on-live-calls-93b4cd68)
- Per-turn grounding audit blocks: retrieved `chunks`, model `citations`, `confidence`, `tools`, latency/cost; voice uses same runtime as chat; citation audit verdicts: `ok`, `no_marker`, `orphan_marker`, `empty_retrieval`. — [Orbit: grounding citations](https://docs.orbit.devotel.io/agents/grounding-citations)
- Gemini Live can enable Grounding with Google Search in session config to reduce hallucinations (web grounding—not enterprise SOP grounding). — [Gemini Live tools](https://aistudio.google.com/docs/live-api/tools)
- Nova Sonic docs list “Knowledge grounding with enterprise data using RAG” as a first-class capability alongside function calling. — [Amazon Nova Sonic](https://docs.aws.amazon.com/nova/latest/userguide/speech.html)

### Inferences
- Industrial pattern: speak “Per LOTO procedure SOP-14 section 4.1…” once; log document id/version/rev/effective date server-side; show the same citation on the HMI transcript for operators who glance at a screen.
- Separate **procedure RAG** from **live plant state tools**; never let the model invent a pressure reading from docs.
- Prefer refusal + escalate to shift supervisor over fluent ungrounded advice on safety-critical topics.

### Gaps
- Sparse public case studies measuring spoken-citation comprehension/error rates on factory floors.
- Vendor “enterprise RAG” claims (Nova) lack open evaluation protocols for hallucination rate under interruption.

---

## What security practices apply (no freeform DB query from model, human-in-the-loop for mutations)?

### Takeaway
Treat model output as a **proposal**, not authority. Allow only typed/allowlisted tools; never freeform SQL from the model; gate irreversible writes with persisted, human-approved payloads re-checked at execution; use idempotency and atomic state transitions so retries cannot double-apply.

### Cited Findings
- AI writes should be proposals until explicit human confirm; re-check object/field/record permissions at confirmation time (TOCTOU); audit proposal + approval + permission check + execution. — [Governed: Human-in-the-Loop AI Writes](https://governed.dev/resources/human-in-the-loop-ai-writes)
- Vercel KB: show proposed action/resource/args; Approve/Deny; bind pending approval to authenticated user/tenant/conversation/tool call/validated args/expiry; never treat model text or client “approved” field as authorization; re-verify on execute; reject altered/expired/replayed approvals; idempotent external writes. — [Vercel: Add human approval](https://vercel.com/kb/prompts/add-human-approval-to-agent-actions)
- HITL gated by reversibility/blast radius: reads auto-run; world-changing writes wait; **confirm/execute non-divergence**—persist normalized validated input before confirm; execute that record, not a re-derived LLM plan; atomic pending→executed. — [Valdemir: HITL as control system](https://valdemird.com/learn/agentic-systems/human-in-the-loop/)
- Approval-bound transactional write: typed corrections against named records (no free-form SQL); deterministic policy ALLOW/DENY/REQUIRE_APPROVAL (no model in policy); approval bound to plan version; one transaction re-reads snapshot for drift, applies correction, writes completion key. — [Agentic Patterns: Approval-Bound Transactional Write](https://www.agentic-patterns.com/patterns/approval-bound-transactional-write)
- Gemini Live: mark irreversible tools `BLOCKING` so model cannot verbally confirm success before result; blocking calls cancelled on new user input ⇒ backends need idempotency. — [Cloud async function calling](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/live-api/asynchronous-function-calling)
- OpenAI Realtime MCP tools support `require_approval`; client must answer `mcp_approval_request` with `mcp_approval_response` before remote tool runs. — [OpenAI Realtime with tools](https://developers.openai.com/api/docs/guides/realtime-mcp)
- Violet: confirmation gate for consequential actions enforced **outside** the model—“nothing happens without your say.” — [Violet voice UX](https://heyviolet.io/learn/voice-ux-barge-in)
- Voqal: agent must not announce authentication method aloud (“confirm with Face ID”) when biometrics bind irreversible ops. — [Voqal UX](https://www.voqal.ai/blog/voice-ux-design-best-practices)
- IndicAgent-ASR prototype explicitly denies voice fund transfer and prompt-injection tools while allowing read tools (mandi, weather, e-health, balance)—safety as first-class module. — [IRO Journals: Language-Routed Speech-to-Action Framework, Nov 2026](https://irojournals.com/jucct/article/view/2479)

### Inferences
- Industrial mapping: `get_tag`/`search_sop` auto; `acknowledge_alarm` maybe confirm; `write_setpoint`/`start_motor`/`bypass_interlock` always HITL with persisted payload + role check + drift check against live PLC state.
- Tool schemas should expose enums and bounded numeric ranges (no raw query strings); backends map tool names to prepared statements/API methods.
- Voice increases social-engineering risk in shared control rooms—prefer visual confirm cards over spoken yes for mutations.

### Gaps
- Few OT-specific published standards tying voice agents to IEC 62443 / functional safety confirmation UX.
- Limited empirical data on verbal vs multimodal confirmation error rates under noise/PPE.

---

## Multilingual / code-switching considerations for Indic + English plant floors?

### Takeaway
Indic plant floors need **unified code-mixed ASR** (not separate monolingual engines), noise-robust models trained on telephony/field audio, vocabulary biasing for equipment/English jargon, and evaluation that scores code-switched WER separately. Nova Sonic natively supports Hindi + Indian English + code-switching for S2S; specialized Indic STT (Sarvam, Gnani, open models) matters more for cascaded stacks and languages beyond Hindi.

### Cited Findings
- Sarvam Saaras v3: single model for multilingual Indian speech with mid-sentence Hindi↔English / Tamil-in-English code-switching; emphasizes 8 kHz telephony noise, factory/street robustness; marketed for voice agents. — [Sarvam AI Speech to Text](https://www.sarvam.ai/speech-to-text)
- Gnani (June 2026): do not trust clean-corpus WER for production; build code-switching test sets; report code-mixed WER separately; Hindi–English noisy telephony: global clouds ~14–16% WER, Indic models ~11–14%, Gnani claims ~9% on their contact-center eval; document Devanagari vs Roman English-word convention. — [Gnani: Benchmark STT on Indian languages](https://www.gnani.ai/resources/research/how-to-benchmark-stt-api-indian-languages)
- Gama (open HF): realtime Indic+English code-mix (hi/mr/ta/ml); first chunk 60 ms; reported WER Hindi+English conversation 12.2%, Tamil+English read 19.1%, Malayalam+English read 21.3%. — [Hugging Face Thanushttk/gama](https://huggingface.co/Thanushttk/gama)
- NVIDIA Nemotron 3.5 ASR: recommended for realtime Hindi–English code-switched calls; auto language detection; chunk sizes 80–1120 ms via Riva. — [NVIDIA Nemotron ASR FAQ](https://perspectives.nvidia.com/nemotron-speech/task/faq/what-open-speech-models-handle-hindi-english-or-mandarin-english-code-switching/)
- IndicAgent-ASR paper: cascade with language/code-switch detection, Indic/English ASR routing, slot canonicalization, tool planning, safety filter, Indic TTS; VoiceAgentBench parameter filling 60.6% English vs 39.2% Indic (strongest ASR–LLM); dependent tool chains drop to 10.0% / 4.3%—tool success collapses on Indic ASR errors. — [IRO Journals IndicAgent-ASR](https://irojournals.com/jucct/article/view/2479)
- Amazon Nova 2 Sonic: Hindi `hi-IN` voices (kiara/arjun), English Indian `en-IN`, polyglot Tiffany/Matthew speak Hindi among other languages; docs claim code-switching within sentences and automatic language detection/switching. — [Nova 2 language support](https://docs.aws.amazon.com/nova/latest/nova2-userguide/sonic-language-support.html); [Nova 2 conversational speech](https://docs.aws.amazon.com/nova/latest/nova2-userguide/using-conversational-speech.html)
- OpenAI `gpt-realtime` marketed as better at switching languages mid-sentence and reading alphanumerics/disclaimers. — [OpenAI gpt-realtime](https://openai.com/index/introducing-gpt-realtime/)
- Web Speech `lang` follows `navigator.language`; on-device language packs via `available({langs, processLocally})`—Indic coverage depends on OS/browser packs, not enterprise plant vocabulary. — [MDN SpeechRecognition.available()](https://developer.mozilla.org/en-US/docs/Web/API/SpeechRecognition/available_static); [Microsoft free browser APIs](https://techcommunity.microsoft.com/blog/azuredevcommunityblog/add-speech-input--output-to-your-app-with-the-free-browser-apis/4358834)

### Inferences
- For Hindi+English plant floors, Nova Sonic or Realtime S2S may suffice for dialogue; for Tamil/Telugu/Kannada-heavy sites, plan a cascaded Indic STT front-end + tool-calling LLM.
- Evaluate on **in-plant recordings**: PPE mics, machine noise, code-mixed equipment tags (“conveyor two ka trip reset karo”); boost English SKUs/tag names.
- Tool argument extraction is the real risk: Indic WER errors destroy slot filling—add confirm-readback for identifiers (tag names, WO numbers) even when the action itself is a read.

### Gaps
- No public Nova Sonic / Gemini Live / OpenAI Realtime WER numbers specifically for plant-floor Indic code-switching under industrial SNR.
- Limited evidence on TTS quality for mixed Hinglish instruction delivery to operators wearing ear protection.
- Sarvam “streaming latency under 150 ms” appeared in search synthesis but was not verified as a precise published SLA in the fetched page body—treat as vendor marketing until confirmed.

---

## Cross-cutting architecture notes for industrial operator assistants

### Takeaway
Prefer speech-to-speech for hands-busy interruption UX; keep a typed tool layer with read/write separation and HITL on writes; ground spoken answers with natural SOP citations + audit logs; budget ~1 s cascaded or tighter S2S core latency plus acknowledgments for SCADA/MES tools; validate Indic code-switch ASR on real plant audio before trusting free Web Speech.

### Cited Findings
- Cascaded vs S2S tradeoff and Twilio ~1.1 s mouth-to-ear launch target. — [Twilio](https://www.twilio.com/en-us/blog/developers/best-practices/guide-core-latency-ai-voice-agents)
- Free browser path vs paid cloud speech. — [Microsoft Tech Community](https://techcommunity.microsoft.com/blog/azuredevcommunityblog/add-speech-input--output-to-your-app-with-the-free-browser-apis/4358834); [OpenAI pricing](https://developers.openai.com/api/docs/pricing)
- Noise robustness claimed by Nova Sonic and Indic STT vendors for real-world/factory conditions. — [Nova Sonic](https://docs.aws.amazon.com/nova/latest/userguide/speech.html); [Sarvam](https://www.sarvam.ai/speech-to-text)
- UX states + confirm-before-write + barge-in cancellation of stale tools. — [orb-ui](https://orb-ui.com/docs/guides/voice-agent-ui); [Picovoice](https://picovoice.ai/guide/voice-agents/voice-ux-latency-turn-taking/); [Vercel HITL](https://vercel.com/kb/prompts/add-human-approval-to-agent-actions)

### Inferences
- Recommended reference architecture for a plant operator assistant: headset/browser capture → (optional local VAD) → Realtime/Live/Nova session **or** Indic STT → allowlisted tools (`search_graph_sop`, `get_timeseries`, `propose_work_order`) → mutation bus requiring operator confirm on HMI → TTS/S2S speak with one spoken citation + parallel transcript panel.
- Cost control: prototype with Web Speech; production audio path paid; cache Realtime input tokens where supported; keep tool results out of audio token waste by returning compact typed JSON.

### Gaps
- No single open reference implementation tying graph-knowledge RAG + voice HITL + Indic code-switch for OT systems found in this research pass.
