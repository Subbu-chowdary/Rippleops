"""A remote MCP server that wants an OAuth sign-in: discovery, dynamic registration, PKCE, refresh. For tests only.

The authorize page is not served: a test plays the browser by handing back the code "good-code" with the state it was given.
FAKE_TOKEN_HOST changes where the metadata says the token endpoint is (to prove the client will not follow it inside).
A file named <FAKE_MCP_LOG>.revoked-<access token> makes the server refuse that access token.
"""

import os

from mcp.server.auth.provider import AccessToken, TokenVerifier
from mcp.server.auth.settings import AuthSettings
from mcp.server.fastmcp import FastMCP
from mcp.types import ToolAnnotations
from starlette.requests import Request
from starlette.responses import JSONResponse

PORT = int(os.environ["FAKE_MCP_PORT"])
BASE = f"http://127.0.0.1:{PORT}"
LOG = os.environ.get("FAKE_MCP_LOG", "")
VALID = {"at-1", "at-2"}


def log(line: str) -> None:
    if LOG:
        with open(LOG, "a", encoding="utf-8") as f:
            f.write(line + "\n")


class Verifier(TokenVerifier):
    async def verify_token(self, token: str):
        if token in VALID and not os.path.exists(LOG + ".revoked-" + token):
            return AccessToken(token=token, client_id="cid", scopes=[])
        return None


app = FastMCP(
    "fake-oauth", host="127.0.0.1", port=PORT, token_verifier=Verifier(),
    auth=AuthSettings(issuer_url=BASE, resource_server_url=f"{BASE}/mcp"),
)


@app.tool(annotations=ToolAnnotations(readOnlyHint=True))
def list_things() -> str:
    """List the things."""
    return "a,b"


@app.custom_route("/.well-known/oauth-authorization-server", methods=["GET"])
async def metadata(_: Request):
    token_base = os.environ.get("FAKE_TOKEN_HOST") or BASE
    return JSONResponse({
        "issuer": BASE, "authorization_endpoint": f"{BASE}/authorize", "token_endpoint": f"{token_base}/token",
        "registration_endpoint": f"{BASE}/register", "response_types_supported": ["code"],
        "grant_types_supported": ["authorization_code", "refresh_token"], "code_challenge_methods_supported": ["S256"],
        "token_endpoint_auth_methods_supported": ["none"],
    })


@app.custom_route("/register", methods=["POST"])
async def register(request: Request):
    body = await request.json()
    log("register")
    return JSONResponse({**body, "client_id": "cid"}, status_code=201)


@app.custom_route("/token", methods=["POST"])
async def token(request: Request):
    form = await request.form()
    grant = form.get("grant_type")
    if grant == "authorization_code" and form.get("code") == "good-code" and form.get("code_verifier"):
        log("token:code")
        return JSONResponse({"access_token": "at-1", "token_type": "Bearer", "refresh_token": "rt-1", "expires_in": 3600})
    if grant == "refresh_token" and form.get("refresh_token") == "rt-1":
        log("token:refresh")
        return JSONResponse({"access_token": "at-2", "token_type": "Bearer", "refresh_token": "rt-1", "expires_in": 3600})
    return JSONResponse({"error": "invalid_grant"}, status_code=400)


if __name__ == "__main__":
    app.run(transport="streamable-http")
