---
title: Agents
description: See and direct everyone who can do work for you, Observer, saved agents, your connected agents, the service accounts that take runs and A2A agents, choose whether a connected agent saves directly or proposes, and hand it a run by mentioning it.
---

Five kinds of agent can do work in a workspace:

- Observer is the built-in agent and needs a model on the server.
- A saved agent is a standing set of instructions for Observer, which [Agent Studio](studio.md) describes.
- A connected agent is an MCP client that you approved to act as you, such as Claude Code.
- A service account that takes runs is a bot with its own key.
- An A2A agent is an outside agent that an Admin added from its agent card, as [Add an A2A agent](studio.md#add-an-a2a-agent) describes.

**Agent Studio** puts the five in one place.
Anyone in a workspace can use it to see who is working, what it cost, and what failed, to connect a new agent, and to choose how a connected agent saves.
This page covers Observer, connected agents and service accounts; saving, triggering and budgeting a saved agent, and adding an A2A agent, are on the [Agent Studio](studio.md) page.

## Before you start

Before you use Agent Studio, check the following:

- You have the Viewer role or higher and you're a signed-in person.
  A service-account key gets 403 `user_session_required`.
- For Observer to show On, the server has a model, as [LLM providers](../connect/llm-providers.md) describes.
- To connect an agent, you installed an MCP client such as Claude Code.

## See your agents

To see your agents, follow these steps:

1. In the sidebar, select **Agent Studio**, which opens `/agents`.
2. Read the list, which [Open Agent Studio](studio.md#open-agent-studio) describes, and select an agent's name to open its page.

**Observer**'s page shows whether the agent is On or Off, and the provider and model that it uses, or "No model configured".
The page also shows four counts for the last seven days: Runs, Failed, Cost, and Median wait.
Cost adds up the runs that recorded a cost.
When some finished runs recorded none, Cost reads "at least" that sum, and a note under it says how many.
Under the counts, "Last 7 days, everyone" shows for an Admin and "Last 7 days, yours" for anyone else.

The list shows only your own live connections.
A connected agent's page shows its **Mode**, its status, and its writes in the last 7 days.
The status is "Working", "Listening", "Offline, last seen" with a time, or "Never seen".
**Manage in Preferences**, in the row's menu and on the page, opens Connected agents in Preferences, where you disconnect an agent.

A service account's page shows its status and its runs.
An Admin also sees each account's runs and failures for the last 7 days, and the row's menu has **API keys**, which opens the page that creates keys (`/keys`).

The page, `GET /api/v1/agents/connected` and `GET /api/v1/agents/service-accounts` need a signed-in person.
`GET /api/v1/agents` also answers a service-account key, with `observe_agent` null.

## Connect an agent

To connect an agent, follow these steps:

1. In **Agent Studio**, select **Connect an agent**.
   A side panel opens with the following command and the text "Waiting for Claude Code to connect":

   ```sh
   claude mcp add --transport http slashobserve MCP_URL
   ```

   In the command, `MCP_URL` is the address of your server's MCP endpoint, which the panel fills in.
2. Run the command in Claude Code.
3. In the browser window that opens, approve the connection.
4. When the panel says "Connected:" with the client's name, select **Done**.

To connect another client, see [Connect your own agent](mcp.md#connect-your-own-agent).

## Open one agent's page

Select an agent's name to open `/agents/REF`, which shows the same counts for that one agent.
Replace `REF` with `observe` for Observer, `grant-ID` for a connected agent, or `sa-ID` for a service account, where `ID` is the ID of the grant or the service account.
A saved agent and an A2A agent open their own pages, which [Agent Studio](studio.md) describes.

The page ends with a **Recent work** list of the runs behind its seven-day counts, newest first.
Each row shows the following:

- The run's title.
- Its state: Queued, Running, Stopping, Done, Failed, or Canceled.
- When someone asked for the run, and what it cost when a cost was recorded.
- The dashboard or observation that the run touched, including the new dashboard of a run that saved it and is still finishing.

**Load more** shows the next page, and an agent with no runs says "No runs yet."
[Who sees which runs](#who-sees-which-runs) has the rules.

## Direct and propose mode

A connected agent has a mode.
To change the mode, use the **Mode** menu on the agent's row or on its page.
The two modes work as follows:

- **Direct**, the default, lets the agent's saves change dashboards as the person who connected the agent can.
- **Propose** makes every dashboard save of the agent a [proposal](../concepts/proposals.md) that someone who can edit merges, even when the person is an Editor.

The mode applies from the agent's next request.
A run assigned to a connected agent keeps that connection's mode, so its saves become a proposal while the mode is propose.
A service account has no mode.

Only a signed-in person can change the mode, and no agent or key can change its own.
Over HTTP, send `PATCH /api/v1/me/grants/{id}` with `{"mode": "propose"}` or `{"mode": "direct"}`.

## Give an agent a run

A comment that mentions an agent hands it work.

To hand a run to an agent, follow these steps:

1. In the web app, open a comment composer and enter `@`.
   The picker lists Observer first, then your connected agents and the service accounts that take runs, and then people.
2. Keep entering text to filter the list.
   The list closes at the first space or when nobody matches, so `@observer add a stat panel` entered straight through is a comment that asks Observer.
   `Enter` selects the highlighted match.
   After a bare `@`, or while names are still loading, `Enter` sends nothing until you move to a match or press `Esc`.
   `Shift+Enter` still starts a new line.
3. Send the comment from a composer that asks the agent.
   [Ask the agent from a comment](review.md#ask-the-agent-from-a-comment) describes the composer.

A message that mentions exactly one agent starts a run for that agent.
That agent becomes the thread's agent, which later plain replies in the web app ask too.
The run answers in the same thread when it ends.
Over the API, MCP, or the CLI, send the message with `to: agent`.
`GET /api/v1/threads` returns the thread's agent with its `state`: `following` while a plain reply asks the agent, and `off` after someone sent a message to everyone.
While an A2A agent's run waits in the thread for an answer, the agent also carries `asking: true`, and the next reply from someone who may run the agent answers the question.
A thread with no agent returns `agent: null`.
A message makes each change of that state, and [States](../reference/states.md) has the moves.

The following table lists the mentions in the comment text.
In the mentions, replace `Name`, `GRANT_ID`, and `ID` with the agent's name and its ID.

| Agent | Mention |
| --- | --- |
| Observer | `@observer` |
| A connected agent | `@[Name](grant:GRANT_ID)` |
| A service account | `@[Name](service_account:ID)` |
| An A2A agent | `@[Name](agent:ID)` |

You can hand a run only to your own connected agents, to service accounts that take runs and to A2A agents you may run.
An A2A agent gets the run when it is active, and a message that mentions a paused or unreachable one is saved with the run refusal `agent_unavailable`.
A service-account key can never mention a connected agent.
A connected agent works only for the person who connected it.

An agent claims its runs with `claim_run`.
For the whole loop, see [Take runs as an agent](mcp.md#take-runs-as-an-agent).

### When no agent takes the run

A run that no outside agent took within 10 minutes fails with the code `agent_unavailable`.
Its reply in the thread reads "No agent picked this up within 10 minutes."
Retrying or continuing such a run goes to the same agent.
The retry returns `assignee_unavailable` when that agent was disconnected or no longer takes runs.

## Who sees which runs

The page follows these rules:

- An Admin sees every run of Observer or of a service account, and the rows then say who asked.
- Anyone else sees only the runs that they asked for.
- The page lists a connected agent's runs only to the person who connected it, even after the connection was revoked or expired.
  Anyone else, an Admin included, gets 404 `not_found` for its ID.
- A dashboard or observation in a folder that you can't see is left out of its row.
- A run opens only for the person who asked for it, so other people's runs show as plain text.
- The page doesn't list suggestion runs because they have no page to open, although the seven-day counts still include them.
- The page lists archived runs, because archiving only hides a run from its requester's own list.

## Reference

### What the agents routes hold

Agent Studio lists the agents from `GET /api/v1/agents`, and the agent pages also read the other two routes in the following table.

| Route | Shows |
| --- | --- |
| `GET /api/v1/agents` | `observe_agent`: whether the built-in agent is on, the provider and model names, its `runtime`, and its runs of the last seven days. `agents`: one list of every agent you can see, described after this table. |
| `GET /api/v1/agents/connected` | `connected`: your own live connections, newest first. |
| `GET /api/v1/agents/service-accounts` | `service_accounts`: every service account that [takes runs](../operate/service-account-keys.md), by name. |

The two lists take `limit` (1 to 250, 250 by default), `offset` or `cursor`, and answer a `next_cursor` and a `total_count`.
Send `cursor` or `offset`, not both.
`GET /api/v1/agents` no longer carries the `connected` and `service_accounts` arrays that it carried before.

The `agents` list of `GET /api/v1/agents` holds Observer, saved agents, your connected agents, the service accounts that take runs and A2A agents.
Each has a `kind` (`builtin`, `saved`, `mcp`, `service_account` or `a2a`), an `owner`, a `state`, its `last_run` and `month_cost_usd`, the cost of this calendar month (UTC).
`month_cost_usd` is null when finished runs exist and none has a recorded cost, and `month_unpriced_runs` counts them, because an unknown price is never counted as zero.
A saved or A2A agent also carries its first three switched-on `triggers`, its `trigger_count` and its `monthly_cap_usd`; an A2A agent its `role`, `endpoint_host` and `write_mode`; a service account its `service_account_id`, and its `role` for an Admin only; and a connected agent its `connected_at` and `grant_id`.
`last_run` names the run's `result_kind` and whether it is an `investigation`.

Everyone sees Observer and the service accounts; you see a saved or A2A agent when you own it, when you are an Admin or when you can see its observation's folder; and you see only the connected agents you connected.
The list takes `kind`, `owner` and `state` filters, `q` for text in the name, and `limit` (50 by default), `offset` or `cursor`, and answers a `next_cursor` and a `total_count`.
The same list is the MCP tool `list_agents` and the command `observe agents list`.
Observer's `last_run` and `month_cost_usd` count only the runs a person or a mention started, yours unless you are an Admin, and a service account's are shown to Admins only.

The `observe_agent` part follows these rules:

- It is null for a service-account key, which reads only `agents`, and the key sees the saved agents it owns.
- The provider and model are names only, never an address or a key.
- `runtime` is always `sidecar`.
- `scope` is `workspace` for an Admin, whose seven days cover every run in the workspace, and `you` for anyone else, whose seven days cover only their own runs.

The `connected` part follows these rules:

- Each entry has the client, its `mode` (`direct` or `propose`), whether it's `present`, its `presence`, when you connected it, and what it did in the last seven days.
- `writes_7d` counts the changes that you made through MCP under its client name in the last seven days.
  Two connections of one client name share that count.

The `service_accounts` part follows these rules:

- Each entry has the name, whether it's `present`, and its `presence`.
- The seven days show to an Admin and are null for anyone else, who still gets the account's name to mention it.

An agent is `present` while it holds a run or asked for work in the last 40 seconds.
`presence` says which: `working`, `listening`, or `offline`.
[States](../reference/states.md) describes the three presences.

### Seven days of work

Each `last_7_days` counts the runs created in the last seven days that were assigned to that agent.
The following table lists the fields.

| Field | Meaning |
| --- | --- |
| `runs` | The runs created in the last seven days. |
| `failed` | The failed runs; canceled runs are left out. |
| `cost_usd` | The sum of the recorded run costs; null when finished runs exist and none has a cost, and the page then shows "Not priced"; canceled runs are never counted as finished. |
| `unpriced_runs` | How many finished runs have no recorded cost; the sum leaves them out, because an unknown price is never counted as zero, and the page notes the count under Cost. |
| `median_queue_wait_seconds` | The middle wait between a request and its start over the runs that started; null when none did. |

### Recent work over HTTP

`GET /api/v1/agents/runs?kind=KIND&id=ID` returns the same list as **Recent work**.
Replace `KIND` with `builtin`, `grant`, or `service_account`, and `ID` with the grant ID or the service account ID.
The route follows these rules:

- It returns 20 runs a page by default and at most 50 with `limit`.
- The `next_cursor` of one page is the `cursor` of the next.
- The server refuses `id` for `builtin`.
- Like the page, it needs a signed-in person, and a service-account key gets 403 `user_session_required`.

### Working now over HTTP

`GET /api/v1/agents/working` lists the runs that are queued, running, or canceling and that you started.
It also lists the runs that any agent is doing on dashboards and observations that you created, newest first.
Each run has an `origin` (`person`, `mention`, `agent` or `a2a`), so a run a saved agent started is told apart from one a person started; the server's own system runs are left out.
The route follows these rules:

- It returns 20 runs by default and at most 50 with `limit`, and has no cursor.
- It leaves out suggestion runs and archived runs, and returns `truncated: true` when more active runs exist.
- A run that someone else started names the agent and the dashboard or observation, never the request: its `title` is null and `mine` is false.
- A dashboard or observation in a folder that you can't see doesn't bring someone else's run into your list, and it comes back as null on a run that you started.
- Unless you're an Admin, someone else's run is left out when it's `restricted` or its answer is kept with Admins for what it's about, as [Chat](chat.md) describes.
- An Admin gets no wider list here, because the Agent Studio already shows the whole workspace.
- It needs a signed-in person, and a service-account key gets 403 `user_session_required`.

## See also

- [MCP](mcp.md) connects clients and lists the tools that an agent can call.
- [Agent Studio](studio.md) saves agents that watch part of your data.
- [Chat and follow-ups](chat.md) asks Observer for a dashboard or an answer.
- [Service-account keys](../operate/service-account-keys.md) creates the keys that a bot uses.
