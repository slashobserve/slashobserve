---
title: Workspace settings
description: Change a workspace's name, agent limits, activity retention and outbound domains as an Admin, see which settings the server's environment fixes, and the limits an install puts on a workspace.
---

This page helps an Admin change a workspace's name, agent limits, activity retention and outbound domains, and see which settings the server's environment fixes and which limits the install puts on a workspace.
An Admin changes them in the web app, with the CLI or with the API.
Each workspace keeps its settings apart, so a change in one workspace does not reach another.
Every change is recorded in the [audit log](audit.md).

## Before you start

Before you change a setting, make sure you have:

- The Admin role in the workspace, either signed in or with an Admin service-account key.
- A setting that the server's environment doesn't already fix; see [Settings the environment gives](#settings-the-environment-gives).

## Change a setting in the app

1. Sign in as an Admin, select **Settings**, and then select **Workspace**.
2. Change a value.
   The page marks what you changed, and **Discard** puts the saved values back.
3. Select **Save changes**.
   If the server refuses a value, such as a daily spend above the workspace's limit, the value stays in its field with the reason.

The page shows these settings in the following table.

| Setting | Key | What it does |
| --- | --- | --- |
| **Name** | None | The name people see for the workspace. Use 1 to 80 characters on one line. The slug that names its [provisioning folder](provisioning.md#provision-each-workspace-from-its-own-folder) doesn't change. |
| **Activity log** | `activity_retention` | How long to keep activity events, from `24h` to `87600h`. The page writes the value in days. |
| **Spend a day** | `agent_daily_max_cost_usd` | The most the built-in agent can spend in one UTC day, in US dollars. Leave the field empty for no limit. |
| **Spend a run** | `agent_run_max_cost_usd` | The cost cap of one run, in US dollars. Leave the field empty for no limit. |
| **Model calls an investigation may grow to** | `agent_run_max_model_calls` | The model calls that one attempt of a built-in run can make, from `20` to `2000`. Leave the field empty for no limit. |
| **Run time limit** | `agent_run_timeout` | The cap on one agent run. The page writes the value in minutes, and an empty field means no limit. |
| **Observer and saved agents** | `builtin_agent` | `on` or `off`. Turns the built-in agent off or on for this workspace only, under **Settings**, **Agents and models**. When the server runs with `SLASHOBSERVE_BUILTIN_AGENT=off` the setting reads `off` and an Admin can't change it. |
| **Connected agents** | `private_chat_connected_agents` | `on` or `off`, `on` by default. Lets a person's connected agents answer their private chats. |
| **Service accounts that take runs** | `private_chat_service_accounts` | `on` or `off`, `on` by default. Lets service accounts that take runs answer a private chat. |
| **A2A agents** | `private_chat_a2a_agents` | `on` or `off`, `on` by default. Lets A2A agents answer a private chat. |
| **Allowed domains** | None | The [outbound access](outbound-access.md) list, in its own card on the page. |

An emptied field returns the setting to its default.
The page shows **Audit trail** as read-only, because retention for the audit log belongs to the whole install and stays in the server's environment.
Sign-in has its own section.
The page leaves out the workspace's address and the install Admin's controls over limits, which come with several workspaces on one server.

## Settings the environment gives

A setting that you give in the server's environment, such as `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD`, is the value of every workspace the server serves, on every start.
The page shows the setting as read-only with the label **Set by the server's environment** and names the variable.
The API refuses a change with status `409` and the code `set_by_environment`.
To change the value, change the variable and restart the server.
To hand the setting to the workspace, remove the variable and restart.
Which variables are workspace settings is listed in [Process and workspace settings](../reference/configuration.md#process-and-workspace-settings).

## Limits on a workspace

An install can limit what a workspace's Admins can do.
A limit of `0` means no limit, and that's the default.
The following table lists the limits.

| Limit | Key | What it holds a workspace to |
| --- | --- | --- |
| Datasources | `limit.datasources` | The datasources added in the app. The server refuses a datasource past the limit and gives the reason. Datasources from files don't count. |
| Agent runs a day | `limit.agent_runs_per_day` | The built-in agent's runs in one UTC day. A run that would pass the limit fails with the reason `daily_run_limit`. |
| Daily spend | `limit.daily_spend_usd` | The most the workspace can allow itself to spend in a day. The server refuses a **Spend a day** above the limit with `over_limit`, and holds an unset **Spend a day** to the limit. |

An Admin can change limits today with `observe workspace settings set limit.datasources 50` or with the API.
The page shows limits as hints, such as **Up to $100, the install Admin's limit**.

## Change a setting from the CLI or the API

The following commands show the settings, change two of them, reset one, and rename the workspace.

```sh
observe workspace settings
observe workspace settings set agent_daily_max_cost_usd 40 agent_run_timeout 45m
observe workspace settings reset agent_run_timeout
observe workspace rename "Platform"
```

The calls are `GET /api/v1/workspace/settings`, `PATCH /api/v1/workspace/settings` and `PATCH /api/v1/workspace`.
Each call needs an Admin, either signed in or with an Admin service-account key.
The server audits the changes as `workspace.settings_update`, which records the keys changed and never the values, and as `workspace.rename`.
A change to `builtin_agent` is also audited as `agent_module.toggle`, which records whether the agent is now on.
Turning `builtin_agent` off ends the workspace's queued built-in runs: one whose cancel was already asked for ends `canceled`, and the others fail with `agent_off`.
No agent or MCP tool reads or changes workspace settings or limits.

## See also

- [The CLI guide](../use/cli.md#workspace) lists every command.
- [Outbound access](outbound-access.md) edits the allowed domains.
- [Run several workspaces](workspaces.md) covers the install Admin's controls.
- [Configuration](../reference/configuration.md#process-and-workspace-settings) lists the variables that are workspace settings.

