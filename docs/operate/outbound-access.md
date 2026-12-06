---
title: Outbound access
description: Control which domains the server may fetch from or call, including the feeds in news panels, the images and GeoJSON files that panels show and the requests that canvas actions send.
---

This page helps an Admin control which domains the server may fetch from or call, including the feeds in news panels, the images and GeoJSON files that panels show and the requests that canvas actions send.
The server fetches content from other sites only from domains on the allowlist.
The list starts empty, so a new deployment makes no such request until an Admin allows a domain.

These calls are not part of the list:

- Datasources defined in the datasources file.
- The identity provider.
- The model provider the server is configured with.

A provider an Admin adds in **Settings**, **Models** is held to the list: its domain joins the list when it is saved, and it is checked again when a run claims it.
See [Models and providers](models-and-providers.md).

A datasource an Admin adds in the app is held to the list in a narrower way, described in [Add datasources in the app](../connect/datasources-in-the-app.md#addresses).

## Before you start

- The Admin role, because only an Admin can allow or remove a domain.
- Access to the server's environment, if you want to fix the list in configuration instead.

## Allow a domain

1. Sign in to the web app as an Admin and open **Settings**, then **Outbound access**.
2. In the **Allowed domains** card, type the domain and choose **Allow domain**.
   Use `example.com` for that host only, or `*.example.com` for its subdomains but not `example.com` itself.
3. To take a domain away again, choose the remove button on its entry, then **Remove domain**.
   The confirmation names the webhooks, connections, datasources and MCP sources that use it.

The web app calls `GET /api/v1/outbound-domains`, `POST /api/v1/outbound-domains` with the body `{"domain": "*.example.com"}`, and `DELETE /api/v1/outbound-domains/{domain}`.
A service-account key cannot call them, so the CLI and MCP cannot change the list; ask an Admin to add the domain.

Write the domain without a scheme, port or path.
The server refuses an IP address, and a name without a dot such as `localhost`, because it only calls public domains.
It stores a name with non-ASCII letters in its ASCII form.
At most 100 domains can be allowed.

An Editor or an Admin can see the list, because the canvas actions editor needs it; a Commenter or a Viewer gets `403`.
Only an Admin can allow or remove a domain.

## Take the decision away from Admins

Set `SLASHOBSERVE_OUTBOUND_DOMAINS` to fix the list in configuration.

- `none` allows nothing.
- A comma-separated list such as `example.com,*.example.org` allows exactly those domains.

The list is then read-only.
**Outbound access** shows it, the API answers changes with `409 managed_by_config`, and the server neither reads nor writes the database table.
The setting never seeds the Settings list.
To switch back, unset it and restart, and the Settings list is what it was before.
On Kubernetes, the chart value `outboundDomains` sets it.

## Know the rules every fetch follows

Every fetch follows these rules, whatever the domain:

- Only `https` on port 443.
- Only public addresses.
- A redirect is followed up to 5 times, and each hop must be an allowed domain on `https`.
- No cookies, credentials or `Referer` are sent.
- Each fetch has a size cap (1 MiB unless the feature asks for more, 8 MiB at most), a 10 second time limit and a content type check.
- The server caches results for 15 minutes, and removing a domain stops its cached results from being served.

The server checks the address it connects to, so a name that resolves to a private, loopback, link-local or cloud metadata address is refused.
The one exception is a [Grafana connection](../use/switch-from-grafana.md) an Admin configures.
Its address may be `http` on any port and may resolve to a private address, and it still has to be on the allowlist.
It still never connects to a link-local or cloud metadata address.

## Webhooks

A [webhook](../use/webhooks.md) an Admin sets up sends workspace activity to an address of their choice.
It follows the same rules: `https` on port 443, a public address, and a domain on the allowlist.

- A webhook never adds its domain to the allowlist.
  An Admin who has not allowed it first gets `403 outbound_domain_not_allowed`.
- When a domain is removed, the webhooks that post to it fail their attempts with `domain_not_allowed` and retry until it is allowed again.
- Webhook requests send a signature header and the event, but no cookies or other credentials.
- The server never logs the address, a header, the body or the receiver's answer.

## MCP sources

A [MCP source](mcp-sources.md) is an MCP server an Admin registers for the agent.
The server connects to it under the same address rules, except that any port is allowed, and it never follows a redirect.
Saving a source adds its domain to the list, and a fixed list refuses a source whose domain is not on it with `403 outbound_domain_not_allowed`.
A source that the [MCP sources file](mcp-sources.md#provision-sources-from-a-file) marks `allowPrivate` is the one exception to the `https` and public address rules, as a Grafana connection is: it may be `http` and resolve to a private address, and its domain must still be on the list.
It still never connects to a link-local or cloud metadata address.

## Domains added for a connection, datasource or MCP source

Saving a Grafana connection, a datasource added in the app or an MCP source adds its host to the list with `from_connection: true`.
Settings shows it as "Added for a connection or datasource".

Deleting the connection, datasource or MCP source, or moving it to another host, removes that entry again.
The entry stays when a webhook, a connection, a datasource, an MCP source or an entry added by hand still uses it.

An Admin who allows that same domain by hand keeps it.
The entry stops being tied to the connection, and the call answers `200` instead of `201`.

## News feeds

News panels read their feed through the server, never from the browser, with `GET /api/v1/news?url=<feed address>`.
Only signed-in people can call it, not service-account keys.

- The feed must be an RSS or Atom feed on an https address, up to 1 MiB, and its domain must be on the allowlist.
- The server caches a feed for 15 minutes and returns at most 50 items as plain text.
- A feed whose domain is not allowed shows a message naming the domain.
- Item links open in a new tab and are not limited by the allowlist.
  The allowlist controls what the server fetches, not where a person may click.

## Images and GeoJSON

The browser never loads an image or a file from another site.
A page's Content-Security-Policy allows only the server's own origin, so panels ask the server instead:

- `GET /api/v1/assets/image?url=<image address>` for a remote image, such as one in a text panel's Markdown.
- `GET /api/v1/assets/geojson?url=<file address>` for a panel that draws a GeoJSON layer.
- The image route also loads each tile of a geomap panel.

Markdown that an agent wrote never calls the image route: a finding, a chat answer, a text block that a run, an MCP client or a service-account key added or edited, and that text in a published RCA revision show each image as a link to its address instead.

Only signed-in people can call these routes, not service-account keys, and the address must be an https address on an allowed domain.
A site that redirects to a content network needs that network's domain on the allowlist too, because each redirect hop is checked.

### Show a basemap

A geomap panel draws map tiles only when every host the tile address can produce is allowed.
Otherwise the map shows country outlines, and a note names the host to allow.
Allow the host of the basemap's tiles:

| Basemap | Domain to allow |
| --- | --- |
| `carto` | `*.basemaps.cartocdn.com` |
| `esri` | `services.arcgisonline.com` |
| `osm` | `tile.openstreetmap.org` |
| `xyz` | The host in the panel's tile address. |

CARTO uses `a.basemaps.cartocdn.com` to `d.basemaps.cartocdn.com`.
The OpenStreetMap servers are volunteer-run and limit heavy use, so read their [tile usage policy](https://operations.osmfoundation.org/policies/tiles/) before you allow them.
For dashboards many people open, prefer CARTO or your own tile server (an `xyz` basemap).

### Limits and errors for assets

- An image can be a PNG, JPEG, GIF, WebP, AVIF or SVG, up to 5 MiB, and its bytes must match the type the site declared.
  The server sends it with a policy that forbids scripts, so an SVG opened on its own never runs script, and the browser keeps it for 1 hour.
- A GeoJSON file can be served as `application/geo+json`, `application/json` or `text/plain`, up to 5 MiB.
  It must be a JSON object whose `type` is a GeoJSON type.
- Both are cached on the server for 1 hour, in a cache separate from the news feeds'.

| Answer | Cause |
| --- | --- |
| `403 outbound_domain_not_allowed` | The domain is not allowed. The panel shows the image's alt text instead. |
| `502 asset_unavailable` | The file cannot be fetched, is too large or is not what it claims to be. |
| `400 invalid_asset_url` | The address is not `https` with a domain name. |
| `400 invalid_request` | The address is over 2000 bytes. |

Each refusal is logged at INFO as `asset fetch failed` with the host, the code and the person's id (`actor_id`), never the address's path or query.

## Actions

A canvas element or a field can carry actions, which are HTTP requests that a person runs from the panel; see [Maps, canvases and actions](../concepts/observespec.md#maps-canvases-and-actions).
A field's actions sit on its panel or on one of its overrides, and a table cell, stat tile, gauge or bar offers them.

The browser never calls the other site.
It asks the server with `POST /api/v1/dashboards/{id}/actions`.
The server sends the request under the same rules as every other outbound call: an allowed domain, `https` on port 443 and a public address.

Only a person with Edit on the dashboard can run an action, because it changes something outside SlashObserve.
Viewers, Commenters and service-account keys are refused.

### What the request carries

The request names the action by its place in the dashboard's latest saved version:

- The panel, the canvas element and the index.
- For a field action, the panel, the override (none for the panel's own actions) and the index.

It adds the values of the dashboard's variables, the time range, the clicked value, and the `inputs` that the person typed for the action's own variables.
The method, address, headers and body template always come from the saved version.
A request made against an older version answers `409 stale_version`.

`__user.login`, `__user.email`, `__user.name` and `__user.id` come from the signed-in person.
The server escapes a value for the place it lands in: the path, the query, a form body or a JSON string.
Typed inputs are escaped the same way and are never logged.

### What the server sends and returns

- No credentials are sent, so an action can call only endpoints that need none.
- The server does not follow a redirect; it returns a `3xx` as the status.
- A request has a 10 second limit and a body of at most 64 KiB.
  The server reads the response body up to 64 KiB and throws it away.
- The answer is `{"status": 204, "ok": true}`, where `ok` is true for a 2xx status.
- Each person can have 2 actions running at once.
- Actions are never cached or merged, so running one twice sends two requests.

| Answer | Cause |
| --- | --- |
| `409 stale_version` | The dashboard changed; the request used an older version. |
| `404 action_not_found` | The action no longer exists in the dashboard. |
| `400 invalid_request` | An input names a key the action does not declare, or a variable the dashboard does not declare. |
| `400 action_invalid` | A declared key has no input, or the action would change its own host, put a line break in a header or leave a JSON body invalid. |
| `429 too_many_actions` | The person already has 2 actions running. |
| `403 outbound_domain_not_allowed` | The domain is not allowed; the answer carries the `host`. |
| `502 action_failed` | A connection error, a timeout or a private address; the answer carries the `host`. |

Every attempt that reaches the network is logged at INFO as `action run`.
The line carries these fields:

- The person (`actor_id`, `actor_role`).
- `dashboard_id`, `version` and `panel`.
- `element` or `override`, when the request has one.
- `action`, `method` and `host`.
- `status`, which is 0 when no answer came.
- `outcome`, one of `ok`, `remote_error`, `refused` or `failed`.
- `duration_ms`.

The line never holds the address, a header, the body, a variable value or an input.

## Reference

### Domain entries

- An entry is `example.com`, which matches that host only, or `*.example.com`, which matches its subdomains but not `example.com` itself.
- A refused entry answers `422 invalid_domain` with the rule it broke, such as `an IP address is not allowed; use a domain name` or `enter the domain without a port`.
- A 101st domain answers `422 too_many_domains`.
- Each entry in `GET /api/v1/outbound-domains` carries `used_by`, the webhooks, Grafana connections, datasources and MCP sources whose address it allows.
  It is empty for an Editor, because those are Admin only, and Settings names them in the confirmation before it removes the entry.
- The response also carries `managed_by`, which is `config` when `SLASHOBSERVE_OUTBOUND_DOMAINS` is set.
- Dashboard feeds, actions and assets are fetched on demand and are not listed, so removing a domain stops them without a warning from the server.

### Records of changes

- The server logs every change at INFO as `allowed an outbound domain` or `removed an outbound domain`, with the person's id (`actor_id`) and the domain.
- The table also keeps who added each entry and when, but a removed entry leaves only the log line.

## See also

- [Models and providers](models-and-providers.md) and [MCP sources](mcp-sources.md) add domains when you save them.
- [Webhooks](../use/webhooks.md) post to a domain on the list.
- [Security model](security-model.md#outbound-requests-and-the-browser) lists the limits of these checks.
- [Configuration](../reference/configuration.md#outbound-access) lists `SLASHOBSERVE_OUTBOUND_DOMAINS`.
