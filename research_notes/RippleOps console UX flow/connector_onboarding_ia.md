# SaaS connector onboarding and console IA (2023–2026)

Actionable research notes for RippleOps (plant knowledge graph + voice): OAuth consent, progressive connector setup, empty states for knowledge products, and consolidating Assistant vs Console into one product shell.

## How do Slack, Notion AI, Glean, Guru, Copilot Studio, Zapier handle connect → sync → ready?

### Takeaway
Mature knowledge/search products treat Connect, Sync, and Ready as distinct states with explicit progress (crawl → index → usable), role gates, scope selection, and post-OAuth success messaging—not a single “Connected” boolean.

### Cited Findings
- **Slack (onboarding after install):** Slack’s marketplace UX fundamentals require clear visual feedback, actionable errors, and active first-time onboarding; onboarding should show progress markers, clear next steps, and close the gap between installation and usage. — [Slack Marketplace guidelines](https://docs.slack.dev/slack-marketplace/slack-marketplace-app-guidelines-and-requirements.md)
- **Slack (first impression):** Design onboarding so users accomplish key tasks in the first ~30 seconds; welcome the installer with a concise CTA (e.g., add bot to a channel); make deeper walkthroughs skippable; do not DM the whole team. — [Slack: Onboarding users to your app](https://docs.slack.dev/app-management/onboarding-users-to-your-app/)
- **Slack (OAuth transparency):** After OAuth redirect, show a clear success or failure message—the user “deserves to know the end of the story.” — [WorkOS OAuth connect UX](https://workos.com/blog/oauth-connect-flow-ux) (quoting Slack docs)
- **Notion AI Connectors:** Workspace owner + source-admin rights required; setup lives in `Settings → Notion AI`; select `+` to connect; ingest can take **up to 36 hours**; new content can take up to **3 hours**; generally indexes ~1 year of history; permissions respected so users only see what they can access. — [Notion AI Connectors overview](https://www.notion.com/help/notion-ai-connectors)
- **Notion Slack connector:** Must start setup in Notion (not Slack); keep Notion open; select all public channels or specific channels (+ future channels option); after join, channel notice may post; process can take up to 36 hours. — [Notion AI connector for Slack](https://www.notion.com/help/notion-ai-connectors-for-slack)
- **Notion Teams connector:** Microsoft admin consent → return to Notion modal (“Got it” or “Customize connected content”); initial sync may take **up to 72 hours**; subsequent syncs incremental. — [Notion AI connector for Microsoft Teams](https://www.notion.com/help/notion-ai-connector-for-microsoft-teams)
- **Glean connector journey (explicit 6-step path):** Find source → review prerequisites → configure in Admin console (`Connectors > Add connector`) → complete data indexing (Crawling then Indexing) → validate → monitor. Tools-only connectors skip crawl. — [Glean: Get started with connectors](https://docs.glean.com/connectors/getting-started)
- **Glean sync phases:** During initial sync: **Crawling** (fetch content/metadata/permissions) then **Indexing** (into Knowledge Graph); monitor `Items synced`; some connectors show **Index readiness** progress for priority content; completion can precede 100% and content may continue indexing. After ready, connector moves to “All connectors” with `Change rate (items/day)`. — [Glean: Monitor connectors sync progress](https://docs.glean.com/connectors/connectors-monitoring); [Glean: Connector settings and visibility](https://docs.glean.com/connectors/connectors-settings-visibility)
- **Guru Sources:** `Manage > Sources` → authenticate → choose content (Selective Sync where supported) → assign Groups / inherit permissions → status goes **Initializing → Synced**; email on first sync complete; `% Indexed` can lag days after sync; re-authorize path exists. — [Guru: How Sources Work](https://help.getguru.com/docs/connecting-sources-to-guru-for-ai-answers); [Guru Advanced Options / Sync Details](https://help.getguru.com/docs/inspecting-and-tuning-a-source-with-advanced-options)
- **Guru Slack:** Connect workspace under Manage → Apps; then `/invite @guru` per channel; Knowledge Agents separately bound to channels. — [Guru Slack app setup](https://help.getguru.com/docs/setting-up-gurus-app-for-slack)
- **Copilot Studio (indexed Copilot connectors):** Tenant admin configures connector + indexing in M365 admin center first; makers then `Add knowledge` → pick connector → pick connection → Add to agent. Semantic labels matter for answer quality. — [Copilot connectors as knowledge](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-copilot-connectors); [Copilot vs Power Platform connectors](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-graph-vs-power-platform-connectors)
- **Copilot Studio (real-time Power Platform connectors):** Multi-step: Sign in → target location/credentials → Next → select tables → name/description → optional synonyms/glossary → Add to agent; status **In progress → Ready** while metadata indexes. — [Add Power Platform connectors as knowledge](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-real-time-connectors)
- **Zapier auth UX:** Prefer OAuth v2 popup on the app’s familiar site; optional pre-auth input fields when account/team/site URL is required before authorize URL; test with a `/me`-style call; connection labels differentiate accounts. — [Zapier OAuth v2](https://docs.zapier.com/integrations/build/oauth); [Zapier auth overview](https://docs.zapier.com/integrations/build/auth)
- **Zapier Connect UI (white-label):** Popup `postMessage` success/error or redirect with `connection_id` / `error=access_denied`; reconnect via `reconnect_id`. — [Zapier connection flow](https://docs.zapier.com/white-label/implementation/connection-flow)
- **Cross-product pattern library:** Separate **Connected** (auth relationship), **Syncing** (data transfer), and **Ready** (usable); preserve return context through OAuth; show account/workspace identity after callback. — [SaaSFrame: Connect third-party](https://www.saasframe.io/patterns/connect-third-party)
- **B2B state machine (2026 synthesis):** Design pending approval, syncing, partly synced, expired, disconnected as first-class UI states with actions and notification targets; post-consent show mapping/preview before first sync; explicit Start sync. — [Humbleteam: B2B SaaS integrations UX](https://humbleteam.com/blog/b2b-saas-integrations-connect-sync-ux)

### Inferences
- For RippleOps, mirror Glean/Guru’s dual progress (synced objects vs indexed/searchable/graph-ready) so voice/Ask does not claim “ready” while the plant KG is still crawling.
- Progressive setup should split **authorize** (OAuth) → **scope** (which plant systems/sites/repos) → **start sync** → **ready for Ask**, with a pilot/validate step like Glean’s test-group visibility.
- Role-gated connectors (Notion, Glean admin, Guru Source Creator) need a first-class “Request approval” path, not a dead-end error—HubSpot/Slack/Entra patterns in Humbleteam’s guide.

### Gaps
- No public primary UX teardown with screenshots for Slack’s own *enterprise search/knowledge* connector console comparable to Glean/Notion (Slack docs are mostly for *building* Slack apps).
- Quantitative “time-to-ready” benchmarks across vendors are sparse beyond Notion’s published 36h/72h ceilings and Guru’s “few days” for full `% Indexed`.

## Wizard vs single form for multi-field connectors (GitHub owner/repo, SharePoint drive)?

### Takeaway
Use a wizard (or accordion setup-flow) when steps are **dependent and sequential** (auth → discover containers → select scope → test → commit); use a single form when fields are few, independent, and safer to scan together.

### Cited Findings
- **Microsoft wizard guidance:** Use wizards for multi-step tasks with a single atomic goal; prefer a dialog/single page if questions need not be sequential or can use defaults; modern wizards drop fluff Welcome/Congratulations pages; include Progress pages for lengthy ops. — [Microsoft: Wizards (Win32 UX)](https://learn.microsoft.com/en-us/windows/win32/uxguide/win-wizards)
- **Grafana design system:** Multistep form when complex/long, logically divisible, ordered, clear begin/end; not for short forms or undividable fields. — [Grafana multistep form page](https://github.com/grafana/design-system/blob/main/docs/07-templates/multistep-form-page.mdx)
- **UX Patterns Guide:** Wizard when later steps depend on earlier credentials/templates/mappings/tests; gate Next/Finish on real prerequisites (valid choice, test connection, preview); retest later steps if earlier connector choices change. — [Wizard UX Pattern](https://uxpatternsguide.com/patterns/wizard/)
- **Customer.io Pluma SetupFlow:** Use when 2–5 *dependent* decisions on one surface ending in one commit; do **not** use when it’s a single form, independent settings that save alone, or optional sections in any order (use Form / Accordion / Stepper instead). — [Pluma SetupFlow](https://pluma.customer.io/components/setup-flow/design)
- **Copilot Studio real-time connector:** Explicit stepped flow: Sign in → location/credentials → Next → select tables → name/description → synonyms → Add; then In progress → Ready. — [Power Platform connectors as knowledge](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-real-time-connectors)
- **SharePoint Server Copilot connector:** Authorize until green check; accept data-indexing notice (Create disabled until checked); Create starts indexing immediately—auth and commit are gated steps. — [Deploy SharePoint Server connector](https://learn.microsoft.com/en-us/microsoft-365/copilot/connectors/sharepoint-server-deployment)
- **Zapier OAuth optional input form:** Most OAuth apps need no pre-form; add fields only when API needs team name / site URL / self-hosted base before authorization URL. — [Zapier OAuth v2](https://docs.zapier.com/integrations/build/oauth)
- **GitHub install scoping (account vs repos):** Installing picks org/repos (`All` vs `Only select repositories`); authorizing is separate (act as user); same app can span personal + multiple orgs—“connected to GitHub” is ambiguous without UI identity. — [WorkOS OAuth connect UX](https://workos.com/blog/oauth-connect-flow-ux)
- **Post-consent configuration (not one mega-form):** After OAuth, show field mapping, 10–25 record preview, overwrite warnings, then explicit Start sync. — [Humbleteam integrations UX](https://humbleteam.com/blog/b2b-saas-integrations-connect-sync-ux)

### Inferences
- **RippleOps recommendation:** For GitHub-like (owner → repos) and SharePoint-like (tenant → site → library/drive): **wizard/setup-flow**, not a flat form—auth unlocks discovery APIs that populate later pickers.
- Keep step count lean: Auth → Select scope → Confirm/preview → Sync; skip Welcome/celebration pages.
- If only 1–2 static fields (e.g., API base URL + token) with no discovery dependency, use a single form + “Test connection” primary action.

### Gaps
- Limited public primary docs describing Notion/Glean’s exact in-product multi-step UI chrome (wizard vs modal) for GitHub/SharePoint beyond help-center step lists.
- No A/B published data comparing wizard vs single-page completion rates specifically for enterprise connectors.

## Where should Conflicts / Lineage / Semantics sit relative to Ask?

### Takeaway
Keep **Ask as the primary work surface**; treat Conflicts, Lineage, and Semantics as **operator/steward tools**—reachable from answer provenance and a Console/Admin area—rather than peer tabs competing with Ask in the default shell.

### Cited Findings
- **Glean product shell split:** End-user left nav centers **New chat**, Search, Library, Agents, etc.; **Admin console** is a separate hub for connectors, users/permissions, customization, insights; Admin Chat is an admin-only help widget, not end-user Ask. — [Glean: About the Admin console](https://docs.glean.com/administration/about); [Glean left navigation defaults](https://docs.glean.com/administration/management/appearance/left-navigation); [Glean March 2026 admin nav](https://docs.glean.com/release-notes/releases/2026-03-25-march-release)
- **Glean July 2026:** Admin console moved into user menu; Insights gets its own path—operator surfaces stay discoverable without polluting Assistant IA. — [Glean July 2026 release](https://docs.glean.com/release-notes/releases/2026-07-01-july-release)
- **Notion:** Ask/search is in-product (chat corner, Notion AI sidebar, Search); connectors managed under **Settings → Notion AI**—setup is settings, not a sibling of Ask. — [Notion AI Connectors](https://www.notion.com/help/notion-ai-connectors)
- **Experio Graph Lineage:** Lineage is **not** injected into routine AI context; available on demand via Provenance / Graph Context / explorer inspector; assistants may call `get_entity_lineage` when user asks origin. — [Experio: Graph Lineage](https://docs.experio.cloud/admin-guide/graph-lineage)
- **Bundata Context Studio IA (knowledge-graph product):** Six tabs over one graph—**Explore** (canvas + discovery chat), **Evidence** (lineage/time-travel), **Quality Review** (conflicts/merges/contradictions), **Library** (governed terms), **Data**, **Enrich**—separating Ask-adjacent explore from quality/lineage stewardship. — [Bundata Context Studio](https://www.bundata.com/product/context-studio)
- **Katonic knowledge graphs:** Schema/semantics live under Knowledge Management / Domain graph tabs (Ontology, Schema attach, Conformance)—admin Control Room, not the agent chat itself. — [Katonic: Govern knowledge graphs with schemas](https://docs.katonic.ai/knowledge/knowledge-bases/graph-schemas)
- **Copilot Studio semantics:** Synonyms/glossary collected during connector add (limited connectors); semantic labels configured in admin connector setup—answer quality knobs live with knowledge config, not in the chat chrome. — [Power Platform connectors as knowledge](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-real-time-connectors); [Copilot vs PP connectors](https://learn.microsoft.com/en-us/microsoft-copilot-studio/knowledge-graph-vs-power-platform-connectors)
- **Guru Advanced Options:** Sync Details / Templates / Fields / Facets are admin inspection tools behind Manage → Sources—not end-user Ask. — [Guru Advanced Options](https://help.getguru.com/docs/inspecting-and-tuning-a-source-with-advanced-options)

### Inferences
- **RippleOps coherent shell:** One app with **Ask (default)** + secondary destinations; put Conflicts / Lineage / Semantics under an **Ops / Graph** or **Console** role-gated area (or deep-link from citation → “View lineage / Resolve conflict”).
- Pattern that converts for plant ops: Ask answers cite sources → citation opens Evidence/Lineage; Conflict queue is a steward inbox (Bundata Quality Review), not a bottom-nav peer to Ask for floor operators.
- Avoid two products (Assistant vs Console) that force context switching; instead one shell + role-based nav defaults (Glean’s approach).

### Gaps
- Few independent case studies of *consolidating* dual Assistant/Console products; Glean/Notion show separation of concerns more than merger narratives.
- Plant-floor / voice-specific IA for conflicts (e.g., conflicting P&ID vs SOP) not covered in public SaaS docs reviewed.

## First-run checklist patterns that actually convert?

### Takeaway
Checklists that convert are short (≈3–5 activation tasks), progress-visible, tied to real completion (not click-only), lead to first value / aha, and dismiss after done—paired with empty states that give one primary action.

### Cited Findings
- **NN/g empty states (complex apps):** Don’t leave blank; use empty states to (1) communicate system status, (2) provide in-context learning (“pull revelations”), (3) offer direct pathways to key tasks; never show “No records” while still loading. — [NN/g: Designing Empty States](https://www.nngroup.com/articles/empty-state-interface-design/)
- **NN/g onboarding vs contextual help:** Contextual, dismissible help often beats forced upfront tutorials. — [NN/g: Onboarding Tutorials vs Contextual Help](https://www.nngroup.com/articles/onboarding-tutorials/)
- **Userpilot best practices:** Keep checklists to **3–5** actions to first value; endowed progress (pre-check account creation); progress bar; launch walkthroughs from tasks; average checklist completion across 188 SaaS cos reported **19.2%**—optimize accordingly. — [Userpilot: Customer onboarding best practices](https://userpilot.com/blog/customer-onboarding-best-practices/)
- **Sked Social (Userpilot):** Four-task checklist + progress; **3× higher conversion** among checklist completers. — [Userpilot: 8 onboarding case studies](https://userpilot.com/blog/user-onboarding-case-studies/)
- **Rocketbots (Userpilot):** Four-task checklist driving channel-connect aha; activation **15% → 30%**, conversion **3% → 5%**. — [Rocketbots case study](https://userpilot.com/blog/rocketbots-aha-moment-case-study-userpilot/)
- **Appointlet (Appcues):** Checklists + personalized experiences → **210%** free-to-paid conversion increase within 3 months (vendor case study). — [Appointlet × Appcues PDF](https://try.appcues.com/hubfs/Appointlet-CaseStudy.pdf)
- **Touchright (Userpilot):** Onboarding checklist among tactics; **11%** trial-to-paid lift reported. — [Touchright customer story](https://userpilot.com/customers/touchright/)
- **Growth.design Psych framework (Blinkist):** Avoid unnecessary friction; build Psych before big asks; delay optional/hard tasks; start from user’s initial need; earn trust before permission/data asks. — [Growth.design: Blinkist onboarding](https://growth.design/case-studies/blinkist-user-onboarding)
- **Growth.design onboarding mistakes:** Don’t ask notifications before aha; be specific in permission copy; keep promised-land benefit visible; avoid early hard sell/scarcity. — [Growth.design: 5 onboarding mistakes](https://growth.design/case-studies/5-product-onboarding-mistakes-to-avoid)
- **Onboarding Optimization (checklist vs empty state):** Empty state for first action in empty workspace; persistent checklist when setup spans multiple sessions; reflect real completion and dependencies; separate required vs optional; remove/collapse when done. — [Choose onboarding patterns](https://onboardingoptimization.com/guides/choose-onboarding-patterns/)
- **Guru first-run (GoodUX/Appcues writeup):** Minimal profile; Frameworks/templates; status page during setup; dashboard pre-populated with Getting Started cards; Chrome extension banner. — [Guru’s accessible wiki creation](https://goodux.appcues.com/blog/gurus-wiki-creation-process)
- **Guru Collections empty path:** Create Collection → blank or pre-populated framework. — [Guru Collections](https://help.getguru.com/docs/creating-managing-and-deleting-a-collection)
- **Slack:** Transparent progress, clear next steps, get to value; skippable non-essential help. — [Slack Marketplace onboarding section](https://docs.slack.dev/slack-marketplace/slack-marketplace-app-guidelines-and-requirements.md)

### Inferences
- **RippleOps first-run checklist (suggested shape):** (1) Connect first plant source, (2) Wait/confirm sync ready (real state), (3) Ask one verified plant question / voice query, (4) Invite an operator or steward—endowed progress on account/plant created.
- Empty Ask state should explain “answers need connected SOPs/P&IDs,” one CTA **Connect a source**, secondary link to sample Qs once partial index exists—never a silent blank chat.
- Mark syncing tasks as **waiting**, not complete, until Glean/Guru-style ready criteria met.

### Gaps
- Vendor case studies (Appcues/Userpilot) are self-reported; treat lift magnitudes as directional, not independent RCTs.
- No public Growth.design case specifically on B2B connector checklists (mostly consumer onboarding psych).

## Mobile bottom-nav conventions when Ask is primary?

### Takeaway
When Ask is primary, prefer a **persistent bottom composer** (and often hide or minimize tab bars); if using bottom nav, keep 3–5 labeled destinations with Ask as home—not a competing floating center button on top of the composer.

### Cited Findings
- **Material Design bottom nav:** 3–5 top-level destinations of similar importance; icons lead to destinations (not menus); don’t use for single-task compose screens or settings; Back doesn’t switch tabs (Android). — [Material: Bottom navigation](https://m1.material.io/components/bottom-navigation.html)
- **Labeled tabs:** Icon + visible label; 3–5 items; strong active state beyond color alone. — [Ramos Labs: Bottom Navigation](https://design.ramoslabs.com/patterns/bottom-navigation/)
- **AI mobile 2026:** Treat keyboard/input as primary UI; pin input bottom always; thumb-reach for send/voice/attach; primary actions in bottom third. — [AYDesign: Mobile UX for AI products 2026](https://www.aydesign.ai/blog/mobile-ux-best-practices-for-ai-products-2026)
- **Enterprise AI input study:** 7/12 systems always-visible input; **100% of standalone chat systems** use persistent bottom panel (ChatGPT, Claude, Gemini, Perplexity, Copilot, v0); avoid modal chat. — [Northbase: AI Input patterns](https://www.northbase.design/patterns/ai-input)
- **Chat-first shell example:** Conversation owns screen; drawer for history/settings; **no persistent bottom tab bar**; New chat top trailing; short empty state. — [Wayfinder mobile chat shell](https://github.com/asdecided/WayfinderRouter/blob/main/designs/WF-DESIGN-0020-mobile-chat-shell.md)
- **Centre action caveat:** Prominent center tab only if it *is* THE primary action; otherwise it fights the composer. — [Ramos Labs Bottom Navigation](https://design.ramoslabs.com/patterns/bottom-navigation/)

### Inferences
- **RippleOps voice+Ask mobile:** Default to Ask full-screen with bottom mic/composer; put Console/Conflicts/Sources in a drawer or a secondary **More** tab—not equal-weight peers to Ask for operators.
- If plant ops need offline checklists + Ask: bottom nav of **Ask | Activity | Plant | More** (≤4), with Ask home and composer visible on Ask tab only.
- Don’t put “Ask” as a raised center FAB *and* a bottom composer—pick one primary affordance.

### Gaps
- Limited published research on voice-first industrial/field apps’ bottom-nav vs chat-shell tradeoffs (most sources are consumer AI chat).
- Accessibility guidance for voice+nav concurrent use (gloves, noise) not found in this pass.

## OAuth consent UX (Google, Microsoft) — progressive connector setup

### Takeaway
Explain scopes in-product before the provider screen; request least privilege and incremental scopes at moment-of-use; model partial grants and reauth as first-class connection states.

### Cited Findings
- **Google:** Choose narrowest scopes; consent screen shows project/policies/scopes; sensitive/restricted scopes need extra verification; brand verification required for name/logo on external production consent. — [Configure OAuth consent screen](https://developers.google.com/workspace/guides/configure-oauth-consent); [Manage OAuth App Branding](https://support.google.com/cloud/answer/15549049)
- **Google granular consent + pre-prompt justification:** Research-backed: explain why permissions are needed before the authorization request; request incrementally when feature is used; handle partial grants. — [WorkOS summarizing Google guidance](https://workos.com/blog/oauth-connect-flow-ux)
- **Microsoft identity platform:** Prefer incremental/dynamic consent for delegated permissions; list admin-restricted permissions in app registration so admins can consent once; least privilege; provide ToS/privacy on consent. — [Consent types developer guide](https://learn.microsoft.com/en-us/entra/identity-platform/consent-types-developer); [Authorization best practices](https://learn.microsoft.com/en-us/security/zero-trust/develop/developer-strategy-authorization-best-practices); [Scopes and permissions](https://learn.microsoft.com/en-us/entra/identity-platform/scopes-oidc)
- **Connection health state machine (design):** Never connected; Connected (account + last used); Connected missing scopes; Needs reauthorization; Broken (reauth won’t fix); Wrong account/org—each with distinct UI. — [WorkOS OAuth connect UX](https://workos.com/blog/oauth-connect-flow-ux)
- **Slack optional scopes / Marketplace:** Less access → more install comfort; explain how each scope is used; optional scopes reduce abandonment. — [Slack Marketplace guidelines](https://docs.slack.dev/slack-marketplace/slack-marketplace-app-guidelines-and-requirements.md); [Humbleteam](https://humbleteam.com/blog/b2b-saas-integrations-connect-sync-ux)

### Inferences
- RippleOps should ship a **pre-consent plain-language permission card** per connector, then return to a **success + next checklist** screen (invite bot / pick sites / start sync).
- Store granted scopes; degrade features gracefully; never show only Connected/Not connected.

### Gaps
- Exact conversion lift from pre-consent explanation screens is cited qualitatively by Google (via WorkOS) without public raw study numbers in sources fetched here.
