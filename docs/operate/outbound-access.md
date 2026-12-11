---
title: Outbound access
description: Control which domains the server can fetch from or call, including the feeds in news panels, the images and GeoJSON files that panels show, and the requests that canvas actions send.
---

This page helps an Admin control which domains the server can fetch from or call, including the feeds in news panels, the images and GeoJSON files that panels show, and the requests that canvas actions send.
The server fetches content from other sites only from domains on the allowlist.
The list starts empty, so a new deployment makes no such request until an Admin allows a domain.

The list doesn't cover these calls:

- Datasources defined in the datasources file.
- The identity provider.
- The model provider that the server is configured with.

The list holds a provider that an Admin adds in **Settings**, **Agents and models**: its domain joins the list when the Admin saves the provider, and the server checks it again when a run claims it.
See [Models and providers](models-and-providers.md).

The list holds a datasource that an Admin adds in the app in a narrower way, described in [Add datasources in the app](../connect/datasources-in-the-app.md#addresses).

An install that serves more than one workspace keeps one list for each workspace.
A list fixed in configuration, as described in [Take the decision away from Admins](#take-the-decision-away-from-admins), applies to every workspace.

## Before you start

Make sure you have:

- The Admin role, because only an Admin can allow or remove a domain.
- Access to the server's environment, if you want to fix the list in configuration instead.

## Allow a domain

1. Sign in to the web app as an Admin and open **Settings**, then **Outbound access**.
2. In the **Allowed domains** card, enter the domain in the **Domain** field and select **Allow domain**.
   Use `example.com` for that host only, or `*.example.com` for its subdomains but not `example.com` itself.
3. Optional: To take a domain away again, select the remove button on its entry, and then select **Remove domain** in the confirmation.
   The confirmation names the webhooks, connections, datasources, MCP sources, and model providers that use the domain.

The web app calls these routes:

- `GET /api/v1/outbound-domains`
- `POST /api/v1/outbound-domains` with the body `{"domain": "*.example.com"}`
- `DELETE /api/v1/outbound-domains/{domain}`

A service-account key can't call them, so the CLI and MCP can't change the list.
Ask an Admin to add the domain.

Write the domain without a scheme, port, or path.
The server refuses an IP address and a name without a dot such as `localhost`, because it only calls public domains.
It stores a name with non-ASCII letters in its ASCII form.
At most 100 domains can be allowed.
Allowing a domain that is already on the list returns `409 domain_exists`, unless a connection added the entry, as [Domains added for a connection, datasource, or MCP source](#domains-added-for-a-connection-datasource-or-mcp-source) describes.

An Editor or an Admin can see the list, because the canvas actions editor needs it.
A Commenter or a Viewer gets `403`.
Only an Admin can allow or remove a domain.

## Take the decision away from Admins

Set `SLASHOBSERVE_OUTBOUND_DOMAINS` to fix the list in configuration.
The setting takes one of these values:

- `none` allows nothing.
- A comma-separated list such as `example.com,*.example.org` allows exactly those domains.

The list is then read-only.
**Outbound access** shows it, the API answers changes with `409 managed_by_config`, and the server neither reads nor writes the database table.
The setting never seeds the Settings list.
To switch back, unset the setting and restart, and the Settings list is what it was before.
On Kubernetes, the chart value `outboundDomains` sets the setting.

## Know the rules every fetch follows

Every fetch follows these rules, whatever the domain:

- Only `https` on port 443.
- Only public addresses.
- The server follows a redirect up to 5 times, and each hop must be an allowed domain on `https`.
- The server sends no cookies, credentials, or `Referer`.
- Each fetch has a size cap (1 MiB unless the feature asks for more, 8 MiB at most), a time limit of 10 seconds, and a content type check.
- The server caches results for 15 minutes, and removing a domain stops its cached results from being served.

The server checks the address that it connects to, so it refuses a name that resolves to a private, loopback, link-local, or cloud metadata address.
The one exception is a [Grafana connection](../use/switch-from-grafana.md) that an Admin configures.
Its address can be `http` on any port and can resolve to a private address, and it still has to be on the allowlist.
The server never connects to a link-local or cloud metadata address, even for a Grafana connection.

## Webhooks

A [webhook](../use/webhooks.md) that an Admin sets up sends workspace activity to an address of their choice.
It follows the same rules: `https` on port 443, a public address, and a domain on the allowlist.
Webhooks also follow these rules:

- A webhook never adds its domain to the allowlist.
  An Admin who hasn't allowed the domain first gets `403 outbound_domain_not_allowed`.
- When an Admin removes a domain, the webhooks that post to it fail their attempts with `domain_not_allowed` and retry until the domain is allowed again.
- Webhook requests send a signature header and the event, but no cookies or other credentials.
- The server never logs the address, a header, the body, or the receiver's answer.

## A2A push notifications

An outside agent that hands a task over [A2A](../use/a2a.md) can ask for a post to its own address when the task ends.
The post follows the webhook rules: `https` on port 443, a public address, and a domain on the allowlist.
A push config never adds its domain to the allowlist, and a post to a domain that isn't allowed is dropped.
The server never logs the address, a header, the body, or the receiver's answer.

## MCP sources

An [MCP source](mcp-sources.md) is an MCP server that an Admin registers for the agent.
The server connects to it under the same address rules, except that any port is allowed, and the server never follows a redirect.
Saving a source adds its domain to the list, and a fixed list refuses a source whose domain isn't on it with `403 outbound_domain_not_allowed`.
A source that the [MCP sources file](mcp-sources.md#provision-sources-from-a-file) marks `allowPrivate` is the one exception to the `https` and public address rules, as a Grafana connection is: it can be `http` and resolve to a private address, and its domain must still be on the list.
The server never connects to a link-local or cloud metadata address, even for such a source.

## Domains added for a connection, datasource, or MCP source

Saving a Grafana connection, a datasource added in the app, or an MCP source adds its host to the list with `from_connection: true`.
Settings shows the entry as "Added for a connection or datasource".

Deleting the connection, datasource, or MCP source, or moving it to another host, removes that entry again.
The entry stays when a webhook, a connection, a datasource, an MCP source, or an entry added by hand still uses it.

An Admin who allows that same domain by hand keeps it.
The entry stops being tied to the connection, and the call returns `200` instead of `201`.

## News feeds

News panels read their feed through the server, never from the browser, with `GET /api/v1/news?url=FEED_ADDRESS`, where `FEED_ADDRESS` is the address of the feed.
Only signed-in people can call it, not service-account keys.
Feeds follow these rules:

- The feed must be an RSS or Atom feed on an https address, up to 1 MiB, and its domain must be on the allowlist.
- The server caches a feed for 15 minutes and returns at most 50 items as plain text.
- A feed whose domain isn't allowed shows a message naming the domain.
- Item links open in a new tab and the allowlist doesn't limit them.
  The allowlist controls what the server fetches, not where a person can select a link.

## Images and GeoJSON

The browser never loads an image or a file from another site.
A page's Content-Security-Policy allows only the server's own origin, so panels ask the server instead.
Panels use these routes, where `IMAGE_ADDRESS` and `FILE_ADDRESS` are the addresses of the image and the file:

- `GET /api/v1/assets/image?url=IMAGE_ADDRESS` for a remote image, such as one in a text panel's Markdown.
- `GET /api/v1/assets/geojson?url=FILE_ADDRESS` for a panel that draws a GeoJSON layer.
- The image route also loads each tile of a geomap panel.

Markdown that an agent wrote never calls the image route.
A finding, a chat answer, a text block that a run, an MCP client, or a service-account key added or edited, and that text in a published RCA revision show each image as a link to its address instead.

Only signed-in people can call these routes, not service-account keys, and the address must be an https address on an allowed domain.
A site that redirects to a content network needs that network's domain on the allowlist too, because the server checks each redirect hop.

### Show a basemap

A geomap panel draws map tiles only when every host that the tile address can produce is allowed.
Otherwise the map shows country outlines, and a note names the host to allow.
The following table lists the host to allow for each basemap:

| Basemap | Domain to allow |
| --- | --- |
| `carto` | `*.basemaps.cartocdn.com` |
| `esri` | `services.arcgisonline.com` |
| `osm` | `tile.openstreetmap.org` |
| `xyz` | The host in the panel's tile address. |

CARTO uses `a.basemaps.cartocdn.com` to `d.basemaps.cartocdn.com`.
The OpenStreetMap servers are volunteer-run and limit heavy use, so read their [tile usage policy](https://operations.osmfoundation.org/policies/tiles/) before you allow them.
For dashboards that many people open, prefer CARTO or your own tile server (an `xyz` basemap).

### Limits and errors for assets

Assets follow these limits:

- An image can be a PNG, JPEG, GIF, WebP, AVIF, or SVG, up to 5 MiB, and its bytes must match the type that the site declared.
  The server sends it with a policy that forbids scripts, so an SVG opened on its own never runs script, and the browser keeps it for 1 hour.
- A GeoJSON file can be served as `application/geo+json`, `application/json`, or `text/plain`, up to 5 MiB.
  It must be a JSON object whose `type` is a GeoJSON type.
- The server caches both for 1 hour, in a cache separate from the news feeds'.

The routes return these errors:

| Answer | Cause |
| --- | --- |
| `403 outbound_domain_not_allowed` | The domain isn't allowed. The panel shows the image's alt text instead. |
| `502 asset_unavailable` | The server can't fetch the file, the file is too large, or the file isn't what it claims to be. |
| `400 invalid_asset_url` | The address isn't `https` with a domain name. |
| `400 invalid_request` | The address is over 2000 bytes. |

The server logs each refusal at INFO as `asset fetch failed` with the host, the code, and the person's ID (`actor_id`), never the address's path or query.

## Actions

A canvas element or a field can carry actions, which are HTTP requests that a person runs from the panel; see [Maps, canvases and actions](../concepts/observespec.md#maps-canvases-and-actions).
A field's actions sit on its panel or on one of its overrides, and a table cell, stat tile, gauge, or bar offers them.

The browser never calls the other site.
It asks the server with `POST /api/v1/dashboards/{id}/actions`.
The server sends the request under the same rules as every other outbound call: an allowed domain, `https` on port 443, and a public address.

Only a person with Edit on the dashboard can run an action, because it changes something outside SlashObserve.
Viewers, Commenters and service-account keys are refused.

### What the request carries

The request names the action by its place in the dashboard's latest saved version:

- For a canvas action, the panel, the canvas element, and the index.
- For a field action, the panel, the override (none for the panel's own actions), and the index.

The request adds the values of the dashboard's variables, the time range, the clicked value, and the `inputs` that the person entered for the action's own variables.
The method, address, headers, and body template always come from the saved version.
A request made against an older version returns `409 stale_version`.

`__user.login`, `__user.email`, `__user.name`, and `__user.id` come from the signed-in person.
The server escapes a value for the place that it lands in: the path, the query, a form body, or a JSON string.
The server escapes entered inputs the same way and never logs them.

### What the server sends and returns

The server handles an action request as follows:

- The server sends no credentials, so an action can call only endpoints that need none.
- The server doesn't follow a redirect; it returns a `3xx` as the status.
- A request has a limit of 10 seconds and a body of at most 64 KiB.
  The server reads the response body up to 64 KiB and discards it.
- The answer is `{"status": 204, "ok": true}`, where `ok` is true for a 2xx status.
- Each person can have 2 actions running at once.
- The server never caches or merges actions, so running one twice sends two requests.

The route returns these errors:

| Answer | Cause |
| --- | --- |
| `409 stale_version` | The dashboard changed; the request used an older version. |
| `404 action_not_found` | The action no longer exists in the dashboard. |
| `400 invalid_request` | An input names a key that the action doesn't declare, or a variable that the dashboard doesn't declare. |
| `400 action_invalid` | A declared key has no input, or the action would change its own host, put a line break in a header, or leave a JSON body invalid. |
| `429 too_many_actions` | The person already has 2 actions running. |
| `403 outbound_domain_not_allowed` | The domain isn't allowed; the answer carries the `host`. |
| `502 action_failed` | A connection error, a timeout, or a private address; the answer carries the `host`. |

The server logs every attempt that reaches the network at INFO as `action run`.
The line carries these fields:

- The person (`actor_id`, `actor_role`).
- `dashboard_id`, `version`, and `panel`.
- `element` or `override`, when the request has one.
- `action`, `method`, and `host`.
- `status`, which is 0 when no answer came.
- `outcome`, one of `ok`, `remote_error`, `refused`, or `failed`.
- `duration_ms`.

The line never holds the address, a header, the body, a variable value, or an input.

## Reference

### Domain entries

Domain entries follow these rules:

- An entry is `example.com`, which matches that host only, or `*.example.com`, which matches its subdomains but not `example.com` itself.
- A refused entry returns `422 invalid_domain` with the rule that it broke, such as `an IP address is not allowed; use a domain name` or `enter the domain without a port`.
- A 101st domain returns `422 too_many_domains`.
- Each entry in `GET /api/v1/outbound-domains` carries `used_by`, the webhooks, Grafana connections, datasources, MCP sources, and model providers whose address it allows.
  The field is empty for an Editor, because those are Admin only, and Settings names them in the confirmation before it removes the entry.
- The response also carries `managed_by`, which is `config` when `SLASHOBSERVE_OUTBOUND_DOMAINS` is set.
- The server fetches dashboard feeds, actions, and assets on demand and doesn't list them, so removing a domain stops them without a warning from the server.

### Records of changes

The server records changes as follows:

- The server logs every change at INFO as `allowed an outbound domain` or `removed an outbound domain`, with the person's ID (`actor_id`) and the domain.
- The table also keeps who added each entry and when, but a removed entry leaves only the log line.

## See also

- [Models and providers](models-and-providers.md) and [MCP sources](mcp-sources.md) add domains when you save them.
- [Webhooks](../use/webhooks.md) post to a domain on the list.
- [A2A](../use/a2a.md#get-a-push-notification-when-a-task-ends) push notifications post to a domain on the list.
- [Security model](security-model.md#outbound-requests-and-the-browser) lists the limits of these checks.
- [Configuration](../reference/configuration.md#outbound-access) lists `SLASHOBSERVE_OUTBOUND_DOMAINS`.
