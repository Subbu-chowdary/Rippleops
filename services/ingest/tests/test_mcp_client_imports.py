"""The MCP client must import its transports with the pinned SDK (mcp 2.x renamed streamablehttp_client)."""


def test_transports_import():
    from mcp.client.sse import sse_client
    from mcp.client.stdio import stdio_client
    from mcp.client.streamable_http import streamablehttp_client

    assert sse_client and stdio_client and streamablehttp_client
