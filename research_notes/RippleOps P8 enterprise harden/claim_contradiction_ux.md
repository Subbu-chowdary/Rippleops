# Claim/evidence contradiction handling for RippleOps (P8)

## How do systems keep conflicting assertions with provenance (without merging)?

### Takeaway
Production-grade patterns treat claims as immutable, evidence-backed nodes: conflicting propositions coexist as separate claims linked by typed edges (`SUPPORTS` / `CONTRADICTS`), each carrying `evidence_ref` / source provenance; resolution is recorded as a separate review artifact—never by collapsing or silently ranking away the loser.

### Cited Findings
- RippleOps architecture already states: “Claims are first-class; conflicting claims stay separate with supporting evidence,” with Claim nodes carrying `verification_state` and minimum provenance metadata (`tenant_id`, `source_id`, `source_version`, `content_hash`, `valid_from`/`valid_to`, `confidence`, etc.). — [RippleOps PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md)
- Current RippleOps ingest extracts Claim nodes + `SUPPORTS` edges from chunks (`verification_state: source_asserted`) but does **not** yet emit `CONTRADICTS` or contradiction groups. — [claims.py](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/services/ingest/rippleops_ingest/claims.py)
- Microsoft GraphRAG optional covariates/claims store subject/object ids, claim type, **status ∈ {TRUE, FALSE, SUSPECTED}**, start/end dates, description, `source_text`, and `text_unit_id` linkage—statused claims with TextUnit provenance rather than merged triples. Claim extraction is **off by default** (needs prompt tuning). — [GraphRAG Outputs](https://microsoft.github.io/graphrag/index/outputs/); [knowledge_context_graphs notes](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/knowledge_context_graphs.md)
- Claimify extracts self-contained, verifiable claims via Selection → Disambiguation → Decomposition; principles require each claim entailed by source text, understandable alone, and that unresolvable ambiguity be **flagged rather than arbitrarily resolved**. — [Claimify blog (Microsoft Research)](https://www.microsoft.com/en-us/research/blog/claimify-extracting-high-quality-claims-from-language-model-outputs/)
- VeriTrail models multi-step workflows (including GraphRAG) as a DAG; for each Claimify claim it selects supporting/refuting **sentences by programmatic IDs** (discarding hallucinated IDs), then assigns Fully Supported / Not Fully Supported / **Inconclusive** (explicitly when source text is ambiguous or **conflicting**). Returns evidence trails (sentence + node ID + summary) for provenance and error-stage localization. Research-only as of Aug 2025 blog; accepted ICLR 2026. — [VeriTrail blog](https://www.microsoft.com/en-us/research/blog/veritrail-detecting-hallucination-and-tracing-provenance-in-multi-step-ai-workflows/); [VeriTrail ICLR 2026 PDF](https://proceedings.iclr.cc/paper_files/paper/2026/file/42ec51d1031d25eca238ccc67559fe84-Paper-Conference.pdf)
- ContextOS Knowledge Graph (foundational spec, last reviewed 2026-10-16): every edge requires `evidence_ref`; on contradictory facts for the same `(subject, predicate)`, retrieval returns **both** edges plus an `EvidenceConflictMarker` (`unresolved` | `resolved`). Unresolved conflicts are never silently ranked away; compiler marks view `insufficient` and `commit_allowed: false`. Resolution must name `resolution_ref` and selected evidence for replay. “The graph detects and describes the disagreement; it does not grant the model authority to resolve it.” — [ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph)
- rrxiv claim-graph spec: claim nodes are **immutable**; updates are new claims with `extends` edges; edge types include `supports` and `contradicts` (“X and Y cannot both be true within their stated scopes”); `contradicts` is non-transitive; disputes about whether a contradiction exists are themselves annotations (`disputed_by`). — [rrxiv 0003 Claim graph](https://rrxiv.com/spec/0003-claim-graph)
- Agent Evidence claim-map draft: support edges include `supports`, `partially_supports`, `contradicts`, `qualifies`; status `contradicted` **must preserve the counter-evidence edge**; `supported` requires supporting edges and no unresolved contradiction of equal/higher authority. — [Agent Evidence claim map](https://limecloud.github.io/agentevidence/en/contracts/claim-map)
- Mareforma: `supports[]` is the provenance chain; `contradicts[]` documents explicit tension—**both claims coexist; neither is silently overwritten**. — [Mareforma The graph](https://docs.mareforma.com/concepts/the-graph)
- Biomedical claim-level evidence graphs use typed edges: Support, Contradiction, Refinement, Supersession, Context, Provenance; design is claim-centric (one document may hold multiple claims with different statuses). — [JAAIR KG-enhanced RAG for conflicting evidence](https://jaair.org/index.php/home/article/view/327)
- Zep/Graphiti takes a different path for **agent memory**: on temporal-overlap contradiction, sets `t_invalid` of the superseded edge to the new edge’s `t_valid` (invalidation/supersession rather than dual-live claims). Useful for conversational memory; poorer fit where both enterprise sources must remain auditable. — [Zep arXiv:2501.13956](https://arxiv.org/abs/2501.13956); [knowledge_context_graphs notes](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/knowledge_context_graphs.md)
- ORCHID (high-risk property classification): “Any conflicting snippets are also visible”; “does not hide conflicting evidence”; VR validator emits AGREE / REVIEW / CONFLICT; CONFLICT routes to SME; append-only audit run-card. — [ORCHID arXiv HTML](https://arxiv.org/html/2511.04956); [ORCHID ACL anthology PDF](https://aclanthology.org/2026.rag4reports-1.7.pdf)
- FalkorDB GraphRAG grounding: evidence trail = answer → passages/facts/relationships with source attribution; `chunk_id` closes the loop to documents. — [FalkorDB Reliability and Grounding](https://docs.falkordb.com/graphrag/reliability-and-grounding)

### Inferences
- For RippleOps (confirm-gated industrial ops), prefer the **dual-live claim + CONTRADICTS edge + ConflictMarker** pattern (ContextOS / rrxiv / Agent Evidence / ORCHID) over Zep-style silent invalidation of the older edge—operators need both SOPs/work-orders visible.
- Distinguish three layers: (1) **corpus claims** stored in the KG with SUPPORTS evidence; (2) **answer-time verification** (VeriTrail/Claimify-style trails over the generation DAG); (3) **conflict adjudication** recorded as human/rule `resolution_ref`, not LLM merge.
- Recommended edge taxonomy for P8: keep existing `SUPPORTS` (Chunk/Evidence → Claim) and `ABOUT` (Claim → Entity/Subject); add `CONTRADICTS` (Claim ↔ Claim, undirected-as-bidirectional or paired); optional later: `QUALIFIES`, `SUPERSEDES` (temporal authority), `ABOUT_SAME_ASPECT` / conflict-group node.

### Gaps
- No single industry-standard JSON schema for “contradiction groups” across vendors; ContextOS and Agent Evidence are the closest portable contracts, but neither is a de-facto enterprise standard.
- Limited public production writeups of SUPPORTS/CONTRADICTS at plant/SOP scale (most are research or foundational specs).

## What UX patterns work for operators (side-by-side evidence, verification_state)?

### Takeaway
Operator trust UX treats conflict as a first-class system state: disclose disagreement in one sentence, show side-by-side excerpts with version/owner/dates, deep-link to spans, surface `verification_state` / verdict badges, and block or escalate actions until a human or authority rule resolves—never a silent single answer.

### Cited Findings
- Enterprise RAG UX guidance: “Do not silently choose between conflicting sources”; prompt “Discover the Source of Conflict,” list differences, versions, and responsible persons; recommended page structure includes Conclusion + scope + update time, sentence-level citations, Evidence Panel (status/version/owner/permissions/snippets), and **explicit abnormal states**: Conflict, expiration, insufficient evidence, no permission. — [JVDS Enterprise RAG UX](https://jiedastudio.com/en/share/ui-design/rag-enterprise-knowledge-base-ux)
- Citation UX patterns: three required states—**insufficient, conflicting, stale**; on conflict show the split and withhold a single verdict (especially price/ACL/safety); each citation needs title, source system, version/effective date, short excerpt, deep link; align highlights to citable units. — [KSX RAG citation UX patterns](https://keshangxian.com/en/insights/rag-citation-ux-patterns)
- Synthmetric design patterns: side-by-side conflicting sources with differing excerpts; one-sentence disagreement summary (“Source A reports X; Source B reports Y”); optional “Most reliable” indicator from trust metrics—without overstating certainty. — [Citations That Users Trust](https://synthmetric.com/citations-that-users-trust-design-patterns-for-rag-uis/)
- Glean citations (enterprise search UX baseline): inline markers + View sources; hover preview; open native app under existing permissions; **citations never grant new access**; deep-linked citations (Q4 2025+, REST Beta) add `referenceRanges[].snippets[]` with quoted text and optional page numbers; fall back to document-level when match uncertain to avoid misleading users; thumbs-down includes “Used incorrect citation or source.” — [Glean Citations docs](https://docs.glean.com/user-guide/assistant/glean-chat/glean-chat-citations/glean-citations); [Glean Deep Linked Citations](https://developers.glean.com/guides/chat/deep-linked-citations)
- VeriTrail operator affordance: instead of reading all DAG nodes, users review selected evidence sentences + summaries; for unsupported claims, UI can show **error stage** (where hallucination entered). Verdicts Fully Supported / Not Fully Supported / Inconclusive map cleanly to verification badges. — [VeriTrail blog](https://www.microsoft.com/en-us/research/blog/veritrail-detecting-hallucination-and-tracing-provenance-in-multi-step-ai-workflows/)
- ORCHID operator loop: provisional decision + cited snippets → VR gate → AGREE (auto if confidence > τ) else SME Accept/Override with short rationale; conflicting snippets remain visible to reviewers; feedback into append-only audit. — [ORCHID arXiv HTML](https://arxiv.org/html/2511.04956)
- GraphRAG claim status vocabulary `{TRUE, FALSE, SUSPECTED}` is an LM-derived correctness assessment on extracted covariates—different from RippleOps `verification_state` (process/governance state), but useful as an optional extraction signal. — [GraphRAG Outputs](https://microsoft.github.io/graphrag/index/outputs/)
- RippleOps retrieval target already lists: evidence sufficiency → citation validation → **answer / clarify / conflict** as terminal paths. — [PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md)
- Prior RippleOps research: production claim systems use coverage/conflict gates + human REVIEW/CONFLICT more often than fully automatic contradiction resolution; LLMs as contradiction validators show **high precision, lower recall**. — [hybrid_retrieval_evidence.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/hybrid_retrieval_evidence.md); [Contradiction Detection arXiv:2504.00180](https://arxiv.org/abs/2504.00180)

### Inferences
- Recommended operator UX for RippleOps:
  1. **Answer banner**: `verification_state` chip (`source_asserted` | `conflict` | `human_verified` | `superseded` | `insufficient`).
  2. **Conflict card**: one-line “Sources disagree on {predicate} for {subject}”; two columns of claim text + excerpt + doc title/version/owner/effective dates; deep-link buttons.
  3. **Evidence panel**: SUPPORTS snippets per claim; Glean-style hover quote when span available.
  4. **Action gate**: if conflict touches a proposed action’s precondition, set `AWAITING_APPROVAL` with conflict payload; no auto-merge.
  5. **Resolution affordance**: “Prefer A / Prefer B / Escalate to owner / Mark both valid under different scopes” → writes `resolution_ref` + updates `verification_state`.
- Voice UX (RippleOps voice path): speak the disagreement in one short sentence and offer clarify/escalate—do not pick a winner orally without confirm.

### Gaps
- Glean public docs emphasize citation deep-links and ACL inheritance, not a documented first-class “conflict panel” UX; conflict-disclosure patterns come mainly from design/architecture sources (JVDS, KSX, ContextOS, ORCHID) rather than Glean product screenshots.
- No measured usability study found for industrial maintenance operators comparing side-by-side vs. “most reliable” default.

## What is a minimal API contract for listing contradictions for a subject/entity?

### Takeaway
A minimal list-contradictions API returns, for a subject (entity/CEID), open conflict groups keyed by `(subject, predicate)` or claim-pair, each with both claim payloads, evidence refs, status, and optional resolution—enough to render the operator conflict card and gate actions.

### Cited Findings
- ContextOS conflict marker shape (production-adjacent contract):
  ```json
  {
    "conflict_id": "conflict:order:ord_881:identity",
    "evidence_refs": ["kg:orders/881#snapshot_41", "crm:orders/881#snapshot_19"],
    "requirements": ["order_lookup"],
    "status": "unresolved",
    "subject": "order:ord_881",
    "predicate": "canonical_order_id",
    "values": ["ord_881", "ord_992"]
  }
  ```
  Retrieval responses also embed `snapshot_version`, `ontology_version`, `hops[]` with per-hop `evidence_ref`, and `conflicts[]`. — [ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph)
- Agent Evidence claim record fields: `claim_id`, `claim_type`, `text`/`range_ref`, `status`, `confidence`, `support_edges`, `risk`, `owner_ref`. — [Agent Evidence claim map](https://limecloud.github.io/agentevidence/en/contracts/claim-map)
- ORCHID validator verdict `v ∈ {AGREE, REVIEW, CONFLICT}` with validation confidence; routing when not AGREE or below τ. — [ORCHID ACL PDF](https://aclanthology.org/2026.rag4reports-1.7.pdf)
- Glean deep-link citation fragment (for evidence payloads inside conflict cards): `sourceDocument{id,datasource,title,url}` + optional `referenceRanges[].snippets[{text, pageNumber}]`. — [Glean Deep Linked Citations](https://developers.glean.com/guides/chat/deep-linked-citations)
- RippleOps Claim properties today: `subject`, `predicate`, `object`, `text`, `verification_state`, `confidence`, `chunk_id`, `doc_id`, `doc_version`. Edges: `SUPPORTS` (chunk→claim), `ABOUT`. — [claims.py](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/services/ingest/rippleops_ingest/claims.py)
- RippleOps SPRINTS names remaining P8 work including “claim contradiction UI.” — [SPRINTS.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/SPRINTS.md)

### Inferences
- **Suggested minimal RippleOps contract** (aligned to existing Claim shape + ContextOS marker):

  `GET /v1/entities/{entity_id}/contradictions?status=unresolved`

  ```json
  {
    "entity_id": "machine:press-04",
    "snapshot_version": "...",
    "conflicts": [
      {
        "conflict_id": "conflict:machine:press-04:REQUIRES",
        "subject": "machine:press-04",
        "predicate": "REQUIRES",
        "status": "unresolved",
        "verification_state": "conflict",
        "claims": [
          {
            "claim_id": "claim-aaa",
            "text": "...",
            "object": "...",
            "verification_state": "source_asserted",
            "confidence": 0.55,
            "valid_from": null,
            "valid_to": null,
            "supports": [
              {
                "chunk_id": "...",
                "doc_id": "...",
                "doc_version": "...",
                "excerpt": "...",
                "url": "..."
              }
            ]
          },
          { "claim_id": "claim-bbb", "...": "..." }
        ],
        "edge_type": "CONTRADICTS",
        "detected_at": "...",
        "detection_method": "nli|rule|human",
        "resolution": null
      }
    ]
  }
  ```

- Companion write APIs for P8+:
  - `POST /v1/conflicts/{conflict_id}/resolve` body: `{ choice: "prefer_a"|"prefer_b"|"scope_both"|"escalate", rationale, actor_id }` → sets `resolution_ref`, updates claim `verification_state`.
  - Answer path already returns conflict in evidence bundle (bundle-before-generation pattern from prior research).

- Detection heuristics for P8 ship: same `(normalized subject, predicate)` with incompatible objects + optional NLI/LLM confirm; persist `CONTRADICTS` edge + Conflict node/group—do not delete either Claim.

### Gaps
- No public OpenAPI from Glean/Microsoft for a dedicated “list contradictions by entity” endpoint; the contract above is synthesized from ContextOS + RippleOps Claim schema, not copied from a shipped enterprise API.
- Exact entity-linking quality needed before `(subject, predicate)` conflict detection is reliable at plant scale was not quantified in reviewed sources.

## What should ship in P8 vs later?

### Takeaway
P8 should ship **detect + store + disclose + gate**: CONTRADICTS edges, unresolved conflict listing API, operator side-by-side UI with verification_state, and action blocking—defer Claimify/VeriTrail-grade multi-step trails, automatic adjudication, SUPERSEDES ontology, and advanced NLI ensembles to later phases.

### Cited Findings
- RippleOps P8 scope: “Enterprise harden — Isolation, recovery, benches”; SPRINTS explicitly lists **claim contradiction UI** among remaining P8 items; P3 already delivered Claim + DocumentVersion + SUPPORTS foundations. — [PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md); [SPRINTS.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/SPRINTS.md)
- AUDIT deferred S10 “Claims / contradictions” / “Speak-both-sides not first-class.” — [AUDIT_2026-11-28.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/AUDIT_2026-11-28.md)
- Prior hybrid-retrieval research recommendation: ship ACL-trimmed hybrid retrieval + deterministic evidence packs for production; treat **automatic contradiction resolution**, abductive missing-premise generation, and cryptographic citation receipts as optional/research until ROI proven; production systems prefer coverage/conflict gates + human REVIEW. — [hybrid_retrieval_evidence.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/hybrid_retrieval_evidence.md)
- VeriTrail is **research-only, not commercially available** (Aug 2025); valuable as design inspiration for evidence trails and Inconclusive verdicts, not a P8 dependency. — [VeriTrail blog](https://www.microsoft.com/en-us/research/blog/veritrail-detecting-hallucination-and-tracing-provenance-in-multi-step-ai-workflows/)
- GraphRAG claim extraction off-by-default; claim status TRUE/FALSE/SUSPECTED oriented historically around malicious-behavior covariates—not a drop-in for industrial SOP conflicts. — [GraphRAG Outputs](https://microsoft.github.io/graphrag/index/outputs/)
- ContextOS: unresolved conflict → `commit_allowed: false` is the enterprise action-gating pattern RippleOps already approximates with propose/confirm. — [ContextOS Knowledge Graph](https://contextosai.com/docs/foundations/knowledge-graph)
- Contradiction detectors (LLM validators) still miss many contradictions (low recall)—unsafe as sole gate without human escalation path. — [Contradiction Detection arXiv:2504.00180](https://arxiv.org/abs/2504.00180)

### Inferences

| Ship in **P8** | Defer **later (P9+)** |
| --- | --- |
| Persist both Claims; add `CONTRADICTS` edge (+ optional Conflict group id) | Claimify-quality LLM claim extraction replacing heuristics |
| `verification_state` values: at least `source_asserted`, `conflict`, `human_verified`, `insufficient` | Full VeriTrail DAG provenance over multi-agent workflows |
| `GET .../contradictions` + conflict payload in answer evidence bundle | Auto-resolution via source-authority ML ranking |
| Operator UI: conflict banner + side-by-side excerpts + deep link to doc/chunk | SUPERSEDES / QUALIFIES edge taxonomy + bi-temporal invalidation UX |
| Gate actions when unresolved conflict intersects proposal | Community-report GraphRAG claim covariates at scale |
| Human resolve API writing `resolution_ref` + audit event | Calibrated NLI ensembles (HALT-RAG-style) as default detector |
| Detection: rule on same `(subject, predicate)` + lightweight LLM/NLI confirm with **high-precision, escalate-on-uncertain** | Voice-native multi-turn conflict mediation |

- Align P8 with “speak both sides” from AUDIT S10: answers must surface conflict, not merge.
- Keep Zep-style edge invalidation for **conversation memory only** (if used); enterprise SOP/work-order claims stay dual-live.

### Gaps
- RippleOps P8 “enterprise harden” mixes isolation/recovery/benches with contradiction UI—exact sprint capacity split is a product call not fixed by external literature.
- No measured latency budget published for contradiction detection at RippleOps’ Relate single-writer constraints; treat detection as async/index-time plus cheap query-time join for P8.
