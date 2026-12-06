# Server

## HTTP

- The strict CSP (`contentSecurityPolicy`, `server.go`) allows images only from self, `data:` and `blob:`; remote images, tiles and GeoJSON load through `/api/v1/assets/image` and `/api/v1/assets/geojson`.
- `compressReads` (`compress.go`) gzips only GET and HEAD responses of 1024 bytes or more and never `text/event-stream`, because another method's response can echo a new secret next to user text (BREACH).
- A precompressed `.br` twin under `assets/` is served only for its original name.
- `server.Phases` moves only through `server.PhaseMachine`; a new boot or shutdown step that needs its own word is a phase in the machine, never free log text.

## `/mcp`

- `/mcp` accepts `Authorization: Bearer` keys and OAuth access tokens and ignores session cookies; for OAuth the registered client name is the origin client and `clientInfo` is ignored.
- It refuses an `Origin` other than `SLASHOBSERVE_PUBLIC_URL`.
- It tries the harness's `sob_` token first, then keys, run tokens and OAuth.
- A `sob_` token is accepted only from a loopback peer and serves only the claim and draft tools through `Registry.CallClaim`, which skips the role check only for tools marked `Claim`.
- A run token is valid only while its claim (attempt and epoch) holds the lease, the run is `running` and its grant, if any, is live.
  `claims.Authenticate` looks the token's hash up in each workspace the server serves and takes the first hit, and `/mcp` then serves the request in that run's workspace; a token of a workspace the server does not serve is refused like an unknown one.

## `show_panel`

- `structuredContent` is sent only to a client that announced `io.modelcontextprotocol/ui` with `text/html;profile=mcp-app`; every other client sees an ordinary tool.
- The server is stateless, so the announcement is carried in the `Mcp-Session-Id` label (`.ui` suffix) or read from per-request capabilities.
- `withPanelUI` adds `_meta.ui.resourceUri` only for such a client.
- `mcp/panelapp/panel.html` is built from `web/mcp-panel.html` and gitignored; without it the resource and metadata are absent.
