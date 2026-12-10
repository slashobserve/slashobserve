# MCP client authorization

The OAuth 2.1 server for MCP clients and `Authenticate`, the only reader of OAuth access tokens; they are accepted only on `/mcp`.

- `oauth_grant_live(g)` is the one SQL rule of a live grant; only revoke statements test `revoked_at IS NULL` alone.
- A token, code or refresh hash carries no workspace, so `Authenticate`, the code exchange, the refresh and the revoke look it up in each served workspace in turn (`inHoldingWorkspace`) and run in the one that holds it; a hash held only by an unserved workspace is refused like an unknown one.
  On `/w/<slug>/mcp` `Authenticate` looks only in the named workspace (`Served.ToSearch`), so another workspace's token is refused with 401; the token's workspace goes on `Access.Workspace`, and `/mcp` runs in it.
- A resource is the bare `<public URL>/mcp` or a workspace's `<public URL>/w/<slug>/mcp` (`resourceSlug` checks shape only).
  `/oauth/authorize` looks the slug up only in single mode and refuses an unserved one with `invalid_target`, because in multi mode the unauthenticated answer must not reveal whether a slug exists.
  A grant is matched by the workspace its row lives in, never by the slug text of its resource, so a grant made on bare `/mcp` in single mode keeps working in multi mode and a slug rename disconnects no agent.
- A connection request (a `login_states` row of kind `oauth`, with the raw `state` and `resource` in `data`) is install-level, because a request exists before its workspace is chosen: `GET` and `deny` on `/oauth/requests/:id` take the `signed_in` floor and answer anywhere, while `approve` keeps the Viewer floor, makes the code in the path's workspace and answers 409 `wrong_workspace` when the request's resource names another.
- A connection request is bound to the browser that started it: `/oauth/authorize` sets the `so_connect` cookie (`browserBinding`, reused while the browser holds one), the request stores only its SHA-256, and the consent routes answer any other browser 403 `browser_mismatch` and neither show nor consume it.
