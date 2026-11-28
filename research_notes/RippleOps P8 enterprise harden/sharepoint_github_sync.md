# Production incremental sync SharePoint OneDrive GitHub

Design notes for RippleOps P8 connectors. Maps Microsoft Graph / SharePoint / OneDrive and GitHub incremental sync patterns onto the existing Go `connector.Connector` surface (`Validate`, `Discover`, `Fetch`, `ListChanges`, `GetPermissions`) already used by Jira / Slack / Drive adapters. Cursor contract in-repo already states: never advance durable cursor before changes are safely recorded (`packages/go/connector/types.go`, `docs/PRODUCTION_ARCHITECTURE.md`).

## SharePoint Graph delta queries driveItem changes site permissions sync

### Takeaway
Use per-drive `driveItem: delta` as the primary change feed (initial crawl + incremental); combine Graph change notifications (webhooks) as a wake-up signal, not as the source of truth. Permission / ACL sync is a separate harder path: delta can annotate sharing changes only with privileged Prefer headers + `Sites.FullControl.All`, otherwise schedule permission re-fetch / periodic full ACL reconcile.

### Cited Findings
- Delta query (change tracking) discovers created, updated, or deleted entities without full re-reads; it is a **pull** model, while change notifications are a **push** model — [Microsoft Graph delta query overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Typical pattern: GET with `/delta` → follow `@odata.nextLink` until `@odata.deltaLink` → later poll that `deltaLink` for changes; a page never contains both links — [Microsoft Graph delta query overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- SharePoint / OneDrive file sync uses `driveItem: delta` on paths such as `GET /sites/{siteId}/drive/root/delta`, `GET /drives/{drive-id}/root/delta` — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Optional `token` parameter: unspecified = enumerate current hierarchy; `token=latest` = empty response with latest delta token (sync-from-now without full crawl); prior token = changes since that token — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); note OneDrive/SharePoint use `token=latest` while Entra resources use `$deltatoken=latest` — [delta query overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Deleted drive items return a `deleted` facet; clients must remove them from local state; delete a folder locally only after it is empty post-sync — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0)
- Microsoft-recommended large-scale pattern: **Discover** locations → **Crawl** via delta → **Notify** via webhooks → **Process changes** via delta again; poll delta alone at high rates causes throttling — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Discover sites with `GET /sites` (and site delta on beta as it rolls out); discover libraries with `/sites/{id}/drives`; each document library is a separate drive to delta/subscribe — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Webhooks: subscribe via Graph subscriptions on drive root (`sites/{site-id}/drive/root` or `/drives/{id}/root`); drive root / list notifications support only `changeType: updated` (covers add/update/delete under hierarchy); acknowledge quickly (202) then run delta — [subscription resource](https://learn.microsoft.com/en-us/graph/api/resources/subscription?view=graph-rest-1.0); [create subscription](https://learn.microsoft.com/en-us/graph/api/subscription-post-subscriptions?view=graph-rest-1.0); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online); [webhook delivery](https://learn.microsoft.com/en-us/graph/change-notifications-delivery-webhooks)
- Even with webhooks, Microsoft recommends a periodic delta catch-up (≤ once/day) so missed notifications do not permanently diverge — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Use `cTag` to decide whether file **content** changed before downloading `/content` — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Permission hierarchy optimization: `Prefer: hierarchicalsharing` returns sharing for hierarchy roots + items with explicit sharing changes (not every inheriting child) — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Permission-change annotation: `Prefer: deltashowsharingchanges` marks items with `"@microsoft.graph.sharedChanged":"True"`; requires joining `Prefer: deltashowremovedasdeleted, deltatraversepermissiongaps, deltashowsharingchanges`; **requires `Sites.FullControl.All`** — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Security webhooks: register subscription with `prefer: includesecuritywebhooks` to get notified when item permissions change (SharePoint / OneDrive for Business only, not consumer OneDrive) — [create subscription](https://learn.microsoft.com/en-us/graph/api/subscription-post-subscriptions?view=graph-rest-1.0); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Least-privilege scanning often uses `Files.Read.All` / `Sites.Read.All` (or `Sites.Selected`); Azure sample **sharepoint-foundryIQ-secure-sync** deliberately skips FullControl and instead: delta for content + **full permission re-scan** via `GET .../items/{id}/permissions` each run — [Azure sample sync README](https://github.com/Azure-Samples/sharepoint-foundryIQ-secure-sync/blob/main/src/sync/README.md)
- Community / RAG research notes: delta does **not** reliably catch library-level ACL changes, SharePoint group membership changes, or M365 group membership changes (items themselves unchanged); recommend periodic full permission re-sync — [voitta sharepoint-permissions-research](https://github.com/voitta-ai/voitta-rag/blob/roman/docs/sharepoint-permissions-research.md); Microsoft Q&A reports cases where permission removal only surfaces drive root without `@microsoft.graph.sharedChanged` on the file — [Microsoft Q&A](https://learn.microsoft.com/en-gb/answers/questions/5937149/how-to-identify-sharepoint-permission-changes-usin)
- Throttling: honor `429`/`503` + `Retry-After`; pause **all** tenant requests while throttled; prefer off-peak for heavy crawls — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Sync reset: delta may return `410 Gone` with empty token → full resync required; tokens expire (directory objects ~7 days; Outlook depends on cache); expect replays and eventual-consistency delays — [delta query overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Also supported: `listItem: delta` and sites delta (for site structure) — [delta query overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Airbyte SharePoint **files** connector: incremental uses file last-modified / start_date cutoff (not Graph deltaLink as primary documented cursor) — [Airbyte Microsoft SharePoint](https://docs.airbyte.com/integrations/sources/microsoft-sharepoint); Airbyte SharePoint **Lists** enterprise uses client-side filter on `lastModifiedDateTime` / `_sharepoint_modified` — [Airbyte SharePoint Lists Enterprise](https://docs.airbyte.com/integrations/enterprise-connectors/source-sharepoint-lists-enterprise)
- Fivetran SharePoint: Magic Folder Mode is **not** incremental; Merge Mode is; change detection uses last modified date after historical sync — [Fivetran SharePoint](https://fivetran.com/docs/connectors/files/share-point)
- Unstructured SharePoint: incremental via provider version ID when `reprocess_all=false`; permissions metadata is point-in-time and **not** updated on ACL-only changes when incremental is on; Auth must migrate to Entra ID (SharePoint app principals deprecated, stop working for all tenants Apr 2, 2026) — [Unstructured SharePoint](https://docs.unstructured.io/pipelines/sources/sharepoint); [Unstructured workflows](https://docs.unstructured.io/pipelines/workflows)

### Inferences
- For RippleOps `ListChanges`: store opaque `Cursor.Token` = full `@odata.deltaLink` URL (or token extracted from it) **per drive**, not a timestamp watermark; GDrive’s `modifiedTime` watermark pattern is the wrong model for SharePoint at scale.
- Map Graph events: no deleted facet → `UPDATED`/`CREATED` (use presence in local store to distinguish); `deleted` facet → `DELETED`; `@microsoft.graph.sharedChanged` → `ACL_CHANGED` (emit without re-download if only ACL).
- `Discover` should enumerate configured sites → drives (libraries), optionally seed with `token=latest` if product only wants forward changes; default knowledge ingest should do full initial delta crawl.
- `GetPermissions` should call `GET /drives/{id}/items/{itemId}/permissions` and map to `PermissionSet` principals/groups; do **not** rely solely on Unstructured-style content-coupled ACL refresh for enterprise hardening.
- P8 MVP: content delta + webhook wake-up + permission fetch on Fetch / on content change + daily ACL reconcile. Full CDC: + security webhooks + `deltashowsharingchanges` (if customer grants FullControl) + group-membership reconcile job.

### Gaps
- Exact official token TTL for SharePoint **driveItem** delta tokens (directory vs Outlook TTLs are documented; driveItem TTL is less clearly stated as a fixed day count in the overview).
- No Microsoft-owned guarantee that every permission removal appears as `sharedChanged` on the affected item (Q&A + third-party notes conflict with ideal docs); treat as known reliability gap.
- RippleOps codebase does not yet implement SharePoint adapter; mapping above is design-only against existing interface.

## GitHub issues PRs docs REST GraphQL watermarks webhooks

### Takeaway
Prefer **REST** with `since` + `updated_at` watermarks (and ETag/If-None-Match polls) for issues/PRs/comments; use **webhooks** as the primary change signal when possible. GraphQL is useful for nested fetches / advanced search but has a separate points rate limit and no ETag conditional caching. Repo “docs” (markdown/wiki/code) need a different stream (Contents/Git Trees or commit-based), not the Issues API.

### Cited Findings
- GitHub REST lists repository issues via `GET /repos/{owner}/{repo}/issues` with `since` (ISO-8601), `state=all`, `sort`, `direction`; every PR is an issue but not every issue is a PR (`pull_request` key present on PRs) — [REST issues](https://docs.github.com/en/rest/issues/issues?apiVersion=latest)
- GitHub docs/best practices: **avoid polling**; subscribe to webhooks; if polling, use fixed schedule, honor `x-poll-interval`, authenticated **conditional requests** — [REST best practices](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
- Conditional GET: store `ETag`, send `If-None-Match` → `304 Not Modified` does **not** count against primary rate limit when authorized; `Last-Modified` / `If-Modified-Since` also supported on many endpoints — [REST best practices](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
- Caveat: ETags can differ across access tokens; conditional caching with rotating installation tokens may miss 304s — [github/docs issue #34689](https://github.com/github/docs/issues/34689)
- Primary REST rate limit: typically 5,000 req/hour authenticated (higher for GHEC org apps); GraphQL separate **points**/hour (often 5,000 points); secondary limits: ≤100 concurrent, per-endpoint/minute points, CPU time — [REST rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api); [GraphQL rate limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api)
- Webhook `issues` event actions include `opened`, `edited`, `closed`, `reopened`, `deleted`, `transferred`, etc.; `issue_comment` is separate; PR activity has `pull_request` / `pull_request_review` / `pull_request_review_comment` — [Webhook events](https://docs.github.com/en/webhooks/webhook-events-and-payloads)
- Collaborator ACL: `GET /repos/{owner}/{repo}/collaborators` returns role/`permissions`; cannot differentiate org-level vs repo-level grant; needs write/maintain/admin (or org membership) — [Collaborators API](https://docs.github.com/en/rest/collaborators/collaborators)
- Webhook `member` event: collaborator `added` / `edited` / `removed` for permission changes — [Webhook events](https://docs.github.com/en/webhooks/webhook-events-and-payloads)
- Prismatic GitHub poll pattern: query issues with `since` = stored position, `state=all`, oldest-first; because `since` is inclusive, dedupe records in the same second; advance position to newest `updated_at` only after processing; empty poll leaves cursor unchanged — [Prismatic GitHub connector](https://prismatic.io/docs/components/github.md)
- Airbyte GitHub: issues/comments/review comments are “pure incremental” via server-side `since`; many other streams are semi-incremental (read all, emit new); `since` inclusive → boundary record re-emitted; recommend Append+Deduped; cursor is **per repository**; interrupted sync may restart unfinished repo — [Airbyte GitHub](https://docs.airbyte.com/integrations/sources/github); [Airbyte PR #85376](https://github.com/airbytehq/airbyte/pull/85376); [streams.py](https://github.com/airbytehq/airbyte/blob/b4cdfd7c/airbyte-integrations/connectors/source-github/source_github/streams.py)
- GraphQL: repository/user issue connections support `filterBy: { since }`; Search API supports `updated:>=YYYY-MM-DD` (and advanced `ISSUE_ADVANCED` as of Mar 2025) but search caps at 1,000 results — [Searching issues and PRs](https://docs.github.com/en/search-github/searching-on-github/searching-issues-and-pull-requests); [GitHub changelog 2025-03-06](https://github.blog/changelog/2025-03-06-github-issues-projects-api-support-for-issues-advanced-search-and-more/); [GraphQL search](https://docs.github.com/en/enterprise-cloud@latest/graphql/reference/search)

### Inferences
- RippleOps GitHub `ListChanges` MVP: per-repo cursor `{watermark: updated_at, token: etag_optional}` calling REST `issues?state=all&sort=updated&direction=asc&since=...`; filter `pull_request` presence to split Issue vs PR object types; treat `deleted` webhook separately (REST list won’t return deleted issues after deletion).
- Prefer CapWebhook: register `issues`, `issue_comment`, `pull_request`, `pull_request_review`, `push` (for docs paths), `member`/`team` for ACL; on notification, enqueue Fetch by id — still keep scheduled `ListChanges` reconcile (Airbyte/Prismatic style) for missed deliveries.
- “Docs” knowledge: for `/docs/**` or wiki, use `push` webhook + compare commits / Contents API / Git Trees, or GraphQL file blobs — not Issues `since`. Commits stream is a natural watermark (`since` on commits API / SHA cursor).
- `GetPermissions`: map collaborators (+ optionally teams) to `PermissionSet`; on private repos ACL is repository-scoped (simpler than SharePoint item ACLs); still refresh on `member` webhook and periodic reconcile because team membership changes may not touch every issue.
- GraphQL: use for Fetch enrichment (issue + comments + reviews in one query) after ListChanges IDs are known; avoid GraphQL for tight poll loops because no 304/ETag savings.

### Gaps
- Official first-class “delta token” for GitHub issues does not exist (unlike Graph); watermark semantics and inclusive `since` are the industry pattern, not true CDC.
- Wiki vs Pages vs repo markdown incremental patterns are thinly documented as a unified connector surface; most ETL connectors treat Issues/PRs/Commits as separate streams.
- Exact behavior of deleted issues in search vs REST after soft-delete/transfer needs product-side verification during adapter spike.

## How should cursors be advanced safely never before durable record

### Takeaway
Advance the durable sync cursor only after the change page (or each event) has been durably recorded for at-least-once downstream processing — matching RippleOps ADR language. Opaque provider tokens (`deltaLink`) and inclusive watermarks (`since`/`updated_at`) both require “commit cursor after persist,” with extra care for mid-page failures and replays.

### Cited Findings
- RippleOps connector Cursor comment: “durable incremental sync position (never advance before record)” — in-repo `packages/go/connector/types.go`
- Production architecture: “Never advance the durable cursor before changes are safely recorded”; deletion/ACL revoke are first-class with fast policy invalidation — [PRODUCTION_ARCHITECTURE.md](../../docs/PRODUCTION_ARCHITECTURE.md) (workspace path `docs/PRODUCTION_ARCHITECTURE.md`)
- Graph guidance: after finishing receiving changes, apply them to local state; then use `deltaLink` for future checks; store new `deltaLink` after processing; expect **replays** — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); [delta overview](https://learn.microsoft.com/en-us/graph/delta-query-overview); [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Graph 410 / expired tokens force full resync — treating cursor as invalid, not “advance anyway” — [delta overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Prismatic: empty poll leaves position unchanged; advance to newest `updated_at` of received records; inclusive same-second dedupe; downstream at-least-once — [Prismatic GitHub](https://prismatic.io/docs/components/github.md)
- Airbyte GitHub: per-repo cursor advances when that repository slice finishes; interrupted mid-repo restarts that repo; inclusive `since` re-emits boundary row — [Airbyte GitHub](https://docs.airbyte.com/integrations/sources/github)
- Unstructured: only records successfully processed documents in incremental history; failed docs retry next run — [Unstructured workflows](https://docs.unstructured.io/pipelines/workflows)
- Idempotency key pattern already defined: `tenant|source|external_id|source_version|transform_version|stage` — `packages/go/connector/types.go`; [PRODUCTION_ARCHITECTURE.md](../../docs/PRODUCTION_ARCHITECTURE.md)

### Inferences
- Safe advance algorithm for Graph:
  1. `ListChanges(cursor)` follows `nextLink` pages into a staging buffer / outbox.
  2. Persist change events + raw fetch jobs (or outbox rows) transactionally.
  3. Only then persist new `deltaLink` as `Cursor.Token`.
  4. If crash after persist events but before cursor write → replay same page (Graph allows replays; idempotency keys absorb duplicates).
  5. Never persist `deltaLink` from a response whose items were not written.
- Safe advance for GitHub watermarks:
  1. Read page sorted `updated asc` with `since=cursor`.
  2. Persist all events with `source_version=updated_at` (or `node_id`+`updated_at`).
  3. Set watermark to max `updated_at` among **successfully recorded** rows (not max of HTTP response if some writes failed).
  4. Keep a small “seen ids in watermark second” set (Prismatic) or rely on idempotency + dedupe.
  5. On empty successful poll, leave cursor unchanged.
- Webhook path: do **not** advance polling cursor from webhook payloads alone; webhooks enqueue Fetch/ACL jobs; polling cursor remains the durable catch-up watermark/token.
- Separately store **subscription** state (Graph subscription id / GitHub hook id + secret) from **sync cursor**; renewals must not reset crawl position.
- Python sync workers should treat Go adapter `ChangePage.NextCursor` as advisory until the worker commits the outbox; workers own durable cursor writes (aligns with hybrid ETL: Go adapter + Python stages).

### Gaps
- No single Microsoft/GitHub doc titled “cursor commit protocol”; safety rules are synthesized from provider replay semantics + RippleOps ADR + ETL platforms.
- Exact Postgres schema for RippleOps durable cursors / outbox was not verified in this research pass beyond architecture docs and `Cursor` type.

## Minimal viable P8 adapter surface vs full CDC

### Takeaway
P8 MVP should implement the five required methods with polling/delta `ListChanges` + durable cursor + basic `GetPermissions`, optionally CapWebhook as wake-up. Full CDC adds security/permission change feeds, CapCDC semantics (near-real-time ordered change log), group-membership expansion, and continuous reconcile — higher Graph/GitHub privilege and ops cost.

### Cited Findings
- RippleOps capabilities already distinguish `CapWebhook` and `CapCDC` from core Validate/Discover/Fetch/ListChanges/GetPermissions — `packages/go/connector/types.go`
- Target sync modes: “full → durable cursor → delta/webhook/CDC + periodic reconcile” — [PRODUCTION_ARCHITECTURE.md](../../docs/PRODUCTION_ARCHITECTURE.md)
- Microsoft’s own “best” pattern is discover + delta crawl + webhook notify + delta process + daily catch-up — not pure CDC log shipping — [scan guidance](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/scan-guidance?view=odsp-graph-online)
- Combining delta query + change notifications “nearly eliminate” frequent polling for supported resources — [delta overview](https://learn.microsoft.com/en-us/graph/delta-query-overview)
- Full permission CDC on SharePoint requires `Sites.FullControl.All` + Prefer headers / security webhooks; least-privilege designs fall back to full ACL re-scan — [driveItem: delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta?view=graph-rest-1.0); [Azure sample](https://github.com/Azure-Samples/sharepoint-foundryIQ-secure-sync/blob/main/src/sync/README.md)
- Unstructured incremental skips ACL-only updates — insufficient for RippleOps “ACL revoke first-class” requirement — [Unstructured SharePoint](https://docs.unstructured.io/pipelines/sources/sharepoint); [PRODUCTION_ARCHITECTURE.md](../../docs/PRODUCTION_ARCHITECTURE.md)
- GitHub officially prefers webhooks over polling for rate-limit hygiene — [REST best practices](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
- Existing GDrive adapter is watermark MVP (`modifiedTime`), stubs permissions as `*`, no webhook — `packages/go/connector/gdrive/adapter.go` — useful baseline for P8 shape, not for SharePoint token semantics

### Inferences

**SharePoint / OneDrive — MVP (P8)**
| Method | Behavior |
| --- | --- |
| Validate | Entra app credentials, tenant, site URL(s), scopes (`Sites.Read.All` or `Sites.Selected` + `Files.Read.All`) |
| Discover | Enumerate drives under configured sites; optional folder path filter |
| ListChanges | Per-drive Graph delta; map deleted facet → DELETED; cursor = deltaLink |
| Fetch | Metadata + `/content` when cTag/eTag changed; store content_hash |
| GetPermissions | Item `/permissions` on fetch and on scheduled ACL reconcile |
| Optional | CapWebhook drive `updated` + daily delta reconcile |

**SharePoint — Full CDC**
- CapWebhook + security webhooks (`includesecuritywebhooks`)
- Delta Prefer sharing headers + `Sites.FullControl.All` (customer opt-in)
- CapCDC: ordered outbox of content + ACL_CHANGED + DELETED with low-latency invalidation before re-embed
- Site/group membership expander job; library-level ACL reconcile
- 410 handling, subscription auto-renew, tenant throttle coordinator

**GitHub — MVP (P8)**
| Method | Behavior |
| --- | --- |
| Validate | App/installation or PAT scopes; repo list |
| Discover | Configured repos (+ optional path prefix for docs) |
| ListChanges | REST issues/PRs (`since`/`updated_at`); optional commits for docs paths |
| Fetch | Issue/PR body + comments (REST or one GraphQL enrichment) |
| GetPermissions | Collaborators (and/or “repo private → installation subjects”) |
| Optional | CapWebhook issues/PR/push; ETag conditional poll when webhooks unavailable |

**GitHub — Full CDC**
- CapWebhook full event set including `member`, `team`, `organization`, `repository`, deletions
- CapCDC: webhook-first pipeline with cursor-backed reconcile; per-repo concurrent workers with secondary-limit queue
- Docs/code knowledge via `push` + tree diff; wiki if required
- Fine-grained ACL: teams → members expansion cached with TTL

**Common P8 vs CDC decision rule**
- Ship P8 when: durable ListChanges + Fetch + GetPermissions + reconcile ≤24h meets freshness/ACL SLO.
- Promote CapCDC when: customers require seconds-level ACL revoke, high churn libraries/repos, or audit of every permission edge change without full re-scan.

### Gaps
- Fivetran/Airbyte are warehouse ETL analogues; they do not implement RippleOps-style permission-aware knowledge graphs — patterns transfer for cursors, not for ACL enforcement.
- No 2025–2026 public “RippleOps competitor” connector interface dump was used; mapping is to Graph/GitHub primaries + Airbyte/Fivetran/Unstructured/Azure samples.
- Teams/Slack-parity webhook worker design in RippleOps Python services was not fully surveyed in this pass; assume same outbox as Jira/Drive workers when implementing.
