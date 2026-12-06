"""Pull knowledge from external MCP servers by calling their read tools, then ingest it into the graph.

Each source is a recipe fixed in code: how the server starts (or its URL), which settings it needs, and the only tools
RippleOps may call on it. Nothing about the command comes from the API or the registry, so registering a connector
can never run a program of the caller's choosing, and the allow-list means a poll can never call a tool that writes
(send a message, edit an issue). The settings a person enters are passed to the server as environment variables or a
bearer header; values whose names hold "token" are redacted whenever a connector leaves the service.

Servers (all MIT licensed, maintained as of 2026-12):
- Slack: korotovsky/slack-mcp-server (npx, stdio)
- Jira and Confluence: sooperset/mcp-atlassian (uvx, stdio)
- GitHub: github/github-mcp-server, the hosted endpoint (streamable HTTP, personal access token)
- Any other server over HTTP ("custom MCP"): only tools whose names read as reads (list, get, search, read, fetch).
"""

from __future__ import annotations

import asyncio
import json
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from typing import Any

from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.mcp_tools import MAX_TOOLS, NotApproved, ToolsChanged, compare, plain, trust_on_first_use

log = get_logger("rippleops.mcp_pull")

CALL_TIMEOUT_S = 60.0
MAX_DOC_CHARS = 200_000


class ToolRefused(Exception):
    """A tool outside the recipe's read-only list. Raised before anything is sent to the server."""


@dataclass
class Doc:
    title: str
    text: str
    external_id: str
    version: str = "1"
    uri: str = ""
    extra: dict[str, Any] = field(default_factory=dict)  # provider fields a normaliser can use (channel_name, key, ...)


class Caller:
    """Calls tools on one open MCP session, only from an allow-list, and returns their text."""

    def __init__(self, session: Any, allowed: frozenset[str] | Callable[[str], bool]):
        self._session = session
        self._allowed = allowed
        self.calls: list[str] = []

    def permits(self, name: str) -> bool:
        return self._allowed(name) if callable(self._allowed) else name in self._allowed

    async def text(self, name: str, args: dict[str, Any]) -> str:
        if not self.permits(name):
            raise ToolRefused(f"tool {name!r} is not on this source's read-only list")
        self.calls.append(name)
        result = await asyncio.wait_for(self._session.call_tool(name, args), timeout=CALL_TIMEOUT_S)
        body = "\n".join(str(getattr(b, "text", "")) for b in (result.content or []) if getattr(b, "text", None))
        if result.isError:
            raise RuntimeError(f"{name} failed: {body[:300]}")
        return body


PollFn = Callable[[Caller, dict[str, Any], str], Awaitable[tuple[list[Doc], str]]]


@dataclass(frozen=True)
class Recipe:
    id: str
    name: str
    kind: str
    category: str
    description: str
    transport: str  # "stdio" or "streamable-http"
    poll: PollFn
    command: str = ""
    args: tuple[str, ...] = ()
    url: str = ""
    env: dict[str, str] = field(default_factory=dict)  # connector setting -> server environment variable
    bearer: str = ""  # connector setting sent as "Authorization: Bearer ..." (HTTP)
    fields: tuple[str, ...] = ()
    required: tuple[str, ...] = ()
    tools: frozenset[str] = frozenset()


def _since_days(watermark: str, default_days: int = 7, cap: int = 30) -> int:
    try:
        then = float(watermark)
    except (TypeError, ValueError):
        return default_days
    return max(1, min(cap, int((time.time() - then) // 86400) + 1))


def _split(v: Any) -> list[str]:
    return [p.strip() for p in str(v or "").replace("\n", ",").split(",") if p.strip()]


def _json(text: str) -> Any:
    try:
        return json.loads(text)
    except (TypeError, ValueError):
        return None


# --- Slack (korotovsky/slack-mcp-server) ---------------------------------------------------------------------------


async def _poll_slack(c: Caller, meta: dict[str, Any], watermark: str) -> tuple[list[Doc], str]:
    channels = _split(meta.get("channels"))
    if not channels:
        raise ValueError("set channels (for example #maintenance, #line-3)")
    window = f"{_since_days(watermark)}d"
    day = time.strftime("%Y-%m-%d", time.gmtime())
    docs: list[Doc] = []
    for ch in channels:
        body = await c.text("conversations_history", {"channel_id": ch, "limit": window})
        if body.strip():
            docs.append(Doc(title=f"Slack {ch} {day}", text=f"Slack channel {ch}, messages from the last {window}.\n\n{body}", external_id=f"slack:{ch}:{day}", version=day, extra={"channel_name": ch}))
    return docs, str(time.time())


# --- Jira and Confluence (sooperset/mcp-atlassian) -----------------------------------------------------------------


def _issue_docs(payload: Any, raw: str, prefix: str) -> list[Doc]:
    items = payload.get("issues") if isinstance(payload, dict) else payload if isinstance(payload, list) else None
    if not isinstance(items, list):
        return [Doc(title=f"{prefix} results", text=raw, external_id=f"{prefix}:{hash(raw) & 0xFFFFFFFF:x}")] if raw.strip() else []
    docs = []
    for it in items:
        if not isinstance(it, dict):
            continue
        key = str(it.get("key") or it.get("id") or "")
        fields = it.get("fields") if isinstance(it.get("fields"), dict) else it
        summary = str(fields.get("summary") or fields.get("title") or "")
        desc = fields.get("description") or ""
        status = fields.get("status")
        status = status.get("name") if isinstance(status, dict) else status
        updated = str(fields.get("updated") or it.get("updated") or "")
        text = "\n".join(x for x in [f"{key}: {summary}", f"Status: {status}" if status else "", str(desc) if desc else ""] if x)
        docs.append(Doc(title=f"{key} {summary}".strip(), text=text, external_id=f"{prefix}:{key}", version=updated or "1"))
    return docs


async def _poll_jira(c: Caller, meta: dict[str, Any], watermark: str) -> tuple[list[Doc], str]:
    days = _since_days(watermark)
    jql = f"updated >= -{days}d ORDER BY updated ASC"
    if meta.get("project"):
        jql = f"project = {str(meta['project']).strip()} AND {jql}"
    raw = await c.text("jira_search", {"jql": jql, "limit": 50})
    return _issue_docs(_json(raw), raw, "jira"), str(time.time())


async def _poll_confluence(c: Caller, meta: dict[str, Any], watermark: str) -> tuple[list[Doc], str]:
    days = _since_days(watermark)
    cql = f'lastmodified >= now("-{days}d")'
    if meta.get("space"):
        cql = f'space = "{str(meta["space"]).strip()}" AND {cql}'
    raw = await c.text("confluence_search", {"query": cql, "limit": 25})
    data = _json(raw)
    docs: list[Doc] = []
    for page in data if isinstance(data, list) else []:
        if not isinstance(page, dict):
            continue
        pid = str(page.get("id") or "")
        title = str(page.get("title") or pid)
        body = page.get("content") or page.get("excerpt") or ""
        body = body.get("value") if isinstance(body, dict) else body
        if pid and str(body).strip():
            docs.append(Doc(title=title, text=f"{title}\n\n{body}", external_id=f"confluence:{pid}", version=str(page.get("version") or "1")))
    if not docs and raw.strip() and data is None:
        docs.append(Doc(title="Confluence results", text=raw, external_id=f"confluence:{hash(raw) & 0xFFFFFFFF:x}"))
    return docs, str(time.time())


# --- GitHub (github/github-mcp-server, hosted) ---------------------------------------------------------------------


async def _poll_github(c: Caller, meta: dict[str, Any], watermark: str) -> tuple[list[Doc], str]:
    owner, repo = str(meta.get("owner") or "").strip(), str(meta.get("repo") or "").strip()
    if not owner or not repo:
        raise ValueError("set owner and repo")
    raw = await c.text("list_issues", {"owner": owner, "repo": repo, "state": "OPEN", "perPage": 50})
    data = _json(raw)
    items = data.get("issues") if isinstance(data, dict) else data
    docs: list[Doc] = []
    for it in items if isinstance(items, list) else []:
        if not isinstance(it, dict):
            continue
        num = it.get("number")
        title = str(it.get("title") or "")
        body = str(it.get("body") or "")
        docs.append(Doc(title=f"{repo}#{num} {title}", text=f"{owner}/{repo}#{num}: {title}\n\n{body}", external_id=f"github:{owner}/{repo}#{num}", version=str(it.get("updated_at") or it.get("updatedAt") or "1"), uri=str(it.get("html_url") or "")))
    return docs, str(time.time())


# --- Any other MCP server over HTTP: the administrator approves the tool; there is no rule about names ---------------


async def _poll_custom(c: Caller, meta: dict[str, Any], watermark: str) -> tuple[list[Doc], str]:
    tool = str(meta.get("tool") or "").strip()
    if not tool:
        raise ValueError("set tool: the read tool to call on each poll")
    args = meta.get("tool_args") or {}
    if isinstance(args, str):
        args = _json(args) or {}
    if not isinstance(args, dict):
        raise ValueError("tool_args must be a JSON object")
    raw = await c.text(tool, args)
    day = time.strftime("%Y-%m-%d", time.gmtime())
    return ([Doc(title=f"{tool} {day}", text=raw, external_id=f"mcp:{tool}:{day}", version=day)] if raw.strip() else []), str(time.time())


RECIPES: dict[str, Recipe] = {
    r.id: r
    for r in [
        Recipe(
            id="slack-mcp", name="Slack (MCP)", kind="slack", category="Chat",
            description="Channel messages through the Slack MCP server. Needs a user (xoxp) or bot (xoxb) token; a bot reads only channels it is invited to.",
            transport="stdio", command="npx", args=("-y", "slack-mcp-server@1.3.0", "--transport", "stdio"),
            env={"slack_user_token": "SLACK_MCP_XOXP_TOKEN", "slack_bot_token": "SLACK_MCP_XOXB_TOKEN"},
            fields=("channels", "slack_user_token", "slack_bot_token", "poll_minutes"), required=("channels",),
            tools=frozenset({"channels_list", "conversations_history", "conversations_replies"}), poll=_poll_slack,
        ),
        Recipe(
            id="jira-mcp", name="Jira (MCP)", kind="jira", category="Workflow",
            description="Issues updated since the last poll, through the Atlassian MCP server. Cloud needs your e-mail and an API token.",
            transport="stdio", command="uvx", args=("mcp-atlassian",),
            env={"base_url": "JIRA_URL", "email": "JIRA_USERNAME", "api_token": "JIRA_API_TOKEN"},
            fields=("base_url", "email", "api_token", "project", "poll_minutes"), required=("base_url", "api_token"),
            tools=frozenset({"jira_search", "jira_get_issue"}), poll=_poll_jira,
        ),
        Recipe(
            id="confluence-mcp", name="Confluence (MCP)", kind="confluence", category="Docs",
            description="Pages changed since the last poll, through the Atlassian MCP server.",
            transport="stdio", command="uvx", args=("mcp-atlassian",),
            env={"base_url": "CONFLUENCE_URL", "email": "CONFLUENCE_USERNAME", "api_token": "CONFLUENCE_API_TOKEN"},
            fields=("base_url", "email", "api_token", "space", "poll_minutes"), required=("base_url", "api_token"),
            tools=frozenset({"confluence_search", "confluence_get_page"}), poll=_poll_confluence,
        ),
        Recipe(
            id="github-mcp", name="GitHub (MCP)", kind="github", category="Code",
            description="Open issues through GitHub's hosted MCP server. Needs a personal access token with read access.",
            transport="streamable-http", url="https://api.githubcopilot.com/mcp/", bearer="github_token",
            fields=("owner", "repo", "github_token", "poll_minutes"), required=("owner", "repo", "github_token"),
            tools=frozenset({"list_issues", "get_issue", "search_issues"}), poll=_poll_github,
        ),
    ]
}

CUSTOM = Recipe(
    id="custom-mcp-tool", name="Any MCP server (read tool)", kind="mcp", category="Custom MCP",
    description="Call one read tool (list, get, search, read, fetch) on an MCP server over HTTP on every poll.",
    transport="streamable-http", fields=("endpoint", "tool", "tool_args", "auth_headers", "poll_minutes"),
    required=("endpoint", "tool"), poll=_poll_custom,
)


def recipe_for(conn: dict[str, Any]) -> Recipe | None:
    tid = str((conn.get("metadata") or {}).get("template_id") or "")
    if tid in RECIPES:
        return RECIPES[tid]
    if tid == CUSTOM.id:
        return CUSTOM
    return None


def catalog_entries() -> list[dict[str, Any]]:
    out = []
    for r in [*RECIPES.values(), CUSTOM]:
        out.append({
            "id": r.id, "name": r.name, "kind": r.kind, "category": r.category, "description": r.description,
            "mode": "mcp_pull", "transport": r.transport, "fields": list(r.fields),
            "capabilities": {"indexing": True, "tools": True, "delta": True, "poll": True},
        })
    return out


async def _with_session(recipe: Recipe, conn: dict[str, Any], fn: Callable[[Any], Awaitable[Any]], auth: Any = None) -> Any:
    from mcp import ClientSession

    meta = conn.get("metadata") or {}
    if recipe.transport == "stdio":
        from mcp import StdioServerParameters
        from mcp.client.stdio import get_default_environment, stdio_client

        env = get_default_environment()
        for setting, var in recipe.env.items():
            v = str(meta.get(setting) or "").strip()
            if v:
                env[var] = v
        params = StdioServerParameters(command=recipe.command, args=list(recipe.args), env=env)
        async with stdio_client(params) as (read, write):
            async with ClientSession(read, write) as session:
                await session.initialize()
                return await fn(session)
    from mcp.client.streamable_http import streamablehttp_client

    url = recipe.url or str(conn.get("endpoint") or "").strip()
    from rippleops_ingest.url_guard import check_url, guarded_client

    check_url(url)
    headers = {str(k): str(v) for k, v in (meta.get("auth_headers") or {}).items()} if isinstance(meta.get("auth_headers"), dict) else {}
    if recipe.bearer and str(meta.get(recipe.bearer) or "").strip():
        headers["Authorization"] = f"Bearer {str(meta[recipe.bearer]).strip()}"
    from rippleops_ingest import mcp_oauth

    if auth is None and mcp_oauth.uses_oauth(conn):
        auth = mcp_oauth.provider_for_sync(conn)
    async with streamablehttp_client(url, headers=headers or None, httpx_client_factory=guarded_client, auth=auth) as (read, write, _):
        async with ClientSession(read, write) as session:
            await session.initialize()
            return await fn(session)


def _run_session(recipe: Recipe, conn: dict[str, Any], fn: Callable[[Any], Awaitable[Any]], auth: Any = None) -> Any:
    """Run fn inside a session. The MCP client wraps what fn raises in an ExceptionGroup (it runs in a task group), which
    would hide the real error from callers that look for ToolsChanged or NotApproved; this puts the real one back.

    A signed-in connection whose access token the server no longer accepts gets one chance to use its refresh token before
    a person is asked: the client library only refreshes a token it believes has expired."""
    from rippleops_ingest import mcp_oauth

    def attempt() -> Any:
        try:
            return asyncio.run(_with_session(recipe, conn, fn, auth))
        except BaseExceptionGroup as group:
            leaf: BaseException = group
            while isinstance(leaf, BaseExceptionGroup) and leaf.exceptions:
                leaf = leaf.exceptions[0]
            raise leaf from None

    try:
        return attempt()
    except mcp_oauth.NeedsSignIn:
        if auth is None and mcp_oauth.uses_oauth(conn) and mcp_oauth.mark_expired(conn):
            return attempt()
        raise


async def _all_tools(session: Any) -> list[dict[str, Any]]:
    """Every tool the server offers (the list is paged), as plain data."""
    out: list[dict[str, Any]] = []
    cursor = None
    for _ in range(20):
        page = await session.list_tools(cursor=cursor) if cursor else await session.list_tools()
        out.extend(plain(t) for t in (page.tools or []))
        cursor = getattr(page, "nextCursor", None)
        if not cursor or len(out) >= MAX_TOOLS:
            break
    return out[:MAX_TOOLS]


def discover(conn: dict[str, Any], recipe: Recipe) -> list[dict[str, Any]]:
    """Ask the server what tools it offers. Calls nothing: only lists."""
    async def run(session: Any) -> list[dict[str, Any]]:
        return await _all_tools(session)

    return _run_session(recipe, conn, run)


def pull(conn: dict[str, Any], recipe: Recipe, on_first_use: Callable[[dict[str, Any]], None] | None = None) -> tuple[list[Doc], str, list[str]]:
    """Open the server, check its tools against what was approved, run the recipe's poll with only the approved tools,
    close. Returns docs, new watermark, calls.

    A ready-made source approves its own read tools on first use (and tells on_first_use so it is remembered). A custom
    server has nothing approved until an administrator chooses. If any approved tool differs from what was approved, or
    is gone, nothing is called at all."""
    meta = conn.get("metadata") or {}
    missing = [f for f in recipe.required if not str(meta.get(f) or ("x" if f == "endpoint" and conn.get("endpoint") else "")).strip()]
    if missing:
        raise ValueError(f"missing settings: {', '.join(missing)}")
    watermark = str(meta.get("watermark") or "")

    async def run(session: Any) -> tuple[list[Doc], str, list[str]]:
        tools = await _all_tools(session)
        approval = meta.get("tool_approval") or None
        if not approval:
            if not recipe.tools:
                raise NotApproved("Choose which of this server's tools may run before syncing.")
            approval = trust_on_first_use(recipe.tools, tools)
            if on_first_use:
                on_first_use(approval)
        review = compare(approval, tools)
        if not review.clean:
            raise ToolsChanged(review.changed, review.removed)
        approved = frozenset(approval["tools"])
        caller = Caller(session, approved & recipe.tools if recipe.tools else approved)
        docs, mark = await recipe.poll(caller, meta, watermark)
        return docs, mark, caller.calls

    docs, mark, calls = _run_session(recipe, conn, run)
    for d in docs:
        d.text = d.text[:MAX_DOC_CHARS]
    return docs, mark, calls
