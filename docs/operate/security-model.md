---
title: Security model
description: What SlashObserve protects, which settings an operator should choose for a safe deployment, and the limits and checks the server applies to sign-in, dashboards, datasources, the agent, outbound requests, keys and connected agents.
---

The security model is the set of guarantees the server keeps for sign-in, dashboards, datasources, the agent, outbound requests, keys, and connected agents, and the settings that the person who runs the server must choose for a safe deployment.
Each section lists what the server guarantees, so you can tell what you still have to configure.

## Harden a new deployment

Work through these steps before you give people access.

1. Put TLS in front and set `SLASHOBSERVE_PUBLIC_URL` to the address people use; see [Run in production](production.md#put-tls-in-front).
2. Set `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` to your own domains, so only they can sign in; `*` allows every account, so don't use it on a shared provider; see [Sign-in with OIDC](../connect/oidc.md).
   In the first workspace, new people are Editors by default, so allow in only people that you trust to create and change dashboards.
3. Set `SLASHOBSERVE_ADMIN_EMAILS` for the first Admins; see [Roles](../teams/roles.md#how-a-role-is-decided).
4. Set `SLASHOBSERVE_SECRET_KEY` before anyone adds a datasource in the app, and keep it with your database backups.
5. Keep `/metrics` on an internal network, or set `SLASHOBSERVE_METRICS=false`; see [Metrics](metrics.md).
6. Leave the outbound allowlist empty until a dashboard needs a domain, or fix it with `SLASHOBSERVE_OUTBOUND_DOMAINS`; see [Outbound access](outbound-access.md).
7. Give each tool its own service account with an expiry; see [Service-account keys](service-account-keys.md).
8. Set `SLASHOBSERVE_TRUSTED_PROXIES` to the narrowest range your proxy connects from, so the [audit trail](audit.md) records the real client address.

## Sign-in and roles

The server keeps these guarantees for sign-in and roles:

- **Sign-in.**
  Only accounts from your OIDC provider, and only in the allowed email domains, get a session.
  The server stores sessions and keys only as SHA-256 hashes, and they are random tokens.
  One client address can start 30 browser sign-ins a minute on each server, and the server sends it back to the login page with the error `too_many_sign_ins` past that, so it can't fill the 10,000 sign-ins that can wait for the identity provider at once.
- **Cookies.**
  Session cookies are `HttpOnly` and `SameSite=Lax`.
  The server refuses a cross-origin write made with a cookie.
  `SLASHOBSERVE_PUBLIC_URL` is the trusted origin.
- **Roles.**
  Every person and service account has a role in its workspace (see [Roles](../teams/roles.md)), and the server checks it on every API route.
- **What only Admins can do.**
  An Admin can see everyone who has signed in, invite people, sign them out, deactivate or remove them, and manage service accounts and keys.
  An Admin can also open the Datasources page, manage Grafana connections and webhooks, read the Audit log, and change the outbound allowlist (unless `SLASHOBSERVE_OUTBOUND_DOMAINS` locks it).
  The activity log records what an Admin changes about people, keys, integrations, and access, without any secret; see [Activity](../use/activity.md#admin-changes).
- **What every person can do.**
  Every person, Viewers included, can ask the agent for dashboards in their My Dashboards.
  That spends model tokens and lets the agent query every configured datasource for them.
- **An admin email needs a verified address.**
  An address in `SLASHOBSERVE_ADMIN_EMAILS` makes a person an Admin only when the provider reports it as verified.
  A provider that lets people set an unverified address can't be used to claim an Admin's address.

## CLI person tokens

`observe login --browser` signs the CLI in as a person, so that an install Admin can run `observe workspaces`, `observe members`, and `observe install-admins`.
See [CLI](../use/cli.md).
The token follows these rules:

- **Only a signed-in browser starts it.**
  `/api/v1/auth/cli/authorize` and the sign-in request routes take only a browser session cookie, and return 401 to any request with an `Authorization` header, so a token can't mint another token.
  The redirect must be `http://127.0.0.1:PORT/callback` or `http://[::1]:PORT/callback`, where `PORT` is the port that the CLI listens on.
- **A sign-in request belongs to the person and the browser that started it.**
  It sets a 10-minute HttpOnly, SameSite=Lax cookie and stores only its SHA-256 hash; another browser gets `403 browser_mismatch`.
  A person has at most 5 waiting requests.
- **PKCE with S256 is required.**
  The code lasts 60 seconds and works once, and a wrong verifier still uses it up.
  One client address can exchange 30 codes a minute on each server.
- **The token is stored only as a SHA-256 hash**, as a session of kind `cli`.
  It lasts `SLASHOBSERVE_CLI_SESSION_TTL`, 12 hours by default and never longer than a session, and the server doesn't renew it.
  A person has at most 20 live CLI sessions, and the 21st sign-in ends the oldest.
- **It reaches only install Admin work.**
  It is accepted only as a Bearer token on `/api/v1`, and only on routes that need an install Admin or only a signed-in person, such as `/me` and signing someone out.
  Every other route returns `403 person_token_scope` and records `auth.scope_rejected`, so an agent that finds the token on disk can't use it to read dashboards, run queries, manage keys, or approve MCP clients.
  The server never accepts it as a cookie, on `/mcp`, or on the Grafana dashboard redirect, and never accepts a browser session as a Bearer token.
- **It ends** at expiry, with `observe logout`, when the person ends it with `DELETE /api/v1/me/cli-sessions/{id}`, at sign out everywhere, and at deactivation.

## Dashboard access

Dashboard access works as follows:

- **Folders hide dashboards.**
  A restricted folder (see [Folders and access](../teams/folders.md)) is hidden from everyone who isn't on its list, didn't create it, and isn't an Admin.
  It is hidden in lists, search, tags, datasource dashboard counts, panel data, comments, events, import records, and the agent.
  The server filters lists by the folders the caller can see, so a failed lookup shows nothing rather than everything.
  It re-checks access on each request, including at every ping of an event stream.
- **Keys and folders.**
  A key matches no folder entry, so only an Admin key reaches a restricted folder.
  A My Dashboards folder is hidden from everyone but its owner, Admins included.
- **Share links need sign-in.**
  The Share pane copies a dashboard or panel address with the time range and variable values, and grants nothing.
  Someone without access to the folder sees "Dashboard not found" after they sign in, the same page as for an ID that doesn't exist.
- **Public links open one dashboard without sign-in.**
  Someone who manages a dashboard's folder can create a [public link](../use/public-links.md), the one way to show data to people with no session.
  The server limits a public link as the next list describes.

The server limits a public link in these ways:

- The token is 32 random bytes, shown once and stored only as a SHA-256 hash with a 12 character prefix.
  Request logs replace it with `:token`.
- The routes under `/api/v1/public/` take no query text.
  They return the latest version's Spec with every query's text, the dashboard's tags and its links left out.
- They run only that dashboard's saved queries, under the proxy's limits, with 8 requests in flight per link.
- Their errors carry a code and a fixed message for that code, never a datasource's own error text.
- A free link accepts a variable value only when it is one of the options the server lists for it.
- Datasource variables keep the datasource stored with the link, or the dashboard's default, on every link, so a viewer never points the queries at another datasource.
- Links are refused for dashboards in My Dashboards and for dashboards whose queries read the viewer's identity.
- Revoking deletes the link at once, and the server sends `Cache-Control: no-store` on every public route.
- A public link can't be embedded in another site, because framing stays refused.

## Datasource credentials and queries

### Credentials stay on the server

Datasource credentials never reach the browser.
The server keeps them in these ways:

- The datasources list returns health only, with no address, user, or secret.
- Only an Admin can read a datasource's address and login.
- No route returns a stored credential.
  The server seals passwords, tokens, API keys, and header values with the workspace's data key, itself sealed with `SLASHOBSERVE_SECRET_KEY`, and writes them, never reads them back.
- An address given in the app passes the outbound allowlist and address checks.
  Only an Admin can add, change, or remove a datasource; see [Add datasources in the app](../connect/datasources-in-the-app.md).
- A query error shows the datasource's own error text, truncated and never naming an address, so people can fix a query from it.
  That holds for datasources in the file and in the app, so point a datasource only at a store whose error text everyone who can run a query on it can read.

The browser gets panel data from the server's query proxy.
The proxy runs only the queries stored in a saved dashboard, and it rejects any query text sent to it with `403 query_not_in_spec`.

### How stored secrets are sealed

Each workspace seals its stored secrets with a key of its own, so nothing can open a secret sealed in one workspace in another.
The key layout has two levels:

- **The install key** is `SLASHOBSERVE_SECRET_KEY`.
  It never seals a credential directly once the workspace has a key.
  It only seals each workspace's data keys.
- **The workspace data key** is random, made by the server the first time the workspace needs it, and kept in the `workspace_secret_keys` table sealed with the install key.
  The key's version and the workspace are bound into that seal, so nobody can copy a stored data key to another workspace or pass it off as another version.
  It seals the workspace's datasource credentials, MCP source headers, Grafana connection tokens, webhook signing secrets, model provider keys, and A2A agent credentials.

Every sealed value starts with a short header that names the data key version, and is also bound to the row that holds it, so a value copied to another row doesn't open.
A value without the header is read as sealed by the install key, which is how 0.1.6 stored them.
The first start after an upgrade seals every stored secret again with its workspace's data key, one table at a time, and the values stay readable all the way through.
[Upgrades and backups](upgrades-and-backups.md#databases-from-older-releases) covers what that asks of you.
After that, the server opens every datasource secret once with the purpose of its kind and refuses to start, naming the datasources, when `SLASHOBSERVE_SECRET_KEY` cannot open one.
`observe doctor` runs the same check as its `schema` row.

An Admin rotates a workspace's data key with `observe workspace rotate-secret-key` or `POST /api/v1/workspace/secret-key/rotate`.
The server makes a new active key, seals every stored secret again with it, and keeps the old key as retired, so a value that a slow server wrote with the old key still opens.
Rotating changes nothing that a person sees: no datasource, source, connection, or webhook needs an edit.
The audit trail records each rotation as `workspace.secret_key_rotate`, and the server never logs, audits or returns key material.
No agent or MCP tool reads or rotates a key.

You must keep the install key: changing it makes every data key unreadable, and with them every stored secret.
The server then makes a new data key at its next start so that credentials entered again can be saved, and the old keys wait in the database for the old install key to come back.
Without `SLASHOBSERVE_SECRET_KEY`, the server stores no credential and the rotation returns `409 secret_key_missing`.

### The three exceptions to saved queries

The proxy runs a query that isn't in a saved dashboard in three cases:

- **The draft preview.**
  A signed-in user who can comment on the dashboard can run an unsaved panel's queries before saving, under the same limits as the agent's tools.
  Service-account keys can't.
  The observation panel editor's draft preview (`POST /api/v1/observations/{id}/blocks/preview`) does the same for a signed-in user who can edit or comment on the observation.
  A datasource that only Admins can query is available there only in an Admins-only folder.
- **The build data routes.**
  `/api/v1/observe/{id}/build/panels/{panel_id}/data` and `/api/v1/observe/{id}/build/variables/{name}/values` run the queries of the dashboard an agent request is still assembling, which isn't a saved version yet.
  Only the signed-in user who made the request, and a signed-in Admin, can call them, and for a revision only while the caller can still view the dashboard.
  Anyone else gets 404, and a service-account key gets `403 user_session_required`.
  They load the stored build on the server, run under the same limits as the agent's tools, and never cache or share results.
- **The explore query.**
  `POST /api/v1/datasources/{uid}/query`, behind the logs page and trace view, runs a query the caller writes against one datasource.
  It works for any signed-in role from Viewer and for service-account keys, under the same limits, and never caches or shares results.

People who can see a dashboard see how far its revision has come, never the build's panels.
The revisions list (`GET /api/v1/dashboards/{id}/revisions`) is visible to every viewer of the dashboard.
It carries a stopped build's progress counts, besides the continue note a person gave.
The build's title is shown only to the person who asked, and is null for everyone else.

### Every query is bounded

Whatever a prompt or a client asks for, each query has a timeout and limits on series, points, and rows, applied on the server.
The server queries ClickHouse only as a read-only user.

## The agent and its builds

The server keeps these guarantees for the agent:

- **Only the requester saves a stopped build.**
  When an agent run fails, the server keeps its build for 7 days.
  The person or key that made the request can save it as one version with `POST /api/v1/observe/{id}/build/save`.
  Its role must be Editor or higher, and it must be able to edit the dashboard (or create dashboards, for a new one).
  Nobody else can, and the route returns 404 to them.
  No query runs when it is saved, because the agent checked each step as it made it.
- **Admins can read every chat, and only read it.**
  `GET /api/v1/observe?scope=all` lists everyone's requests for an Admin and returns 403 to anyone else.
  `GET /api/v1/observe/{id}` lets an Admin open any request with `read_only: true` and no allowed actions.
  `GET /api/v1/observe/{id}/build` and the build data routes let an Admin read another person's build the same way.
  Cancel, continue, retry, rename, pin, archive, and build save stay with the requester.
  An investigation's finding in someone's personal folder stays hidden, as does a build on a dashboard in someone's personal folder.
- **Only the requester cancels or continues a request.**
  `POST /api/v1/observe/{id}/cancel` and `POST /api/v1/observe/{id}/continue` return 403 to anyone else, or 404 for a new-dashboard request that they can't see.
  No role or folder level overrides that.
  Continue also needs the access that starting a run needs.
  A run that doesn't end holds back other editors' revisions on its dashboard until its limits, its requester or a run time limit end it.
- **The built-in agent's token only works beside the server.**
  The agent process claims runs with a token that is new at each start.
  The server accepts it only from a loopback peer on a request with no forwarding header, and it lists only the five run claim tools, the two tools that take query drafts, and the two tools that take model list requests; see [The agent process](../concepts/agent.md#the-agent-process).
- **A2A pushes need no sign-in, only the run's own push token.**
  When an A2A agent's card offers push notifications, the server gives the agent a push address, `/a2a/push/<workspace id>/<run id>` under `SLASHOBSERVE_PUBLIC_URL`, and a bearer token for that run alone.
  The route takes no session, key, or run token, and the server keeps only the push token's SHA-256 hash, which a new claim of the run replaces.
  It answers 401 to any other token, to a workspace the server doesn't serve, and to a run that isn't an A2A agent's, and it reads at most 1 MiB.
  A push can only move its own run as a poll of the agent's task can, and the server reads the run again before it applies one.
  Pushes are rate limited per client address and in total, and an address whose pushes fail verification 30 times in a minute is refused for the rest of that minute; see [Per server and fleet-wide limits](scaling.md#per-server-and-fleet-wide-limits).
  The route is served only while `SLASHOBSERVE_BUILTIN_AGENT` is on.
- **Draft questions are capped.**
  Each person or key can start 60 draft queries per clock hour, a count that every server shares, on top of the limits on concurrent drafts.
  The server refuses a draft over the limit with `429 too_many_requests` and calls no model.
- **The agent can only save dashboards.**
  Its only product is a dashboard definition that the server validates, and no code or markup written by the model is rendered.
  The server refuses a save from the agent or an MCP client when it writes HTML in a text panel (`html_not_allowed`) or adds or changes a canvas or field action (`action_not_allowed`), so only people and imports can create them.
  Through MCP, a key can also list datasources, run bounded queries and sample rows, and create and update dashboards.

## Outbound requests and the browser

The server keeps these guarantees for outbound requests and the browser:

- **Outbound requests are allowlisted.**
  The server fetches content from other sites only for domains on the allowlist, which starts empty.
  It uses only `https` to public addresses, and refuses private, loopback, and metadata addresses even when a name resolves to one.
  This covers news feeds, images, map tiles, GeoJSON files, and actions.
  The server checks redirects hop by hop, and sends no cookies or credentials.
  A canvas or field action also needs Edit on the dashboard and a confirmation in the browser, and the server never follows a redirect for it.
  See [Outbound access](outbound-access.md).
- **Two exceptions to public addresses.**
  A Grafana connection that an Admin configures can use `http` and a private address, because the Grafana being migrated usually runs inside the same network.
  A datasource that an Admin adds in the app can use `http` and a private address, and an IP address or a single-label host while the allowlist is unlocked, because the stores that it queries usually run inside the same network.
  Neither, nor an MCP source the MCP sources file marks `allowPrivate`, ever connects to a link-local or cloud metadata address.
- **Datasource addresses are re-checked.**
  The server checks the allowlist for these datasources every 10 seconds and at start.
  A datasource whose domain is removed, or whose IP address is no longer allowed once `SLASHOBSERVE_OUTBOUND_DOMAINS` locks the list, turns Unavailable.
  The server never connects to a link-local, cloud metadata, or unspecified address, even when a name resolves to one.
- **Model provider addresses are checked at save and at claim.**
  An Admin can add model providers to a workspace, each with a base URL and a key; see [Models and providers](models-and-providers.md).
  The server refuses a link-local, cloud metadata, unspecified, or multicast address, and a domain name joins the allowlist or must already be on it when the list is locked, as for a datasource.
  It checks the address when the provider is saved and again when a run claims it, and then hands it to the agent harness, which opens the connection.
  Nothing checks the address at the moment of dialing, and nothing guards against DNS rebinding, so the harness still calls a name that resolves to an internal address after the check.
  An Admin who can add a provider can therefore point the harness's model calls at any host the harness can reach, including an internal one, and the call carries the provider's key if it has one.
  Only an Admin manages providers, no agent or MCP tool does, and the server seals a key with the workspace's data key and never returns, logs, or audits it.
  Keep the network of the server and its harness closed to what a model call has no business reaching.
- **Webhooks are an Admin's decision.**
  Only an Admin, or a key with the Admin role, can send workspace activity to an outside address, and no agent or MCP tool can.
  A webhook sends only what its owner could read when it sends.
  It signs each request with an HMAC and a timestamp, and keeps its secret sealed with `SLASHOBSERVE_SECRET_KEY`.
  It goes through the same outbound rules, so it can't reach a private address or an unlisted domain.
  See [Webhooks](../use/webhooks.md).
- **The browser loads nothing from other sites.**
  Every response carries a strict `Content-Security-Policy`.
  Scripts, stylesheets, images, fonts, and connections come only from the server's own origin.
  Images can also be `data:` or `blob:` URLs, and inline styles are allowed.
  The policy refuses plugins, frames, media, and `<base>`.
  So even if someone bypassed a sanitizer, injected script couldn't run or send data to another site.
  Images and GeoJSON from other sites reach the browser only through the server, which fetches them from allowlisted domains; see [Outbound access](outbound-access.md#images-and-geojson).
- **Links are limited to safe schemes.**
  A link in a dashboard, panel, override or canvas element whose address starts with a scheme other than `http`, `https`, or `mailto` is refused when the Spec is saved (`unsafe_link`).
  That holds over the API, the CLI and MCP alike, and the browser drops such a link from a stored Spec as well.
- **HTML in text panels is sanitized.**
  HTML written by a person or imported from Grafana passes through one allowlist in the browser before it is drawn.
  The sanitizer removes scripts, styles, forms, embedded frames, and event handler attributes.
  It removes links and images with any scheme but http, https, and (for links) mailto.
  It also removes inline style declarations that load a resource or read a variable.
  Every image loads through the server, so the policy above still decides what the browser fetches.
- **Framing is refused.**
  Responses carry `X-Frame-Options: DENY` and `frame-ancestors 'none'` in the policy.
- **Other headers.**
  Responses also carry `X-Content-Type-Options: nosniff` and `Referrer-Policy: strict-origin-when-cross-origin`.
- **HTTPS only.**
  When `SLASHOBSERVE_PUBLIC_URL` is an `https` URL, responses carry `Strict-Transport-Security: max-age=31536000`, so browsers keep to HTTPS for a year.
  With an `http` URL, the server doesn't send the header.
- **`/metrics` needs no sign-in.**
  The series hold route templates, codes, and model names, and no IDs, user names, or query text.
  Anyone who can reach the route can read them, so keep it on an internal network or block it at the proxy, or set `SLASHOBSERVE_METRICS=false`; see [Metrics](metrics.md).

## Keys

Keep these rules for keys:

- **Keep keys short-lived.**
  Prefer an expiry and one service account per tool or person.
  Revoke on the API keys page when a laptop or pipeline is retired.
- **Keys from a file are the operator's.**
  `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` lets the server create service accounts and their keys at boot from files on its own disk; see [Service-account keys](service-account-keys.md#declare-service-accounts-in-a-file).
  Anyone who can write those files or the server's environment can mint a key with the listed role, so protect them like the database URL.
- **The file stays the one place that decides.**
  The server stores only the key's hash and never logs it.
  It never takes over an account that was created in the web app, and it refuses role changes and revocation of a file key through the API.

## Connected agents (OAuth)

People connect their own MCP clients, such as Claude Code, VS Code, and Cursor, to the `/mcp` address under `SLASHOBSERVE_PUBLIC_URL`.
Each client then acts as the person who approved it.
The server keeps these guarantees for connected agents:

- **SlashObserve is its own authorization server.**
  It uses the person's web session, which the identity provider created, for the approval page, and issues its own tokens.
  It never hands the identity provider's tokens to a client.
- **Clients register themselves.**
  Dynamic client registration is open, and a registered redirect URI must be `https` or `http` on `localhost`, `127.0.0.1`, or `[::1]`, with no fragment.
  A redirect must match a registered one exactly, except that a loopback address can use any port.
  An unknown client or an unregistered redirect never receives a redirect.
- **A connection request belongs to the browser that started it.**
  `/oauth/authorize` sets a 10-minute HttpOnly, SameSite=Lax cookie, `__Host-` prefixed under an https public URL, and stores only its SHA-256 hash with the request.
  The consent page reads and answers the request only with that cookie, and any other browser gets `403 browser_mismatch`, so a person who gets the consent link from someone else can't approve it.
- **PKCE with S256 is required.**
  Codes last 60 seconds and work once, and a code used twice disconnects the connection it produced.
  Clients are public, so no client secret exists.
- **Codes and tokens are stored only as SHA-256 hashes.**
  The server never logs a code, a token, the `state`, a redirect URI, or a client name.
- **Access tokens last 1 hour and refresh tokens 30 days, replaced on every use.**
  Using an already replaced refresh token more than 10 seconds later disconnects the connection.
  Inside 10 seconds it only fails, so a client with two processes doesn't lose its connection.
  A connection ends at 90 days whatever its use, and the person then approves again, which passes through the identity provider's sign-in.
- **`/mcp` takes only a bearer token.**
  A service-account key or an OAuth access token works there, and a session cookie is ignored.
  A request with an `Origin` header other than `SLASHOBSERVE_PUBLIC_URL` is refused with `403 forbidden_origin`.
- **Tokens are bound to the `/mcp` address under `SLASHOBSERVE_PUBLIC_URL` and accepted nowhere else.**
  Changing `SLASHOBSERVE_PUBLIC_URL` therefore disconnects every connected agent.
- **A connected agent has exactly the person's role and folder access, read again on every request.**
  Deleting a person disconnects their agents.
- **The client's name is a self-chosen label.**
  The server freezes it when the client registers, shows it on the approval page with the host the browser returns to, and never uses it in an access decision.
  A client can claim any name, and can only mislabel writes that it makes as the person who approved it.
- **Abuse limits.**
  Registration, authorization, token and revocation requests are rate limited per client address and in total.
  The database caps unused clients at 1,000, pending approvals at 10,000, and connected agents per person at 20.
  The totals are divided among the live servers; the per-address limits and the per-client token limit are per server.
  One address can register 10 clients an hour on each server, and a client that never connected is removed after 24 hours.
  See [Per server and fleet-wide limits](scaling.md#per-server-and-fleet-wide-limits) for the numbers.

### Cut someone off

To cut someone off:

1. Remove them at the identity provider.
2. Deactivate them on the People page; see [People](../teams/people.md).
   This ends their sessions, CLI person tokens included, disconnects their agents and refuses their next sign-in.

**Sign out everywhere** only ends sessions and connections, a connection approved but not yet completed included, and the person can sign in again.

## Related resources

- [Run in production](production.md) puts TLS in front and sets the trusted proxies.
- [Sign-in with OIDC](../connect/oidc.md) and [Roles](../teams/roles.md) cover who can sign in and what they can do.
- [Service-account keys](service-account-keys.md) covers creating and revoking keys.
- [Outbound access](outbound-access.md) controls the domains that the server can call.
- [Audit trail](audit.md) records who did what.
- [Configuration](../reference/configuration.md#stored-secrets) lists the stored-secrets settings.
