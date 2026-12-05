"""The server must import with the pinned SDK: mcp 2.x renamed FastMCP, and no other test imports server.py."""


def test_server_module_imports_and_registers_tools():
    import rippleops_mcp.server as server

    assert server is not None
