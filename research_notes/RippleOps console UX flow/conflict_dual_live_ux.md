# Conflict dual-live UX for RippleOps (2023–2026)

Dense notes for presenting unresolved claim conflicts, side-by-side evidence, write-action gating, and integrating conflict UX into the main operator flow (not a buried Knowledge nav leaf). Map to RippleOps `CONTRADICTS` edges + confirm-gated work orders. Period focus: product/docs patterns 2023–2026.

## ContextOS / claim graph / evidence conflict markers in product UX?

### Takeaway
Production-adjacent specs treat conflict as a first-class epistemic state: dual-live competing evidence stays visible with an `EvidenceConflictMarker`; unresolved required conflicts fail closed (`commit_allowed: false`); the model may describe disagreement but must not resolve it. Operator UX should disclose conflict in the answer/confirm path, not only on a separate Conflicts page.

### Cited Findings
- ContextOS Knowledge Graph: when two edges assert contradictory facts on the same `(subject, predicate)`, retrieval returns both plus an `EvidenceConflictMarker` naming conflicting `evidence_refs`, affected requirements, and `status` ∈ {`unresolved`, `resolved`}. Unresolved conflicts are never silently ranked away; the Context Pack Compiler marks the view `insufficient` and keeps `commit_allowed: false`. A resolved conflict must name `resolution_ref` and selected evidence so replay can reconstruct the discarded branch. “The graph detects and describes the disagreement; it does not grant the model authority to resolve it.” — [ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph)
- ContextOS Agentic Context Engineering: the compiled view materializes which claims are supported, which requirements remain open, and which sources disagree; consistency rule = an unresolved conflict on required evidence keeps the obligation open even when both items are individually current and verified. — [Agentic Context Engineering](https://contextosai.com/docs/foundations/agentic-context-engineering)
- ContextOS 2026 evolution: `CompiledContext` is a proof-carrying view with `EvidenceConflictMarker`, `EvidenceGate.sufficiency`, and `commit_allowed` derived from gate state—not model confidence. An unresolved required conflict fails closed; a resolved conflict leaves the losing branch auditable as `superseded_by_resolution`. ACL 2026 temporal-conflict results cited: models may describe a temporal conflict correctly and then fail to apply it to the final prediction—hence hard-fail rather than model improvisation. — [ContextOS 2026](https://contextosai.com/docs/evolution-2026)
- Context Pack Compiler: on conflict marker, report `sufficiency: insufficient` and block commit. — [Context Pack Compiler](https://contextosai.com/docs/reference/components/context-pack-compiler)
- GraphRAG covariates (optional claim extraction): fields include `subject_id`, `object_id`, `status` ∈ {TRUE, FALSE, SUSPECTED}, dates, `source_text`, `text_unit_id`. Status is LM-derived claim correctness with TextUnit provenance—not a dual-live conflict UI, but a claim-level marker vocabulary useful as an extraction signal. Claims are off by default. — [GraphRAG Outputs](https://microsoft.github.io/graphrag/index/outputs/)
- Enterprise RAG UX: “Do not silently choose between conflicting sources”; prompt “Discover the Source of Conflict”; list differences, versions, and responsible persons; recommended page structure includes abnormal states Conflict / expiration / insufficient evidence / no permission as first-class UI. — [JVDS Enterprise RAG UX](https://jiedastudio.com/en/share/ui-design/rag-enterprise-knowledge-base-ux)
- Citation UX patterns: three required states—**insufficient, conflicting, stale**; on conflict show the split and withhold a single verdict (especially price/ACL/safety); each citation needs title, source system, version/effective date, short excerpt, deep link. — [KSX RAG citation UX patterns](https://keshangxian.com/en/insights/rag-citation-ux-patterns)
- Synthmetric (Nov 2025): show conflicting sources side-by-side with differing excerpts; one-sentence disagreement summary (“Source A reports X; Source B reports Y”); optional “Most reliable” indicator from trust metrics without overstating certainty. — [Citations That Users Trust](https://synthmetric.com/citations-that-users-trust-design-patterns-for-rag-uis/)
- Ground (AI Design Lab prototype): when sources disagree, AI must not blend them; banner says sources disagree; user picks one or leaves the claim flagged; per-claim freshness/surety meters. Evolution from footnote lists → clickable claims → disagreement side-by-side. — [Ground](https://www.davidpaterni.com/portfolio/ai-product-design-lab/ground/)
- RippleOps already ships dual-live `CONTRADICTS`, Conflicts console with Prefer A/B / Keep both / Escalate, and copy that unresolved conflicts block work-order confirm; architecture audit notes Overview guided FLOW omits Conflicts though confirm is gated on unresolved CONTRADICTS. — [Conflicts.tsx](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/apps/web/src/pages/Conflicts.tsx); [current_product_audit.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/research_notes/RippleOps%20console%20UX%20flow/current_product_audit.md); [PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md)

### Inferences
- Map ContextOS `EvidenceConflictMarker` → RippleOps conflict card: `conflict_id`, subject/predicate, both claim values + evidence refs, `unresolved|resolved`, affected action (work-order confirm / stock write).
- Map `commit_allowed: false` → RippleOps confirm gate: disable Confirm on Actions/VoiceConsole when any open CONTRADICTS touches the proposed write’s subject/entity; show why.
- Do not treat GraphRAG `{TRUE,FALSE,SUSPECTED}` as the operator resolution vocabulary; keep RippleOps `verification_state` (`source_asserted` | `conflict` | `human_verified` | …) for governance and use GraphRAG status only as optional ingest signal.
- Integrating into main flow: surface conflict banner on Ask answer, Overview FLOW step, and confirm drawer—Conflicts page remains the durable queue, not the only entry.

### Gaps
- ContextOS is a foundational/spec product surface, not a widely shipped industrial console with published screenshots; UX mapping is by contract analogy, not measured field studies.
- No public Glean “conflict panel” product doc found; enterprise conflict disclosure patterns come mainly from design/architecture sources (JVDS, KSX, ContextOS, Ground).

## Legal/medical dual-opinion UI analogies?

### Takeaway
High-stakes domains keep competing opinions as separate, inspectable artifacts (never overwrite), show them side-by-side or as independent reports with agreement/disagreement summary, attach status/worklist lifecycle, and notify the requester when review completes—strong analogies for RippleOps dual-live claims + escalate.

### Cited Findings
- Medical radiology (AlemHealth): comparison reads load prior/current studies in synchronized side-by-side panels (up to six); Link scrolled series + Sync Windowing; dates on thumbnails. Request Review flow: study → Request Review → choose reviewer (colleague/senior/external) + note → status “Under Review” → reviewer notified + worklist → “Review Completed” with feedback attached inline; **review feedback does not overwrite the original report**. — [Comparing studies side by side](https://support.alemhealth.com/hc/en-us/articles/35033294667666-Comparing-studies-side-by-side); [Request Review Flow](https://support.alemhealth.com/hc/en-us/articles/26638947330450-Request-Review-Flow)
- MicroDicom: study statuses include Unread, In Progress, Reviewed, Urgent/STAT (red), On Hold, **Second Opinion**, Dictated, Signed; split-screen compare with synchronized zoom/pan/slice/windowing. — [MicroDicom features](https://www.microdicom.com/dicom-viewer-user-manual/features.html)
- Expert.Med: up to three independent radiologist reports plus AI summary of where they agree and differ; each report kept separately; patient can ask follow-ups against the aggregated view. — [Expert.Med](https://www.expert.med/)
- SecondOp: patient + specialist share the same DICOM study in-browser; evidence-cited clinical summary with findings linked to exact report lines; signed specialist opinion as a distinct deliverable. — [SecondOp](https://secondop.ai/)
- Legal citators (Shepard’s / KeyCite): treatment signals (followed, overruled, questioned, distinguished) at a glance; Analysis can show a case overruled on one point of law but followed on another, and jurisdiction splits. — [Citator Comparison (Franklin County Law Library)](https://fclawlib.libguides.com/ohiosecondary/citatorcomparison)
- Shepard’s At Risk (Lexis+): header notification when a case may be vulnerable because relied-upon authority was later negatively treated; opens analysis panel with highlighted passage, relied-upon authority, overruling case, links—**without changing the case’s own Shepard’s Signal** when there is no direct citing relationship. Notifications appear in document header, Citing Decisions, and Table of Authorities. — [Shepard’s At Risk](https://lnrc.custhelp.com/app/answers/answer_view/a_id/1129348/~/shepard%E2%80%99s-at-risk-on-lexis%2B-for-government-)
- LOIS (Filevine): green check vs amber caution on citations; hover shows exact quotation; Citate analyzes whether a highlighted holding is still good law including implicit conflicts traditional citators miss. — [LOIS Legal Research](https://support.filevine.com/hc/en-us/articles/55094400475931-LOIS-Legal-Research)
- Judicio: separate **verification** badge (Verified / Resolved to different case / Could not verify) and **treatment** badge—deliberately independent so a correctly resolved cite can still be overruled. No numeric confidence score in Research. — [Judicio Understanding results](https://docs.judicio.ai/legal-research/understanding-results)
- Fact-check / dual-source tools: Loki presents hierarchical credibility → claim → evidence → evidence detail and assists rather than replaces the human judgment; FACTS&EVIDENCE shows credibility coloring + evidence panel with support/not-supported/irrelevant and user toggles to include/exclude sources. — [Loki](https://arxiv.org/html/2410.01794); [FACTS&EVIDENCE PDF](https://arxiv.org/pdf/2503.14797v1.pdf)

### Inferences
- RippleOps escalate ≈ AlemHealth Request Review: attach conflict to a named owner, status under_review, notify, original claims remain dual-live until resolution_ref written.
- Prefer separate badges for “claim identity verified” vs “governance treatment” (Judicio pattern) rather than one overloaded confidence number.
- Shepard’s At Risk pattern maps well to plant ops: show an in-context banner on the work order / Ask answer when a related CONTRADICTS exists, even if the user did not open Conflicts—without silently changing claim text.

### Gaps
- Few published UX studies comparing “multi-report panel” vs “forced prefer A/B” for industrial maintenance operators.
- Document AI managed HITL is deprecated (post Jan 2025); analogy for confidence-threshold routing to human review remains historically useful but product is gone. — [Document AI HITL](https://docs.cloud.google.com/document-ai/docs/hitl)

## Blocking vs warning on write actions when conflicts exist?

### Takeaway
For required / safety / money / ACL-sensitive writes, industry pattern is **hard block until resolve or explicit escalate**; soft warnings suit informational reads or non-required conflicts. ContextOS and generic conflict-resolution UX both disable commit while required conflicts remain open and demand an audit trail of what was kept vs discarded.

### Cited Findings
- ContextOS: unresolved conflict → `EvidenceGate` insufficient → `commit_allowed: false`; resolution requires `resolution_ref` + selected evidence. — [ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph); [ContextOS 2026](https://contextosai.com/docs/evolution-2026)
- UX Patterns Guide — Conflict resolution: “blocks commit until required decisions are complete”; final commit disabled/intercepted while required conflicts unresolved, previews invalid, or manual-tool items open; when commit disabled, **state which conflicts or validation errors block it**; weak anti-pattern: silent last-write-wins or Commit while unresolved. — [Conflict resolution UX Pattern](https://uxpatternsguide.com/patterns/conflict-resolution/)
- The Verifier: “The server cannot save until approval is explicit”; persistence gated by one-time token; save UI shows blocked until human decides; dual adversarial lanes (support vs contradiction) so a confident answer cannot hide conflict. — [The Verifier](https://the-verifier.vercel.app/)
- KSX: on conflicting sources for price/ACL/safety, show the split and **withhold a single verdict**; insufficient/conflict/stale are launch-gated product states, not edge bugs. — [KSX RAG citation UX patterns](https://keshangxian.com/en/insights/rag-citation-ux-patterns)
- JVDS: better to refuse or surface conflict than quietly merge; “no answer” is an official system state. Latest/authoritative can be default **only when authority is clear**; otherwise display conflict. — [JVDS Enterprise RAG UX](https://jiedastudio.com/en/share/ui-design/rag-enterprise-knowledge-base-ux)
- LithicBlue: optional **document authority** levels can auto-resolve contradictions (later signed-off beats draft); humans Validate or Override (Claim A wins / Claim B wins / No conflict both valid). Viewing free; resolving gated to Pro—shows product distinction between disclose vs adjudicate. — [LithicBlue Managing Contradictions](https://www.lithicblue.com/docs/project-management/contradictions)
- Labelbox workflows: Issues pause the asset until formally resolved; Reject sends to Rework; reviewer Approve/Reject is a hard gate before Done. ConflictResolutionStrategy on import: KeepExisting / OverrideWithPredictions / OverrideWithAnnotations—explicit, never silent. — [Labelbox Issues](https://docs.labelbox.com/horizon/guides/issues-comments); [Labelbox Workflows](https://docs.labelbox.com/horizon/guides/workflows); [Labelbox Project API](https://docs.labelbox.com/horizon/developer-guides/project)
- Google Document AI HITL (historical): confidence-threshold filters routed low-confidence extractions to human verification **before** critical business use; product deprecated after 2025-01-16. — [Document AI HITL](https://docs.cloud.google.com/document-ai/docs/hitl)
- RippleOps Conflicts page already states unresolved conflicts block work-order confirm. — [Conflicts.tsx](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/apps/web/src/pages/Conflicts.tsx)

### Inferences
- **Block** Confirm for work orders / stock writes when an open CONTRADICTS shares subject/entity with the proposal; copy must name the blocking conflict_id(s) and link to resolve.
- **Warn** (amber banner, still allow read/clarify) on Ask answers that cite conflicting claims but propose no write; still withhold a single assertive SOP sentence.
- Optional later: authority-rule auto-prefer (LithicBlue document authority) for low-risk predicates only; never for safety/torque/lockout—always human Prefer/Escalate.
- Escalation is not a soft bypass of the gate: escalate should leave confirm blocked and transfer ownership (AlemHealth Under Review), unless policy defines “escalate + proceed under supervisor override” as a recorded exception with resolution_ref.

### Gaps
- No public A/B study found quantifying plant-operator error rates for warn-only vs block-on-conflict for work-order confirms.
- RippleOps confirm-gate enforcement path in Actions/VoiceConsole vs Conflicts page was flagged as FLOW-incomplete in the product audit; this research recommends in-path blocking UI regardless.

## Notification / badge patterns for unresolved conflicts?

### Takeaway
Badge only what the current operator can act on; use attention/amber for unresolved conflicts that gate writes; hide zero counts; put count on the primary operator surfaces (nav Conflicts item, Overview, confirm drawer)—not only a buried Knowledge leaf. Pair badge → durable queue with unresolved count and deep links into the conflicting unit.

### Cited Findings
- Statecraft Notifications: classify events as action-required / informational / history; **badge counts action-required only**, not every unread; each item links to the exact place; inline actions for common responses (Approve, Reply, Mark done). — [Statecraft Notifications](https://statecraftux.com/patterns/notifications)
- Cinatra: “Needs action” = viewer-eligible decisions, not raw pendingness; bell is badge + link to `/notifications` (no flyout); badge driven by same eligibility signal. — [Cinatra Application Design — Notifications](https://docs.cinatra.ai/references/design/application-design-notifications.html)
- PatternFly Notification badge: unread (blue) vs **attention (red)** for severity=error; use attention only when infrequent and truly immediate; report count in most cases; unread alerting loses effect if always present. — [PatternFly Notification badge](https://www.patternfly.org/components/notification-badge/design-guidelines/)
- UX Patterns Guide: conflict list state with **unresolved count and current conflict position**; open resolver from a known conflict; clear conflict badge only after server accepts resolved version. — [Conflict resolution UX Pattern](https://uxpatternsguide.com/patterns/conflict-resolution/)
- LithicBlue: stats bar Total / **Awaiting Review (highlighted)** / Validated / Overridden; reach conflicts from source file “View contradictions” as well as project Contradictions view. — [LithicBlue Managing Contradictions](https://www.lithicblue.com/docs/project-management/contradictions)
- Shepard’s At Risk: multi-location notifications (header + citing tab + TOA) without inventing a false primary signal change. — [Shepard’s At Risk](https://lnrc.custhelp.com/app/answers/answer_view/a_id/1129348/~/shepard%E2%80%99s-at-risk-on-lexis%2B-for-government-)
- Labelbox Issues tab: filter All / Open / Resolved; issue marker jumps to the exact label spot; creating an issue pauses workflow. — [Labelbox Issues](https://docs.labelbox.com/horizon/guides/issues-comments)
- Scale SGP queues: priority-ordered personal + general queues; statuses Pending → In Progress → Completed → Audit; skip demotes priority; dashboard shows queue progress. — [SGP Annotation Queue](https://docs.gp.scale.com/docs/annotation-queue)
- RippleOps audit: Conflicts exists under Knowledge nav but Overview guided FLOW omits it though confirm depends on it—classic “buried nav item” failure. — [current_product_audit.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/research_notes/RippleOps%20console%20UX%20flow/current_product_audit.md)

### Inferences
- Recommended RippleOps badge set:
  1. Nav `Conflicts` label + numeric badge = count of unresolved CONTRADICTS the user can resolve/escalate (hide at 0).
  2. Overview FLOW: include Conflicts as an explicit step when count > 0 (amber).
  3. Confirm drawer: hard stop + “N conflicts block confirm” with deep link to first conflict.
  4. Ask/Voice answer: inline conflict chip when cited claims have open CONTRADICTS (Shepard’s At Risk–style contextual alert).
- Prefer amber/attention for unresolved conflicts that gate writes; reserve red for system/error severity so conflict backlog does not cry-wolf.
- Do not badge “informational” conflict discoveries the operator cannot adjudicate; route those to history or owner assignment.

### Gaps
- PatternFly attention=red may be too strong for chronic unresolved SOP conflicts; plant UX may need a dedicated “conflict amber” token (seen in some sync UIs) but no single open standard.
- No published PatternFly/Statecraft example specifically labeled “knowledge claim conflict”; mapping is by analogy from approvals/errors/sync conflicts.

## Side-by-side prefer A/B + escalate flows that feel trustworthy?

### Takeaway
Trustworthy adjudication UX: one-line disagreement summary; side-by-side Claim A/B with source, date, excerpt, deep link; AI suggestion labeled as suggestion (never as human verdict); actions Prefer A / Prefer B / Keep both (scoped) / Escalate; advance through remaining conflicts; record who decided; leave losing evidence auditable.

### Cited Findings
- LithicBlue: Claim A vs Claim B with sources + dates; AI Reasoning shown; **Validate** (agree with AI) vs **Override** (A wins / B wins / No conflict both valid + note); By Document (Validate All) vs By Claim; jump-to-quote in source; Show resolved. Document authority can auto-prefer higher authority. — [LithicBlue Managing Contradictions](https://www.lithicblue.com/docs/project-management/contradictions)
- Liro Citation Verification (added Oct 2026): claim beside evidence excerpts; human verdicts supported / partly / unsupported / **conflicting**; model verdict labeled “Suggested by a model, not checked” and counted as still needing a person; `advanceOnVerdict` moves to next unreviewed claim. — [Liro Citation Verification](https://liro.dev/components/citation-verification)
- Ground: disagreeing sources side by side; banner; pick one or leave flagged; review log of every claim checked; softening wording ≠ adding evidence. — [Ground](https://www.davidpaterni.com/portfolio/ai-product-design-lab/ground/)
- The Verifier: dual lanes Support vs Contradiction; deterministic date-metadata tie-break as proposal; human approval before save; voice or button. — [The Verifier](https://the-verifier.vercel.app/)
- UX Patterns Guide: durable workspace listing every unresolved conflict; name each version source; separate choose-local / choose-remote / merge / save-copy / skip / commit; resolved preview + discarded-change summary before commit; escalate unsupported/high-risk to manual route; avoid ambiguous “Ours/Theirs” without owner/timestamp. — [Conflict resolution UX Pattern](https://uxpatternsguide.com/patterns/conflict-resolution/)
- Honest UI Conflict Resolver: lists only true conflicts; choose mine / theirs / write different value; header counts conflicts left. — [Honest UI Conflict Resolver](https://www.honestui.com/docs/product/conflict-resolver)
- Synthmetric: one-sentence disagreement + side-by-side excerpts + optional Most reliable without overclaiming. — [Citations That Users Trust](https://synthmetric.com/citations-that-users-trust-design-patterns-for-rag-uis/)
- Loki HITL principles: Transparency and Trust; Hierarchical Presentation; Assisting, not Replacing. — [Loki](https://arxiv.org/html/2410.01794)
- AlemHealth escalate analog: Request Review with optional note → Under Review → Review Completed; original preserved. — [Request Review Flow](https://support.alemhealth.com/hc/en-us/articles/26638947330450-Request-Review-Flow)
- RippleOps current resolver: Prefer this (A/B), Keep both (reviewed), Escalate, Inspect in Graph—aligned with industry actions but thin on evidence excerpts, AI-suggestion labeling, unresolved progress (“2 of 3”), and in-path confirm gating. — [Conflicts.tsx](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/apps/web/src/pages/Conflicts.tsx)

### Inferences
- Trust checklist for RippleOps prefer A/B + escalate:
  1. Headline: “Sources disagree on {predicate} for {subject}.”
  2. Columns: claim value, doc title, version/effective dates, owner, SUPPORTS excerpt, deep link.
  3. Buttons: Prefer A | Prefer B | Keep both under different scopes | Escalate to {owner} — labeled with consequence (“Prefer A will unlock confirm for WO-…; losing claim stays auditable”).
  4. If system suggests a winner (authority rule / date), label “Suggested — not human-verified” (Liro).
  5. Progress: “Conflict 2 of 5 · Confirm still blocked”.
  6. Escalate opens assignee + note; status under_review; Confirm remains blocked until Prefer/Keep-both or policy override with resolution_ref.
  7. After resolve: clear badges only when API accepts; show resolution in audit/Decision Record.
- Integrate into main operator flow: Ask answer conflict card → “Resolve now”; Actions confirm blocked → same card inline; Overview FLOW step; Conflicts page as backlog—four entries, one resolver component.

### Gaps
- LithicBlue/Ground/Liro are knowledge/finance/prototype UIs—not published plant-floor operator studies; industrial voice constraints (short spoken disagreement + confirm) need product-specific design beyond these sources.
- Limited open detail on Scale’s contributor UI for “two model predictions conflict” beyond queue/priority/rework mechanics.
