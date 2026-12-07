---
title: Metrics
description: Scrape the Prometheus metrics that the server serves at /metrics, keep the route private, and see what each series counts.
---

This page helps an operator scrape the server's Prometheus metrics, keep the route private, and alert on what the series report.
The server serves them at `/metrics` in the text exposition format, for the API, the agent, the query proxy, the database pool, the scheduler, and the audit recorder.
The series carry route templates, codes, and model names, never dashboard IDs, user names, query text, or prompt text.

## Before you start

Make sure you have:

- A Prometheus that can reach the server's address on an internal network.
- Access to the server's environment, to turn the route off or to keep it private.

## Scrape the metrics

1. Point a Prometheus scrape job at the server's address with the path `/metrics`, as in this example:

   ```yaml
   scrape_configs:
     - job_name: slashobserve
       metrics_path: /metrics
       static_configs:
         - targets: ["slashobserve.internal:8080"]
   ```

2. Reload Prometheus, and check that the target is up.
3. Chart the series with the [internals dashboard](observe-slashobserve.md), or query them as [Run useful queries](#run-useful-queries) shows.

A series with labels appears after its first observation, so a server that has run no agent request serves no `slashobserve_agent_runs_total` yet.
On Kubernetes, the Helm chart adds `prometheus.io` scrape annotations to the pod and can create a Prometheus Operator ServiceMonitor.
See [Run on Kubernetes](kubernetes.md#metrics).

## Keep the route private

The route needs no sign-in, so keep it off the public internet.
Let Prometheus reach the server on an internal network, or block `/metrics` at the reverse proxy in front of the server.
The server logs scrapes at `debug` only, like health checks.

## Turn the route off

The `SLASHOBSERVE_METRICS` setting controls the route.
The route is on by default.
Set the setting to `false` to remove the route, so the path answers like any unknown page.

## Read audit counts

The `slashobserve_audit_*` series describe only the audit recorder's own health.
The server doesn't export counts of audit events by action, person, or outcome here, because `/metrics` is open to anyone and those counts are for Admins only.
For the same reason, the server leaves queries on the built-in audit datasource (`slashobserve-audit`) out of `slashobserve_proxy_query_duration_seconds` and the slot gauges, since they would show when Admins read the trail.
Read audit counts through that datasource instead.
See [Audit queries](../reference/audit-queries.md).

## Run useful queries

The following queries cover common questions about a server.

The share of API requests that failed with a server error over the last 5 minutes:

```promql
sum(rate(slashobserve_http_request_duration_seconds_count{status=~"5.."}[5m]))
  / sum(rate(slashobserve_http_request_duration_seconds_count[5m]))
```

The number of live servers:

```promql
max(slashobserve_fleet_servers)
```

How much of each datasource's slots the whole fleet uses:

```promql
sum by (datasource) (slashobserve_datasource_slots_in_use) / sum by (datasource) (slashobserve_datasource_slots_limit)
```

How much of each datasource's slots this server uses:

```promql
slashobserve_datasource_slots_in_use / slashobserve_datasource_slots_limit
```

The 95th percentile time an agent request waited for a worker:

```promql
histogram_quantile(0.95, sum by (le) (rate(slashobserve_agent_queue_wait_seconds_bucket[15m])))
```

The 95th percentile time of a query draft's model call, by model:

```promql
histogram_quantile(0.95, sum by (model, le) (rate(slashobserve_model_call_duration_seconds_bucket[15m])))
```

Agent runs that failed in the last day, by failure code:

```promql
sum by (outcome) (increase(slashobserve_agent_runs_total{outcome!="succeeded"}[1d]))
```

The share of panel data requests that the cache answered:

```promql
sum(rate(slashobserve_proxy_cache_total{result="hit"}[15m])) / sum(rate(slashobserve_proxy_cache_total[15m]))
```

## Reference

### Series

The following table lists every series:

| Series | Type | Labels | What it counts |
| --- | --- | --- | --- |
| `slashobserve_http_request_duration_seconds` | histogram | `route`, `method`, `status` | Time to answer an HTTP request. |
| `slashobserve_agent_runs_total` | counter | `kind`, `outcome` | Agent runs that ended. |
| `slashobserve_agent_queue_wait_seconds` | histogram | `source` | Time that an agent request waited before the agent claimed it. |
| `slashobserve_thread_replies_abandoned_total` | counter | none | Replies of finished agent runs that the server couldn't post in their comment thread within 24 hours, so the server stopped trying; the run reads `reply.state` `abandoned`. |
| `slashobserve_model_call_duration_seconds` | histogram | `provider`, `model`, `outcome` | Time of one model call of a query draft, including its retries, as the agent process reports it. |
| `slashobserve_model_tokens_total` | counter | `direction` | Tokens the model provider reported for query drafts. |
| `slashobserve_proxy_query_duration_seconds` | histogram | `datasource_type`, `outcome` | Time of one datasource call from the query proxy. |
| `slashobserve_proxy_cache_total` | counter | `result` | Panel data lookups in the query proxy's shared result cache. |
| `slashobserve_scheduler_jobs_total` | counter | `job`, `outcome` | Scheduled job runs that ended. |
| `slashobserve_scheduler_job_running` | gauge | `job` | Runs of a scheduled job in flight on this server. |
| `slashobserve_db_pool_connections` | gauge | `state` | Database pool connections that are `acquired`, `idle`, or `constructing`. |
| `slashobserve_db_pool_max_connections` | gauge | none | The most connections the database pool opens. |
| `slashobserve_db_pool_acquires_total` | counter | none | Connections taken from the database pool. |
| `slashobserve_db_pool_empty_acquires_total` | counter | none | Acquires that waited because the pool had no idle connection. |
| `slashobserve_db_pool_acquire_wait_seconds_total` | counter | none | Time spent waiting to acquire a pool connection. |
| `slashobserve_datasource_slots_in_use` | gauge | `datasource` | Queries running against a datasource on this server. |
| `slashobserve_datasource_slots_limit` | gauge | `datasource` | Queries this server allows against a datasource at once. |
| `slashobserve_fleet_servers` | gauge | none | Servers that sent a heartbeat to this database in the last 30 seconds, this one included. |
| `slashobserve_server_phase` | gauge | `phase` | 1 for the phase this server process is in and 0 for every other. |
| `slashobserve_audit_dropped_total` | counter | `reason` | Audit events not stored, or data keys dropped. |
| `slashobserve_audit_write_seconds` | histogram | none | Time of one attempt to write a batch of read and refusal events. |
| `slashobserve_audit_buffer_events` | gauge | none | Read and refusal events waiting in this server's buffer at the last flush. |
| `slashobserve_audit_partitions_ahead` | gauge | none | Daily audit partitions after today. |
| `slashobserve_audit_export_lag_seconds` | gauge | none | Seconds between the newest audit event and the last one the audit export sent. |
| `slashobserve_audit_export_rejected_total` | counter | none | Audit events that the receiver accepted the request for but refused in its answer. |
| `slashobserve_audit_export_dropped_total` | counter | `reason` | Audit events the audit export gave up on. |

The Go runtime series (`go_*`) and the process series (`process_*`) come from the Prometheus client library.

These series need more than a cell:

- `slashobserve_agent_queue_wait_seconds` doesn't count a retry after a restart or a lost lease.
- `slashobserve_proxy_query_duration_seconds` times panel data, variable values and save checks alike.
- `slashobserve_datasource_slots_limit` is this server's share of the datasource's `maxConcurrentQueries`.
- `slashobserve_audit_partitions_ahead` drops below 14 when the `audit_partitions` job stops.

### Labels

The series use these labels:

- `route` is the route template, such as `/api/v1/dashboards/:id`, never the path a caller sent, so dashboard ids stay out of the labels.
  A request that matched no route, a page of the web app included, is `unmatched`.
- `method` is the HTTP method, or `other` for a method that the server doesn't serve.
- `status` is the HTTP status code that the server answered.
- `kind` is `create` for a new dashboard, `revise` for a change to an existing one, `suggest` for a single suggested panel, and `investigate` for an investigation.
- `source` on `slashobserve_agent_queue_wait_seconds` is the request's source: `comment`, `prompt`, `observe`, `suggest`, or `investigate`.
- `outcome` on `slashobserve_agent_runs_total` is `succeeded` or the failure code the request shows, such as `rate_limited`, `run_timeout`, or `canceled`.
- `outcome` on `slashobserve_model_call_duration_seconds` is `ok`, `rate_limited`, `call_timeout`, `provider_auth`, `provider_error`, or `error` for any other failure.
- These two series don't include the model calls of agent runs; each run's model use and cost are on the run (`usage`).
- `direction` is `input`, `output`, `cache_read`, or `cache_write`.
- `datasource_type` is the datasource type, such as `prometheus` or `clickhouse`.
- `outcome` on `slashobserve_proxy_query_duration_seconds` is `ok` or the query error code a panel shows, such as `query_invalid`, `query_timeout`, `limit_exceeded`, or `datasource_unavailable`.
- `result` is `hit` or `miss`.
- `job` on the scheduler series is the scheduled job's name.
  The scrape adds its own `job` label, so Prometheus stores the scheduler series' value as `exported_job`, unless the scrape job sets `honor_labels: true`.
  The internals dashboard groups by `exported_job`.

### Audit series

`slashobserve_audit_dropped_total` counts events and data keys by `reason`, which has these values:

- `buffer_full`: the buffer was full.
- `write_failed`: a batch write failed for a reason that a retry can't fix, or was still failing when the server stopped.
- `record_failed`: the direct write of a change's request event failed.
- `undeclared_key`: data keys that an event didn't declare.

`slashobserve_audit_write_seconds` includes an attempt that timed out.

`slashobserve_audit_export_lag_seconds` is `0` when the [audit export](audit-export.md) has caught up.
It stays above `0` while the export is stuck, a long transaction hides new events from it, or no server runs the job.
Every server that has the export set reads the value from the database every 15 seconds, so a scrape of any of those servers shows it.
A server without the export set exposes the series at `0` and never updates it.

`slashobserve_audit_export_rejected_total` counts events that the receiver of the [audit export](audit-export.md) accepted the request for but refused in its partial success answer.
The server doesn't send them again.

`slashobserve_audit_export_dropped_total` counts by `reason`, which has these values:

- `refused`: events that the receiver refused on their own with `400`, `413`, or `422`.
- `retention`: gaps where events were deleted before they were exported.

### How the audit recorder retries a write

The recorder keeps a batch that times out, loses its connection, waits for a lock, or meets a database that is read-only during a failover, and writes it again every second.
It retries for as long as the database stays unavailable, so a slow database moment loses nothing while the buffer has room.
The recorder never writes twice, or counts as dropped, a batch that an earlier attempt already stored.
The recorder splits in half, and writes as two, a batch that the server cancels for taking too long or that times out three times in a row.

While a batch is kept, new events queue up behind it.
Once the buffer is full, the recorder drops them as `buffer_full`, and one `audit.gap` event records how many once writing resumes.
During that time, each new event can wait up to 100 milliseconds for room.
A change's own event is written straight to the database rather than in a batch.
When that write fails in one of the ways above, the recorder hands it to the same retry, up to the size of the buffer, and a refused row costs only itself.
Events that are still unwritten when the server stops count as `write_failed`.

## See also

- [Observe SlashObserve](observe-slashobserve.md) charts these series on the internals dashboard.
- [Audit trail](audit.md) says what to watch for the audit series.
- [Run on Kubernetes](kubernetes.md#metrics) adds scrape annotations and a ServiceMonitor.
- [Configuration](../reference/configuration.md#server-and-logging) lists `SLASHOBSERVE_METRICS`.
