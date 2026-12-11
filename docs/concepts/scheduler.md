---
title: Scheduled jobs
description: How the server runs background jobs on a schedule, once across all servers, with a lease that a crashed server gives up on its own, and the list of every job with its interval.
---

The server runs recurring background work, such as deleting old activity events, as scheduled jobs.
Each job has a name and an interval, and it runs once per interval across all the servers that share a database, never once per server.

For example, `activity_prune` runs every hour.
If you run three servers against one Postgres, one server runs it at 10:00, one server runs it at 11:00, and the others skip each run.
You don't configure the schedule, and you don't start a second scheduler.
This page explains how a job runs and what happens when a server stops, and it lists every job with its interval.

You can see jobs in three places:

- An Admin lists them with `GET /api/v1/jobs`, which gives each job's `state`: `running`, `interrupted`, `due`, or `waiting`.
- The `jobs` table of the database has one row per job, and [two metrics](#metrics) report runs.
- A failed run also leaves a `job.run` event in the audit trail.

## How a job runs

Every server registers the same jobs when it starts.
Each server then looks for due jobs at start and every 15 seconds after.
The steps for each job are:

1. The server writes or updates one row per job in the `jobs` table.
   A job seen for the first time is due at once.
   When a newer server changes a job's interval, the row takes the new interval and keeps its next run time.
2. A server claims a due job with a lease.
   The claim is one database statement, so two servers looking at the same moment never both get the job.
3. The server runs the job in its own goroutine.
   A long job, such as the dashboard health check, never holds up a short job that is due at the same time.
4. When the job ends, the server records the outcome and releases the lease.
   The next run is due one interval after this run started.

A job that runs every 5 minutes and starts at 10:00 is due again at 10:05, whether it succeeded or failed.
The server retries a failing job on its normal schedule.

## What happens when a server stops

The lease lasts the job's interval, at most 10 minutes.
When the lease ends, the server cancels the job's context, so a job must stop when its context is done.
What happens next depends on how the server stopped:

- A server that crashes mid-run leaves its lease behind.
  The first server that finds the job due after the lease ends takes it over, and records the crashed run's outcome as `interrupted` with no error.
- A server that shuts down mid-run gives the lease back at once and records no outcome.
  Another server runs the job without waiting for the lease to end.
- A job that ignores its context is not killed.
  Once its lease has ended, another server might start the job again, and the server doesn't record the late result of the first run.

## Run the health check now

An Admin can start the `dashboard_health` job from the dashboards list with **Check now**; see [Check now](../use/dashboard-health.md#run-a-check-now).
The run takes the job's lease like a scheduled run, and the server records it with a `trigger` of `manual`.
You can't start any other job by hand.
When the job already holds a lease, the request records a `job.run` event with the outcome `denied` and the reason `already_running`.

## Reference

### Columns of a job row

Each row in the `jobs` table has these columns:

| Column | Holds |
| --- | --- |
| `name` | The job name, the primary key. |
| `every_seconds` | The interval. |
| `next_run_at` | When the job is next due. |
| `leased_by`, `lease_until` | The server that holds the job and when its lease ends. |
| `last_started_at`, `last_finished_at` | When the last run began and ended. |
| `last_outcome` | `succeeded` or `failed`, or `interrupted` after a server took over the lease of a run that crashed. |
| `last_error` | A short description of a failure. |

### States of a job

`GET /api/v1/jobs` computes a job's `state` from its row on every read, and nothing stores it.
The [states reference](../reference/states.md#scheduled-job) lists the same four states.

| State | When |
| --- | --- |
| `running` | A server holds its lease and is running it. |
| `interrupted` | Its last run did not finish, because the server crashed or shut down. The next server that finds it due runs it again. |
| `due` | Its next run time has passed and no server has claimed it yet. |
| `waiting` | Its last run finished, or it never ran, and the next run time is ahead. |

The `last_error` column follows these rules:

- It holds `key=value` pairs: `error_type`, and when they apply `sqlstate`, `errno`, and `panic_type`.
- It never holds the error's own text, which can echo queries or credentials.
- A job that panics records `error_type=scheduler.panicError` and `panic_type=<Go type of the panic value>`.

### The audit event of a run

The transaction that writes the outcome also records one `job.run` audit event in two cases:

- A person started the run, whatever its outcome.
- The run failed, whoever started it.

A scheduled run that succeeds records no event, and neither does a job that a shutdown stopped.
The event has these fields:

| Field | Value |
| --- | --- |
| Target | Kind `job`, with the job name as the id. |
| Actor | The person who started a manual run, or the system for a scheduled failure. |
| `trigger` | `schedule` or `manual`. |
| `duration_ms` | How long the run took. |
| Outcome | `success`, or `failed` with the reason `job_failed`, or `panic` when the job panicked. |

### Jobs

The server registers these jobs:

| Job | Interval | What it does |
| --- | --- | --- |
| `scheduler_heartbeat` | 5 minutes | Does nothing. |
| `dashboard_health` | 1 hour | Runs the [dashboard health check](../use/dashboard-health.md#the-health-check). |
| `activity_prune` | 1 hour | Deletes old [activity](../use/activity.md#retention) events. |
| `webhook_deliveries_prune` | 1 hour | Deletes [webhook](../use/webhooks.md#attempts) attempts older than 7 days. |
| `oauth_prune` | 1 hour | Deletes expired OAuth data. |
| `oauth_clients_prune` | 1 hour | Deletes OAuth clients that no workspace uses. |
| `login_states_prune` | 1 hour | Deletes expired sign-in handshakes. |
| `run_tokens_prune` | 1 hour | Deletes expired run tokens. |
| `agent_workers_prune` | 1 hour | Deletes stale agent worker records. |
| `agent_requests_sweep` | 1 minute | Settles stuck agent requests. |
| `a2a_push` | 1 minute | Posts the A2A tasks that ended to their [push notification](../use/a2a.md#get-a-push-notification-when-a-task-ends) addresses. |
| `query_terms_backfill` | 1 minute | Indexes the metrics, services and tables of up to 200 dashboards and 200 observations that have no index yet, so [agents find them](agent.md) before building something new. |
| `audit_partitions` | 24 hours | Keeps the audit table's partitions. |
| `run_event_partitions` | 24 hours | Creates the next months of the run events table's partitions. |
| `audit_export` | 10 minutes | Posts audit events to a receiver, when configured. |
| `workspace_purge` | 1 minute | Deletes the data of [deleted workspaces](../operate/workspaces.md#suspend-delete-and-purge-a-workspace). |

The `scheduler_heartbeat` job works as follows:

- Every server registers it.
- It keeps a row in the `jobs` table and a series in the metrics from the first start, so you can tell that the scheduler runs before any other job exists.

The `oauth_prune` job works as follows:

- It deletes expired OAuth codes and tokens.
- It deletes grants that expired or were revoked more than 30 days ago.

The `login_states_prune` job works as follows:

- It deletes every expired browser sign-in, MCP connection request and CLI sign-in, in one statement for the whole install.
- A new sign-in counts only the live ones against its limit, so an expired one never blocks it.

The `oauth_clients_prune` job works as follows:

- It deletes clients that registered over 24 hours ago and never signed in, which [MCP](../use/mcp.md) clients leave behind.
- It counts a client as used when any workspace holds a grant, code or request for it.

The `run_tokens_prune` job works as follows:

- It deletes expired run tokens.

The `agent_workers_prune` job works as follows:

- It deletes the records of agent workers whose service account is gone or whose grant is gone, revoked or expired, in any workspace.

The `agent_requests_sweep` job works as follows:

- It fails agent requests that ran out of attempts, which is 2.
- It ends requests whose run was canceled.
- It expires requests that no agent claimed within 10 minutes.
- It retries thread replies that did not post in the last 24 hours.
- It deletes expired build records.
- A claim of an agent request also runs the sweep first, at most once every 5 seconds on each server.

The `query_terms_backfill` job works as follows:

- A save indexes its own dashboard or observation, so this job only covers content saved before the index existed and content an upgrade of the extractor left behind.
- It runs once for each workspace.

The `audit_partitions` job works as follows:

- It keeps the audit table's daily partitions 14 days ahead and drops those older than `SLASHOBSERVE_AUDIT_RETENTION`; see [Configuration](../reference/configuration.md#audit).
- Every server also runs it once at start.

The `run_event_partitions` job works as follows:

- It keeps the run events table's monthly partitions for the current month and the next three.
- It never deletes events or drops a partition.
- Every server also runs it once at start.

The `audit_export` job works as follows:

- It exists only when `SLASHOBSERVE_AUDIT_OTLP_ENDPOINT` is set.
- It keeps one server posting audit events to the receiver for the whole lease, and the next run starts as that one ends; see [Audit export](../operate/audit-export.md).

The `workspace_purge` job works as follows:

- It exists only when `SLASHOBSERVE_WORKSPACES` is `multi`.
- It takes each workspace that has been `deleting` for at least 30 seconds, so every server has stopped serving it.
- It deletes the workspace's rows in batches of 1,000, then its secret keys and the workspace, and records `workspace.purge` with the row counts.
- A workspace that fails is logged and tried again on the next run, and does not hold up the others.

### Metrics

The scheduler reports two series:

| Series | Type | Labels | Meaning |
| --- | --- | --- | --- |
| `slashobserve_scheduler_jobs_total` | counter | `job`, `outcome` | Runs that ended. |
| `slashobserve_scheduler_job_running` | gauge | `job` | 1 while this server runs the job. |

The `outcome` label is `succeeded`, `failed`, or `interrupted`, which marks a run that a shutdown stopped.

## Related resources

- [Metrics](../operate/metrics.md) for how the server serves the scheduler series.
- [Run more than one server](../operate/scaling.md) for what a fleet sharing one database counts on.
- [Audit trail](../operate/audit.md) for where a failed run's `job.run` event is stored.
