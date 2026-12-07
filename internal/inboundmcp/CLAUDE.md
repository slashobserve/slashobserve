# MCP sources

Admin-registered MCP servers this server reads from as a client; not `internal/server/mcp`, the `/mcp` endpoint.

- `Service` is the one writer of `mcp_sources` and `mcp_source_tools`; secrets are sealed with a `sealed.Sealer` (the workspace key).
- The client (`MCPConnector`) goes through `egress.Client.CallTripper`, so a call passes only the outbound allowlist of its own workspace; `open` falls back to legacy SSE only when the initialize POST answers 4xx.
- `reconcile` (`tool.go`, pure) is the one decision of a tool's state after discovery: nothing new is approved, a changed hash becomes `changed` and stops being served, a missing tool becomes `gone`.
- A tool moves only through `ToolMachine`.
- `refusalOf` refuses only a tool marked `destructiveHint: true` or over the size limits.
- The `read_only` mark is part of the hash (`hashOf`) only when false, so a tool that stops being marked read-only becomes `changed`.
- `ApproveReadOnly` approves only offered tools marked read-only; every other tool is approved by name.
- `Provision` keeps the rows with `provisioned` true in step with the MCP sources file at each start, never touches a row added in the app, and approves only newly offered tools.
