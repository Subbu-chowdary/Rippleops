"""A tiny MCP server over streamable HTTP (port in FAKE_MCP_PORT), for proving the probe reaches a real server."""

import os

from mcp.server.fastmcp import FastMCP
from mcp.types import ToolAnnotations

app = FastMCP("fake-http", host="127.0.0.1", port=int(os.environ["FAKE_MCP_PORT"]))


@app.tool(annotations=ToolAnnotations(readOnlyHint=True))
def list_things() -> str:
    """List the things."""
    return "a,b"


@app.tool(annotations=ToolAnnotations(readOnlyHint=False, destructiveHint=True))
def delete_thing(id: str) -> str:
    """Delete a thing."""
    return "gone"


if __name__ == "__main__":
    app.run(transport="streamable-http")
