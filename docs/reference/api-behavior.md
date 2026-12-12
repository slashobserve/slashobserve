---
title: API behavior
description: How the HTTP API treats workspace addresses, list queries, unknown query parameters, rejected panels, caching and compression, for scripts, agents and proxies.
---

This page is a reference for how `/api/v1` treats workspace addresses, query parameters, paging, caching, non-finite numbers and compression.
It is for people who write scripts, agents and proxies that call the API.
Read it before you write a client that lists items, filters them or caches reads.
The task sections after the tables show how to call a workspace's API, catch a misspelt parameter and read every page of a list.

## Workspace addresses

This table shows how the server answers each kind of request that names a workspace in its path:

| Request | Answer |
| --- | --- |
| A path under `/w/<slug>/` for a workspace you are a member of | Served in that workspace. |
| A path under `/w/<slug>/` for a workspace that does not exist, is suspended, or that you are not a member of | `404 not_found`, the same body in every case. |
| A path under `/w/<slug>/` with no credential | `401`, for any slug. |
| A key used under another workspace's base | `401`, as for an unknown key. |
| An install operation under a base: `/api/v1/auth/*` and every operation the API description marks `x-scope: install`, such as `GET /api/v1/me/workspaces` | `404`; call it at the root. |
| `/healthz`, `/readyz`, `/metrics`, `/oauth/*`, `/.well-known/*` and `/assets/*` under a base | `404`; they are served only at the root. |
| A redirect from a path under a base | Its `Location` stays under the base. |
| In multi mode, a workspace route at the root with a session | `403 forbidden_role`; name the workspace in the path. |
| In multi mode, a key at the root | Served in the key's own workspace, so scripts written before multi mode keep working. |
| In multi mode, a web page at the root with a session | `302` to the same page under your home workspace: the workspace whose pages this browser last opened, if you are still an active member, otherwise the first workspace if you belong to it, otherwise the oldest active one you joined. |
| A public link token or an agent run token under a base | Served only when it belongs to that workspace; at the root it is served in its own workspace. |

A slug that is renamed stops answering at once, and links that spell the old slug answer `404`.
That includes public links, the links an observation pinned to a dashboard writes into its annotation, and the session URL of a run claimed before the rename.
Keys, connected agents and public link tokens keep working under the new slug.

## Query parameters

- A list route refuses an undocumented parameter, a value the parameter does not accept and an unparseable query string, with `400 invalid_request`.
- The refusal names up to 10 unknown parameters, separated by commas, and ends with `...` when more were unknown.
- Every other route ignores undocumented parameters and sets `X-Unknown-Query-Parameters` in every deployment.
  The header lists up to 10 names, separated by commas, and ends with `...` when more were ignored.
  A name that is not 1 to 64 letters, digits or `_.[]-` is left out of the list, and `...` ends the list.
- Parameters that start with `var-` are dashboard variable selections.
  The document does not list them by name, so the server never reports them.
- Routes that read a free-form query by design, such as the query proxy and the log tail, already answer `400 invalid_request` for a parameter they do not know.
- With `SLASHOBSERVE_API_CONTRACT_CHECK=true`, which is meant for test stacks, a request with an unknown parameter makes the response a `500 contract_violation`.
  An integration test of a client then finds the mistake before it ships.
  See [Configuration](configuration.md#testing-only).

## Paging

A list route pages with these rules:

| Item | Rule |
| --- | --- |
| `limit` | An integer from 1 up to a maximum the route documents. |
| `offset` | How many rows to skip, from 0 to 100000, for numbered pages. |
| `cursor` | The `next_cursor` of the previous page, unchanged. |
| `next_cursor` | `null` on the last page. |
| `total_count` | How many rows match the request's filters, whatever `limit`, `offset` and `cursor` say. |
| `offset` with `cursor` | `400 invalid_request`. |
| A `limit` out of range | `400 invalid_request`. |
| A cursor the server does not recognize | `400 invalid_request`. |

Only the routes that document `offset` and `total_count` take and answer them.
`GET /api/v1/dashboards` is one of them, and its `offset` page `N` of size `limit` starts at `(N - 1) * limit`.

## Caching

Every `/api/v1` response is `Cache-Control: no-store` unless the following table says otherwise.
These routes set their own headers:

| Route | Header |
| --- | --- |
| `GET /api/v1/folders` | `private, no-cache`, `ETag`, `Vary: Authorization, Cookie` |
| `GET /api/v1/dashboards/{id}/versions/{version}` | `private, no-cache`, `ETag`, `Vary: Authorization, Cookie` |
| `GET /api/v1/assets/image` | `private, max-age=3600` |
| `GET /api/v1/assets/geojson` | `private, max-age=3600` |

### Details of `no-cache` and `ETag`

`no-cache` means a browser or proxy keeps a copy but asks the server before every use.
The server still checks who is asking and what they can see.
It answers `304 Not Modified` without a body when the `ETag` sent in `If-None-Match` is still current.
The tag is a weak hash of the body, so it changes when the dashboard, a folder or the caller's permissions on it change.

Query proxy data, such as `/dashboards/{id}/versions/{version}/panels/{panel_id}/data`, is never cached.
It comes from a live data source and depends on who asks.

## NaN and infinite values

JSON has no NaN or infinity, so a data frame field writes them as `null` in `values` and lists their indexes in `entities`.
`entities.nan` lists NaN, `entities.inf` positive infinity and `entities.neg_inf` negative infinity, and `entities` is absent when a field has none.
For example, a Prometheus `histogram_quantile` over empty buckets returns `"values":[0.25,null],"entities":{"nan":[1]}`.
A client that ignores `entities` reads those values as gaps.
Panel data, previews, builds, answer evidence, public links, explore queries and observation snapshots all use this encoding, and a snapshot keeps it when it is stored.
Prometheus and Loki send NaN and infinity as sample values, and ClickHouse returns them from float columns; Elasticsearch, OpenSearch, Tempo and Jaeger never return them.
An expression keeps infinity and writes NaN as a gap, because it reads a gap as NaN.

## Compression

The server compresses responses by these rules:

- A `GET` or `HEAD` response of 1024 bytes or more is gzip-compressed when the client sends `Accept-Encoding: gzip`.
- Event streams and responses to other methods are never compressed.

## Names kept from v0.1.7

Clients written against v0.1.7 keep working in v0.1.8 through the names below.
Every one of them is removed in v0.1.9, so move to the name in the right column before you upgrade again.

MCP tools answer to their v0.1.7 names with the same arguments, except that `reply_to_comment` takes `comment_id` where `post_message` takes `thread_id`, and `tools/list` describes each old name as deprecated:

| Old name | Use instead |
| -------- | ----------- |
| `create_comment` | `open_thread` |
| `list_comments` | `list_threads` |
| `reopen_comment` | `reopen_thread` |
| `reply_to_comment` | `post_message` |
| `resolve_comment` | `resolve_thread` |
| `save_finding` | `save_answer` |

The rest of v0.1.7 is kept this way:

| v0.1.7 | v0.1.8 |
| ------ | ------ |
| `observe comments` | `observe threads`; the old name prints one line on stderr naming the new one. |
| `observe comments add` | `observe threads open`, likewise. |
| The id of a finding in `/observe/{id}/answer` and its sub-routes | The id of the run that gave the answer. |

`claim_run` still returns `thread_context`, but only for runs started before v0.1.8; read the thread in `get_run_brief`.
The `/api/v1/findings` routes are gone in v0.1.8 with no alias; read an answer at `/observe/{id}/answer`, as in [Investigate](../use/investigate.md).

## Call a workspace's API

A server started with `SLASHOBSERVE_WORKSPACES=multi` gives each workspace a base, `/w/<slug>`.
Put the base in front of every path you call:

```sh
curl -H "Authorization: Bearer $OBSERVE_TOKEN" https://observe.example.com/w/payments/api/v1/dashboards
```

In this command, `OBSERVE_TOKEN` holds a service-account key of the `payments` workspace.
The workspace's MCP server is at `/w/<slug>/mcp`, and its pages are under `/w/<slug>/`.
A service-account key belongs to one workspace, so it answers `401` under another workspace's base.
`GET /api/v1/me/workspaces`, called at the root, lists the workspaces you belong to with each one's base in `url`.
When you belong to no active workspace, its `ask` lists up to three install Admins who can invite you.

A server in single mode answers at the root as before, and also under the first workspace's base.

In multi mode every address the server returns carries the workspace's base: dashboard, observation, chat and explore links in API and MCP answers, public links (`/w/<slug>/p/<token>` and `/w/<slug>/rca/<token>`), and an agent run's session URL (`/w/<slug>/mcp`).
An invite's sign-in link is `/api/v1/auth/login?return_to=/w/<slug>/`, so the person always passes through the identity provider, which accepts the invite, and lands in the workspace that invited them.
In single mode these addresses have no base, as before.

## Catch a misspelt parameter

A list route is a `GET` that returns a page of items.
It refuses a query parameter it does not document, so a misspelt filter never returns an unfiltered list.

1. Send a request with a parameter the route does not take:

   ```sh
   curl -sS -H "Authorization: Bearer $OBSERVE_TOKEN" \
     "$OBSERVE_SERVER/api/v1/dashboards?health=duplicate_title"
   ```

   `OBSERVE_SERVER` is the address of your server, such as `https://observe.example.com`.

2. Read the `400` answer.
   It has the code `invalid_request` and names the parameters the route does take:

   ```json
   {"error": "unknown query parameter health; this route takes ...", "code": "invalid_request"}
   ```

3. Fix the name and send the request again.

A value the parameter does not accept is refused the same way.
`?order=oldest` answers `query parameter "order" must be one of updated, folder, views, name`.
A query string that cannot be parsed, such as an unescaped `;`, is refused as well.

## Detect an ignored parameter on other routes

Every other route reads the parameters it documents and ignores the rest.
So that you notice, the server names the ignored parameters in a response header:

```http
X-Unknown-Query-Parameters: health
```

The status and body do not change.
A script that must not act on an ignored parameter should fail when the header is present.

## Read every page of a list

1. Request the list with a `limit`:

   ```sh
   curl -sS -H "Authorization: Bearer $OBSERVE_TOKEN" \
     "$OBSERVE_SERVER/api/v1/activity?limit=50"
   ```

2. Read `next_cursor` from the answer.
   It is `null` on the last page.
3. Send the value back unchanged as `cursor` to read the next page.

The `observe` command line follows cursors with `--all` and reads numbered pages with `--page`; see [the command line](../use/cli.md#lists-and-paging).

## Save a panel as a service account

A person's session can save a panel block that returns no data, after the web app warns.
A service-account key can't.
When a key adds or changes a panel block of an observation, the server runs the same panel check as the `add_block` and `update_block` MCP tools.
A rejected panel answers `422 invalid_spec` with `issues` that name the failing paths.

## See also

- [The command line](../use/cli.md#lists-and-paging) follows cursors with `--all` and reads numbered pages with `--page`.
- [Configuration](configuration.md#testing-only) lists `SLASHOBSERVE_API_CONTRACT_CHECK`.
- [Run several workspaces](../operate/workspaces.md) turns on the mode that gives each workspace a base.
