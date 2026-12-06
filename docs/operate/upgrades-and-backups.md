---
title: Upgrades and backups
description: Back up Postgres, upgrade the server and return to an older version.
---

This page helps an operator back up Postgres, move the server to a newer version, and go back when they must.
SlashObserve is under active development, and releases before 1.0 can include breaking changes.
Before you upgrade, read the [changelog](https://github.com/slashobserve/slashobserve/blob/main/CHANGELOG.md) for each release between your version and the new one.
A release that has breaking changes lists them under "Breaking changes".

## Before you start

- A Postgres login that can run `pg_dump` and `pg_restore` against the server's database.
- The value of `SLASHOBSERVE_SECRET_KEY`, which a restore needs.
- A way to replace the server's image and restart it.

## Back up Postgres

Postgres is the only state.
It holds everything people make in the app: dashboards, observations, comments, folders, people, teams and invites, webhooks, the datasources added in the app and the activity log.

1. Take a dump before every upgrade, and on a schedule:

   ```sh
   pg_dump --format=custom --file slashobserve.dump --dbname "<the SLASHOBSERVE_DATABASE_URL value>"
   ```

   If your connection string carries pgx-only parameters such as `pool_max_conns`, remove them first, because `pg_dump` does not understand them.
2. Keep `SLASHOBSERVE_SECRET_KEY` with the dump.
   The credentials of datasources added in the app, the Grafana connection tokens and the webhook signing secrets are in the dump encrypted with it.
   They cannot be read after a restore without the same key.
3. Keep the rest of the configuration in your own secret and config management.
   That is the datasources file, the OIDC settings and the LLM key.
4. Protect the dump like the database itself, because it contains session and key hashes and your dashboards.

To restore, create an empty database and run `pg_restore --no-privileges --dbname "<database URL>" slashobserve.dump`.
`--no-privileges` leaves out the grants to the old database's app role, which the server makes again for the new database's role on its next start; if your login cannot create roles, create that role first as [Database role and row-level security](production.md#database-role-and-row-level-security) shows, since its name follows the database name.

For the [demo](demo.md), which runs Postgres in Compose:

```sh
docker exec slashobserve-astronomy-postgres-1 pg_dump -U slashobserve slashobserve > slashobserve.sql
```

## Upgrade

1. Take a backup.
2. Pull the new image tag (or build your own image) and replace the container.
   On Kubernetes, see [Upgrade and roll back](kubernetes.md#upgrade-and-roll-back).
3. Watch the log.
   The server applies pending migrations at startup, each logged as `applied migration` with its version.
4. Wait for `/readyz` to return 200, which it does once the migrations are done.

Migrations run under a Postgres lock, so starting several servers at once is safe: one migrates and the others wait.
With `SLASHOBSERVE_DATABASE_DIRECT_URL` set, migrations and their lock run on that connection.
An edition may add migration sets with their own version tables, which run after the server's and under the same lock.
[Run more than one server](scaling.md) covers a rolling upgrade.

A browser tab opened before the upgrade keeps working when the new server only adds fields to its responses and to the events of its live streams, because the app ignores fields it does not know.
Reload it to get the new version of the app.

### Databases from older releases

A database from 0.1.5 or an earlier release is not upgraded, because the migration history of the 0.1.x releases was replaced by one baseline migration and nothing converts a database that has the old history.
The server refuses to start on it with `migration_failed` and the message "this database is from a release before this one and cannot be upgraded; start this release on a new database", and applies nothing.
Start the server on a new, empty database instead.

A database made by 0.1.6 upgrades in place: migrations 00006 to 00045 run on the first start of a newer release, each logged as `applied migration`, and apart from the deletion below they add columns, tables and checks and back-fill a few values.
Stop every 0.1.6 server before the first 0.1.7 server starts, for example by scaling the Deployment to zero (`kubectl scale deployment -l app.kubernetes.io/instance=<release> --replicas=0`) before `helm upgrade`, since a rolling update starts the new pod while the old one still serves: these migrations change the keys the older servers write against, so a 0.1.6 server still running next to a migrated database fails some writes and cannot restart.
Migrations 00019 to 00021, 00023, 00026, 00031 to 00033, 00036 to 00039, 00042, 00043 and 00045 put saved prompts, starred dashboards, home dashboards, teams, team members, service accounts, service account keys, datasources, datasource access requests, outbound domains, draft query spend, MCP sources and their tools, Grafana connections, imports and import items, webhooks, webhook deliveries, folders, folder permissions, saved searches, dashboards, their versions, dashboard imports, annotations, the records of provisioned and applied dashboard files and of starter content, dashboard health checks, views, viewers, observations, their blocks, snapshots, RCAs, findings, pins, outputs and public links, runs, run builds, sessions and tokens, chats and their queued turns, proposals and their revisions, threads, their messages, mentions and read marks, the activity log, inbox cursors and item states, access requests, audit events, and MCP authorization requests, codes, grants and tokens in the one workspace every existing row belongs to, without rewriting the tables, and turn on row-level security for them; the start after them creates and grants the database's app role, as [Database role and row-level security](production.md#database-role-and-row-level-security) describes.
Migrations 00036, 00038 and 00042 build the new indexes of the biggest tables with `CREATE INDEX CONCURRENTLY` before the rest of each conversion runs, so no index build holds a lock that blocks reads and writes.
On a database with 5 million audit events (4.2 GB) and 2 million activity rows, on an Apple M4 with 16 GB running Postgres 18 in Docker and no other traffic, migration 00042 took 4.2 seconds and migration 00043 took 0.2 seconds, and neither rewrote a table.
The audit table only gains a column that defaults to the one workspace, so its size changes nothing; a busy server or slower disks make the index builds of 00042 take longer, in proportion to the activity table.

One of them, migration 00006, deletes the pending MCP connection requests, the ones an agent started in the last 10 minutes and nobody approved yet, so an agent that was connecting starts again.
Connections that were already approved are kept.

Migration 00022 adds the table that holds each workspace's settings, and the first start after it stores the [workspace settings](../reference/configuration.md#process-and-workspace-settings) you set in the environment for the one workspace.

Migration 00041 adds the table that holds each workspace's secret key, and the first start after it seals every stored credential again with the workspace's own key: datasource credentials, MCP source headers, Grafana connection tokens and webhook signing secrets.
Each table is sealed again in one transaction, and a second server starting at the same time waits for the first and finds nothing left to do.
A server from 0.1.6 cannot open a value sealed again, so it is one more reason to stop every 0.1.6 server first, and a restore of a dump taken after the first start needs the same `SLASHOBSERVE_SECRET_KEY` as before.
A value the install key cannot open is left as it is and counted in the log, so a wrong key never destroys a credential.

## Check which releases are supported

Before 1.0 only the latest release is supported: fixes go into the next release, never into an older one.
A release can change the dashboard format, the HTTP API and the settings, and its notes in the [changelog](https://github.com/slashobserve/slashobserve/blob/main/CHANGELOG.md) say what breaks.
There is no upgrade path from a release before 0.1.6, as [Databases from older releases](#databases-from-older-releases) explains.

## Go back to an older version

The server runs migrations forward only and never runs a migration's down section.
To go back, restore the backup you took before upgrading rather than running the older image against a migrated database.

## Reference

### Shutdown and leases

On `SIGTERM` the server answers 503 on `/readyz` (`status` and `phase` are `stopping`) for 5 seconds while it keeps serving, so a load balancer or Kubernetes Service stops sending new requests, then it stops accepting requests, gives running requests the rest of 15 seconds from the signal, and hands a running agent request back to the queue without using up an attempt.
After 10 seconds it ends the requests still open, such as live tails, event streams and `/mcp` streams.
Each one records its audit event before the server writes its last buffered audit events and exits.

A worker holds a 60-second lease on its request and renews it every 5 seconds while the run is in flight.
A crash instead leaves the lease to expire, so the next process picks the request up within a minute.
The built-in agent gives a run up when the lease ends without a renewal the server answered: it makes no further model call or report for that run and logs `lease lapsed without a successful report` at `WARN`.

## See also

- [Run on Kubernetes](kubernetes.md#upgrade-and-roll-back) upgrades and rolls back with Helm.
- [Run more than one server](scaling.md) covers a rolling upgrade.
- [Run in production](production.md#database-role-and-row-level-security) covers the database role a restore needs.
- [Audit trail](audit.md#back-up-and-restore-the-trail) says what the dump holds of the trail.
