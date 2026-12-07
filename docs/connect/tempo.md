---
title: Connect Tempo
description: Add a Tempo server as a datasource for traces panels, read by trace id or by a TraceQL search, with its authentication, a first query and the rules for queries and discovery.
---

This page helps an Admin connect a Tempo server, so people can open traces by id, search them with TraceQL, and draw them as span trees in dashboards and on the Traces page.
An Admin adds the server to the datasources file, or in the app as [Add datasources in the app](datasources-in-the-app.md) describes.

## Before you start

Before you connect Tempo, make sure that you have the following:

- A Tempo server reachable from the host that runs the SlashObserve server.
- A login for Tempo, and its tenant id if Tempo is multi-tenant.
- Access to the server's datasources file and env file, and the right to restart the server.

## Connect a Tempo server

1. Add an entry to the [datasources file](../reference/datasources-file.md) that `SLASHOBSERVE_DATASOURCES_FILE` names:

   ```yaml
   datasources:
     - uid: tempo
       type: tempo
       name: Tempo
       tempo:
         url: http://tempo:3200
   ```

2. Restart the server.
   The server reads the file once, at startup, and refuses to start when an entry is invalid.
3. Check the connection.
   The **Datasources** page shows the entry as "From file" with its health, and the CLI prints the same information:

   ```sh
   observe datasources list
   observe datasources recheck tempo
   ```

   The health check reads `/ready`.
4. Run a first search:

   ```sh
   observe traces --query '{ resource.service.name =~ ".+" }' --datasource tempo
   ```

   The command prints a table of up to 100 traces, newest first, with the columns STARTED, SERVICE, SPAN, DURATION, SPANS, and ERRORS.
5. Get a trace id, because the table has no id column.
   Read the `TraceId` field of the same search with `--json`, or take the id from the Traces page.
   Then open that trace:

   ```sh
   observe traces 4bf92f3577b34da6a3ce929d0e0e4736 --datasource tempo
   ```

   The command prints the trace as a span tree.
   The same queries work on the [Traces page](../use/logs-and-traces.md).

## Connect a Tempo behind a login

Reference a secret by variable name or by file, never by value.
The variable name must start with `SLASHOBSERVE_`, and it must not be a name that the server uses for its own configuration.
Put the variable in the same env file as the server's other settings.

The following entry reads the password from an environment variable:

```yaml
- uid: tempo
  type: tempo
  name: Tempo
  tempo:
    url: https://tempo.example.com
    basicAuth:
      username: reader
      passwordEnv: SLASHOBSERVE_TEMPO_PASSWORD
```

You can't combine basic auth and a bearer token.
A multi-tenant Tempo takes its tenant as an `X-Scope-OrgID` header under `headers`.

## Find a trace by id or by TraceQL

A query that is a trace id reads that trace, and any other query is a TraceQL search.
[Queries](#queries) lists what each one returns, how long a search can run and which variables and macros it takes.

## Find tags and services

Tempo has no query variables, so use a custom or text box variable for trace ids or service names.
[Variables and discovery](#variables-and-discovery) lists what the agent can read.

## Reference

### Fields

Every entry also takes the [fields common to every datasource](../reference/datasources-file.md).
These fields are specific to this datasource type:

| Field | Notes |
| --- | --- |
| `url` | Required. `http` or `https`, with a host, and no user info, query or fragment. |
| `headers` | Plain request headers. Not for secrets. |
| `headersFromEnv`, `headersFromFile` | Maps of header name to an environment variable name or a file path. |
| `basicAuth` | `username` plus one of `passwordEnv` or `passwordFile`. The password is required. |
| `bearerTokenEnv`, `bearerTokenFile` | A bearer token from an environment variable or a file. |

Details of `headers`:

- The server manages `Accept`, `Host`, and `Content-Length`, and refuses them here.
- The server refuses `Authorization`; use `basicAuth` or a bearer token.

Details of `bearerTokenEnv` and `bearerTokenFile`:

- You can't combine them with `basicAuth`.

The server doesn't follow redirects, so give the final address.
The server also refuses a response over 64 MiB.

### Queries

A query that is a trace id, 32 or 16 hexadecimal characters, reads that trace and returns one row per span.
The row has the following fields, which the traces panel draws as a span tree:

- `TraceId`, `SpanId`, `ParentSpanId`, `SpanName`, and `ServiceName`
- `StartTime` and `Duration` in nanoseconds
- `StatusCode`, which is `Ok`, `Error`, or `Unset`
- `StatusMessage`, the text the span set with its status, such as "card declined", or empty
- `SpanAttributes` and `ResourceAttributes`, both JSON objects

The server refuses a trace with more spans than the datasource's row limit, and a trace that Tempo doesn't know returns no data.

Any other query is a TraceQL search, such as `{ resource.service.name = "checkout" && status = error }`, over the dashboard's time range.
It returns one row per matching trace, newest first and at most the row limit.
Each row has `TraceId`, `SpanName`, and `ServiceName` of the root span, `StartTime` and `Duration`.
A search result names no spans, so its `SpanId` is the trace id and each trace shows as one bar.
Tempo refuses a search longer than its own maximum search duration, 168 hours by default.

The server adds `with (most_recent=true)` to a search unless the query has its own `with` hints.
On a long range it searches the newest hour first, then wider windows further back.
The search stops when the row limit is full or the query's time runs out, and in that case the traces found come back marked partial.
[Logs and traces](../use/logs-and-traces.md#results) describes what the page shows.

Queries take dashboard variables, escaped as in PromQL.
Put a variable that holds a trace id in quotes, such as `"${trace_id}"`, because a search refuses a bare trace id that starts with a digit.
Queries also take the following macros:

- `$__interval`, `$__interval_ms`, `$__range`, `$__range_s`, `$__range_ms`, `$__from`, and `$__to`
- `$__dashboard` and the `$__user` macros

### Variables and discovery

Tempo has no query variables.

The agent can do the following on Tempo:

- List tags, scoped as TraceQL writes them (`resource.service.name`, `span.http.method`, or an intrinsic such as `name` or `status`).
- List the values of one tag, optionally narrowed by a TraceQL query.
- Run `get_schema`, which lists the services seen in the last hour with their span names and the attributes TraceQL can filter on.

The services list reads the values of `resource.service.name` over a recent window.
The query editor's lint accepts a trace id and checks that a TraceQL query has a spanset and that its brackets and quotes balance.

## See also

- [Add datasources in the app](datasources-in-the-app.md) to add the datasource without a file or a restart.
- [Datasources file](../reference/datasources-file.md) for the fields every datasource takes.
- [Logs and traces](../use/logs-and-traces.md) to search and open the traces.
- [Jaeger](jaeger.md) and [OpenSearch](opensearch.md#read-spans-that-jaeger-stored) for other ways to read traces.
