# Authentication and roles

- A person's role is their `workspace_members` row in the workspace of the request, and a person without one has no role there: `auth.RoleSignedIn` is the floor for `/me`, `/me/workspaces` and `/instance`, any other floor refuses them, and `GetUserPrincipal` finds no principal for them (webhook workers, Studio triggers, queued revisions and MCP stop).
  Sign-in writes the user, a pending invite and the membership in one transaction (`registerUser`), and every role write goes through `auth.Service.writeRole`.
- Under a workspace's base, a person without a membership there gets 404 `not_found` from `require`, after the CSRF check, the same body as for an unknown slug, recorded as the install-level `auth.workspace_refused`; `RequestPrincipal` applies the same rule and also ends a stream once the workspace is no longer served.
- `auth.RequireUser` is a separate principal-kind check after the role, so a key cannot manage keys whatever its role.
- Sessions, CLI person tokens and sign-in codes, keys, public link tokens and OAuth codes and tokens are made by `opaquetoken.New` and stored only as SHA-256.
- Cookie-authenticated mutations pass `http.CrossOriginProtection`.
- Request OIDC `groups` only when discovery lists it in `scopes_supported`.
- Use `SLASHOBSERVE_OIDC_ISSUER_URL` exactly as given (issuer comparison is exact); `SLASHOBSERVE_OIDC_INTERNAL_URL` only rewrites the back-channel host.
- `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` is the only credential made with no person in the loop: keys come from `keyFile`, never inline, and are stored only as SHA-256.
  `auth.EnsureProvisioned` (decision in `planProvision`) never adopts an account it did not create, and the API answers 409 `provisioned` to role changes and revocation on those accounts.
- A CLI person token (`sop_`, from `observe login --browser`) is a `sessions` row of kind `cli`, resolved only in `auth.Service.require`.
  It is accepted only as a Bearer on `/api/v1` and only on the `RoleInstallAdmin` and `RoleSignedIn` floors: `RequireRole` answers any other floor 403 `person_token_scope` and records `auth.scope_rejected`.
  It is never accepted as a cookie, on `/mcp`, or through `BearerPrincipal` or `RequestPrincipal`, and a browser session is never accepted as a Bearer.
- `/auth/cli/authorize` and the `/auth/cli/requests` routes take only a browser cookie session and answer 401 to any `Authorization` header, and a request is bound to the person and the browser that started it (the `so_cli_login` cookie).
