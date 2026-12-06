"""Where an administrator may point a custom MCP server: public hosts only, unless the operator allows an internal one.

A custom server's address is typed by a person and then fetched by this service, so without a guard it could be turned
into a way to reach things only this service can reach: the cloud metadata address, localhost, the control plane, or
anything on the plant network. Every address a name resolves to is checked, and the check runs again on every redirect
hop, because a public address can answer with a redirect to an internal one.

Operators who really run an MCP server inside their network name its host in RIPPLEOPS_MCP_ALLOWED_HOSTS (comma
separated, exact host names or addresses). RIPPLEOPS_MCP_ALLOW_PRIVATE=on lifts the check entirely, for a developer's
machine; it is refused when RIPPLEOPS_ENV=production.

Not covered: a name that changes its answer between this check and the connection (DNS rebinding). Closing that needs the
connection itself pinned to the checked address.
"""

from __future__ import annotations

import ipaddress
import os
import socket
from typing import Any
from urllib.parse import urlsplit

import httpx

ALWAYS_BLOCKED_NAMES = frozenset({"metadata.google.internal", "metadata", "instance-data"})


class UnsafeEndpoint(ValueError):
    """The address is not one this service will connect to. The message is safe to show to the administrator."""


def _production() -> bool:
    return os.getenv("RIPPLEOPS_ENV", "").strip().lower() == "production"


def _allowed_hosts() -> set[str]:
    return {h.strip().lower() for h in os.getenv("RIPPLEOPS_MCP_ALLOWED_HOSTS", "").split(",") if h.strip()}


def _private_lifted() -> bool:
    return os.getenv("RIPPLEOPS_MCP_ALLOW_PRIVATE", "").strip().lower() in {"on", "1", "true"} and not _production()


def _addresses(host: str, port: int) -> list[str]:
    try:
        infos = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    except socket.gaierror:
        raise UnsafeEndpoint(f"Could not find the host {host}.") from None
    return sorted({str(i[4][0]).split("%")[0] for i in infos})


def _public(addr: str) -> bool:
    ip = ipaddress.ip_address(addr)
    if isinstance(ip, ipaddress.IPv6Address) and ip.ipv4_mapped:
        ip = ip.ipv4_mapped
    # is_global is false for private, loopback, link-local (incl. 169.254.169.254), shared 100.64/10, multicast, reserved.
    return ip.is_global and not ip.is_multicast


def check_url(url: str) -> str:
    """Return the url if it may be fetched, otherwise raise UnsafeEndpoint with a reason."""
    try:
        parts = urlsplit(str(url or "").strip())
        port = parts.port
    except ValueError:
        raise UnsafeEndpoint("That is not a valid address.") from None
    host = (parts.hostname or "").lower().rstrip(".")
    if parts.scheme not in ("https", "http") or not host:
        raise UnsafeEndpoint("Use an https address, for example https://mcp.example.com/mcp.")
    if parts.scheme == "http" and _production():
        raise UnsafeEndpoint("An https address is required.")
    if parts.username or parts.password:
        raise UnsafeEndpoint("Do not put a sign-in in the address; add it as a header instead.")
    if host in ALWAYS_BLOCKED_NAMES:
        raise UnsafeEndpoint("That address is not allowed.")
    if _private_lifted() or host in _allowed_hosts():
        return url
    for addr in _addresses(host, port or (443 if parts.scheme == "https" else 80)):
        if not _public(addr):
            raise UnsafeEndpoint(
                "That address points inside a private network or to this machine, which is not allowed. "
                "If this server really runs inside your network, ask the operator to allow its host."
            )
    return url


def guarded_client(headers: dict[str, str] | None = None, timeout: httpx.Timeout | None = None, auth: Any = None) -> httpx.AsyncClient:
    """An HTTP client for MCP that checks every request, redirect hops included, and ignores proxy settings in the environment."""
    import anyio

    async def check(request: httpx.Request) -> None:
        await anyio.to_thread.run_sync(check_url, str(request.url))

    kwargs: dict[str, Any] = {"follow_redirects": True, "max_redirects": 5, "trust_env": False, "event_hooks": {"request": [check]}}
    kwargs["timeout"] = timeout if timeout is not None else httpx.Timeout(30.0, read=300.0)
    if headers is not None:
        kwargs["headers"] = headers
    if auth is not None:
        kwargs["auth"] = auth
    return httpx.AsyncClient(**kwargs)
