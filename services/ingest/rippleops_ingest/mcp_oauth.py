"""Signing in to a remote MCP server with OAuth 2.1 (discovery, dynamic registration, PKCE), kept in the connection.

The MCP client library does the protocol. What this adds is the part a console needs: the browser round trip, split into
"start" (give the person an address to open) and "complete" (the browser came back with a code), and keeping the result
with the connection so that later syncs run without a person, refreshing the token as needed.

While a sign-in is waiting for the browser, the client library's flow stays alive on a background thread, held in memory
for ten minutes. A restart loses it, and the person simply starts again. The sign-in details (tokens, the registered
client) live in the connection's server-only metadata and are never sent to a browser.
"""

from __future__ import annotations

import asyncio
import concurrent.futures
import queue
import threading
import time
from typing import Any
from urllib.parse import parse_qs, urlsplit

PENDING_SECONDS = 600
START_WAIT_SECONDS = 30
DEFAULT_REDIRECT = "http://localhost/callback"


class NeedsSignIn(Exception):
    """The server wants a person to sign in (or sign in again). Nothing was called."""

    def __init__(self, message: str = "Sign in to this server again. Its access has expired or was taken back."):
        super().__init__(message)


def uses_oauth(conn: dict[str, Any]) -> bool:
    return str((conn.get("metadata") or {}).get("auth_mode") or "") == "oauth"


class ConnectionStorage:
    """The client library's token store, kept in the connection's server-only metadata."""

    def __init__(self, connector_id: str, org_id: str | None):
        self.cid = connector_id
        self.org = org_id

    def _read(self) -> dict[str, Any]:
        from rippleops_ingest import connectors

        conn = connectors.get_connector(self.cid, self.org) or {}
        return dict((conn.get("metadata") or {}).get("oauth") or {})

    def _write(self, **parts: Any) -> None:
        from rippleops_ingest import connectors

        cur = self._read()
        cur.update(parts)
        connectors.update_connector(self.cid, {"metadata": {"oauth": cur}}, org_id=self.org)

    async def get_tokens(self):
        from mcp.shared.auth import OAuthToken

        raw = self._read().get("tokens")
        if not raw:
            return None
        return OAuthToken.model_validate(raw)

    def expires_at(self) -> float | None:
        """When the stored access token runs out, counted from when it was really issued."""
        data = self._read()
        life = (data.get("tokens") or {}).get("expires_in")
        return float(data.get("saved_at") or 0) + float(life) if life else None

    async def set_tokens(self, tokens) -> None:
        self._write(tokens=tokens.model_dump(mode="json", exclude_none=True), saved_at=time.time())

    async def get_client_info(self):
        from mcp.shared.auth import OAuthClientInformationFull

        raw = self._read().get("client_info")
        return OAuthClientInformationFull.model_validate(raw) if raw else None

    async def set_client_info(self, client_info) -> None:
        self._write(client_info=client_info.model_dump(mode="json", exclude_none=True))


def mark_expired(conn: dict[str, Any]) -> bool:
    """Treat the stored access token as expired so the next try refreshes it. False when there is no refresh token to use."""
    store = ConnectionStorage(str(conn.get("id")), conn.get("org_id"))
    tokens = store._read().get("tokens") or {}
    if not tokens.get("refresh_token"):
        return False
    store._write(saved_at=0)
    return True


def _provider(url: str, redirect_uri: str, storage: ConnectionStorage, redirect, callback):
    from mcp.client.auth import OAuthClientProvider

    class Provider(OAuthClientProvider):
        async def _initialize(self) -> None:
            await super()._initialize()
            # The library does not know how old stored tokens are; tell it, so an old one is refreshed before it is tried.
            self.context.token_expiry_time = storage.expires_at()

    return Provider(server_url=url, client_metadata=_metadata(redirect_uri), storage=storage, redirect_handler=redirect, callback_handler=callback)


def _metadata(redirect_uri: str):
    from mcp.shared.auth import OAuthClientMetadata

    return OAuthClientMetadata(
        redirect_uris=[redirect_uri],  # type: ignore[list-item]
        client_name="RippleOps",
        token_endpoint_auth_method="none",
        grant_types=["authorization_code", "refresh_token"],
        response_types=["code"],
    )


def provider_for_sync(conn: dict[str, Any]):
    """An httpx auth for a connection that is already signed in. If the server wants a person, it raises NeedsSignIn."""
    async def refuse(*_: Any):
        raise NeedsSignIn()

    meta = conn.get("metadata") or {}
    redirect = str((meta.get("oauth") or {}).get("redirect_uri") or DEFAULT_REDIRECT)
    url = str(conn.get("endpoint") or "").strip()
    return _provider(url, redirect, ConnectionStorage(str(conn.get("id")), conn.get("org_id")), refuse, refuse)


class _Pending:
    def __init__(self, org: str, connector_id: str, user: str):
        self.org, self.connector_id, self.user = org, connector_id, user
        self.code: concurrent.futures.Future = concurrent.futures.Future()
        self.thread: threading.Thread | None = None
        self.error: BaseException | None = None
        self.expires = time.time() + PENDING_SECONDS


_PENDING: dict[str, _Pending] = {}
_LOCK = threading.Lock()


def _drop_expired() -> None:
    now = time.time()
    with _LOCK:
        for s in [s for s, p in _PENDING.items() if p.expires < now]:
            p = _PENDING.pop(s)
            if not p.code.done():
                p.code.set_exception(NeedsSignIn("The sign-in took too long. Start again."))


def start(conn: dict[str, Any], org_id: str, user: str, redirect_uri: str) -> dict[str, Any]:
    """Begin signing in. Returns {"authorize_url": ...} to open in the person's browser, or {"signed_in": True} when the
    connection already works. Raises ValueError for an address that cannot be used."""
    from rippleops_ingest import connectors, mcp_pull
    from rippleops_ingest.url_guard import check_url

    parts = urlsplit(redirect_uri)
    if parts.scheme not in ("http", "https") or not parts.netloc or parts.fragment:
        raise ValueError("The return address must be an http or https address of this console.")
    check_url(str(conn.get("endpoint") or ""))
    _drop_expired()
    recipe = mcp_pull.recipe_for(conn)
    if recipe is None or recipe.transport == "stdio":
        raise ValueError("Only a remote MCP server can be signed in to.")

    cid = str(conn["id"])
    with _LOCK:  # one sign-in at a time per connection: a new start replaces the old
        for s in [s for s, p in _PENDING.items() if p.connector_id == cid and p.org == org_id]:
            old = _PENDING.pop(s)
            if not old.code.done():
                old.code.set_exception(NeedsSignIn("Replaced by a newer sign-in."))
    connectors.update_connector(cid, {"metadata": {"auth_mode": "oauth", "oauth": {**((conn.get("metadata") or {}).get("oauth") or {}), "redirect_uri": redirect_uri}}}, org_id=org_id)
    fresh = connectors.get_connector(cid, org_id) or conn
    pending = _Pending(org_id, cid, user)
    seen: queue.Queue = queue.Queue()

    async def redirect(url: str) -> None:
        shown = urlsplit(url)
        if shown.scheme not in ("http", "https"):
            raise NeedsSignIn("The server sent an unusable sign-in address.")
        state = (parse_qs(shown.query).get("state") or [""])[0]
        with _LOCK:
            _PENDING[state] = pending
        seen.put(("url", url))

    async def callback() -> tuple[str, str | None]:
        return await asyncio.wait_for(asyncio.wrap_future(pending.code), PENDING_SECONDS)

    def run() -> None:
        try:
            provider = _provider(str(fresh.get("endpoint")).strip(), redirect_uri, ConnectionStorage(cid, org_id), redirect, callback)

            async def lists(session: Any) -> Any:
                return await mcp_pull._all_tools(session)

            mcp_pull._run_session(recipe, fresh, lists, auth=provider)
            connectors.update_connector(cid, {"status": "connected", "last_error": ""}, org_id=org_id)
            seen.put(("done", None))
        except BaseException as e:  # noqa: BLE001
            pending.error = e
            seen.put(("error", e))

    pending.thread = threading.Thread(target=run, daemon=True, name=f"mcp-oauth-{cid}")
    pending.thread.start()
    try:
        kind, value = seen.get(timeout=START_WAIT_SECONDS)
    except queue.Empty:
        raise ValueError("The server did not answer in time.") from None
    if kind == "url":
        return {"authorize_url": value}
    if kind == "done":
        return {"signed_in": True}
    raise value


def complete(org_id: str, user: str, state: str, code: str = "", error: str = "") -> dict[str, Any]:
    """The browser is back: hand the code to the waiting flow and wait for it to finish signing in."""
    _drop_expired()
    with _LOCK:
        p = _PENDING.get(state)
        if p is None or p.org != org_id or p.user != user:
            raise KeyError("sign-in not found")
        del _PENDING[state]
    if error or not code:
        p.code.set_exception(NeedsSignIn("Sign-in was cancelled or refused: " + (error or "no code came back")[:120]))
    else:
        p.code.set_result((code, state))
    if p.thread:
        p.thread.join(60)
    if p.error is not None:
        raise p.error
    return {"signed_in": True, "connector_id": p.connector_id}
