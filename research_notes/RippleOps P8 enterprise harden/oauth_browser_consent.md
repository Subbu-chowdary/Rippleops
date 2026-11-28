# Enterprise SaaS OAuth 2.0 / OIDC browser consent for knowledge connectors (2025–2026)

Research date: 2026-11-28. Prefer primary vendor docs and RFC 9700 / OAuth 2.1 consolidation notes. RippleOps already has `packages/go/connector/oauth` stubs (`Lifecycle` + `CredentialRef` / `secret_ref`) and Postgres `oauth_credential_refs` / `connector_credentials` tables that store refs only.

## What are the current OAuth endpoints and recommended scopes for Drive, Slack, Atlassian Cloud, Microsoft Graph for file/chat indexing?

### Takeaway
Use authorization-code + offline/refresh for all four vendors; scope for **indexing** means broad read scopes (often restricted/admin-consent), not picker-only scopes. Endpoints below are the current official authorize/token/revoke surfaces as of late 2025–2026 docs.

### Cited Findings

#### Google Drive
- Authorize: `https://accounts.google.com/o/oauth2/v2/auth` (HTTPS only). Token: `https://oauth2.googleapis.com/token`. Revoke: `POST https://oauth2.googleapis.com/revoke` with form/`token` (access or refresh). — [Google web-server OAuth](https://developers.google.com/identity/protocols/oauth2/web-server); [OIDC API reference](https://developers.google.com/identity/openid-connect/reference)
- For refreshable background sync set `access_type=offline`; refresh token is returned on first code exchange when offline is requested. Use `prompt=consent` when you must force a new refresh token. — [Google web-server OAuth](https://developers.google.com/identity/protocols/oauth2/web-server)
- Drive scopes (relevant to indexing):
  - `https://www.googleapis.com/auth/drive.readonly` — view and download all Drive files (**restricted**; verification for public apps).
  - `https://www.googleapis.com/auth/drive.metadata.readonly` — metadata only (**restricted**).
  - `https://www.googleapis.com/auth/drive.file` — only files opened/shared via the app/picker (**non-sensitive**; **insufficient** for org-wide indexing of existing content).
  - Full `drive` is read/write all files (**restricted**). — [Choose Drive API scopes](https://developers.google.com/workspace/drive/api/guides/api-specific-auth); [OAuth scopes list](https://developers.google.com/identity/protocols/oauth2/scopes)
- Google recommends least privilege, incremental authorization, and secure token storage (encrypt at rest for multi-user servers; never plaintext transit). DPoP is optionally recommended to bind refresh tokens. Docs last updated noted as **2026-11-19** on best-practices page. — [Google OAuth best practices](https://developers.google.com/identity/protocols/oauth2/resources/best-practices)

#### Slack
- Authorize: `https://slack.com/oauth/v2/authorize` (GovSlack: `https://slack-gov.com/oauth/v2/authorize`). Code exchange / refresh: `POST https://slack.com/api/oauth.v2.access`. Legacy long-lived → rotatable: `oauth.v2.exchange`. Revoke single token: `GET/POST https://slack.com/api/auth.revoke`. Uninstall app: `apps.uninstall`. — [Installing with OAuth](https://docs.slack.dev/authentication/installing-with-oauth/); [Token rotation](https://docs.slack.dev/authentication/using-token-rotation/); [auth.revoke](https://docs.slack.dev/reference/methods/auth.revoke)
- Bot scopes via `scope=`; user scopes via `user_scope=` (comma-separated). Scopes are additive across reinstalls; removing a scope requires full revoke/reinstall. — [Installing with OAuth](https://docs.slack.dev/authentication/installing-with-oauth/)
- History indexing (bot must be a channel member): `channels:history`, `groups:history`, `im:history`, `mpim:history` for `conversations.history` / replies. — [conversations.history](https://docs.slack.dev/reference/methods/conversations.history/); [channels:history](https://docs.slack.dev/reference/scopes/channels.history/); [groups:history](https://docs.slack.dev/reference/scopes/groups.history)
- Real-time Search (AI/RAG-style retrieval without bulk store) requires at least `search:read.public`; private/IM/MPIM search needs user token + `search:read.private` / `search:read.im` / `search:read.mpim`; files/users via `search:read.files` / `search:read.users`. RTS is limited to directory-published or internal apps. — [Real-time Search API](https://docs.slack.dev/apis/web-api/real-time-search-api/)
- With token rotation enabled, access tokens expire in **12 hours** (`expires_in: 43200`); each refresh returns a **new** refresh token and revokes the previous after a short grace period. Persist every new refresh token. Max **2** concurrent active access tokens if refreshed repeatedly. — [Token rotation](https://docs.slack.dev/authentication/using-token-rotation/)

#### Atlassian Cloud (Jira / Confluence 3LO)
- Authorize: `https://auth.atlassian.com/authorize?client_id=…&scope=…&redirect_uri=…&state=…&response_type=code&prompt=consent`. Token: `POST https://auth.atlassian.com/oauth/token` (JSON body). Cloud ID / sites: `GET https://api.atlassian.com/oauth/token/accessible-resources`. — [Implementing OAuth 3LO](https://developer.atlassian.com/cloud/oauth/getting-started/implementing-oauth-3lo/); [Confluence 3LO apps](https://developer.atlassian.com/cloud/confluence/oauth-2-3lo-apps/)
- Request `offline_access` in `scope` to receive a **rotating** refresh token. Refresh: same token URL with `grant_type=refresh_token`. Defaults: inactivity expiry **90 days**; reuse leeway **10 minutes**. Always replace stored refresh token with the newly issued one. — [Refresh tokens](https://developer.atlassian.com/cloud/oauth/getting-started/refresh-tokens/); [Jira 3LO apps FAQ](https://developer.atlassian.com/cloud/jira/platform/oauth-2-3lo-apps/)
- Classic scopes recommended for indexing:
  - Jira: `read:jira-work`, `read:jira-user` (add `write:*` only if actions required). — [Jira 3LO scopes](https://developer.atlassian.com/cloud/jira/platform/scopes-for-oauth-2-3LO-and-forge-apps/)
  - Confluence: `read:confluence-content.all`, `read:confluence-content.summary`, `search:confluence`, `read:confluence-space.summary`, `readonly:content.attachment:confluence` for bodies/search/attachments. — [Confluence 3LO scopes](https://developer.atlassian.com/cloud/confluence/scopes-for-oauth-2-3LO-and-forge-apps/)
- Product permissions still constrain the token; scopes do not override user/site ACLs. — [Determining scopes](https://developer.atlassian.com/cloud/oauth/getting-started/determining-scopes/)
- Atlassian staff stated apps **cannot** revoke a user’s 3LO grant via API; user must revoke in Connected Apps (or admin uninstalls the app). — [Atlassian Community thread (2023)](https://community.developer.atlassian.com/t/revoke-access-refresh-token-from-3lo-app-on-behalf-of-user/73838)

#### Microsoft Graph (OneDrive / SharePoint / Teams chat)
- Authorize: `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/authorize`. Token: `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token`. `{tenant}` = `common` | `organizations` | `consumers` | tenant ID/domain. Include `offline_access` to get refresh tokens. — [Auth on behalf of a user](https://learn.microsoft.com/en-us/graph/auth-v2-user); [Auth code flow](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow)
- PKCE (`code_challenge` / `S256`) is **recommended for all app types** and **required** for SPAs using auth code. — [Auth code flow](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow)
- File / SharePoint indexing (delegated, signed-in user ACLs apply):
  - `Files.Read.All` — all files the user can access (delegated; admin consent not required per OneDrive scope table).
  - `Sites.Read.All` — documents/list items across site collections the user can access (work/school).
  - Prefer these over `Files.ReadWrite*` for read-only RAG. Application permissions (`Files.Read.All` / `Sites.Read.All` app-only) need admin consent and are not user-ACL-scoped the same way. — [OneDrive permissions](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/permissions_reference?view=odsp-graph-online); [Permissions overview](https://learn.microsoft.com/en-us/graph/permissions-overview?tabs=http)
- Teams / chat indexing (if in scope):
  - Delegated `Chat.Read` / `ChatMessage.Read` — 1:1 and group chats for signed-in user (no admin consent).
  - Delegated `ChannelMessage.Read.All` — channel messages; **admin consent required**.
  - Application `Chat.Read.All` / `ChannelMessage.Read.All` — org-wide; admin consent. — [Graph permissions reference](https://learn.microsoft.com/en-us/graph/permissions-reference)
- Microsoft does **not** expose a standard OAuth token-revocation endpoint that revokes **one app’s** refresh token. Documented options are user/admin-wide (`POST /me/revokeSignInSessions`) or local cache deletion; `/oauth2/v2.0/logout` ends SSO session, not a single RP refresh token. — [revokeSignInSessions](https://learn.microsoft.com/en-us/graph/api/user-revokesigninsessions?view=graph-rest-1.0); [Microsoft Q&A on per-app revoke](https://learn.microsoft.com/en-us/answers/questions/993951/revoke-oauth-refresh-token-api)

#### Cross-cutting OAuth security (2025 BCP / OAuth 2.1)
- RFC 9700 (Jan 2025 BCP): authorization code + PKCE; confidential clients **SHOULD** use PKCE; public clients **MUST**; AS **MUST** support PKCE; exact redirect URI matching; implicit and ROPC omitted from modern guidance. CSRF: use `state` unless relying on PKCE/OIDC `nonce` as allowed. — [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700); [oauth.net/2.1](https://oauth.net/2.1/)

### Inferences
- For RippleOps knowledge connectors, default Google scope should be `drive.readonly` (or metadata+content split), accepting Google restricted-scope verification for multi-tenant SaaS; do not ship with only `drive.file`.
- Slack indexing for Glean-style assistants typically needs bot history scopes **and** membership of indexed channels; private search/RAG often also needs per-user OAuth (`user_scope`) or RTS with user tokens.
- Microsoft enterprise file connectors should start with delegated `Files.Read.All` + `Sites.Read.All` + `offline_access` using tenant=`organizations` (or customer tenant ID); add Teams scopes only when chat indexing is explicitly in P8 scope.
- Atlassian Revoke in the SDK should mean “delete local secrets + mark connector disconnected,” with UX pointing users to Atlassian Connected Apps, because API revoke does not exist.

### Gaps
- No authoritative public “Glean / Notion AI connector OAuth scope matrix” was found in primary vendor docs; enterprise assistant UX patterns below are inferred from vendor + RFC practices, not from Glean/Notion primary security whitepapers.
- Whether Atlassian still requires `audience=api.atlassian.com` on authorize varies across older vs newer pages; implement against the current Developer Console “Configure OAuth 2.0 (3LO)” URL for the app.
- Exact Google verification timelines / security assessment requirements for `drive.readonly` in a multi-tenant SaaS were not fully enumerated in this pass.

## How should a connector SDK expose AuthorizationURL / ExchangeCode / Refresh / Revoke without storing raw tokens in Postgres?

### Takeaway
Keep the existing RippleOps shape: Postgres holds only `CredentialRef` / `secret_ref` metadata; a vault-backed `Resolver` returns short-lived `TokenSet` in memory; `Lifecycle` implementations perform vendor HTTP and **write tokens only to the secret backend**, never to SQL columns.

### Cited Findings
- RippleOps already defines `Lifecycle` with `AuthorizationURL`, `ExchangeCode`, `Refresh`, `Revoke`, plus `CredentialRef{OrgID, ConnectorID, Provider, SecretRef, Scopes, ExpiresAt}` and `TokenSet` with `json:"-"` on secrets; comment states secrets stay in vault and only refs live in Postgres. — RippleOps `packages/go/connector/oauth/oauth.go`
- Control-plane schema already has `connector_credentials.secret_ref` and `oauth_credential_refs(secret_ref, scopes, expires_at, metadata)` with no token columns. — RippleOps `services/auth/internal/store/store.go` (`oauth_credential_refs`)
- Google: store client credentials in a secret manager; store user tokens securely; for server-side multi-user apps encrypt at rest; revoke and permanently delete when unused. — [Google OAuth best practices](https://developers.google.com/identity/protocols/oauth2/resources/best-practices) (updated 2026-11-19)
- Slack: store refresh tokens like access tokens in a secure datastore (not in code); after each refresh, persist the **new** refresh token because the old one is revoked. — [Token rotation](https://docs.slack.dev/authentication/using-token-rotation/)
- Atlassian rotating refresh tokens: replace the previous refresh token on every successful refresh; failing to do so causes `invalid_grant`. — [Refresh tokens](https://developer.atlassian.com/cloud/oauth/getting-started/refresh-tokens/)
- Microsoft: replace old refresh token with newly acquired refresh token on refresh responses. — [Auth on behalf of a user](https://learn.microsoft.com/en-us/graph/auth-v2-user)
- RFC 9700: confidential clients should use PKCE in addition to client authentication; redirect URIs exact-match. — [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700)

### Inferences
Recommended SDK contract for Go control plane + Python ingest:

1. **`AuthorizationURL(ctx, ref, redirectURI, state, pkce Challenge)`**  
   - Builds vendor authorize URL.  
   - Persists ephemeral browser-consent session (state, PKCE verifier, org_id, connector_id, redirectURI, created_at) in **Redis/short-TTL store** (or encrypted cookie), **not** Postgres long-term.  
   - Extend current interface with PKCE verifier/challenge parameters (or a `ConsentSession` type).

2. **`ExchangeCode(ctx, session, code)`**  
   - Validates state + PKCE.  
   - Exchanges code at vendor token endpoint using **platform** client_id/secret from secret manager (per-provider app credentials), not from tenant Postgres.  
   - Writes `{access_token, refresh_token, expires_at, token_type, raw_scopes}` to vault path e.g. `rippleops/{org_id}/connectors/{connector_id}/oauth` (or cloud KMS-wrapped blob).  
   - Upserts Postgres `oauth_credential_refs` + `connector_credentials` with `secret_ref`, `scopes`, `expires_at`, provider metadata (Slack team_id, Atlassian cloudid, Entra tenant).  
   - Returns `CredentialRef` to callers; never returns refresh token over HTTP to the browser.

3. **`Refresh(ctx, ref)`**  
   - `Resolve` → refresh → **atomic vault overwrite** of new token pair → update `expires_at` in Postgres.  
   - Must be single-flight per `secret_ref` (mutex/lease) because Slack/Atlassian rotate refresh tokens and concurrent refresh races cause `invalid_grant`.  
   - Python ingest should call Go control-plane “get access token” / refresh API rather than holding refresh tokens in the ingest process.

4. **`Revoke(ctx, ref)`**  
   - Best-effort vendor revoke where available (Google revoke, Slack `auth.revoke` / `apps.uninstall`).  
   - Always delete vault secret + clear/null `secret_ref` + set connector status `disconnected`.  
   - For Microsoft/Atlassian without per-app revoke API: local delete + user instruction to remove Connected App / Enterprise app consent.

5. **Python ingest**  
   - Continues to accept `secret_ref` in connector metadata; resolves via control-plane or shared vault client.  
   - Never logs token values; treat vault miss / 401 as reconnect signal.

Multi-tenant pitfalls to encode in the SDK:
- One RippleOps SaaS OAuth app per provider (shared client_id) with **per-org secret paths**; never share vault objects across `org_id`.
- Bind consent `state` to authenticated RippleOps user + org + connector to prevent cross-tenant linking.
- Store granted scopes actually returned (may be subset) and gate sync features on them.
- Client secrets for Google/Slack/Atlassian/Microsoft apps live in platform secret manager, rotated independently of tenant tokens.

### Gaps
- RippleOps does not yet document a production vault backend (only `EnvResolver`); concrete Vault/AWS SM/GCP SM adapter choice is an implementation decision, not sourced from vendor docs.
- No primary source prescribing whether refresh should live in Go vs Python for hybrid control planes; recommendation above is architectural inference from current RippleOps layout.

## What are best practices for redirect URI, state CSRF, and reconnecting expired tokens in enterprise assistants (Glean/Notion AI style)?

### Takeaway
Use a single HTTPS redirect callback per environment with exact string matching, unguessable `state` bound to the user/org session, PKCE S256, and a connector UX that surfaces `needs_reauth` and relaunches browser consent without deleting indexed data.

### Cited Findings
- Google: `redirect_uri` must **exactly** match a registered URI (scheme, case, trailing slash). Validate `state` equals the value you sent; use a unique non-guessable value to reduce CSRF. Prefer full browsers, not embedded webviews. — [Google web-server OAuth](https://developers.google.com/identity/protocols/oauth2/web-server); [Best practices](https://developers.google.com/identity/protocols/oauth2/resources/best-practices)
- Google desktop/native docs: PKCE with S256 strongly recommended; `code_verifier` 43–128 chars. — [OAuth for desktop apps](https://developers.google.com/identity/protocols/oauth2/native-app)
- Atlassian: `state` is **required for security** and should be associated with the user (e.g., hash of session ID), unguessable; `prompt=consent` required on authorize URL. — [Implementing OAuth 3LO](https://developer.atlassian.com/cloud/oauth/getting-started/implementing-oauth-3lo/)
- Microsoft: `redirect_uri` must exactly match registration; `state` recommended for CSRF; SPA redirect type requires PKCE; confidential web apps still should send PKCE. Refresh when access token expires; if refresh fails, return to `/authorize`. — [Auth code flow](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow); [Auth on behalf of a user](https://learn.microsoft.com/en-us/graph/auth-v2-user)
- RFC 9700 / OAuth 2.1: exact redirect URI matching; PKCE required (2.1) / strongly recommended (9700) for auth code; CSRF protection via `state` or PKCE/OIDC nonce. — [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700); [oauth.net/2.1](https://oauth.net/2.1/)
- Slack: if access token expires without timely refresh, API calls fail; schedule refresh before `expires_in`; token rotation cannot be turned off once enabled. — [Token rotation](https://docs.slack.dev/authentication/using-token-rotation/)
- Atlassian: on `invalid_grant` / expired refresh (90-day inactivity), user must restart full authorization flow. Password change can also invalidate refresh. — [Jira 3LO FAQ](https://developer.atlassian.com/cloud/jira/platform/oauth-2-3lo-apps/)
- Google: handle refresh token revocation/expiration by prompting user on next use and cleaning up; optional Cross-Account Protection for revocation notifications. — [Best practices](https://developers.google.com/identity/protocols/oauth2/resources/best-practices)

### Inferences
Enterprise-assistant reconnect pattern for RippleOps (aligned with how products like Glean/Notion AI typically behave, though not confirmed from their primary docs):

| Concern | Practice |
|---|---|
| Redirect URI | One stable callback: `https://{api}/v1/oauth/callback` (plus localhost for dev). Register exact URIs per provider console. No wildcards. Do not put org_id in the registered URI path; encode tenant context in `state`. |
| state CSRF | 128-bit+ random; server-side session maps `state → {org_id, user_id, connector_id, provider, code_verifier, redirect_uri, nonce, exp}`. One-time use; TTL ~10 minutes. |
| PKCE | Always S256 for all providers that accept it (Google, Microsoft; send if Slack/Atlassian support; still use client secret). |
| Consent UX | Admin “Connect Google Drive” → browser popup/redirect → success returns to connectors settings with status `connected`. Incremental scopes when adding chat vs files. |
| Background refresh | Control-plane refreshes ~5 minutes before expiry (Slack: well before 12h). On refresh failure → connector `status=needs_reauth`, pause sync, keep cursors/source_objects. |
| Reconnect | Same AuthorizationURL flow; on success overwrite vault secret; resume from last cursor. Do not wipe ACL-captured docs until explicit disconnect. |
| Disconnect | Revoke best-effort + delete vault secret; optionally retain tombstoned source metadata for audit. |
| Admin vs user consent | Microsoft admin-consent for app-only or high-privilege delegated scopes; Slack workspace install vs per-user `user_scope`; Atlassian site selection via `accessible-resources`. |

### Gaps
- Primary public documentation from Glean or Notion AI describing their exact reconnect UX / token storage was not located; treat the table above as industry-pattern inference.
- Slack PKCE support details for classic bot install flows were not fully confirmed in the fetched Slack OAuth install guide (Slack historically uses client secret on `oauth.v2.access`).

## What must RippleOps implement in P8 vs defer?

### Takeaway
P8 should ship real browser consent + vault-backed token lifecycle for the first connector set already in product (Drive, Slack, Jira/Atlassian), with Microsoft SharePoint/OneDrive as the SharePoint deep-sync companion; defer DPoP, RTS-only Slack, app-only Graph, and marketplace verification polish where they are not required to close the “OAuth browser consent” gap called out in sprints.

### Cited Findings
- RippleOps sprint note: remaining P8 includes **“OAuth browser consent”**, SharePoint/GitHub deep sync, claim contradiction UI, partitioned graph capacity gates. — [docs/SPRINTS.md](../../docs/SPRINTS.md)
- Production architecture first connector set includes Drive/SharePoint, Slack/Teams, Jira/ServiceNow; P8 labeled “Enterprise harden”. — [docs/PRODUCTION_ARCHITECTURE.md](../../docs/PRODUCTION_ARCHITECTURE.md)
- Current connectors already expect `secret_ref` for Drive/Slack/Jira sync metadata, but OAuth lifecycle methods are stubs. — RippleOps ingest connectors catalog + `StubLifecycle`
- Vendor constraints that force product work in P8: Google offline refresh + revoke; Slack optional/required rotation; Atlassian `offline_access` rotating refresh + no revoke API; Microsoft offline_access + no per-app revoke. — sources cited in sections above

### Inferences

#### Implement in P8 (must)
1. **Consent HTTP API (Go control plane)**  
   - `POST /v1/connectors/{id}/oauth/start` → AuthorizationURL + redirect.  
   - `GET /v1/oauth/callback` → ExchangeCode, vault write, ref upsert.  
   - Org-scoped authn on start; state binding.
2. **Provider Lifecycle implementations** for Google, Slack, Atlassian; Microsoft Graph for SharePoint/OneDrive if SharePoint deep sync is in the same P8 slice.
3. **Vault-backed Resolver** replacing env-only for production paths; Postgres remains refs-only (`oauth_credential_refs`).
4. **Refresh worker / on-demand refresh** with single-flight; map vendor errors to `needs_reauth`.
5. **Revoke/disconnect** with best-effort vendor calls + guaranteed local secret deletion.
6. **PKCE + state + exact redirect URI** per RFC 9700.
7. **Scope matrix baked into connector catalog** (Drive `drive.readonly`; Slack history scopes; Jira `read:jira-work` + Confluence read scopes if Confluence; Graph `Files.Read.All Sites.Read.All offline_access`).
8. **Reconnect UX** in console: badge + “Reconnect” CTA without deleting cursors.
9. **Multi-tenant isolation tests**: cannot complete another org’s state; secret paths include `org_id`.

#### Defer post-P8
1. Google **DPoP** sender-constrained refresh tokens (recommended by Google for high-sensitivity, not required to ship consent).
2. Slack **Real-time Search API** path (directory/publish constraints) vs bulk `conversations.history` ingest already started.
3. Microsoft **Teams chat** scopes / app-only Graph permissions and admin-consent enterprise installers.
4. Full Google **restricted scope verification** / security assessment paperwork (start process in P8 if public SaaS, but do not block internal/dev tenants).
5. Per-customer BYO OAuth apps (bring-your-own client_id) — platform shared apps first.
6. GitHub OAuth deep sync (listed alongside SharePoint in sprints but outside this OAuth notes’ four vendors unless bundled).
7. Cross-Account Protection (Google) / continuous access evaluation refinements.
8. Automatic deletion of indexed content on disconnect (prefer soft-disconnect first).

### Gaps
- Exact P8 engineering capacity / sequencing vs SharePoint deep sync was not specified beyond sprint bullets; Microsoft Graph may slip if SharePoint is split to a later harden slice.
- ServiceNow / GitLab OAuth not researched here (out of assigned vendor list).
`}