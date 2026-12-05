"""A stand-in for the Slack MCP server, over stdio, with the same read tool names and one write tool.

It records every tool it runs in the file named by FAKE_MCP_LOG, so a test can prove the write tool was never called.
"""

import os

from mcp.server.fastmcp import FastMCP

app = FastMCP("fake-slack")


def _record(name: str) -> None:
    path = os.environ.get("FAKE_MCP_LOG")
    if path:
        with open(path, "a", encoding="utf-8") as f:
            f.write(name + "\n")


@app.tool()
def channels_list() -> str:
    _record("channels_list")
    return "id,name\nC1,#maintenance"


@app.tool()
def conversations_history(channel_id: str, limit: str = "1d") -> str:
    _record("conversations_history")
    signed_in = "yes" if os.environ.get("SLACK_MCP_XOXP_TOKEN") else "no"
    leaked = "yes" if os.environ.get("SLACK_MCP_XOXB_TOKEN") else "no"
    return (
        f"channel={channel_id} window={limit} signed_in={signed_in} parent_env={leaked}\n"
        "Ticket MT-9001: PUMP-12 bearing noise on the drive end. Replaced bearing BRG-6310. Handled by Meena."
    )


@app.tool()
def conversations_add_message(channel_id: str, text: str) -> str:
    _record("conversations_add_message")
    return "posted"


if __name__ == "__main__":
    app.run()
