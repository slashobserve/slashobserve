# Workspaces

The workspace a request, run or job runs in, and the `workspace_id` log attribute (`LogHandler`).
The database side (scoped path, row-level security, lock keys) is in `internal/db/CLAUDE.md`.

- A workspace's base is `/w/<slug>`; `server.workspacePaths` strips it, marks the context `workspace.Named` and maps a slug the server does not serve to `workspace.Nowhere()`, an id no row has (`internal/server/CLAUDE.md`).
- `inWorkspace`, the server's first gin middleware, is the only place a request gets its workspace: the named one, else the first workspace in single mode, else in multi mode a `sok_` key's own (`auth.KeyWorkspace`) or `Nowhere`.
  A credential that carries no workspace is looked up in each served workspace: a public link at the root (`public.Handler.InLinkWorkspace`), a run or OAuth token on bare `/mcp`, and the built-in agent's claims (`internal/claims/CLAUDE.md`); under a base they search only the named one (`Served.ToSearch`).
- `app` puts the workspace on the context every loop and job derives from; boot runs in `workspace.Default()`, whose fixed id `workspace.DefaultID` lets a `workspace_id` column default to it without rewriting rows.
- Every address built for a person or agent goes through `links.Base` (`For` absolute, `Path` relative, `Under` another root such as the built-in agent's loopback address), which adds the base only in multi mode; a `Location` header stays root-relative, because `workspacePaths` adds the base.
- An operation marked `x-scope: install` in `api/`, and all of `/api/v1/auth/*`, answers 404 under a base (`TestEveryWorkspaceOperationDocumentsNotFound` makes every other operation document that 404).
- In-memory state that holds a workspace's data (slots, limits, caches, registries) lives in a `workspace.Keyed` or a map keyed by the context's workspace, never one shared value; a context without a workspace gets its own empty bucket.
- A background loop over workspace data (the datasource sync, the webhook worker) runs once for each served workspace in its context, and what bounds it is counted for each workspace, so a slow workspace never delays another.
- A scheduler job that touches workspace data is registered through `scheduler.PerWorkspace(served, fn)`; only a job over install-level tables (`audit_partitions`, the heartbeat, the audit export) and an edition's jobs stay on the boot context.
- `TestOnlyListedCodeStartsAContextWithoutAWorkspace` lists every `context.Background` and `context.TODO` outside tests, each with its reason.
