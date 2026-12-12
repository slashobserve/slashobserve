---
title: Agent Studio
description: Save an agent that watches part of your data, give it instructions, a scope, a tool list and budgets per run and per month, run it by hand, and read what it found in its own observation.
---

A saved agent is a standing set of instructions for Observer.
You write what to watch and what is worth reporting, choose what the agent can read and which tools it can call, and run it when you want.
A run starts when someone selects **Run now**, or when one of the agent's [triggers](#triggers) wakes it.
Use this page to save an agent that watches part of your data, run it, and keep its cost in check.
The page is for Editors and Admins.

Each saved agent has one observation, which the server makes when you save the agent and names after the agent.
The agent's answers land there, and the observation follows the rules of every [observation](observations.md).

## Before you start

Make sure you have the following:

- The Editor role, to save an agent.
  An Admin can also run, change, and pause another person's agent, and can pause every agent.
- A model for the server, so the agent can run.
  The model must have a price, or you can't save or run the agent, because its budget couldn't be enforced.
  For more information, see [LLM providers](../connect/llm-providers.md).
- At least one datasource that you can read, because a saved agent reads only what its owner can read.
  For more information, see [Datasources in the app](../connect/datasources-in-the-app.md).
- For a rule trigger, a Prometheus datasource that holds span metrics.
- To use Agent Studio from a terminal, the [CLI](cli.md), installed and signed in.
  [Manage agents from the API, MCP, and the CLI](#manage-agents-from-the-api-mcp-and-the-cli) lists the commands.

## Open Agent Studio

**Agent Studio** is the page that was called Agents.
It lists every agent that you can see: Observer, saved agents, your connected agents, the service accounts that take runs, and A2A agents.
Each row shows the agent's kind, its owner, its state, its last run and, for a saved agent, its spend this month against its monthly budget.
The line under a name says how the agent wakes, with a saved agent's first triggers, when you connected an agent, a service account's role, or an A2A agent's address and what happens to its changes.
**Search agents** finds agents by name, and **Kind**, **Owner** and **State** narrow the list (`q`, `kind`, `owner` and `state` in the address).
The list shows 50 agents per page, and the pager under it sets 50, 100 or 250 (`page` and `page_size` in the address).

A saved agent's row has a **Run now** button where you can run it.
Each row's menu opens the agent and, where the server allows them for you, edits, pauses or resumes a saved agent.
An Admin also sees **Pause all**, and **Resume all** in a note that says when an Admin paused agents.
Everyone sees the note.

An Editor or an Admin sees **New agent**, where you describe the agent to Observer (see [Describe](#describe)).
While Observer is the only agent listed, an Editor or an Admin sees an empty Studio in place of the list.
It asks what your first agent should watch, offers three requests under **Try one** that fill the composer, and shows Observer under **Agents**.
Sending the request from its composer opens **New agent** with the draft on its way.

A saved agent's page is its chat, with no tabs.
Each wake is a message by the agent that reads "Woke on" and the trigger, each **Run now** is a message by the person who pressed it, and each run hangs below its message as a thread digest that opens the run in the centre.
An Editor or an Admin who can read the agent's observation can ask the agent in the composer, which reads "Everyone here" with the agent as the responder.
The top bar shows the state after the name, then **Setup**, **Pause** or **Resume**, **Run now**, and the **Observation** toggle.
The panel on the right is the agent's observation: its pattern summary once the observation has one, and one dated section for each run, newest first, each with **Open run** and, when the same trigger woke the agent before this week, a note such as "3rd time this week, like Tue 10:12".
The section of the open run is highlighted.

**Setup** opens the setup page, which shows the agent's state, whose access it acts with, its model and effort, its version, and:

- what wakes it, its instructions, and its access and limits: datasources, folders, tools, who it tells, model, budgets, and the observation where its answers land;
- **History**, which lists each version of the agent, who made it, and what changed.

On the setup page, **Add trigger** adds a trigger, **Backtest** replays it before you save it, each trigger's switch turns it on or off, and its menu edits or deletes it.
**Edit**, **Pause**, **Resume**, **Run now**, and **Delete agent** appear only where the server allows them for you.

## When the built-in agent is off

The person who runs the server can switch the built-in agent off with `SLASHOBSERVE_BUILTIN_AGENT=off`, and an Admin can switch it off for one workspace in **Settings**, **Agents and models**.
For that person, [Turn the built-in agent off](../connect/llm-providers.md#turn-the-built-in-agent-off) lists what the server stops doing.
This section is for everyone else, who sees these changes in the app, the CLI and the API.

In the web app:

- Agent Studio still lists saved and A2A agents, but their rows open no page and have no **Run now**, because saved agents need the built-in agent.
  The pages for a new, an open or an edited saved agent open Agent Studio instead.
- **Settings** calls the **Agents and models** section **Agents**.
  It keeps everyone's connected agents, the API keys and the run time limit, and it has no providers, models or spend limits.
- The model picker next to a message box is gone, and `@observer` isn't offered when you mention an agent.
- Where Home would offer a message box, it says "The built-in agent is off." with a **Connect an agent** link.
  Home has no **New observation**, and its scope row ends with **All chats**.
  **Settings > Agents** shows the built-in agent as off.
  When the server's variable set it, the switch is read only and names the variable, and when an Admin turned it off for the workspace, an Admin can turn it back on.

In the CLI, `observe agents draft`, `observe models`, `observe models providers` and a prompt that asks for a query with `--ask` print `The built-in agent is off on this server.`
`observe doctor` has a `builtin_agent` row that says `off`, and it skips the `model` check, because there is no model to check.

In the API, `GET /api/v1/me` answers `builtin_agent: false` and `studio: false`.
The routes that need the built-in agent answer `404 agent_off`.
That differs from `503 agent_unavailable`, which means the agent is on but has no model.
An agent that you connected over [MCP](mcp.md) keeps working.

## Describe

Describing is the only way to make an agent in the web app.
**New agent** is a split page: your chat with Observer and its composer on the left, and the draft in a panel on the right.
You write what to watch in the composer, such as "tell me when checkout errors pass 2%", or pick a request under **Try one**, and Observer returns a draft.
Until the first draft, each row of the panel reads "Not set" and **Wakes on** reads "No triggers yet".
On a narrow screen, the draft shows in the chat once Observer makes it.

The draft panel shows the following:

- The agent's name, the draft's number, and that it isn't saved.
- What the agent watches.
- The datasources, folders, and tools it reads.
- Its budget per run and per month.
- Its triggers as real rules, under **Wakes on**.

**Wakes on** replays each trigger over the last 7 days, as [Backtest](#backtest) describes, and shows how often the agent would have woken and the most that would cost.
Pick **Last 24 hours**, **Last 7 days**, or **Last 30 days** and select **Backtest** to replay every trigger over that range.
Nothing is saved and nothing runs until you select **Save agent**.

The panel's header offers these actions:

- **Save agent** saves the agent and its triggers in one step, and the server checks everything again.
- **Discard** drops the draft.

To ask for a change, enter it in the composer, such as "check every 5 minutes" or "spend less".
Observer makes the next draft, with the next number, and names what moved.

The draft picks only datasources, folders, and tools that you can use, and it always has a budget.
The panel drops a pick that you can't use and lists it.
To change an agent's model, effort, or who it tells, edit it after you save it.

Over the API, send the draft's `run_id` as `draft_run_id` to `POST /api/v1/saved-agents`, and nothing else, to create the agent from the stored draft with any edit you made to it.
The server checks it like any create, and only the person who drafted it can use it.

When an agent that you can view already watches the same rule on the same datasources, the chat shows that agent instead of a new draft.
**Build a new one anyway** drafts a new agent regardless.
The choice stays with the draft and its changes, so the server doesn't check them again.
When you save the agent, the server writes the choice to the [audit trail](../reference/audit-queries.md) once, as `build_new` on the `saved_agent.create` event.
Over the CLI, run `observe agents draft --build-new`, and then `observe agents create --build-new`.
The check runs after the model drafts, because only the draft shows the rule, so it costs one model call.
The call counts toward the hourly limit that it shares with query drafts.

The empty Studio has the same composer, and sending from it opens **New agent** with the draft.
Once another agent is listed, Agent Studio shows the list and has no composer.

Over the API, the request is `POST /api/v1/saved-agents/draft`, over MCP the `draft_agent` tool, and over the CLI `observe agents draft`.
The answer backtests each trigger of a new draft, and each trigger a change adds, over the last 7 days, or over `window_seconds` from 1 hour to 30 days, no further back than a rule's datasource keeps data.
A server with no model answers `agent_unavailable`.
A request that can't become an agent answers `cannot_draft` with the reason.

### Draft a change to an agent

A draft can also change an agent you own, or any agent if you're an Admin.
The request starts from the agent as it is, such as "also watch new dashboards" or "spend less", and the draft shows what would move: the fields, the triggers it adds and the triggers it takes away.
Drafting a change saves nothing on the agent, and the agent keeps its version until you apply it.
The draft is kept on a hidden run that no run list, the agent's chat or the Inbox shows, so you can edit it and apply it later; it never expires, and it is deleted with the agent.
A draft also has rows for who the agent tells and which model it uses, which you set by hand.
A trigger whose filter or cooldown changes is taken away and added again, so it starts over, with no rule state or wake history.
A request that would change nothing answers `cannot_draft`.

The `change` also carries `from_version`, `to_version` and `rows`, one for each field or trigger it adds, removes or changes with its value before and after, so the card can read "Version 3 to 4"; an edit to the draft keeps the rows in step.
A change is drafted from one version of the agent, so when the agent changes after that, the server answers `version_conflict` and you draft it again.

Over the API, send `agent_id` with `POST /api/v1/saved-agents/draft`, and over MCP with `draft_agent`.

Applying a drafted change saves it as one new version of the agent, all or nothing: the fields it moves, the triggers it adds and the triggers it takes away.
The server compares the draft with the agent again and checks it as it checks any edit, so an edited draft is fine, as long as it keeps every field and its `remove_triggers` names every trigger it leaves out.
When the agent or one of its triggers changed after the draft was made, the server answers `version_conflict` and you draft it again.
Over the API, send the draft's `run_id`, or the draft itself, to `POST /api/v1/saved-agents/{id}/apply-draft`, and over MCP use `merge_agent_draft`.
To edit a draft first, send the fields to change to `PATCH /api/v1/saved-agents/drafts/{run_id}`; it checks the edited draft as a drafted one is checked and makes no model call.
Applying a draft raises the agent's version, so the same draft can't be applied twice.
Applying works with the built-in agent off.

## Run an agent now

**Run now** starts an ordinary investigation as the owner, with the agent's instructions, datasource scope, model, and effort.
The agent's tool list, folder scope, and cost cap hold for that run only, and editing the agent later changes none of the runs already waiting.
The run record names the saved agent that it ran for, and the answer lands in the agent's observation.
Each agent has one shared chat, made with the agent, and the run answers in a thread of it, under a message that reads "Run now by" and your name, and not in your Chats.
If someone deleted the agent's observation, **Run now** makes a new one with the same name.
Deleting an agent keeps its observation and answers, and deletes its chat with the wakes and run replies in it.

### Runs as threads

`GET /api/v1/saved-agents/{id}/threads` lists the agent's runs as the threads of its shared chat, newest first, for anyone who can view the agent.
Each wake and each **Run now** is one thread, with its root message, its latest run and state, the run's answer, and the number of replies.
A retry answers in the same thread, so the thread shows the retry's state, while a question someone asks in the thread doesn't change it.
While an A2A agent's run waits for an answer, the thread's `question` holds the agent's latest message in it; it is null otherwise.
A thread shows an answer only when it is in the agent's observation, and a run whose answer is kept with Admins shows only to its requester and Admins.
A refused wake has no thread, so it is listed as `not_woken`, with its summary and reason.
`show` narrows the list:

- `all`, the default, lists everything.
- `findings` keeps threads whose run ended with an answer that reports something.
- `quiet` keeps threads whose run succeeded with nothing to report.
- `not_woken` keeps refused wakes.

The list takes `limit`, up to 100, and `cursor`, and answers `next_cursor`.
No MCP tool or `observe` command reads it yet; `list_agent_wakes` and `observe agents wakes` list the wakes.

## Triggers

A trigger wakes the agent without anyone selecting **Run now**.
An agent has at most 20 triggers, and a workspace has at most 200 rule triggers.
There are three kinds of trigger:

- **Event**: an event of the kinds that you choose in the [activity](activity.md) log, optionally on one dashboard, folder, or observation.
  The trigger reads the log as the agent's owner, so it sees only what the owner can see, and it starts from the moment you add it.
  You can't choose administrative event types or any `saved_agent.` event, such as the wake records `saved_agent.woke` and `saved_agent.wake_refused`.
- **Rule**: one signal of one service on a Prometheus datasource that holds span metrics.
  The signal is `error_rate`, `p95_latency_ms`, or `request_rate`, compared `above` or `below` a threshold, optionally for a hold time, and checked every minute or at the interval you set.
  The threshold is in the signal's unit: `error_rate` is a percent, so `5` means 5%, `p95_latency_ms` is milliseconds, and `request_rate` is requests per second.
  The server builds every read itself, as the owner, over a short window, and rules on the same datasource and signal share one read.
  A rule is `ok`, `pending` (past the threshold, waiting out its hold), `firing`, `no_data`, or `error`.
  The states `no_data` and `error` never wake the agent.
  A rule wakes the agent once when it starts firing, and not again until it has gone back to `ok`.
- **Schedule**: every so many seconds, at least 60.

Every trigger has a **cooldown**, which is the quiet time after a wake.
The default is 30 minutes, and none for a schedule.

### What a wake does

A wake starts an ordinary run as the owner, the same as **Run now**.
The run answers in a thread of the agent's shared chat, under a wake message that carries the wake's summary, and the agent's page shows that thread as a digest.
A refused wake posts nothing in the chat.
The run's `trigger` reads the kind of the trigger that woke it (`schedule`, `event` or `rule`), where **Run now** reads `person`, and the trigger's wake history (`GET /api/v1/saved-agents/{id}/wakes`) names the run.
The server checks the following, in order:

1. The built-in agent is on for the workspace (`builtin_agent_off`).
   The trigger job does not evaluate a workspace with it off, and it moves each event cursor and schedule past the time spent off, so a turn back on replays no missed wake.
2. The chain of agents waking agents is at most 3 deep, counted from the first wake (`hop_limit`).
   An event that another agent's run wrote, or the section that a rule wake added to its observation, carries that wake's depth.
3. The agent is `active`.
   The server refuses a paused, budget-paused, Admin-paused, or stopped agent with its state.
4. The trigger's cooldown has passed (`cooldown`).
5. The same cause hasn't already woken the agent in the last 10 minutes (`duplicate`).
6. The owner can still read the whole scope, the model has a price, and the month's budget has room, as for **Run now** (`stopped_lost_access`, `model_unpriced`, `budget_spent`).

An agent never wakes itself.
The server doesn't deliver events on the agent or on its own observation, or events that one of its own runs wrote, to its triggers.

The server records every wake and every refused wake on the trigger's history and in the activity log.
Each person on the Tell list who can view the agent's observation folder gets an Inbox item when the server refuses a wake, with the reason.
A wake that woke the agent tells them only when its run ends with a finding that reports something; a run that finds nothing wrong, or saves no finding, tells nobody.
The server records a refusal once for each trigger every 10 minutes or its cooldown, whichever is longer, so a stuck trigger doesn't fill the log.

A rule wake that the server refuses leaves the rule `pending` with the same start.
The next check then wakes the agent once it can run, if the rule is still past its threshold.
Editing a rule or resuming a paused one ends its open episode, so a breach that carries on wakes the agent again.

A rule wake also adds one section to the agent's observation, headed with the agent and what fired, with a link to the run it started, and closes the section with when the rule came back to `ok`.
If you resume the trigger or edit its rule while the rule is still firing, the section closes with that reason instead.
The agent's answer follows in the same observation.
When the agent's owner has lost access, the agent starts nothing: the server refuses the wake and moves the agent to `stopped_lost_access`.

A create can carry a `triggers` list (at most 20).
The server then saves the agent and all its triggers in one step, checking each trigger as a single create would, and if it refuses any trigger, it saves nothing.
Over the CLI, `observe agents create --triggers-file triggers.json` takes the same list as JSON.

### Backtest

Before you save a trigger, **Backtest** replays it over the last 7 days and saves nothing.
It reports how often the trigger would have woken the agent, honoring the cooldown, and the model spend that would have cost.
The spend has two figures: an estimate from the average of the agent's last 10 priced runs, and an upper bound from its budget per run.
A rule backtest also shows the series against the threshold.
It reads the same server-built series as a live rule and counts at most 1000 events.
The API, `backtest_agent_trigger` and `observe agents triggers backtest` take a window from 1 hour to 30 days, 7 days by default.
When a rule's series starts later than the window, as when its datasource keeps less data, the backtest starts where the series does.
A rule over more than 7 days is read at coarser steps, up to 21 minutes for 30 days, and an event count stopped at 1000 starts at the oldest event it counted.

You can also backtest a trigger before its agent exists, which is how a draft on **New agent** shows its rules.
You give the trigger, the datasources that the agent would read, and its budget per run, and the server makes the reads as you.
There is no estimate, because the agent has no runs yet, only the upper bound from the budget.
This kind of backtest needs an Editor, saves nothing, and starts no run.

### Triggers and a real model provider

On a server whose model provider isn't `replay`, a new trigger starts `paused`, so nothing calls a model until a person sets it `active`.
On a `replay` server, a new trigger starts `active`.
The server refuses with a 422 a request that creates a trigger as `active` on a server with a real provider.
Create the trigger paused, and then a person turns it on with an update.
Every wake costs what a run costs, so check the backtest's spend before you turn a trigger on.

## Budgets

The cost of a run is the `cost_usd` that the server records for it, and that is the only cost source.
The agent's spend this month is the sum of the runs that finished since the month began in UTC, plus the cost so far of every run still going, whenever it started.
The server counts a run whose model had no price at the budget per run it was given, never as zero, so editing the agent's budget later doesn't change what past runs cost.

A run that is queued or hasn't made a model call yet holds its budget per run until it has a cost.
**Run now** counts those holds against what is left of the month.
A run is capped at the smaller of the agent's budget per run and what is left of its monthly budget, so the month's budget is the most that the agent's runs can add up to, even when several start at once.
**Run now** says when runs still going hold what is left, and works again when they finish.

When the spend reaches the monthly budget, the agent moves to `paused_budget`.
A job checks every minute, and **Run now** and a worker that claims a queued run check too.
A run over the budget starts nothing and says so.
Once the agent is `paused_budget`, **Run now** returns 409 `invalid_transition` with the state and the reason.
If the agent is still `active` when its spend reaches the cap, **Run now** returns 409 `saved_agent_budget_spent`.
A queued run ends as failed with `saved_agent_refused`.

The agent runs again when the month turns, or at once when its owner or an Admin raises its monthly budget above the spend.
Resume doesn't lift a `paused_budget` agent: only more budget or a new month does.
The workspace's own daily and per-run limits still apply on top of every agent's budgets.

## Pause every saved agent

An Admin can pause every saved agent in the workspace at once, for example when spend is running away.
The following actions do it:

- **Pause all** in Agent Studio, `POST /api/v1/saved-agents/pause-all`, and `observe agents pause-all` move every `active` and `paused_budget` agent to `paused_admin`.
  Agents that their owners paused and agents that stopped for lost access stay as they are.
- **Resume all**, `POST /api/v1/saved-agents/resume-all`, and `observe agents resume-all` return every `paused_admin` agent to `active`.
  The budget check then pauses again any agent that has used its month.

A person can still select **Run now** on a `paused_admin` agent, and its budgets still apply.
Only an Admin, signed in or with an Admin service-account key, can pause or resume every agent.
There is no MCP tool for it, and no agent or trigger can call it.
The server writes both actions to the audit trail as `saved_agent.pause_all` and `saved_agent.resume_all` with the number of agents that they moved.

While an Admin has the built-in agent off for the workspace, every `active`, `paused_budget` and `paused_admin` agent reads `paused_admin` with `state_reason` `builtin_agent_off`.
`GET /api/v1/agents` and the `state` filter of both lists, and `observe agents list --state`, use the same reading.
The server stores nothing for this, so an agent that its owner paused stays `paused`, an Admin's **Pause all** is still there, and turning the built-in agent back on returns each agent to its own state.
**Run now** answers 409 `builtin_agent_off`, and no trigger wakes an agent.

A run on a paused agent starts nothing and says why.
The 409 names the state and the reason, whether the agent is paused, over its monthly budget, paused by an Admin, or stopped.

## Add an A2A agent

An Admin can add an outside agent that speaks A2A 1.0 from its agent card.
In Agent Studio, choose **Connect an agent**, then **A2A agent**, and enter the card URL, the sign-in, the role and what happens to its changes.
After **Add agent**, the panel shows the card the server read: its name, interface and skills.
Agent Studio lists them with their state, and an agent's page shows its connection; **Edit** there changes it, rotates its secret or reads its card again.
When you edit it, a secret field that reads "Stored" keeps the stored secret while you leave it empty.
From the API, send `protocol: a2a` and `card_url` to `POST /api/v1/saved-agents`, or run `observe agents add --a2a <card url>`.
The card URL can be the card itself or the agent's base URL, where the server reads `/.well-known/agent-card.json`.

To read a card before adding the agent, an Admin sends `card_url`, and `allow_private` for an agent on a private network, to `POST /api/v1/saved-agents/a2a-card`.
It answers the card's name, description, binding, endpoint, whether it streams and its skills, under the same allowlist and address rules as adding the agent, and saves nothing.

The server fetches the card through the outbound domain allowlist and keeps the first interface over `JSONRPC` or `HTTP+JSON`.
The agent's name defaults to the name on its card.
An A2A agent takes these settings:

- `auth_kind`: `bearer`, `api_key` or `oauth2_client_credentials`, or none.
  `api_key` and `oauth2_client_credentials` need a matching scheme on the card.
- `secret`, and `client_id` for OAuth.
  The server seals the secret with the workspace's data key and never returns or logs it.
- `role`: the role the agent acts with when it reads and writes through the server's MCP tools, `viewer` by default.
  A run's token never acts with more than the role of the person the run acts for.
- `write_mode`: `direct` saves its dashboard changes at once, and `propose` (the default) proposes them.
- `allow_private`: lets the server reach the agent at a private address or over plain `http`.

It also takes the datasource and folder scope, the Tell list and the triggers of a saved agent, and it can be paused, resumed and paused with every agent.
It takes no instructions, tools, model, effort or budget, because it runs on its own service.
A workspace has at most 20 A2A agents.
Only an Admin adds, changes or removes one, and no MCP tool adds, changes, pauses or resumes one or adds or changes its triggers: those tools answer `a2a_agent_admin_only`.

When the server can't use a card, the add answers 422 with one of these codes: `a2a_card_unreachable`, `a2a_card_refused`, `a2a_card_invalid`, `a2a_no_supported_binding` or `a2a_auth_not_offered`.
A change to `card_url`, `allow_private` or the credential, or `refresh_card`, fetches the card again.
When the new card sends a stored credential to another host (its endpoint, or its token URL for OAuth), the change answers 422 `a2a_secret_needed` unless it carries the secret again or clears `auth_kind`.
To rotate an OAuth secret, send only `secret`; the stored `client_id` is kept.

### Runs of an A2A agent

**Run now** and a trigger's wake start an A2A agent's run like any saved agent's, as its owner and in its observation, with no model price or budget to check.
A Run now asks with the prompt `Run now`, and a wake with what woke the agent.

Within about 30 seconds the server hands the run to the agent in one A2A message.
The message's `contextId` is the run's thread, its text is the prompt, and its data parts are the run's input (`run_input.v1`) and an MCP session (`mcp_session.v1`).
The session is the server's `/mcp` address and a run token that acts as the person who asked, with the lower of their role and the agent's `role`, reaches only that run and ends with it.
The agent works the run through the server's MCP tools and saves its finding, proposal or version there; nothing it writes in its own task reaches the product.

The server follows the agent's task in the way its card offers, and keeps the run going while the task is submitted or working.
When the card says the agent streams, the server sends the run with `SendStreamingMessage` and follows the task's status updates as they come.
When the card says the agent sends push notifications, the message carries a push config for `/a2a/push/<workspace id>/<run id>` under `SLASHOBSERVE_PUBLIC_URL`, with a bearer token that only this run accepts.
The server answers a push without that run's current token with 401, ignores a push it has applied in the last few minutes, and limits each sender to 600 pushes a minute on each server.
A sender whose pushes fail that check 30 times in a minute is refused for the rest of the minute, so pushes with a wrong token can't use up the 6000 pushes a minute that the fleet accepts in all.
Otherwise, or when the stream ends early or the agent refuses the push config, the server asks the agent how its task stands every 15 seconds.
A streamed or pushed run is still checked about once a minute, so a lost update never leaves it waiting.
For pushes to arrive, the agent must reach `SLASHOBSERVE_PUBLIC_URL`.

A run with a time limit ends with `run_timeout` when the limit passes, whatever its task's state.
When the task completes, the run ends as `finish_run` ends it: it succeeds only if the agent saved a finding, a proposal or a version.
A task that fails, is rejected or is canceled by the agent fails the run with `agent_failed` and the agent's message, and a task that asks for credentials fails it with `a2a_auth_required`.

A task that asks for input parks the run in `input_required`, which reads as running, releases its lease and slot, and posts the agent's question in the run's thread of the agent's chat.
Someone who may run the agent answers in that thread, in the run's page or with `POST /api/v1/chats/{id}/messages` and the thread's `thread_id`.
The answer queues the same run again and goes to the agent as a reply to the same task, then the run is followed as before.
Cancelling a parked run, or deleting the agent, cancels the agent's task.
A run started by a mention in a comment thread on a dashboard or an observation block asks in that thread the same way: the agent's question is a message in the thread, and a reply from someone who may run the agent answers it instead of starting a run.
The thread's `agent` carries `asking: true` while a run waits in it, and the web composer then reads "Your reply answers the agent's question" and sends with "Send answer".
A reply from someone who may not run the agent is saved without an answer and carries the `agent_not_yours` refusal.
A parked run does not expire, and a run with no thread of its own to ask in still fails with `agent_failed` when its task asks for input.

When the agent does not answer the handoff within a few seconds, the run fails with `agent_failed` rather than being sent again, since the agent may have taken it.
When the agent no longer knows the task, the run fails with `agent_failed`; any other error from the agent leaves the run to the next check.

When a person cancels the run, the server cancels the task and the run ends `canceled`.
An A2A agent holds at most 10 runs at once, and the next run waits until one of them ends.
When the server can't reach the agent, it moves the agent to `unreachable` and the run waits for it.
The server reads the card of an unreachable agent about once a minute and moves the agent back to `active` once the card answers.
A run that no agent takes within 10 minutes fails with `agent_unavailable`.
Deleting an A2A agent fails its unfinished runs with `agent_unavailable`, or ends them `canceled` when someone already asked to cancel them, and the server asks the agent to cancel their tasks.
While the built-in agent is off for the workspace, an A2A agent's runs are refused like every saved agent's.

## Agent versions

A saved agent has a version.
It starts at 1, and it rises by one each time someone changes the agent's definition: its name, instructions, scope, tools, who it tells, model and effort, or either budget, or when a trigger is added or removed.
Pausing, resuming, running and switching a trigger on or off don't change it.
For an A2A agent, a change to its card or connection settings, or `refresh_card`, also raises it, and its definition shows `secret_set`, never the secret.

`GET /api/v1/saved-agents/{id}/versions`, the `list_agent_versions` tool and `observe agents versions` list the changes, newest first.
Each one names who made it and when, which fields changed, and the whole definition before and after, with its triggers.
Anyone who can see the agent can read them, and anyone else gets 404.
The list pages by offset and reports `total_count`.
Versions are listed by their number, newest first.
Two edits at once to different fields both apply, and each is its own version; the same edit twice at once is one version.

An agent's setup page lists them under **History**, with version 1 when the agent was created.
The server reads the list from the `saved_agent.update` events of the [audit trail](../reference/audit-queries.md), so a change goes when the audit retention removes its event.
A change made before versions were kept still shows, with its changed fields but without a version number, a before, or an after.

## Manage agents from the API, MCP, and the CLI

The API is `/api/v1/saved-agents`: list, create, read, change, pause, resume, run, and delete.
The `GET /api/v1/saved-agent-tools` request lists the tools that an owner can allow.
When an Admin edits someone else's agent, `?agent_id=` gives the list of that agent's owner.

`list_saved_agents` takes `state`, `limit` and `cursor`, and answers `next_cursor` and `total_count`, the number of agents that match.
The MCP tools for agents are `list_saved_agents`, `get_saved_agent`, `draft_agent`, `create_saved_agent`, `update_saved_agent`, `merge_agent_draft`, `pause_saved_agent`, `resume_saved_agent`, and `run_saved_agent`.
The MCP tools for triggers are `list_agent_triggers`, `create_agent_trigger`, `update_agent_trigger`, `backtest_agent_trigger`, and `list_agent_wakes`.
The MCP tool for versions is `list_agent_versions`.
No MCP tool deletes, and an agent inside a run can't call any of them.
A run started over the API, with `run_saved_agent` or with `observe agents run --json` answers its `chat_id` and `thread_id`, and each wake that woke the agent lists its `thread_id`.

The agent's owner, Admins and anyone who can read the agent's observation can ask a question at the top level of the agent's chat, with `POST /api/v1/chats/{id}/messages` or `post_message`.
The question runs as the person who asks, with Observer and not with the agent, so it counts against Observer and not the agent's budget.
The agent's instructions and scope are the run's definition, the answer appears inline in the chat, and nothing is added to the person's Chats list.
The run needs Comment on the agent's observation, and with the built-in agent off the post answers 503 `agent_unavailable`.

The trigger routes are:

- `GET` and `POST /api/v1/saved-agents/{id}/triggers`.
- `POST .../triggers/backtest`.
- `POST /api/v1/saved-agents/backtest`, for an agent that isn't saved yet.
- `POST /api/v1/saved-agents/a2a-card`, which reads an A2A agent's card without adding it.
- `PATCH` and `DELETE .../triggers/{trigger_id}`.
- `GET .../wakes`.
- `GET .../threads`, the runs as threads of the agent's chat.
- `GET /api/v1/saved-agents/{id}/versions`.

The CLI has the following commands:

- `observe agents list`, `get`, `draft`, `create`, `add`, `update`, `pause`, `resume`, `run`, `delete`, `pause-all`, and `resume-all`.
  The `create` and `update` commands take `--budget` and `--monthly-budget`.
- `observe agents triggers` with `list`, `create`, `update`, `backtest`, and `delete`.
  For an agent that isn't saved yet, run `backtest` without an id and with `--agent-datasource` and `--budget`.
- `observe agents wakes`, which lists when triggers woke the agent and why a wake was refused.
- `observe agents versions`, which lists the changes made to the agent's definition.

The following example adds a rule:

```sh
observe agents triggers create --kind rule --datasource prom --signal error_rate --service checkout --comparison above --threshold 5 --hold 300
```

The server writes every create, change, pause, resume, stop, run, delete, budget pause, Pause all or Resume all, trigger change, and wake to the [audit trail](../reference/audit-queries.md).

## Reference

### What a saved agent holds

A saved agent has the following fields:

- **Name**: unique ignoring case, at most 120 characters.
  Renaming the agent renames its observation.
- **Owner**: the person or the service-account key that saved the agent.
  A run starts as the owner, so it reads only what the owner can read.
- **Instructions**: what to watch and what is worth reporting.
  They are the prompt of every run.
- **Scope**: the datasources and folders that a run can read.
  Empty means everything that the owner can read.
  A scope can hold only what the owner can read, and a run narrows every read to the scope.
  The agent's own observation stays writable so answers land.
- **Tools**: the tools that a run can call, besides `save_answer`, `note_hypotheses`, `list_more_tools`, `react`, `unreact`, and `whats_changed`.
  You can list only investigation tools that the owner can call, and the MCP source tools need a source that is open to the owner.
  A run that calls a tool outside the list gets a refusal with a plain reason and carries on.
- **Tell**: the people and teams that the answers are for.
  A wake of the agent, and a wake that the server refused, puts an Inbox item on each of them.
  Each must exist when you add it.
  Someone who is deactivated later stays on the list as unavailable until you take them off.
- **Model and effort**: checked against the models that the server allows, like the model of any run.
  When you leave them empty, a run uses the server's default.
  The model must have a price, or you can't save or run the agent, because its budget couldn't be enforced.
- **Budget per run**: the most that one run can cost, 1 US dollar by default.
  The server's own limit per run still applies, and the lower of the two ends the run.
- **Budget per month**: the most that the agent's runs can cost in a calendar month (UTC), 50 US dollars by default and at most 100000.
  The budget per run can't be above it.
  Agents saved before monthly budgets existed start at 50 US dollars, or at their budget per run when that is higher.
  For more information, see [Budgets](#budgets).
- **Activation**: `manual`.
  What wakes the agent by itself is its [triggers](#triggers), which you add on its page.

### States

The following table lists the states of a saved agent.

| State | Meaning |
|---|---|
| `active` | Ready: **Run now** starts a run. |
| `paused` | Switched off by the owner or an Admin. **Run now** is refused until someone resumes the agent. |
| `paused_budget` | The agent used its monthly budget. It runs again when the month turns or its budget is raised. |
| `paused_admin` | An Admin paused every saved agent. Only a person's **Run now** starts the agent until an Admin resumes them all. |
| `stopped_lost_access` | Stopped because the owner can no longer read a datasource or folder in the scope. |
| `unreachable` | An A2A agent whose card or endpoint stopped answering. The server makes it active again when it answers, and an Admin can resume it to try again. |

The server checks the scope when a run is queued and again when a worker claims it.
If the owner lost access in between, the agent moves to `stopped_lost_access` and the run ends as failed with the reason `saved_agent_refused`.
Resume a stopped agent once the access is back, or change its scope, and resuming checks the scope again.
The [states reference](../reference/states.md) lists every move.

### Who can do what

Anyone with the Editor role can save an agent.
The owner and Admins can change, pause, resume, run, and delete the agent, and add, change, and delete its triggers.
Admins can run another person's agent, and the run still starts as its owner.
Only Admins can add, change, pause, resume and delete an A2A agent.
Only Admins can retry, re-run, continue or apply an A2A agent's run, and anyone else gets `assignee_unavailable`.
Anyone who can view the agent's observation can read the agent and its chat, which shows only the runs they can read.
Only the owner and Admins get the agent's last runs in its `runs` field.

## See also

- [Observations](observations.md) hold an agent's answers.
- [Agents](agents.md) describes the pages of Observer, connected agents, and service accounts.
- [Activity](activity.md) records every wake and every refused wake.
- [States](../reference/states.md) lists every move of a saved agent.
- [How the agent builds a dashboard](../concepts/agent.md) explains the tool loop of a run.
