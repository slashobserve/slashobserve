---
title: Workspace settings
description: Change a workspace's name, agent limits, activity retention and outbound domains as an Admin, see which settings the server's environment fixes, and the limits an install puts on a workspace.
---

This page helps an Admin change a workspace's name, agent limits, activity retention and outbound domains, and see which settings the server's environment fixes and which limits the install puts on a workspace.
An Admin changes them in the web app, with the CLI or with the API.
Each workspace keeps its settings apart, so a change in one workspace does not reach another.
Every change is recorded in the [audit log](audit.md).

## Before you start

- The Admin role in the workspace, signed in or with an Admin service-account key.
- A setting that the server's environment does not already fix; see [Settings the environment gives](#settings-the-environment-gives).

## Change a setting in the app

1. Sign in as an Admin and open **Settings**, then **Workspace**.
2. Change a value.
   The page marks what you changed, and **Discard** puts the saved values back.
3. Choose **Save changes**.
   A value the server refuses, such as a daily spend above the workspace's limit, stays in its field with the reason.

The page shows these settings:

| Setting | Key | What it does |
| --- | --- | --- |
| Name | none | What people see for the workspace. 1 to 80 characters on one line. The slug that names its [provisioning folder](provisioning.md#provision-each-workspace-from-its-own-folder) does not change. |
| Activity retention | `activity_retention` | How long to keep activity events, from `24h` to `87600h`. The page writes it in days. |
| Spend a day | `agent_daily_max_cost_usd` | What the built-in agent may spend in one UTC day, in US dollars. Leave it empty for no limit. |
| Spend a run | `agent_run_max_cost_usd` | The cost cap of one run, in US dollars. Leave it empty for no limit. |
| Model calls | `agent_run_max_model_calls` | Model calls one attempt of a built-in run may make, `20` to `2000`. Leave it empty for no limit. |
| Run time limit | `agent_run_timeout` | The cap on one agent run. The page writes it in minutes, and an empty field is no limit. |
| Allowed domains | none | The [outbound access](outbound-access.md) list, in its own card on the page. |

An emptied field returns the setting to its default.
Audit retention shows on the page as read-only, because it belongs to the whole install and stays in the server's environment, and sign-in has its own section.
The page leaves out the workspace's address and the install Admin's controls over limits, which come with several workspaces on one server.

## Settings the environment gives

A setting you give in the server's environment, such as `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD`, is the value of every workspace the server serves, on every start.
The page shows it read-only as `Set by the server's environment` and names the variable, and the API refuses a change with `409` and the code `set_by_environment`.
To change it, change the variable and restart, or remove the variable to hand the setting to the workspace.
Which variables are workspace settings is listed in [Process and workspace settings](../reference/configuration.md#process-and-workspace-settings).

## Limits on a workspace

An install can limit what a workspace's Admins may do.
A limit of `0` is no limit, and that is the default.

| Limit | Key | What it holds a workspace to |
| --- | --- | --- |
| Datasources | `limit.datasources` | The datasources added in the app. Adding one past the limit is refused with the reason, and datasources from files do not count. |
| Agent runs a day | `limit.agent_runs_per_day` | The built-in agent's runs in one UTC day. A run that would pass it fails with the reason `daily_run_limit`. |
| Daily spend | `limit.daily_spend_usd` | The most the workspace may allow itself to spend in a day. A **Spend a day** above it is refused with `over_limit`, and an unset one is held to the limit. |

An Admin changes limits today, with `observe workspace settings set limit.datasources 50` or the API, and the page shows them as hints such as `Up to $100, the install Admin's limit`.

## From the CLI and the API

```sh
observe workspace settings
observe workspace settings set agent_daily_max_cost_usd 40 agent_run_timeout 45m
observe workspace settings reset agent_run_timeout
observe workspace rename "Platform"
```

The calls are `GET` and `PATCH /api/v1/workspace/settings` and `PATCH /api/v1/workspace`, for an Admin signed in or with an Admin service-account key.
They are audited as `workspace.settings_update`, which records the keys changed and never the values, and `workspace.rename`.
No agent or MCP tool reads or changes workspace settings or limits.

## See also

- [The CLI guide](../use/cli.md#workspace) lists every command.
- [Outbound access](outbound-access.md) edits the allowed domains.
- [Run several workspaces](workspaces.md) covers the install Admin's controls.
- [Configuration](../reference/configuration.md#process-and-workspace-settings) lists the variables that are workspace settings.

