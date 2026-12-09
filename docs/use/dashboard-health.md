---
title: Dashboard health
description: Find the dashboards that broke after a move from Grafana or rotted since, from panels with no data to dashboards nobody opens, and ask the agent to repair them.
---

The server checks every dashboard about once a day for panels that stopped working, and the health list shows each dashboard with a problem.
Work through that list after [switching from Grafana](switch-from-grafana.md), and come back to it as datasources and metrics change.
An Editor or an Admin can use the list to find the dashboards that need work and ask the agent to repair them.

## Before you start

Before you use the health list, check the following:

- To read the list, you have the Viewer role or higher, as [Roles](../teams/roles.md) describes.
- To repair a dashboard, you have the Editor role and edit access to the dashboard, and the server has a configured LLM provider, as [LLM providers](../connect/llm-providers.md) describes.
- To run a check at once, you have the Admin role.
- To read the list from a terminal, you installed the [CLI](cli.md) and signed in.

## Find dashboards with problems

To find dashboards with problems, follow these steps:

1. In the sidebar, select **Dashboards**, or go to `PUBLIC_URL/health`.
   That address opens the dashboards list filtered to dashboards with any problem, and keeps `kind` and `folder`.
2. Read the **Health** column.
   Each dashboard with a problem shows its first problem, "+N more problems" for the others, and the state of its repair.
3. Select the problem to open a popover with every problem, when and on which version the dashboard was last checked, and **Repair** (**Repair all** when several panels or variables fail).
4. To narrow the list, use the **Problem** menu, which holds one kind of problem or any problem.
   Its items are "Query fails" (`query_failed`), "Variable resolves to nothing" (`variable_failed`), "No data" (`no_data`), "Duplicate title" (`duplicate_title`), and "Not opened in 90 days" (`unopened`).

In the address, replace `PUBLIC_URL` with the public address of your server.

Health shows in two places: the [dashboards list](#in-the-dashboards-list) and [a dashboard](web.md#health-on-a-dashboard).

### In the dashboards list

A dashboard that was checked and has no problem shows a **Queries OK** badge.
Its popover says "No problems found" and when and on which version the dashboard was checked.
The badge says only that the panel and variable queries ran.
The badge doesn't read the numbers, so a stat past its threshold can sit beside it.

The address keeps the **Problem** choice, as `?kind=KIND_OR_ANY&folder=FOLDER_ID`.
The Health column still shows every problem of a dashboard under a filter, because the filter chooses dashboards and not problems.
For Editors, the **Problem** menu also has **Imported, not verified**, at `?kind=imported`, which holds the repair queue of imported dashboards.
The queue pages like the list, 50 dashboards at a time with a pager under it, and its count covers every dashboard in the queue.
For more information, see [Repair](switch-from-grafana.md#repair).

A summary line above the list counts the dashboards that are failing, have no data, haven't been opened in 90 days, or have a duplicate title, such as **2 dashboards failing**.
The line says when the last check finished or that one is going now.
It shows to everyone when there is something to report, and an Admin always sees it.

## Repair a dashboard

An Editor can ask the agent to repair a dashboard whose last check found a `no_data`, `query_failed`, or `variable_failed` problem.
To repair a dashboard, follow these steps:

1. Open the problem popover in the dashboards list, or open the dashboard.
2. Select **Repair** (**Repair all** when several panels or variables fail).
3. Watch the repair state in the Health column.
   The column shows Repair queued, Repairing, Repaired, Repair proposed, or Repair failed.
   When the check of the repaired version still finds no data, a failing query, or a failing variable, the list offers **Repair** again.
   Repair proposed means that the repair finished as a [proposal](../concepts/proposals.md), as every revision by the agent does, and changes nothing until you merge it.
   You find the proposal in your inbox and on the dashboard, and the list offers no **Repair**.
   Once you merge the proposal, the dashboard has a new version, and its next check decides whether the repair worked.

The repair is an ordinary revision with a prompt that names each failing panel and variable.
It shows in the dashboard's history, and you can review and revert it like any other revision.
The repair needs a configured LLM provider and edit access to the dashboard.

A dashboard saved since its last check has nothing to repair until the next check, because the problems on record belong to an older version.
The repair then returns `nothing_to_repair`.
The server skips a dashboard that already has a revision queued or running.

## Run a check now

An Admin can start a run at once with **Check now** in the dashboards list's top bar, for example right after a large import.
Next to it the top bar says when the last check finished, or "Checking now" while one runs.
The run checks the dashboards that are due, as the hourly run does.
The button is disabled while a run is going, and when a run is already going, nothing more starts.
The row under the top bar appears only when there is something to report: dashboards failing, without data, not opened in 90 days or with a duplicate title, or a last run that failed or was interrupted.

## From the CLI

`observe health` lists the same problems in a terminal, in the same ranked order.
`observe health repair DASHBOARD_ID...` queues repairs, and `observe health run` starts a check.
In the repair command, replace `DASHBOARD_ID` with one or more dashboard IDs.
For more information, see [CLI](cli.md).

The `STATE` column of `observe health` shows each dashboard's state.
The `REPAIR` column shows the outcome of the latest health repair:

- `repair queued`
- `repair running`
- `repaired in version N`
- `repair saved version N, still failing`
- `repair proposed, waiting to be merged`
- `repair failed: ERROR`
- `repair failed`, when the failure has no sentence
- `-`, when the dashboard never had a repair

A listed dashboard with no problem, such as an `outdated` one kept in the list for its repair, shows one row with `-` as its kind and target.
A line after the table says that outdated dashboards wait for a recheck and that their problems belong to an earlier version.
In the `repair failed: ERROR` line, `ERROR` stands for the sentence that the failed repair ended with.

## From MCP clients

MCP clients call `list_dashboard_health` with a Viewer key or higher.
The tool returns the same dashboards and problems in the same ranked order, with the state of the job.
The tool works as follows:

- It takes `folder_id`, `kind`, `limit` (up to 50), and `cursor`.
- It takes `dashboard_id` for one dashboard, and returns the dashboard even when it has no problem, with empty `problems`.
- Each dashboard carries `can_edit`, which is false on a starter, and its `state`.
- An outdated dashboard carries a `note` that says its problems belong to `checked_version` and a recheck is pending.
- The first page also carries the same `summary` counts.
- A dashboard with a health repair carries the repair's `state` and `outcome`, with `version` when it succeeded and `error` when it failed.

An Admin's client can start a run with `run_dashboard_health`, which does what **Check now** does.
A client fixes a failing panel with its own model, by reading the panel with `get_panels` and saving the fix with `update_panels`, so the repair needs no LLM provider on the server.
For more information, see [MCP](mcp.md).

## Reference

### What counts as a problem

The following table lists the kinds of problem.

| Kind | Meaning |
| --- | --- |
| `no_data` | A panel query runs but returns nothing over the last 7 days. |
| `query_failed` | A panel query fails. |
| `variable_failed` | A variable resolves to no value, so the panels that use it can't run. |
| `duplicate_title` | Another dashboard in the same folder has the same title, compared without case. |
| `unopened` | Nobody opened the dashboard in the last 90 days. |

The kinds follow these rules:

- `no_data` leaves out alert list panels and panels over the built-in audit datasource, because a quiet audit trail isn't a fault.
- `query_failed` covers a syntax error, an unknown metric, or a datasource that doesn't answer.
- `unopened` counts from when the dashboard was created if nobody ever opened it.
- The health check finds the first three kinds.
  The server works out `duplicate_title` and `unopened` every time it reads the list, so they change as soon as someone renames, moves, or opens a dashboard.

An open is one person loading the dashboard page, and the server keeps each person's latest open.
Opens through an API key, the CLI, or MCP don't count.

### The health check

A server job named `dashboard_health` runs every hour.
The following table lists the rules of a run.

| Rule | Value |
| --- | --- |
| Time a run can spend | 8 minutes |
| Dashboards checked at once | 2 |
| A healthy dashboard is checked | About once a day; a run skips a dashboard that was checked in the last 23 hours |
| Range of each query | The last 7 days |

A run checks dashboards in this way:

- A run takes the dashboards that were never checked first, and then the oldest checks.
- No run checks a dashboard more than once.
- A dashboard whose last check found a `query_failed` or `variable_failed` problem is checked again on the next hourly run.
  A brief outage of a datasource stops showing within an hour of the datasource coming back.
- A dashboard saved since its last check is also checked on the next hourly run, so a repair shows its result within an hour.

A check runs every panel and variable query of the dashboard's latest version the way a save does.
The check uses the last 7 days instead of the dashboard's own time range, so a dashboard that only shows the last 15 minutes isn't reported because the last 15 minutes were quiet.

A check runs with no viewer.
The server doesn't check a dashboard whose queries read `${__user.login}`, `${__user.email}`, or `${__user.name}`, and marks it `depends_on_viewer`.
A check that can't run at all is recorded as a `query_failed` problem with the code `check_failed`, and the server log has the cause.

### API

`GET /api/v1/health` lists the dashboards with a problem in folders that the caller can see.
The response carries the state of the job beside the list.
The following table lists the parameters.

| Parameter | Meaning |
| --- | --- |
| `folder_id` | Narrow to one folder. |
| `dashboard_id` | Repeats up to 50 times, and lists only those dashboards. |
| `kind` | One of the kinds above. |
| `limit` | Up to 100. |
| `cursor` | The `next_cursor` of the previous page. |

The `dashboard_id` parameter follows these rules:

- It lists only the dashboards that the caller can see, whether or not they have a problem.
- A checked dashboard with no problem comes back with empty `problems`.
- A dashboard that was never checked has `state` `unchecked` with null `checked_at` and `checked_version`.
- With `kind` as well, the list keeps only the dashboards with a problem of that kind.
- `summary` is null on every page when `dashboard_id` is given.
- The web app reads a dashboard's Queries OK badge this way.

`GET /api/v1/dashboards?problem=KIND_OR_ANY` narrows the dashboards list to the dashboards with that problem by the same rules, and keeps its order, paging, and `total_count`.
Replace `KIND_OR_ANY` with a kind or `any`.

#### Order of the list

The list is ranked, so the dashboards most worth fixing come first.
The following table lists the ranks.

| Rank | Dashboards |
| --- | --- |
| 0 | A `query_failed` or `variable_failed` problem |
| 1 | A `no_data` problem |
| 2 | A `duplicate_title` problem |
| 3 | Only `unopened` |

The order follows these rules:

- Inside a rank, the most recently opened dashboard comes first, never-opened dashboards come last, and ties go by title.
- A `kind` filter keeps each dashboard's rank, so the same order holds inside one kind.
- `next_cursor` pages through that order.
- A cursor from an older server, which ordered by last update, returns 400 `invalid_request`, and the client starts again from the first page.

#### Summary counts

The first page, requested without `cursor`, carries `summary`, and later pages have `summary` set to null.
Each count is of dashboards, not problems, over every dashboard in the folders that the caller can see.
`folder_id` narrows the counts, and `kind` and the page never do.
The following table lists the counts.

| Count | Dashboards |
| --- | --- |
| `dashboards` | With any problem, or waiting for a recheck of one |
| `failing` | With a `query_failed` or `variable_failed` problem |
| `query_failed`, `variable_failed`, `no_data` | With that problem |
| `duplicate_titles` | With a `duplicate_title` problem |
| `unopened` | With an `unopened` problem |

#### State of a dashboard

Each dashboard carries a `state`: `unchecked`, `outdated`, `skipped`, `failing`, or `healthy`, which the server computes from its last check.
`no_data`, `duplicate_title`, and `unopened` stay problems in the list but don't make a dashboard `failing`, as [States](../reference/states.md) describes.

An `outdated` dashboard still lists the problems of the older check, but they belong to `checked_version`.
An outdated dashboard follows these rules:

- The counts above (except `dashboards`) and the `kind` filter leave out its `query_failed`, `variable_failed`, and `no_data` problems until the next check.
- The web app shows it as **Recheck pending** instead of listing them.
- Without a `kind`, such a dashboard, and a dashboard with a health repair on record, stays in the list after the dashboards with current problems.
  A repaired dashboard doesn't vanish before its next check.
- Its `duplicate_title` and `unopened` problems are current and stay.

#### Repair of a dashboard

Each dashboard carries `repair`, its latest health repair whatever its age.
`repair` is null when the dashboard never had a repair, and always null for a starter dashboard, which no repair can change.
The following table lists the fields of `repair`.

| Field | Holds |
| --- | --- |
| `state` | The status of the repair's run: `queued`, `running`, `succeeded`, or `failed`. |
| `outcome` | What the repair came to: `queued`, `running`, `repaired`, `still_failing`, `proposed`, or `failed`. |
| `version` | The version that a succeeded repair saved, and null otherwise. |
| `error` | The sentence that a failed repair ended with, and null otherwise. |
| `updated_at` | When the repair finished, else when it started, else when it was queued. |
| `request_id` | The revision request, which `GET /api/v1/dashboards/{id}/revisions/{revision_id}` reads. |

The outcomes mean the following:

- `repaired` means that the repaired version wasn't checked yet, or that the check on it, or on a later version, found no `no_data`, `query_failed`, or `variable_failed` problem.
- `still_failing` means that the check still found one of them.
- `proposed` means that the repair became a proposal instead of a version, and `version` is null.

#### Example response

The following response shows a healthy dashboard with one `no_data` problem and a repaired version:

```json
{
  "dashboards": [
    {
      "id": "0a1b2c3d-0000-4000-8000-000000000001",
      "title": "Checkout",
      "url": "https://observe.example.com/d/0a1b2c3d-0000-4000-8000-000000000001/checkout",
      "folder": { "id": "0a1b2c3d-0000-4000-8000-0000000000f1", "title": "Shop", "general": false, "personal": false },
      "can_edit": true,
      "state": "healthy",
      "checked_version": 4,
      "checked_at": "2026-11-06T03:00:12Z",
      "last_viewed_at": "2026-11-05T17:41:00Z",
      "skipped": null,
      "problems": [
        {
          "kind": "no_data",
          "panel_id": "p_rps",
          "panel_title": "Requests per second",
          "variable": null,
          "code": "query_empty",
          "message": "query returned no data for the dashboard's default time range and variable values"
        }
      ],
      "repair": {
        "state": "succeeded",
        "outcome": "repaired",
        "request_id": "0a1b2c3d-0000-4000-8000-0000000000a1",
        "version": 5,
        "error": null,
        "updated_at": "2026-11-06T03:12:40Z"
      }
    }
  ],
  "next_cursor": null,
  "summary": {
    "dashboards": 1,
    "failing": 0,
    "query_failed": 0,
    "variable_failed": 0,
    "no_data": 1,
    "duplicate_titles": 0,
    "unopened": 0
  },
  "job": {
    "last_started_at": "2026-11-06T03:00:00Z",
    "last_finished_at": "2026-11-06T03:04:31Z",
    "last_outcome": "succeeded",
    "running": false
  }
}
```

#### Repairs and runs

`POST /api/v1/health/repairs` takes `{"dashboard_ids": [...]}` with up to 50 dashboards and needs the Editor role.
The response is 202 with the repairs that the server queued and the dashboards that it skipped.
The route follows these rules:

- The skip reasons are `active`, `nothing_to_repair`, `not_found`, `forbidden_role`, and `provisioned`.
- A dashboard has one repair at a time: whoever asks first holds it, and a later request skips the dashboard as `active` until that run ends.
- The route skips a starter dashboard as `provisioned`, because the server keeps it current with each release.
  Duplicate the dashboard to repair a copy.
- The route returns 503 `agent_unavailable` when no LLM provider is configured.

`POST /api/v1/health/run` needs the Admin role and returns 202 while the run starts in the background.

## See also

- [Switch from Grafana](switch-from-grafana.md) moves a team over and ends in this list.
- [Import Grafana dashboards](import-grafana.md) explains the panels marked unverified.
- [Edit a panel](edit-panel.md) fixes a panel by hand.
- [Proposals](../concepts/proposals.md) explains why a repair waits to be merged.
