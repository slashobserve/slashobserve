# Server

## HTTP

- The strict CSP (`contentSecurityPolicy`, `server.go`) allows images only from self, `data:` and `blob:`; remote images, tiles and GeoJSON load through `/api/v1/assets/image` and `/api/v1/assets/geojson`.
- `compressReads` (`compress.go`) gzips only GET and HEAD responses of 1024 bytes or more and never `text/event-stream`, because another method's response can echo a new secret next to user text (BREACH).
- A precompressed `.br` twin under `assets/` is served only for its original name.
- `workspacePaths` (`workspacepath.go`) serves a workspace's base `/w/<slug>`: it reads the slug from the escaped path, answers 404 to an unclean path, and passes only `/api/v1` (not `/api/v1/auth`), mounts with `InWorkspace` and web pages; everything else under a base, built from `Options.Mounts`, the health routes, the server prefixes and the web files, answers 404.
  It adds the base to a root-relative `Location`, so every redirect under a base stays in the workspace.
  In single mode a web page under the first workspace's base answers 302 to the root path; in multi mode a web page at the root with a session answers 302 to the person's home (`Landing.Home`), and a same-site GET of a page under a served workspace's base remembers that workspace for the next landing (`Landing.RememberWorkspace`, the `so_last_workspace` cookie), only for a signed-in active member, so the response never tells anyone else that the slug exists.
- `server.Phases` moves only through `server.PhaseMachine`; a new boot or shutdown step that needs its own word is a phase in the machine, never free log text.

## `/mcp`

- `/mcp` accepts `Authorization: Bearer` keys and OAuth access tokens and ignores session cookies; for OAuth the registered client name is the origin client and `clientInfo` is ignored.
- It refuses an `Origin` other than `SLASHOBSERVE_PUBLIC_URL`.
- It tries the harness's `sob_` token first, then keys, run tokens and OAuth.
- A `sob_` token is accepted only on bare `/mcp` (`observeAgent` in `internal/app/agentruntime.go`) and only from a loopback peer and serves only the claim and draft tools through `Registry.CallClaim`, which skips the role check only for tools marked `Claim`.
- A run token is valid only while its claim (attempt and epoch) holds the lease, the run is `running` and its grant, if any, is live.
  `claims.Authenticate` looks the token's hash up in each workspace the server serves and takes the first hit, and `/mcp` then serves the request in that run's workspace; a token of a workspace the server does not serve is refused like an unknown one.
- On `/w/<slug>/mcp`, a run or OAuth token whose workspace is not the named one is refused with 401 (`ofNamedWorkspace`), and a key, run token or OAuth token is looked up only in the named workspace.
  The 401's `WWW-Authenticate` names the metadata of the path the request came in on: `/.well-known/oauth-protected-resource/mcp` on bare `/mcp`, `/.well-known/oauth-protected-resource/w/<slug>/mcp` under a base (`mcpauth.Server.ResourceMetadataURL`).
  In multi mode a run's session URL is its workspace's `/w/<slug>/mcp`, on the loopback address for the built-in agent.

## `show_panel`

- `structuredContent` is sent only to a client that announced `io.modelcontextprotocol/ui` with `text/html;profile=mcp-app`; every other client sees an ordinary tool.
- The server is stateless, so the announcement is carried in the `Mcp-Session-Id` label (`.ui` suffix) or read from per-request capabilities.
- `withPanelUI` adds `_meta.ui.resourceUri` only for such a client.
- `mcp/panelapp/panel.html` is built from `web/mcp-panel.html` and gitignored; without it the resource and metadata are absent.
