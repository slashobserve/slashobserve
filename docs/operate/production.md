---
title: Run in production
description: Put TLS in front of the server, set the public URL and trusted proxies, keep live streams open, check the health endpoints, grant the database role and run behind a connection pooler.
---

This page helps an operator put SlashObserve behind a reverse proxy or load balancer for real users.
It applies to every install; [Run on Kubernetes](kubernetes.md) covers the Helm chart, and [Observe SlashObserve](observe-slashobserve.md) covers the dashboard that watches the server.

## Before you start

Make sure you have:

- A reverse proxy or load balancer that terminates TLS, because the server speaks plain HTTP.
- The address that people will use, for example `https://observe.example.com`.
- An OIDC identity provider where you can register a redirect URI, for browser sign-in.
- Access to the server's environment, and for the database role steps, a Postgres login that can grant a role.

## Put TLS in front

The server speaks plain HTTP and has no TLS settings.
Terminate TLS in a reverse proxy or load balancer, and then tell the server the address that people use.
To do so, follow these steps:

1. Set `SLASHOBSERVE_PUBLIC_URL` to that address, scheme and host included, for example `https://observe.example.com`.
2. Register `https://observe.example.com/api/v1/auth/callback` with your identity provider.
3. Start the server and sign in through the proxy.
   The session cookie is now marked `Secure` and uses the `__Host-` prefix.

Use an `http` address only for local development.
With `http`, the server doesn't mark cookies `Secure`.

The public URL controls three things:

- It is the base of the OIDC redirect URI.
- It is the one origin that the MCP endpoint accepts in an `Origin` header.
- It is the trusted origin for the cross-origin check on cookie-authenticated writes.

## Keep live streams open

The server sends five Server-Sent Events streams.
Don't buffer them or time them out in the proxy:

- `GET /api/v1/dashboards/{id}/events`
- `GET /api/v1/chats/{id}/events`
- `GET /api/v1/activity/stream`
- `GET /api/v1/audit/stream`
- `GET /api/v1/datasources/{uid}/tail`

Every stream ends after 30 minutes, and browsers reconnect on their own.
Past a stream limit, the server answers `429` (per person) or `503` (per server process) with the code `too_many_streams`.
On the dashboard, chat, activity, and audit streams, the body's `reason` is `per_caller` or `server_capacity`.
The audit stream answers `429` for both limits, so read the `reason` there.
Before the server ends a dashboard, chat, activity, or audit stream itself, it sends a last `closed` event whose `reason` says why, for example `lifetime` or `stopping`.
A dashboard stream ends with `slow_subscriber` when the client read too slowly to keep up with the dashboard's events, which a proxy that buffers the response can cause.
A stream that ends without `closed` was cut by the client, the network, or a proxy.

Also set your proxy to do the following:

- Allow request bodies of at least 8 MiB, the size limit of a Grafana import and of an MCP request.
- Keep `/metrics` off the public internet, because the route needs no sign-in (see [Metrics](metrics.md)).
- Send `X-Forwarded-For` or another forwarding header when the proxy runs on the same host as the server, so the server can tell the proxy's traffic from the built-in agent's; see [The agent process](../concepts/agent.md#the-agent-process).

## Record the real client address

Set `SLASHOBSERVE_TRUSTED_PROXIES` to the addresses or CIDR ranges that your proxy connects from.
The audit trail then records the person's address and not the proxy's, and the limits per client address on sign-in and on connecting agents count each person's address.
Unset behind a proxy, every request shares the proxy's address and those limits apply to everyone together.
The following example trusts one range and one address:

```sh
SLASHOBSERVE_TRUSTED_PROXIES=10.0.4.0/28,10.0.9.12
```

Unset, which is the default, the client address is the address that the connection came from, and the server ignores `X-Forwarded-For`.
Set, the server reads `X-Forwarded-For` only on a connection from a listed address.
The server takes the rightmost address in the header that isn't itself listed, so a client can't choose its own address by sending the header.

Follow these rules:

- List every proxy that appends to the header, such as a CDN and the load balancer behind it.
  The server takes an address that you leave out for the client.
- List the narrowest range that your proxy or Ingress controller connects from, never the whole pod network.
  A client inside a listed range can send any address it likes.
- Don't list a range with no network bits, such as `0.0.0.0/0` or `::/0`.
  The server refuses the range at startup.
- If a load balancer writes `ip:port` into `X-Forwarded-For`, as some cloud ones do, expect the server to record the proxy's own address.
  The server doesn't accept an entry with a port.

The check that keeps the built-in agent's token off forwarded requests still uses the connection's own address.
The check refuses the token on any request that carries a forwarding header.

## Serve the app over HTTP/2

Serve the proxy over HTTP/2.
The server itself speaks HTTP/1.1, which lets a browser fetch about six files at once.
The first visit loads the app's script files, about 35 on the entry page and 270 KB gzipped, and over HTTP/2 the files load in one wave.

Two proxy settings matter:

- A proxy that recompresses responses must pass `Content-Encoding: br` through and key its cache on `Accept-Encoding`, which the server lists in `Vary`.
- A proxy can cache files under `/assets/` for a year, because the files carry a content hash in their name and `Cache-Control: immutable`.

Compression works as follows:

- Files under `/assets/` ship brotli-compressed at build time, and the server sends that copy to a browser that accepts `br`.
- The largest file, the shared vendor chunk, is about 19 percent smaller than its gzip copy (200 KB against 246 KB).
- The server compresses every other response with gzip.

## Check that the server is healthy

Point your load balancer or orchestrator at the endpoints in the following table.

| Endpoint | Meaning |
| --- | --- |
| `GET /healthz` | Liveness. The endpoint checks nothing else, so use it to decide whether to restart. |
| `GET /readyz` | Readiness. The endpoint returns 200 when Postgres answers and no migration is pending, and 503 otherwise. From the shutdown signal on, it returns 503 with `status` `stopping`. |

The `/readyz` body names each check and the phase that the server process is in:

```json
{"status":"ok","checks":{"database":"ok","migrations":"ok"},"phase":"ready","details":{"row_security":"enforced"}}
```

A failing check shows `error` in the body and logs `readiness_check_failed`.
`details` never fails readiness; `row_security` is described in [Database role and row-level security](#database-role-and-row-level-security).
`phase` is `ready` while the server serves and `stopping` from the shutdown signal on.
The same word is the `phase` attribute of the log line that each phase starts with (`starting slashobserve-server`, `migrating database`, `provisioning`, `listening`, `shutting down`, `server stopped`) and the `phase` label of the `slashobserve_server_phase` series, so one word finds a phase in a probe, the log, and an alert.
The six phases and their order are in [States](../reference/states.md#server-process).
Datasources never affect `/readyz`.
An unreachable Prometheus shows up as a datasource health problem, not as a server that's down.

The image's Docker health check runs `slashobserve-server healthcheck`.
The command requests `/readyz` on the listen address and exits 1 unless the endpoint answers 200.

## Database role and row-level security

The server keeps every workspace's rows apart with Postgres row-level security.
Each pooled statement runs as the database's app role, in the workspace that the statement belongs to.
The app role isn't a superuser, has no `BYPASSRLS`, and owns no table.
The next statement on the connection is back to your login with no workspace set.
Migrations, backups, the audit partitions, and the direct connection keep using your login, which owns the tables and sees every workspace.

Roles belong to the whole Postgres cluster, so each database gets its own app role, and two SlashObserve databases on one cluster never share one.
The role is `slashobserve_app_DATABASE_NAME` when the database name has only lowercase letters, digits, and `_` and is at most 46 bytes long.
Otherwise, the role is `slashobserve_app_` followed by the first 16 hex digits of the name's MD5.
Run this query in the database to get the role name:

```sql
SELECT CASE WHEN current_database() ~ '^[a-z0-9_]{1,46}$'
  THEN 'slashobserve_app_' || current_database()
  ELSE 'slashobserve_app_' || left(md5(current_database()), 16) END;
```

On every start, after the migrations and under their lock, the server does these things:

- Creates the app role if the role is missing.
- Grants the role to the login of `SLASHOBSERVE_DATABASE_URL`.
- Grants the role what it needs on every table, view, and sequence that lacks the privileges and that your login owns or can grant.
  If the login can't grant a relation, the server leaves the relation out without stopping the rest.

These steps need a login that can create roles, such as a superuser.
On managed Postgres, where the login usually can't, run the following statements once as an admin.
The example is for a database named `slashobserve`:

```sql
CREATE ROLE slashobserve_app_slashobserve NOLOGIN;
GRANT slashobserve_app_slashobserve TO LOGIN;
```

Replace the following:

- `slashobserve_app_slashobserve`: the role that the previous query gives for your database.
- `LOGIN`: the name of the login in `SLASHOBSERVE_DATABASE_URL`.

The server then grants the table privileges itself, because your login owns the tables.

At start, the server measures whether row-level security applies to a pooled statement and logs `row security` with `enforced` set to `true` or `false`.
The server also shows `row_security` as `enforced` or `not_enforced` in the `/readyz` `details`, or `unknown` when the measurement itself fails.
If the server can't create or grant the role, it logs one warning, `app_role_unavailable`, with the `role` that it needs and the `step` that failed, and runs as before with `row_security` `not_enforced`.
With one workspace, nothing else changes.

Row-level security here guards against a query of ours that forgets its workspace, not against injected SQL, because any statement can reset its role or its workspace setting.

## Behind a connection pooler

A transaction-mode pooler such as PgBouncer breaks the two things that need one Postgres session for a long time.
They are `LISTEN`, which carries live dashboard updates and wakes the agent workers, and the lock that makes concurrent migrations safe.
To keep them working, follow these steps:

1. Point `SLASHOBSERVE_DATABASE_URL` at the pooler.
2. Point `SLASHOBSERVE_DATABASE_DIRECT_URL` straight at Postgres, at the same database.
3. On PgBouncer 1.21 or newer, set `max_prepared_statements` above `0` so the server's prepared statements work in transaction mode.
   On an older PgBouncer, add `default_query_exec_mode=exec` to `SLASHOBSERVE_DATABASE_URL`.

Live updates and migrations with their lock use the direct URL, and every other query uses the pooled one.
Without the direct URL behind a transaction pooler, live updates and the migration lock don't work.
Each server keeps 3 connections open on the direct URL for `LISTEN`, and one more while it migrates, so count 4 per server in Postgres' `max_connections`.
For several servers, see [Run more than one server](scaling.md).

## Reference

### Direct URL errors

If the direct URL fails, the server stops at startup and logs one of the codes in the following table.

| Code | Cause |
| --- | --- |
| `database_direct_url_mismatch` | The direct URL reaches another database than the pooled one. |
| `invalid_database_direct_url` | The direct URL isn't a valid PostgreSQL connection string. |
| `database_unavailable` | The direct URL doesn't connect, and the log has `connection` set to `direct`. |

### Stream limits

The following table lists the limits and ping interval of each stream.

| Stream | Per person | Per server process | Ping |
| --- | --- | --- | --- |
| Dashboard events | 20 | 1000 | 15 seconds |
| Activity stream | 5 | 500 | 15 seconds |
| Audit stream | 5 | 20 | 5 seconds |
| Log tail | 5 | 200 | 15 seconds |

The dashboard events stream also tells the page within 5 seconds when the person's own role changes.
The stream ends at the first ping after its session or key stops being valid, or after the person can no longer see the dashboard.

### The image

The image carries `slashobserve-harness` at `/usr/local/bin/slashobserve-harness` beside `slashobserve-server`.
The server starts `slashobserve-harness` whenever a model provider is configured.
The base is `distroless/base-nossl`, which has glibc for the `slashobserve-harness` binary and still runs as the non-root user `nonroot`.

## See also

- [Run on Kubernetes](kubernetes.md) installs the chart with the same settings.
- [Run more than one server](scaling.md) covers several servers behind one pooler.
- [Upgrades and backups](upgrades-and-backups.md) covers backups and shutdown.
- [Configuration](../reference/configuration.md#server-and-logging) lists `SLASHOBSERVE_PUBLIC_URL`, `SLASHOBSERVE_TRUSTED_PROXIES`, and the database URLs.
