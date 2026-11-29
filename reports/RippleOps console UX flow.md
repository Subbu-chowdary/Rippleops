# Unify ops under one shell

RippleOps should abandon dual homes and ship a **single console-primary shell with a persistent voice overlay**, so Ask, evidence, confirm, connectors, and conflicts share one session instead of competing start screens. The product audit already shows the fracture: `/home` (light Assistant, TTS on) versus `/app` (dark Overview), inverted mobile Ask/Home labels, Graph “Use in Ask” deep-links that VoiceConsole ignores, DocsUpload that stages filenames without uploading, Workflows progress that is a timeout animation, and Overview FLOW that omits Conflicts even though confirm is gated on unresolved `CONTRADICTS`. External research converges on the same remedy—voice as intent and narration, console as spatial work surface, progressive evidence disclosure, risk-tiered HITL, and Connect→Sync→Ready as distinct states—while P8 enterprise constraints demand that UX never silent-merge claims, never bury confirm, never treat OAuth “Connected” as graph-ready, and surface capacity rejection as an operator-visible failure rather than a hang. Significance is operational: plant operators cannot trust a voice agent that speaks a single SOP winner, claims sync is done while indexing, or hides Approve under Advanced. Impact is a concrete IA, four end-to-end journeys, a keep/merge/redesign/cut screen map, and a P0–P2 ship plan whose acceptance criteria enforce confirm-gated writes, dual-live conflict disclosure, and honest connector readiness.

## Verdict on current UX problems

The dominant failure is **two primary homes**. Login lands on `/home` Assistant outside AppShell while the ops console lives at `/app` under dark chrome; mobile bottom nav further inverts Ask versus Home relative to desktop. That matches the anti-pattern industrial and conversational design sources warn against: next action buried in chat history, fullscreen voice chrome that adds little visual value, and a standalone “chat app” competing with the structured work surface ([BestHub Industrial Agent UX](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f); [Android Central on Gemini Live](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live); [Google Connected Apps guidelines](https://developers.google.com/connected-apps/mcp/guidelines)). Gemini Live’s 2026 redesign collapsed voice into a floating pill so content and actions stay on screen while conversation continues—the opposite of RippleOps’s equal-weight Assistant and Console ([Android Central](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live); [9to5Google floating pill redesign](https://www.9to5google.com/2026/02/28/gemini-live-floating-redesign/)).

Broken journeys compound the split. Graph “Use in Ask” navigates to `/app/ask?q=` but only Assistant reads `q`; DocsUpload is theatrical; Workflows strip is not live telemetry; Actions dumps raw JSON for stock and work orders; errors surface as `String(err)` or `<pre>`; Connectors present a mega-form with opaque `secret_ref` placeholders and OAuth in `_blank`. Theme split (light `#f7f8fa` auth/Assistant versus hardcoded dark `#070b12` AppShell) signals two products to the eye before any feature is used.

Architecture intent is already clearer than the UI: voice is the interface; evidence before speak; propose→confirm writes; dual-live claims never silent-merge. P8 hardens that contract with vault-backed OAuth, cursor-safe sync, `CONTRADICTS` disclosure with confirm gating, and capacity errors that reject before OOM. The UX verdict is therefore not “add polish”—it is **collapse to one shell, make Ask the default work surface, put confirm and conflicts in-path, and make connector and capacity states honest**.

## Research-backed design principles

**One shell, voice as overlay.** Treat conversation as the intent and narration channel and the console as the structured work surface; keep a persistent collapsible voice rail rather than a second home ([Google Connected Apps guidelines](https://developers.google.com/connected-apps/mcp/guidelines); [Android Central](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live)).

**Progressive evidence, critical uncertainty never buried.** Lead with a short answer plus **2–4 evidence chips** (support / relevant / stale); put passages, PDFs, and graph paths in a secondary drawer. Keep ambiguous asset, stale data, missing procedure, and conflict warnings in the first viewport—presence on the initial display signals importance ([NN/g Progressive Disclosure](https://www.nngroup.com/articles/progressive-disclosure/); [Delfers voice-first industrial copilot](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask); [KSX RAG citation UX](https://keshangxian.com/en/insights/rag-citation-ux-patterns)).

**Confirm once, with consequence, risk-tiered.** Spoken read-back plus an **inline action card** for routine governed writes; blocking modal or durable Actions inbox for irreversible, hazardous, or cross-role mutations; never vague “Are you sure?”; never claim completion before tool success ([Siemens IX Confirming requests](https://ix.siemens.io/docs/guidelines/conversational-design/designing-conversations/confirming-request); [Siemens warning messages](https://ix.siemens.io/docs/guidelines/language/messaging/warning-messages); [OpenAI Realtime voice prompting](https://developers.openai.com/api/docs/guides/voice-prompting); [MUI X Tool Approval](https://mui.com/x/react-chat/ai-and-agents/tool-approval/)).

**Dual-live conflict fails closed on writes.** Unresolved `CONTRADICTS` on a required subject keep `commit_allowed`-style gating: disclose side-by-side, withhold a single verdict for safety/ACL, block Confirm until Prefer / Keep-both / recorded override with `resolution_ref` ([ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph); [JVDS Enterprise RAG UX](https://jiedastudio.com/en/share/ui-design/rag-enterprise-knowledge-base-ux); [UX Patterns conflict resolution](https://uxpatternsguide.com/patterns/conflict-resolution/)).

**Connect ≠ Sync ≠ Ready.** Model auth relationship, crawl/index progress, and Ask-usable readiness as separate states with role gates, scope selection, and post-OAuth next steps—Glean’s crawl→index→validate path and Notion’s multi-hour sync ceilings ([Glean connector monitoring](https://docs.glean.com/connectors/connectors-monitoring); [Notion AI Connectors](https://www.notion.com/help/notion-ai-connectors); [WorkOS OAuth connect UX](https://workos.com/blog/oauth-connect-flow-ux)).

**Voice never authorizes.** ASR may propose; role checks, ID/digit read-back, and explicit UI confirm authorize—same audit trail as any other interface ([Delfers](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask); [BestHub](https://www.besthub.dev/articles/industrial-agent-ux-designing-for-gloves-noise-and-offline-reality-ffb4f6e4fd5f)).

**Capacity and reauth are first-class operator states.** `needs_reauth`, partial sync, and non-retryable capacity exceeded must appear as actionable banners—not infinite spinners—aligned with P8 vault refresh pause and Relate logical/RSS admission rejection.

## Recommended information architecture

**Single product shell.** One authenticated AppShell owns theme, tenant context, and session. Post-login default is **Ask** (merged Assistant + VoiceConsole), not a separate light “home.” Overview becomes a secondary “Plant status” destination for stewards and supervisors, not a competing home.

**Primary nav (desktop).** Ask · Activity (durable Actions / HITL queue) · Plant (graph + live context) · Conflicts (badge = unresolved count the user can act on; hide at 0) · More (Sources/Connectors, Semantics, Lineage, Admin). Glean-style separation keeps connectors and schema in admin/settings paths while Ask stays the work surface ([Glean Admin console](https://docs.glean.com/administration/about); [Notion AI Connectors](https://www.notion.com/help/notion-ai-connectors)). Conflicts must not live only under a buried Knowledge leaf—Overview FLOW includes Conflicts whenever unresolved count &gt; 0 ([Statecraft Notifications](https://statecraftux.com/patterns/notifications); [PatternFly Notification badge](https://www.patternfly.org/components/notification-badge/design-guidelines/)).

**Persistent voice layer.** Collapsible rail / floating pill: context chip (tenant / site / line / asset), transcript, mic, and sticky confirm tray when a proposal is pending. Content (answer, evidence chips, action card) owns the viewport; waveform-only fullscreen chrome is cut ([Android Central](https://www.androidcentral.com/apps-software/ai/i-barely-use-chatbot-after-trying-new-gemini-live)).

**Mobile.** Ask full-screen with **persistent bottom composer + mic**; bottom destinations **Ask | Activity | Plant | More** (≤4 labeled tabs). No raised center FAB competing with the composer ([Material bottom navigation](https://m1.material.io/components/bottom-navigation.html); [Northbase AI input patterns](https://www.northbase.design/patterns/ai-input); [AYDesign Mobile UX for AI 2026](https://www.aydesign.ai/blog/mobile-ux-best-practices-for-ai-products-2026)). Align Ask/Home labels with desktop—no inversion.

**Steward tools.** Lineage, Semantics, and connector Advanced sync details remain role-gated under More / Admin, deep-linked from citation → “View lineage” / “Resolve conflict,” matching Experio on-demand lineage and Bundata’s Quality Review separation from Explore ([Experio Graph Lineage](https://docs.experio.cloud/admin-guide/graph-lineage); [Bundata Context Studio](https://www.bundata.com/product/context-studio)).

## Canonical end-to-end flows

### First-run (activation)

1. Account and plant/org exist (endowed progress).
2. Empty Ask shows status copy (“Answers need connected SOPs / P&amp;IDs”) and one primary CTA: **Connect a source**—never a blank chat while loading ([NN/g empty states](https://www.nngroup.com/articles/empty-state-interface-design/)).
3. Short checklist (3–5 tasks): Connect first source → Wait until Sync Ready (real state) → Ask one verified plant question → Invite operator/steward; dismiss when done ([Userpilot onboarding best practices](https://userpilot.com/blog/customer-onboarding-best-practices/); [Onboarding Optimization patterns](https://onboardingoptimization.com/guides/choose-onboarding-patterns/)).
4. Optional sample questions unlock only after partial index readiness—not before.

### Ask → evidence → confirm

1. **Ask** (voice or typed): resolve site/line/asset context; speak a short preamble if retrieval will take time ([OpenAI Realtime](https://developers.openai.com/api/docs/guides/voice-prompting); [Delfers](https://delfers.com/resources/voice-first-industrial-copilot-what-should-be-safe-to-ask)).
2. **Evidence:** 1–2 sentence finding + confidence/refusal chip; 2–4 evidence chips with support/stale/conflict labels; drawer or graph path on demand—not raw retrieval JSON ([Google Connected Apps](https://developers.google.com/connected-apps/mcp/guidelines); [KNOWNET](https://doi.org/10.1109/tvcg.2024.3456364)).
3. **Propose:** action tray with editable fields, blast-radius label, links to affected objects ([Visual UIX agentic patterns](https://www.visualuix.com/en/blog/ai-uiux-design/agentic-ui-patterns-action-trays-confirmations-and-recovery-when-ai-acts-for-users)).
4. **Confirm once:** consequence copy + verb-named buttons (“Create work order”); voice “yes” alone insufficient server-side; if open `CONTRADICTS` touches the subject, Confirm stays disabled with deep link to resolver ([Siemens IX](https://ix.siemens.io/docs/guidelines/conversational-design/designing-conversations/confirming-request); [ContextOS](https://contextosai.com/docs/foundations/knowledge-graph)).
5. **Complete** only after tool success; pending items survive navigation in Activity ([LangChain HITL frontend](https://docs.langchain.com/oss/python/langchain/frontend/human-in-the-loop)).

### Connect → sync → ready

1. Pre-consent plain-language permission card (scopes and why); then provider OAuth with return context preserved ([WorkOS](https://workos.com/blog/oauth-connect-flow-ux); [Google OAuth consent](https://developers.google.com/workspace/guides/configure-oauth-consent)).
2. Success or failure message in-product—no silent `_blank` dead-end ([Slack via WorkOS](https://workos.com/blog/oauth-connect-flow-ux)).
3. **Wizard for discovery-dependent scope:** Auth → Select sites/repos/drives → Preview → Start sync (not a mega-form) ([Microsoft wizards](https://learn.microsoft.com/en-us/windows/win32/uxguide/win-wizards); [Humbleteam integrations UX](https://humbleteam.com/blog/b2b-saas-integrations-connect-sync-ux); [Copilot Studio connectors](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-real-time-connectors)).
4. States: Connected · Syncing (crawl) · Indexing · Ready · Needs reauth · Capacity blocked—Ask must not claim ready while still crawling ([Glean](https://docs.glean.com/connectors/connectors-monitoring); [Guru Sources](https://help.getguru.com/docs/connecting-sources-to-guru-for-ai-answers)).
5. Reconnect relaunches consent, overwrites vault secret, **keeps cursors/source objects** (P8); capacity rejection shows non-retryable error with steward CTA.

### Conflict → resolve → unblock

1. Detection surfaces as Ask conflict chip, Overview FLOW amber step, Activity block, and Conflicts queue badge ([Shepard’s At Risk multi-location pattern](https://lnrc.custhelp.com/app/answers/answer_view/a_id/1129348/~/shepard%E2%80%99s-at-risk-on-lexis%2B-for-government-); [Synthmetric](https://synthmetric.com/citations-that-users-trust-design-patterns-for-rag-uis/)).
2. Voice speaks one short disagreement sentence; never orally picks a winner without human confirm (P8 / ContextOS).
3. Resolver card: headline “Sources disagree on {predicate} for {subject}”; side-by-side claim value, title, version/dates, owner, SUPPORTS excerpt, deep link ([LithicBlue](https://www.lithicblue.com/docs/project-management/contradictions); [Ground](https://www.davidpaterni.com/portfolio/ai-product-design-lab/ground/)).
4. Actions: Prefer A · Prefer B · Keep both (scoped) · Escalate to owner (Under Review; confirm still blocked) ([AlemHealth Request Review](https://support.alemhealth.com/hc/en-us/articles/26638947330450-Request-Review-Flow); [UX Patterns](https://uxpatternsguide.com/patterns/conflict-resolution/)).
5. On API-accepted `resolution_ref`, clear badges; losing claim remains auditable; Confirm unblocks for the affected write.

## Screen-by-screen inventory

| Surface (today) | Disposition | Target |
|---|---|---|
| `/home` Assistant | **Merge** | Fold into AppShell Ask; single theme |
| `/app` Overview | **Redesign** | Plant status + guided FLOW including Conflicts when count &gt; 0; not post-login home |
| VoiceConsole Ask | **Redesign** | Primary Ask; honor `?q=`; confirm in sticky tray not Advanced |
| Actions | **Redesign** | Human-readable proposals; durable HITL queue; no raw JSON primary |
| Conflicts | **Keep + elevate** | Same Prefer A/B / Keep both / Escalate; richer excerpts; badge; in-path from Ask/Confirm |
| Connectors | **Redesign** | Wizard + state machine; in-app OAuth return; pre-consent card |
| DocsUpload | **Redesign or cut theater** | Real upload + progress, or remove until wired |
| Workflows stage strip | **Cut / replace** | Live job telemetry or remove fake timeout animation |
| Graph explorer | **Keep** | “Use in Ask” must open Ask with query/context applied |
| Semantics / Lineage | **Keep (secondary)** | More / Admin; deep-link from citations |
| Auth login/register | **Keep + unify theme** | Land on Ask inside shell |
| Mobile bottom nav | **Redesign** | Ask \| Activity \| Plant \| More; fix inverted labels |
| Dual light/dark themes | **Merge** | One token system across shell |

## Phased ship plan

### P0 — One shell, honest Ask, confirm in path

Ship single AppShell; default route Ask; merge Assistant + VoiceConsole; sticky confirm tray; honor Graph `q` deep-links; remove or disable theatrical DocsUpload/Workflows; unify theme; mobile nav labels fixed; empty Ask CTA to Connect.

**Acceptance:** No `/home` outside shell after auth; one Ask surface speaks and shows evidence chips; Confirm visible without opening Advanced; `?q=` pre-fills Ask; no false “Done” on upload/workflow stubs; glove-reachable mic+composer on mobile Ask.

### P1 — Connectors and conflict unblock

Connector wizard (auth → scope → sync → ready); vault-backed OAuth return UX with `needs_reauth`; dual progress (objects synced vs Ask-ready); Conflicts badge + Overview FLOW step; confirm drawer hard-blocks with named conflict IDs; side-by-side resolver with excerpts; escalate leaves confirm blocked.

**Acceptance:** Post-OAuth success screen with next checklist; Ask refuses “ready” while status ≠ Ready; unresolved `CONTRADICTS` disables Confirm with deep link; Prefer A/B writes `resolution_ref` and clears badge only after API success; voice speaks both sides without picking winner.

### P2 — Steward polish and capacity UX

Activity inbox durability across refresh/handoff; lineage/semantics deep-links; capacity and ACL-stale banners; authority-rule suggestions labeled “Suggested — not human-verified” for low-risk predicates only; progressive disclosure of graph explorer during speech (no simultaneous full graph animation); optional pilot visibility for new connectors (Glean-style validate).

**Acceptance:** Pending HITL survives refresh; capacity 507/429 maps to non-retryable UI with steward CTA; no silent merge for safety predicates; citation → lineage round-trip under existing ACL (citations never grant new access) ([Glean Citations](https://docs.glean.com/user-guide/assistant/glean-chat/glean-citations/glean-citations)).

## Explicit non-goals

This plan does **not** ship a second consumer chatbot product, fullscreen waveform-only voice mode, or chat-as-HMI that executes process commands from ambient speech. It does not auto-resolve safety, lockout, torque, or ACL conflicts via model ranking or Zep-style silent invalidation of the older claim. It does not treat alarm acknowledgment UX as authorization for process writes ([Rockwell alarm banner](https://www.rockwellautomation.com/en-tr/docs/factorytalk-services-platform/17-00/factorytalk-services-platform-help-ditamap/factorytalk-alarms-and-events-help/alarm-and-event-banner/configure-the-alarm-banner/alarm-banner-prop-general.html); [Siemens WinCC acknowledgment](https://docs.tia.siemens.cloud/r/en-us/v21/working-with-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/principles-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledgement-basic-panels-panels-comfort-panels-rt-advanced-rt-professional/acknowledging-alarms-basic-panels-panels-comfort-panels-rt-advanced-rt-professional)). It does not expand P0 into DPoP, Claimify/VeriTrail full pipelines, FullControl CDC, BYO OAuth apps, or Relate engine migration—those remain P8 measured promotions. It does not replace certified control paths with LLM tool calls. It does not badge informational conflicts the current user cannot adjudicate, and it does not present raw tool JSON, stack traces, or retrieval dumps as the primary operator answer.

## Conclusion

The research changes the product question from “which chat UI looks modern” to “where does authority live in the interface.” Authority belongs in vaulted consent, cursor-honest sync states, dual-live conflict cards, and confirm controls that survive navigation—not in a second home or a buried Advanced menu. Shipping the single shell with Ask-first IA and in-path conflict gating is the shortest path from the current theatrical audit to an operator console that can carry P8 enterprise constraints without apologizing for them on the plant floor.
