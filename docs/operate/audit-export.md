---
title: Audit export
description: Send every audit event to an OpenTelemetry collector or any OTLP/HTTP logs receiver, in order and at least once, with the settings, the record layout, and the metric to watch.
---

This page helps an operator copy the audit trail, as it grows, to a log pipeline that the operator already runs.
When you set `SLASHOBSERVE_AUDIT_OTLP_ENDPOINT`, the server posts each audit event as an OTLP log record, so a collector, a SIEM, or a log store can keep a copy of the trail.
While the setting is unset, the server sends nothing.

## Before you start

Make sure you have:

- An OTLP/HTTP logs receiver that the server can reach, such as an OpenTelemetry collector.
- A file of request headers, if the receiver needs a token.
- Access to the server's environment, to set the variables and restart the server.
- A retention period longer than the longest receiver outage that you accept; see [Know what is guaranteed](#know-what-is-guaranteed).

## Send the audit trail to a collector

1. Point the server at an OTLP/HTTP receiver:

   ```sh
   SLASHOBSERVE_AUDIT_OTLP_ENDPOINT=http://collector:4318
   ```

   The server posts to this URL followed by `/v1/logs`.

2. Optional: If the receiver needs a token, write the headers to a file, one `Name: value` per line:

   ```text
   Authorization: Bearer TOKEN
   ```

   Replace `TOKEN` with the receiver's token.
   Then point the server at the file:

   ```sh
   SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE=/run/secrets/audit-otlp-headers
   ```

   Keep the file out of the image and mount it as a secret.

3. Restart the server.
   If a value is bad, the server stops at start and names the setting.
4. Watch `slashobserve_audit_export_lag_seconds` fall to near 0, as [Watch the export](#watch-the-export) describes.

The first export starts at the oldest event that the audit table still holds, so a new setting sends the existing history before the new events.
The server never logs the endpoint, the header values, or the text of a receiver's answers.

## Watch the export

`slashobserve_audit_export_lag_seconds` is the time between the newest audit event in the database and the last event that the export sent.
Alert when the value stays high for several minutes.
Before the server exports the first event, the value is the span of the events that the audit table holds.

The value stays above 0 in these cases:

- The receiver refuses events.
- No server runs the `audit_export` job.
- A long-running transaction in the database hides newer events from the export until the transaction ends.

Every server that has the export set reads the lag from the database every 15 seconds, whether or not it holds the job.
One scrape of any such server shows the real lag, and the value never reads `0` just because the job isn't running.
A server without the export set exposes the series at `0` and never updates it, so read the series from a server that has the export.

See [Metrics](metrics.md) for the other audit series.

## Know what is guaranteed

While the receiver accepts events within the audit retention period (`SLASHOBSERVE_AUDIT_RETENTION`), the export delivers every event at least once and in order.

The export doesn't change retention.
The daily `audit_partitions` job still deletes a partition once the partition is older than the retention period, whether or not the export sent its events.
When the receiver was down, or refused every request, for longer than the retention period, the server deleted events before it could send them.

To keep the copy complete:

- Keep the retention period longer than the longest receiver outage that you accept.
- Alert on `slashobserve_audit_export_dropped_total{reason="retention"}`, `slashobserve_audit_export_dropped_total{reason="refused"}`, and `slashobserve_audit_export_rejected_total`.

### How the server finds a retention gap

The server notices a gap when the event at the stored position is older than the oldest event that the table still holds, and the next event doesn't directly follow it.
The server logs a warning with the size of the gap and adds one to `slashobserve_audit_export_dropped_total{reason="retention"}` for each gap.
Then the server continues with the oldest event that is left.

The server finds a gap at the start of a run and after a failed attempt, so the gap can take a few minutes to show.
A caught-up export on a quiet system reports nothing when retention deletes its last event, because the next event follows it directly.
A sequence number that a rolled-back change skipped can, rarely, make a harmless report.
The server counts events that it gave up on in other ways as `refused` and in `slashobserve_audit_export_rejected_total`.

## Handle a receiver that refuses events

The server retries a failed post with the same events and a growing wait from 1 second to 1 minute.
The server honors a `Retry-After` header of the receiver up to that limit.
This holds for a network error, a timeout, and every status except `400`, `413`, and `422`.

A `401`, `403`, or `404` means that the endpoint or the headers are wrong.
The export keeps trying and skips nothing until you fix the setting.

### When the receiver answers 400, 413, or 422

The receiver has refused the request itself.
The server halves the batch and tries again, down to one event.
If the receiver still refuses an event alone, the server skips the event.
The position moves past the event, `slashobserve_audit_export_dropped_total{reason="refused"}` counts it, and the log names its sequence number and the status.

Skipping is for one bad event among good ones.
After 3 events in a row are skipped with none accepted in between, the server stops skipping.
The server treats the refusal as a configuration problem, keeps the position where it is, retries with the growing wait like a `401` or `404`, and logs once that the receiver refuses every event.
That is what a wrong service behind the endpoint looks like.
An accepted event resets the count, and so does a restart.

### When the receiver answers 200 with a partial success

A receiver can answer `200` and still refuse some records in its `partialSuccess` answer, for example records that are too large or too old.
The server treats those refusals as final.
The server moves the position past the records, adds their count to `slashobserve_audit_export_rejected_total`, and logs the count and the status.

## Understand how delivery works

One server holds the export at a time, through the `audit_export` job described in [Scheduler](../concepts/scheduler.md).
The server reads events in the order that it committed them, from a position stored in the database, and posts up to 500 at a time as OTLP JSON.
The position moves only after the receiver answers with a `2xx` status, so a failed post sends the same events again.
A restart, or another server taking over the job, continues from the stored position.

Delivery is at least once.
The position write that follows a `2xx` answer isn't cut short when the job's lease ends.
A database timeout can still fail the write, and so can a crash, a lost database connection, or any other failed write between the answer and the write.
Then the server sends the same batch of up to 500 events again, and again each time the write fails, until a position write succeeds.
So an event can reach a receiver more than twice.

Receivers should deduplicate on the event ID.
`slashobserve.audit.id` identifies an event, so a receiver or a query can drop the repeats.

The request goes out through the same dialer as the datasources, so the endpoint is an operator choice and the [outbound domain list](outbound-access.md) doesn't hold it.
The dialer behaves as follows:

- It doesn't follow redirects.
- It refuses a direct connection to a link-local or cloud metadata address.
- It honors `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY` like the datasources do, so you can reach a collector behind a proxy.
  When the server uses a proxy, it connects only to the proxy, and the proxy decides which addresses it reaches.

## The record

Each event is one log record in the `slashobserve.audit` scope, under the resource `service.name = slashobserve`.
The following table lists the OTLP fields of a record:

| OTLP field | Holds |
| --- | --- |
| `timeUnixNano` | When the event happened. |
| `eventName` and `event.name` | The action, such as `dashboard.update`. |
| `body` | The line that the Audit page and `observe audit` show for the event. |
| `severityNumber` | 9 (`INFO`) for `success`, 13 (`WARN`) for `denied` and `unknown`, 17 (`ERROR`) for `failed`. |
| `traceId` | The event's trace ID, when it has a valid one. |

The attributes use the standard names where one exists: `user.id`, `client.address`, `user_agent.original`, `http.route`, `http.request.method`, and `http.response.status_code`.
Every other field is under `slashobserve.audit.`, for example `slashobserve.audit.outcome`, `slashobserve.audit.category`, `slashobserve.audit.actor_name`, `slashobserve.audit.target_kind`, and `slashobserve.audit.run_id`.
The record leaves out a field that an event doesn't have.
The export covers every workspace of the server, so each record also carries `slashobserve.audit.workspace_id`, the ID of the workspace that the event belongs to.
The attribute exists in the export only and isn't a field of the audit queries.
[Audit queries](../reference/audit-queries.md#fields) lists the full set of fields.

### Query text in the export

The data of a `query.run` event and of an `audit.search` event carries the query text, and the export sends the text to the collector as the server recorded it.
Before the server cuts the text at 4 KiB and stores it, the server replaces these secrets in the text with `***`:

- The user and password of a URL, as in `scheme://user:pass@host`.
- The credential arguments of the ClickHouse functions and engines `s3`, `s3Cluster`, `gcs`, `azureBlobStorage`, `hdfs`, `url`, `mysql`, `postgresql`, `mongodb`, `redis`, `remote`, `remoteSecure`, `jdbc`, and `odbc`.
  The same goes for the arguments of `deltaLake`, `iceberg`, `hudi`, `s3Queue`, `azureBlobStorageCluster`, `MaterializedPostgreSQL`, and `MaterializedMySQL`.
  These arguments are access keys, secrets, passwords, connection strings, and the values of `headers(...)`.
- The value after `password`, `passwd`, `pwd`, `secret`, `token`, `api_key`, `access_key`, or `secret_key`.
  This also covers a name with a prefix such as `access_token`, `client_secret`, or `X-Api-Key`.
  The forms are `key=value`, `key: value`, `key!=value`, or `key=~value` in any case, with quoted, unquoted, unterminated, or escaped values.
- The credential after `authorization` with any scheme (the scheme word stays), and a `Bearer` token.
- AWS access key IDs, JSON web tokens, and PEM private key blocks, wherever they appear.

The server stores everything else as typed, and it travels through the export.
A secret in a form that this list doesn't name, such as a password in a free-text log search, is in the trail and in the collector, with the retention and readers of each.
Give the collector no wider an audience than the Admins who can read the trail.

## Reference

### Settings

The export has two settings:

| Variable | Default | Notes |
| --- | --- | --- |
| `SLASHOBSERVE_AUDIT_OTLP_ENDPOINT` | unset | An absolute `http` or `https` URL of an OTLP/HTTP receiver. |
| `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE` | unset | A file of request headers for a receiver that needs a token. The setting needs the endpoint. |

The settings follow these rules:

- The endpoint URL can have a path.
  It can't have a query, a fragment, or user info.
- The server reads a header value from the headers file only.
- Each line of the headers file is a header name, a colon, and a value.
  A name appears once, and a value isn't empty and holds no control character.
  The file needs at least one header.
- If you set the headers file without the endpoint, the server stops at start.

### Delivery numbers

The export uses these fixed numbers:

| Value | Number |
| --- | --- |
| Events per post | Up to 500 |
| Wait between posts when caught up | 5 seconds |
| Wait after a failed post | 1 second, growing to 1 minute |
| Time limit of one post | 30 seconds |
| Events skipped in a row before the export stops skipping | 3 |
| How often a server reads the lag | 15 seconds |

## See also

- [Audit trail](audit.md) covers what is recorded, retention and write pressure.
- [Metrics](metrics.md) lists the audit export series.
- [Audit queries](../reference/audit-queries.md) searches the same events in the app, the CLI, and MCP.
- [Configuration](../reference/configuration.md#audit) lists the audit settings with the rest of the server's.
