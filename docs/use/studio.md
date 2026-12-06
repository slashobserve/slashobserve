---
title: Agent Studio
description: Save an agent that watches part of your data, give it instructions, a scope, a tool list and budgets per run and per month, run it by hand, and read what it found in its own observation.
---

A saved agent is a standing set of instructions for the Observe Agent.
You write what to watch and what is worth reporting, choose what it may read and which tools it may call, and run it when you want.
A run starts when someone presses **Run now**, or when one of its [triggers](#triggers) wakes it.
This page helps an Editor or an Admin save an agent that watches part of their data, run it, and keep its cost in check.

Each saved agent has one observation, made when you save it and named after the agent.
Its findings land there, and it follows the rules of every [observation](observations.md).

## Before you start

- You need the Editor role to save an agent; an Admin can also run, change and pause another person's agent, and pause every agent.
- The server needs a model for the agent to run, and the model must have a price, or the agent cannot be saved or run, because its budget could not be enforced; see [LLM providers](../connect/llm-providers.md).
- A saved agent reads only what its owner can read, so you need at least one datasource you can read; see [Datasources in the app](../connect/datasources-in-the-app.md).
- A rule trigger needs a Prometheus datasource that holds span metrics.
- To use Agent Studio from a terminal, install the [CLI](cli.md) and sign in; [Manage agents from the API, MCP and the CLI](#manage-agents-from-the-api-mcp-and-the-cli) lists the commands.

## Open Agent Studio

**Agent Studio** is the page that was called Agents, and it has four tabs: **Saved agents**, **Observe Agent**, **Connected agents** and **Service accounts**.
**Saved agents** lists every agent you can see with its owner, state, budget per run, spend this month against its monthly budget, and a **Run now** button where you may run it.
An Admin also sees **Pause all**, and **Resume all** in a note that says when agents are paused by an Admin; everyone sees the note.
An Editor or an Admin sees **New agent**, which opens in **Describe** (see [Describe](#describe)) with **Manual** one click away.
Manual is the form to name the agent, write its instructions, pick datasources, folders and tools, choose who to tell, set a model, an effort and a budget per run and per month, and save it.
With no saved agents, the Saved agents tab shows the Describe composer in place of its list.

An agent's page shows the same fields, its last runs, its triggers with each one's last firing and why a wake was refused, and a link to the observation its findings land in.
The triggers section adds, edits, pauses, resumes and deletes triggers and runs a backtest before you save one.
**Edit**, **Pause**, **Resume**, **Run now** and **Delete** appear only where the server allows them for you.

## Describe

**New agent** has two modes behind a toggle, **Describe** and **Manual**.
**Manual** is the form.
In **Describe** you write what to watch in the one composer, such as "tell me when checkout errors pass 2%", and the Observe Agent returns a draft.
The draft is a card with the agent's name, instructions, who it acts as, the datasources and tools it reads, its triggers as real rules, what it writes to, and its budget per run and per month.
Its **Backtest** replays each rule over the last 7 days, as [Backtest](#backtest) does, and shows how often the agent would have woken and what that would cost.
Nothing is saved and nothing runs until you press **Save agent**.

- **Save agent** saves the agent and its triggers in one step through the same create as the form, which checks everything again.
- **Edit in Manual** opens the form filled with the draft.
  Its triggers are listed under Wakes on, each with a Remove button; a rule whose datasource you took out of the agent is marked and blocks Save until you remove it or add the datasource back.
- **Discard** drops the draft.
- Ask for a change in the composer, such as "check every 5 minutes" or "spend less".
  The next draft has the next number, and a chip names what moved.

The draft picks only datasources, folders and tools you can use, and always has a budget.
A pick you cannot use is dropped and listed on the card.
When an agent you can view already watches the same rule on the same datasources, the card shows that agent instead of a new draft.
**Build a new one anyway** drafts a new agent regardless.
The choice stays with the draft and its changes, so they are not checked again, and it is written to the [audit trail](../reference/audit-queries.md) once, as `build_new` on the `saved_agent.create` event when you save the agent.
Over the CLI that is `observe agents draft --build-new`, then `observe agents create --build-new`.
The check runs after the model has drafted, because only the draft shows the rule, so it costs one model call; the call counts toward the hourly limit it shares with query drafts.

The Describe composer is also the empty state of the Studio home, shown only while there are no saved agents.
With saved agents, the home lists them and has no composer.

Over the API it is `POST /api/v1/saved-agents/draft`, over MCP the `draft_agent` tool, and over the CLI `observe agents draft`.
A server with no model answers `agent_unavailable`.
A request that cannot become an agent answers `cannot_draft` with the reason.

## Run an agent now

Run now starts an ordinary investigation as the owner, with the agent's instructions, datasource scope, model and effort.
Its tool list, folder scope and cost cap hold for that run only; editing the agent later changes none of the runs already waiting.
The run record names the saved agent it ran for, and the finding lands in the agent's observation.
If the agent's observation was deleted, Run now makes a new one with the same name.
Deleting an agent keeps its observation and findings.

## Triggers

A trigger wakes the agent without anyone pressing **Run now**.
An agent has at most 20 triggers, and a workspace at most 200 rule triggers.
There are three kinds.

- **Event**: an event of the kinds you choose in the [activity](activity.md) log, optionally on one dashboard, folder or observation.
  It reads the log as the agent's owner, so it sees only what the owner can see, and it starts from the moment you add it.
  Administrative event types and the wake records of saved agents (`saved_agent.woke`, `saved_agent.wake_refused`) cannot be chosen.
- **Rule**: one signal of one service on a Prometheus datasource that holds span metrics: `error_rate`, `p95_latency_ms` or `request_rate`, compared `above` or `below` a threshold, optionally for a hold time, checked every minute or at the interval you set.
  The server builds every read itself, as the owner, over a short window, and rules on the same datasource and signal share one read.
  A rule is `ok`, `pending` (past the threshold, waiting out its hold), `firing`, `no_data` or `error`.
  `no_data` and `error` never wake the agent.
  A rule wakes the agent once when it starts firing and not again until it has gone back to `ok`.
- **Schedule**: every so many seconds, at least 60.

Every trigger has a **cooldown**, the quiet time after a wake: 30 minutes by default, none for a schedule.

### What a wake does

A wake starts an ordinary run as the owner, the same as **Run now**, with the trigger named on the run.
It checks, in order:

1. The chain of agents waking agents is at most 3 deep, counted from the first wake (`hop_limit`).
   An event written by another agent's run, or the section a rule wake added to its observation, carries that wake's depth.
2. The agent is `active`; a paused, budget-paused, Admin-paused or stopped agent is refused with its state.
3. The trigger's cooldown has passed (`cooldown`).
4. The same cause has not already woken the agent in the last 10 minutes (`duplicate`).
5. The owner can still read the whole scope, the model has a price and the month's budget has room, as for Run now (`stopped_lost_access`, `model_unpriced`, `budget_spent`).

An agent never wakes itself: events on the agent or on its own observation, and events written by one of its own runs, are not delivered to its triggers.

Every wake and every refused wake is recorded on the trigger's history and in the activity log, and each person on the Tell list who can view the agent's observation folder gets an Inbox item, with the reason when it was refused.
A refusal is recorded once for each trigger every 10 minutes or its cooldown, whichever is longer, so a stuck trigger does not fill the log.
A rule wake that is refused leaves the rule `pending` with the same start, so the next check wakes the agent once it can run, if the rule is still past its threshold.
Editing a rule or resuming a paused one ends its open episode, so a breach that carries on wakes the agent again.
A rule wake also adds one section to the agent's observation, headed with the agent and what fired, and closes it with when the rule came back to `ok`.
The agent's finding follows in the same observation.
An agent whose owner has lost access starts nothing: the wake is refused and the agent moves to `stopped_lost_access`.

A create can carry a `triggers` list (at most 20).
The agent and all its triggers are then saved in one step, each trigger checked as a single create would be, and if any is refused nothing is saved.
Over the CLI, `observe agents create --triggers-file triggers.json` takes the same list as JSON.

### Backtest

Before you save a trigger, **Backtest** replays it over the last 7 days and saves nothing.
It reports how often the trigger would have woken the agent, honoring the cooldown, and the model spend that would have cost: an estimate from the average of the agent's last 10 priced runs, and an upper bound from its budget per run.
A rule backtest also shows the series against the threshold.
It reads the same server-built series as a live rule and counts at most 1000 events.

A trigger can also be backtested before its agent exists, which is how a Describe draft shows its rules.
You give the trigger, the datasources the agent would read and its budget per run, and the reads are made as you.
There is no estimate, since the agent has no runs yet, only the upper bound from the budget.
It needs an Editor, saves nothing and starts no run.

### Triggers and a real model provider

On a server whose model provider is not `replay`, a new trigger starts `paused`, so nothing calls a model until a person sets it `active`.
On a `replay` server it starts `active`.
Creating a trigger as `active` on a server with a real provider is refused with a 422; create it paused, then a person turns it on with an update.
Every wake costs what a run costs, so look at the backtest's spend before you turn one on.

## Budgets

The cost of a run is the `cost_usd` the server records for it, and that is the only cost source.
The agent's spend this month is the sum of the runs that finished since the month began in UTC, plus the cost so far of every run still going, whenever it started.
A run whose model had no price is counted at the budget per run it was given, never as zero, so editing the agent's budget later does not change what past runs cost.
A run that is queued or has not made a model call yet holds its budget per run until it has a cost, and Run now counts those holds against what is left of the month.
A run is capped at the smaller of the agent's budget per run and what is left of its monthly budget, so the month's budget is the most the agent's runs can add up to, even when several are started at once.
Run now says when what is left is held by runs still going, and works again when they finish.

When the spend reaches the monthly budget the agent moves to `paused_budget`.
A job checks every minute, and Run now and a worker claiming a queued run check too, so a run over the budget starts nothing and says so: Run now answers 409 `saved_agent_budget_spent`, and a queued run ends as failed with `saved_agent_refused`.
The agent runs again when the month turns, or at once when its owner or an Admin raises its monthly budget above the spend.
Resume does not lift a `paused_budget` agent; only more budget or a new month does.
The workspace's own daily and per-run limits still apply on top of every agent's budgets.

## Pause every saved agent

An Admin can pause every saved agent in the workspace at once, for example when spend is running away.
**Pause all** in Agent Studio, `POST /api/v1/saved-agents/pause-all` and `observe agents pause-all` move every `active` and `paused_budget` agent to `paused_admin`; agents their owners paused and agents stopped for lost access stay as they are.
A person can still press Run now on a `paused_admin` agent; its budgets still apply.
**Resume all**, `POST /api/v1/saved-agents/resume-all` and `observe agents resume-all` return every `paused_admin` agent to `active`, and the budget check then pauses again any that has used its month.
Only an Admin, signed in or with an Admin service-account key, can do this.
There is no MCP tool for it, and no agent or trigger can call it.
Both are written to the audit trail as `saved_agent.pause_all` and `saved_agent.resume_all` with the number of agents they moved.

A run on a paused agent starts nothing and says why: the 409 names the state and the reason, whether the agent is paused, over its monthly budget, paused by an Admin or stopped.

## Manage agents from the API, MCP and the CLI

The API is `/api/v1/saved-agents`: list, create, read, change, pause, resume, run and delete, with `GET /api/v1/saved-agent-tools` listing the tools an owner may allow, and `?agent_id=` giving the list of that agent's owner when an Admin edits someone else's agent.
The MCP tools are `list_saved_agents`, `get_saved_agent`, `draft_agent`, `create_saved_agent`, `update_saved_agent`, `pause_saved_agent`, `resume_saved_agent` and `run_saved_agent`, and for triggers `list_agent_triggers`, `create_agent_trigger`, `update_agent_trigger`, `backtest_agent_trigger` and `list_agent_wakes`.
No MCP tool deletes, and an agent inside a run cannot call any of them.
The trigger routes are `GET` and `POST /api/v1/saved-agents/{id}/triggers`, `POST .../triggers/backtest`, `POST /api/v1/saved-agents/backtest` for an agent that is not saved yet, `PATCH` and `DELETE .../triggers/{trigger_id}` and `GET .../wakes`.
The CLI has `observe agents list`, `get`, `draft`, `create`, `update`, `pause`, `resume`, `run`, `delete`, `pause-all` and `resume-all`; `create` and `update` take `--budget` and `--monthly-budget`.
`observe agents triggers` has `list`, `create`, `update`, `backtest` (without an id and with `--agent-datasource` and `--budget` for an agent that is not saved yet) and `delete`, and `observe agents wakes` lists when triggers woke the agent and why a wake was refused; `triggers create --kind rule --datasource prom --signal error_rate --service checkout --comparison above --threshold 5 --hold 300` adds a rule.
Every create, change, pause, resume, stop, run, delete, budget pause, Pause all or Resume all, trigger change and wake is written to the [audit trail](../reference/audit-queries.md).

## Reference

### What a saved agent holds

- **Name**: unique ignoring case, at most 120 characters.
  Renaming the agent renames its observation.
- **Owner**: the person or the service-account key that saved it.
  A run starts as the owner, so it reads only what the owner can read.
- **Instructions**: what to watch and what is worth reporting.
  They are the prompt of every run.
- **Scope**: the datasources and folders a run may read.
  Empty means everything the owner can read.
  A scope can only hold what the owner can read, and a run narrows every read to it; the agent's own observation stays writable so findings land.
- **Tools**: the tools a run may call, besides `save_finding`, `note_hypotheses` and `list_more_tools`.
  Only investigation tools the owner may call can be listed, and the MCP source tools need a source open to the owner.
  A run that calls a tool outside the list is refused with a plain reason and carries on.
- **Tell**: the people and teams the findings are for.
  A wake of the agent, and a wake that was refused, puts an Inbox item on each of them.
  Each must exist when you add it.
  Someone who is deactivated later stays on the list as unavailable until you take them off.
- **Model and effort**: checked against the models the server allows, like the model of any run.
  Left empty, a run uses the server's default.
  The model must have a price, or the agent cannot be saved or run, because its budget could not be enforced.
- **Budget per run**: the most one run may cost, 1 US dollar by default.
  The server's own limit per run still applies, and the lower of the two ends the run.
- **Budget per month**: the most the agent's runs may cost in a calendar month (UTC), 50 US dollars by default and at most 100000.
  The budget per run may not be above it.
  Agents saved before monthly budgets existed start at 50 US dollars, or at their budget per run when that is higher.
  See [Budgets](#budgets).
- **Activation**: `manual`.
  What wakes the agent by itself is its [triggers](#triggers), which you add on its page.

### States

| State | Meaning |
|---|---|
| `active` | Ready: Run now starts a run. |
| `paused` | Switched off by the owner or an Admin. Run now is refused until it is resumed. |
| `paused_budget` | The agent used its monthly budget. It runs again when the month turns or its budget is raised. |
| `paused_admin` | An Admin paused every saved agent. Only a person's Run now starts it until an Admin resumes them all. |
| `stopped_lost_access` | Stopped because the owner can no longer read a datasource or folder in the scope. |

The server checks the scope when a run is queued and again when a worker claims it.
If the owner lost access in between, the agent moves to `stopped_lost_access` and the run ends as failed with the reason `saved_agent_refused`.
Resume a stopped agent once the access is back, or change its scope; resuming checks the scope again.
The [states reference](../reference/states.md) lists every move.

### Who may do what

Anyone with the Editor role can save an agent.
The owner and Admins can change, pause, resume, run and delete it, and add, change and delete its triggers.
Admins can run another person's agent, and the run still starts as its owner.
Anyone who can view the agent's observation can read the agent; only the owner and Admins see its last runs.

## See also

- [Observations](observations.md) hold an agent's findings.
- [Agents](agents.md) shows the Observe Agent, connected agents and service accounts beside saved agents.
- [Activity](activity.md) records every wake and every refused wake.
- [States](../reference/states.md) lists every move of a saved agent.
- [How the agent builds a dashboard](../concepts/agent.md) explains the tool loop of a run.
