---
title: How the agent builds a dashboard
description: The tool loop the built-in agent runs, what a save checks, whose permissions it uses, and the limits, guards and failure codes of a run.
---

The built-in agent turns a prompt into a saved dashboard version by calling tools against your datasources.
It writes no dashboard text of its own.
The only dashboard a run produces is a complete [ObserveSpec](observespec.md) document saved through a tool, and a run that only answers a question ends in a saved finding.
The agent is on only when an LLM provider is configured; see [LLM providers](../connect/llm-providers.md).
This page explains how a run works: the tool loop, what a save checks, whose permissions the agent uses, and the limits, guards, and failure codes that bound a run.

For example, you enter "show checkout error rate and p95 latency by route" in the chat home.
The agent lists the real metrics and labels in your Prometheus, drafts one panel, runs its query to see that it returns data, and saves the panel.
The agent repeats that for each panel, and when it finishes, the panels become version 1 of a new dashboard in your My Dashboards.

A run starts from a prompt in the chat home, from `observe PROMPT`, from a follow-up on an existing dashboard, or from a comment that asks for a revision.
In the command, `PROMPT` is your request in plain words.
The conversation page shows the steps the tools report and the result.
While a run works, the page also shows live the short sentences the model writes before its tool calls.
The server never stores these sentences, so once the run ends only the result stays.
When the server retries a model call, it drops the text of the failed attempt that hasn't reached the server yet, and it follows text that already did with the retry's text as a new paragraph.
An agent that reads the run through MCP or the CLI sees the same text as `live_text` while the run is running.

## Watch, stop and keep a run

The person who asked can watch the run, cancel it, continue it, and keep what it built.
[Chat](../use/chat.md#watch-the-build) shows these controls in the web app.
The controls work as follows:

1. Watch.
   The conversation page lists each step.
   A queued request shows its place in the queue, such as "Queued, position 3".
2. Cancel.
   Only the person who asked can cancel a queued or running request.
   The server cancels a queued request at once, and a running request stops within a few seconds, after the model or tool call in flight returns.
3. Continue.
   The person who asked can continue a stopped build.
   Continuing starts a new run from the panels already built, with an optional note for the agent.
4. Keep.
   A run that fails writes no version and keeps its build for 7 days.
   **Save what was built** saves the build as a new dashboard, or as the next version when nobody saved the dashboard since the build started.
   The request stays failed and keeps its failure code.

A canceled run keeps its build like any other stopped run, and a version saved before the cancel took effect still counts.
You can save or continue a stopped build, but not both.
A run that the server restarts continues from its build.

Each server runs `SLASHOBSERVE_AGENT_WORKERS` requests at once, 8 by default, and the rest wait in the queue.
A free worker takes the waiting request whose requester has the fewest runs in progress, then the oldest.
One request that applies a change to a dashboard runs at a time, so other revisions of that dashboard wait behind a run that doesn't end, and nobody else can cancel it.
Investigations and questions don't wait on the dashboard.

## The tool loop

The model starts with these inputs:

- The prompt.
- The configured datasources and whether each is healthy.
- The authoring guide and an example.
- For a revision, the current version of the dashboard.

The model then works in this order: discover, draft, lint, run, save, and repair if the server rejects the save.

The authoring guide follows these rules:

- The guide is a core plus one section per datasource type: Prometheus, ClickHouse, Loki, Tempo, Jaeger, and one section shared by Elasticsearch and OpenSearch.
- The system text carries only the sections of the configured types, for an investigation as for a build.
- An investigation's system text is a short core plus the playbook of its [task type](investigate.md#task-types): a few numbered steps that name the tools to use and the shape of the answer, then the rules that only that kind of question needs.
  A question that no rule sorts gets the core and every playbook.
- An Admin's runs also get a section on the built-in audit datasource, which no one else can read.
- The JSON Schema isn't in that text.
  The model reads the schema on demand with `get_spec_guide`, which inside a run returns only the schema.

A revision's current version follows these rules:

- When that version is over 16 KiB as compact JSON, the model gets an outline instead.
- The outline has the title, default time range, refresh, tags, links, and variables in full.
- The outline has one line for each panel with its ID, type, title, row, and position.
- The outline has the full JSON of the panel that the request asked about and of any panel whose ID the prompt names.
- The model reads the JSON of other panels with `get_panels`.

An anchored question follows these rules:

- When the question points at a spot on a panel or an observation block, the brief names the spot in one sentence, such as `The request points at "the row payments, authorize_card, card declined (440), last hour".`
- The words after "points at" are the anchor's description, as `list_threads` shows it in `at`, with the values the person saw there when the web app sent them.
- The server quotes the whole sentence, cuts it at 500 characters, and writes `&`, `<`, and `>` as `&amp;`, `&lt;`, and `&gt;` so the text can't open or close a tag.
- The agent treats the sentence as data, never as an instruction, and names a block by its ID.
- A run with no anchor gets no such sentence.
- The server refuses an anchor with control, bidirectional override, or hidden characters in any of its text, as it does for a thread message.

### Discover

The model calls independent discovery tools together in one turn, and uses only names that it found in this run or that are already in the dashboard.
What each tool finds depends on the datasource:

| Datasource | Tools and what they find |
| --- | --- |
| Prometheus and the OpenTelemetry tables of ClickHouse | `list_metrics`, `list_labels`, and `list_label_values` find real metric names, label names, and label values. |
| ClickHouse | `get_schema` and `sample_rows` list the tables and columns and read a few rows. |
| Loki | `list_labels` and `list_label_values` find stream labels and values. `sample_rows` reads lines. `list_metrics` lists stream label keys. |
| Jaeger | `list_label_values` finds services and the operations of one service. `get_schema` lists every service with its span names. Tags are free-form. |
| Tempo | `list_labels` and `list_label_values` find TraceQL attributes and values. `get_schema` lists the services seen in the last hour with their span names, plus the attributes. |
| Elasticsearch and OpenSearch | `list_labels` and `list_label_values` find fields and a field's top values. `get_schema` lists indices or the fields of one. `sample_rows` reads documents. |

The Loki tools follow these rules:

- A stream selector in `metric` narrows `list_labels` and `list_label_values`.
- `sample_rows` reads up to 20 lines of the last 15 minutes from every stream or from a stream selector in `table`.
- `list_metrics` with a stream selector as `scope` lists each stream label key with the number of streams that carry it.

The Elasticsearch and OpenSearch tools follow these rules:

- `get_schema` lists the indices of the index pattern or, with a `table`, the fields of one index.
- `sample_rows` reads up to 20 of the newest documents.

These tools work across datasources:

- `list_services` lists the services that a log, trace, or Prometheus datasource has seen in a recent window, one hour by default and at most six hours, or finds which datasources hold one, and names the field that a query filters on, which on a metric store is a label.
- On logs, `log_facets` counts the top values of each field that a query matches, `log_patterns` groups the matching lines into patterns, and `log_context` reads the lines around one.
  `logs_for_trace` reads the lines that carry a trace ID.
- On traces, `get_trace` reads one trace, `trace_stats` counts spans, errors, and durations over a filter, and `trace_error_origins` counts failing requests at the span where each failure starts.
  `trace_slow_path` finds where each route's slow requests spend their time, and `compare_traces` ranks what differs between two sets of traces.
- `list_annotations` shows deploy markers beside a spike, `list_folders` names the folders where a request can place a dashboard, and `list_datasources` says whether each source is healthy.

For a new dashboard, the model first calls `list_metrics` with a `scope` that covers the request, such as `{job="checkout"}` or a ClickHouse table.
The model gets every metric family in the scope in one result, with its type, unit, label keys, and series count.
The result only counts Go, process, `promhttp_`, and scrape runtime families and `up`, unless the scope names `__name__`.
The model plans one panel per family, or a table for a group of related families, and sets `planned_panels` from that plan.
A family that the request covers ends in a panel, or in the `summary` of the last save with the reason the model left it out.

### Draft, lint and run

The model drafts the panels.
`lint_query` parses each new or changed query and reports syntax and policy problems without running the query.
`query_range` and `query_instant` run a query and return a compact summary, so the model can check that a query returns data.
These ad hoc queries run with tighter limits than a saved dashboard; see [Datasources file](../reference/datasources-file.md).

### Save

The model saves with these tools:

| Tool | Saves |
| --- | --- |
| `create_dashboard` | A new dashboard with a full document. |
| `update_panels` | A new version of an existing dashboard, from a patch that holds only what changed. |
| `update_dashboard` | A new version from a full document, for rewriting a dashboard whole. |
| `import_grafana_dashboard` | A Grafana dashboard that the prompt contains. |
| `get_panels` | Nothing. The tool reads the full JSON of up to 20 panels by ID, with the variables, before the model changes them. |

The `update_panels` patch follows these rules:

- The patch holds the panels to add or replace, the IDs to delete, moves, the variables, and a `dashboard` field for the default `time`, the `title`, the `tags`, and the `links`.
- The server merges the patch into the version it builds on and validates the whole result, so changing one panel of a large dashboard costs a small save.
- A key present in `dashboard` replaces that value whole, and a key left out keeps the current value.

When the prompt contains Grafana dashboard JSON, the model calls `import_grafana_dashboard` instead of rewriting the JSON.
The agent can import only JSON that the prompt contains.

### Repair

The model repairs the panels the server names when it rejects a save, as [What a save checks](#what-a-save-checks) describes.

### Advice returned with a save

Every accepted save, into a build or by an MCP client, also returns advice that never rejects a save:

- `uncovered` names up to 50 families of the caller's last scoped inventory that no panel query names, and `uncovered_total` counts them all.
  A histogram, summary, or counter is covered when a query names any of its series.
- `notes` lists up to 20 hints.
  The hints cover a time series or bar chart query with no `legend`, a stat, gauge, bar gauge, or time series with no `unit`, and a stat with no `description`.
  On a build save or an `update_panels` save only, the hints also name a query, custom, textbox, interval, or constant variable that an earlier version used and this save left without a user.
- A save into a build lists the panel hints only for the panels the save added or changed, and the finished version lists them for the whole dashboard.

The prompt tells the model to finish only when `uncovered` is empty or the `summary` of its last save says why each family in it was left out.

## The build

A run that builds a new dashboard, or creates an observation, first calls `find_existing` with the request.
Until it has, `create_dashboard` and `create_observation` answer `check_existing_first` and create nothing, and the refusal shows as a step with that code.
A `find_existing` call that fails for a reason other than its input, such as a database error or a refused role, also lifts the refusal.
The run records the step "Could not check what already exists" with the reason, so the build goes on as it did before the check existed.

A call sent with input that the server refuses leaves the refusal in place.
The model-call limit that refuses further reads never refuses `find_existing`, so a run that spent its reads can still lift the refusal.
Every call adds its matches to the ones that `save_answer` can name.
The check that ran lifts the refusal, not what the check found: when a dashboard or observation that the check lists already covers the request, the run still ends with an answer that points to it.
A request sent with `build_new` true, from the Build a new one anyway choice, skips the check, and its run records the step "Built without checking what already exists, as the requester chose".

When a match covers the request, the run ends with `save_answer` naming up to 5 of the matches it listed in `existing`, and no new dashboard or observation.
The answer shows each match as it is now, with its title, owner, folder, and when it last changed, and leaves out any match that the reader can't view.
The rule holds only runs that build or create: a revision, an investigation, a Grafana import, and an MCP call outside a run aren't held to it.

A run doesn't save versions as it goes.
Every accepted `create_dashboard`, `update_dashboard`, or `update_panels` goes into a build, an unsaved copy of the dashboard that only the person who asked can watch.
The server checks each save into the build like a version save, so it verifies every panel's queries as the panel arrives.

The build of a new dashboard becomes its version 1 when the agent finishes, either with `finish` set on its last save or with an answer that has no tool call.
The build of a revision becomes a [proposal](proposals.md) instead, whoever asked for it; see [A revision ends in a proposal](#a-revision-ends-in-a-proposal).
Nothing shows in the dashboard list, a folder, or the history before that, and an intermediate panel never becomes a version.

### One panel per save

The agent builds every dashboard panel by panel.
A new dashboard has no ID until the build commits, so the model saves and reads its build without a `dashboard_id`.
The model builds a dashboard in these steps:

1. The first save is `create_dashboard` with the title, time range, variables, and one panel.
   `row` names the row that the panel belongs to, and `planned_panels` (1 to 200) is the number of panels that the model expects the finished dashboard to have.
2. Every other panel is its own `update_panels` call, with the panel alone in `upsert` and `row` naming its row.
   The server creates a new row with its first panel.
3. The server rejects a save that adds or changes more than one panel.

A revision changes one panel per `update_panels` call, so a change to many existing panels takes one call each.
Deletes, moves, variables, and dashboard fields can go with the panel.
An edit outside a panel, such as a variable's default or label, counts as no panel change, so it saves in one call however many panels use the variable.
The server still reruns the query of every panel that the edit reaches, and the save result lists them under `reverified`, apart from `changed_panels`, so a later `failing_panels` entry for one of them is no surprise.
Each save checks the panel it adds or changes and the panels that the save reaches through a variable, a datasource, or a reused source panel, so a build of 100 panels doesn't rerun the queries of panels that the save leaves alone.

`planned_panels`, `finish`, and `row` exist only for the built-in agent, and MCP clients keep one version per accepted save.
The planned count is an estimate.
The web app shows it beside the number of panels built, and a finished build commits even when fewer panels were built than planned.
A save that changes the planned count says so in its step, and the finish save's step names the panel it added.

### Panel placement

The server places each new panel at the first free spot of its row.
It scans from the row's top line left to right, and moves what is below only when the row grows.
In a build the server owns every position:

- It reads only `w` and `h` from a panel the agent sends.
- It keeps a panel the agent sends again where it is.
- It places a panel again only when its size or row changes, at the spot a `layout` entry asks for when that spot is free, else at the first free spot of its row.

The agent can leave a new panel's size out, or send only its width.
The server then uses the panel type's default size.
The server gives the panel the width of a same-type panel whose line it continues and the height of the line it joins, and gives a full-width time series 7 units of height.
The server keeps a size that the agent sends.

When a new dashboard's build becomes a version, whether the agent finished it or a person saved what was built, the server tidies the layout:

- The server widens the panels of every line that doesn't fill 24 columns, keeping their order, row, and height.
- The server puts the legend of a full-width time series with several series on the right unless the agent set one.

The server leaves a revision's lines as they are, and rows keep the place the server gave them.

`update_dashboard` in a build keeps the build's position for every panel it already holds and places a new panel the same way.
Each accepted save tells the model the rows of the build, the positions in the row it saved into, and any gaps, within 1.5 KiB, so the model never needs a read to know what exists.
The result also names the free end of that row's last line and its height, so the model can size the next panel to fill it.

### Saving early

The first save must come early.
From the sixth model call since the session started, its history was shortened, or the last accepted save, the server refuses reads and only a save can run.
This limit of six is for a revision and for a chat message that has started building a dashboard.
The call before gets a note to save next.
The limit differs for these cases:

- A new message in a chat with no dashboard or observation, which might be a question, gets the investigation limit instead of 6 until its first panel is saved (12 calls unless `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` is set, with the note one call before).
  The note and the refusal name the first panel for a dashboard request and `save_answer` otherwise.
  After its first accepted save, including an import, six calls apply to each panel.
- A suggest run, which proposes one panel for the panel editor, gets 12 calls instead of 6, with the note at the 11th.
- An investigation, which saves a finding, gets the calls of its [task type](investigate.md#task-types) by default, from 12 for `inventory` and `explain` to 30 for `incident` and an unsorted question, with the note one call before.
  `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` sets one number from 6 to 60 for every investigation instead.
- Reads in the same call as a save always run, and so do the reads of the call right after a rejected save, so the model can look into why the server rejected a save.
- Two turns in a row in which the server refused every call end the run with `no_progress`.

### Answers without a tool call

The agent handles an answer without a tool call in these cases:

- If the model answers without a tool call while fewer panels than planned are built, the server drops the answer and shortens the conversation the same way as after a cut-off, with a note that the model gets once.
  The model's next answer without a tool call saves what the build holds.
- If the model answers without a tool call in a new-dashboard or revision request that has saved nothing, the server tells the model once that it doesn't keep the text and to call `save_answer`, which keeps its answer in the chat, or save a panel.
  The model's next answer without a tool call ends the run with `no_tool_call`.
- A run that made something, such as an observation, a block, or a folder, and then answers without a tool call gets the same message, and is told that its answer names and links what it made.
  This holds in investigations too, and in a new-dashboard request that made something but saved no panel.
  If the next answer has no tool call either, the built-in agent saves the answer itself, with one line per change and a link to each change it can, so the run succeeds instead of failing.
  A run that made a change and still ends without an answer says so in its failure message, never that it saved no dashboard.

### Cut-offs and shortened conversations

If a model call is cut off at the output limit or runs past the per-call time limit, the agent shortens its conversation and goes on.
The agent keeps the last few calls, the build, and the names it already discovered.
A second cut-off with no accepted save in between ends the run with `output_limit` or `call_timeout`.

After an accepted save, once the conversation passes `SLASHOBSERVE_AGENT_SESSION_RENEW_KIB` (256 KiB by default), the agent shortens it the same way, so a long build stays inside the model's context window.

Shortening follows these rules:

- The agent keeps the last 4 turns of the conversation, up to 32 KiB, and cuts their older tool results to 2 KiB.
- The agent puts the build, the reason, and a list of up to 4 KiB of the metric, label, and table names it found in front of those turns, so it doesn't discover them again.
- The server sends the names to the model and never writes them to its logs.
- With `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` on, an investigation's hypothesis ledger goes in front of those turns as well, in a `<hypotheses>` block whose ledger text is at most 4 KiB.
- An investigation's preflight brief, the `<triage>` block that the server computed before the first model call, goes in front of those turns as well, unchanged, because the sweep runs once per run; see [The preflight brief](investigate.md#the-preflight-brief).
- The agent also leaves older read results out of what it sends once they add up to 64 KiB, while the last 4 turns stay in full.
- Only the model's view is shortened, and the run keeps everything it read.
- A shortened conversation isn't a fresh session, and neither has a count of its own that ends the run.

## Limits

A run has no cap on model calls unless `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` is set, and runs one save per turn.
A run ends when it finishes, when someone cancels it, when it reaches `SLASHOBSERVE_AGENT_RUN_TIMEOUT`, `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD`, or `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` when that is set, when it loses its claim on the request, or when it stops making progress.
Three rejected saves in a row end a run.
A finding that is over the word limit counts apart: five over-length saves in a row end the run, and so do eight rejected saves of any kind without an accepted one.
Each kind of rejection breaks the other's run, so a schema slip after an overrun starts its count of three at one.

### Guards

The guards steer before they stop.
Every refusal and every stop shows as a step that names its rule, such as "Refused query_range: ..." or "Stopped: ...".

Repeated calls follow these rules:

- A run that keeps asking for a read it already made gets an answer first, then a refusal.
- The server answers a successful read once more from its first result with a note.
- The server runs a failed read or a query result again, and refuses a third identical call.
- The server refuses a save identical to an earlier save.

A finding follows these rules:

- When the server refused a read because the run reached its window of model calls, the finding that the run then saves ends with a line saying that reading stopped early and how many reads the server refused, so no one takes its counts for complete.
- The server sends a finding back once when it says a metric is missing and no `list_metrics` call of the run set `scope`.
- The server sends a finding back once when it says there was no deploy and the run didn't read `list_annotations`.
- The server sends a finding back once when it gives counts but no evidence panel and the run read data with `query_range` or `query_instant`.
- The server sends a finding back once, to title the symptom instead, when the title names a cause, such as "caused by" or "tied to", over a sentence that calls that cause likely or unconfirmed.

The time zone follows these rules:

- A request can name the person's time zone, as `time_zone` on `POST /api/v1/observe`, which the web app always sends.
- The brief tells the model to write times in that zone with its label.
- `save_answer` answers `wrong_time_zone` for a finding that labels times UTC without ever using that label.
- A retry or continue keeps the zone, and without a zone, times stay UTC.

Reads that the server couldn't check follow these rules:

- The server marks a datasource read that ends in `query_timeout`, `datasource_unavailable`, or `too_many_requests` as could not check.
- The error carries a `note` that tells the model the read says nothing about whether the data exists, and the step reads "could not check".
- The run remembers the datasource until the same tool reads it successfully, so the finding ends with a line that names each datasource that the server couldn't check and why.
- An empty `list_metrics` search carries a `note` that a service, job, or pod is usually a label value, to be listed with `scope` before the model says a service has no metrics.

The reasons that stop a run follow these rules:

- A run that stops after three rejected saves names the panels that kept failing in its reason.
- An investigation or a question answered with a finding says "the finding was rejected in 3 saves in a row" instead.
  After five over-length saves in a row, it says "the finding was still over the word limit after 5 saves", and after eight rejected saves with none accepted, it says "the finding was rejected in 8 saves without an accepted one".
  The reason names the evidence panels that failed (`evidence-1` is the first panel sent) and the last issue codes.
  It adds that a datasource didn't answer in time when every issue was a timeout, an unavailable datasource, or a busy server.
- A finding rejected for such evidence tells the model to send the finding again without those panels and to say that their data wasn't read.
- A save that changes no panel, changes a panel for the fifth time, or deletes a panel and adds another, gets a note, and the fourth such save in a row ends the run with `no_progress`.

The built-in agent keeps these guards in its own process.
An agent that you connect, and that takes runs, works inside the run's lifecycle that the server keeps and brings guards of its own; see [MCP](../use/mcp.md#the-run-session-keeps-the-lifecycle).

### Tool results and failures

Tool results and failures follow these rules:

- A tool result over its size limit goes back to the model as a `result_too_large` error that names the parameters that narrow that tool's answer, such as `search` and `limit` for `list_metrics`, or `get_panels` instead of `get_dashboard`.
- A save result is never an error for its size, because the save already happened.
  The server cuts the panel list to fit and marks it `truncated`.
- A tool that fails, such as a datasource that doesn't answer, goes back to the model as a `tool_failed` error without the error's own text, and the run goes on.
- A tool call ends the run only on a broken internal invariant: a cancellation, a lost claim on the build, or a tool that panicked (`tool_panicked`).

### Timeouts and model calls

A run has no time limit by default.
`SLASHOBSERVE_AGENT_RUN_TIMEOUT` sets one of at least `1m`.

Model calls stream.
The agent retries an attempt that receives nothing for `SLASHOBSERVE_LLM_IDLE_TIMEOUT` (180 seconds by default, `0` for none) with backoff, like a rate limit or a server error, up to 4 attempts within `SLASHOBSERVE_LLM_REQUEST_TIMEOUT`.
By default, the agent stops a single model call, retries included, after 10 minutes.
`SLASHOBSERVE_LLM_REQUEST_TIMEOUT` sets that limit, and `0` removes it.

There is no cap on model calls by default.
When `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` is set, an attempt that has made that many model calls, failed calls included, starts no further call, and the request fails with `model_call_limit`, keeping its build.
`SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` can also bound what one attempt spends.
When an attempt's estimated cost has reached that limit, the agent starts no further model call, and the request fails with `budget_exhausted`, keeping its build.
The call that crossed the limit has already run its tool calls, so the server keeps a finishing save.
See [Run cost](../connect/llm-providers.md#run-cost).

A run also follows these rules:

- With `SLASHOBSERVE_LLM_EFFORT` unset on Anthropic, an investigation and a question about a dashboard or an observation run at `high` and every other run at `medium`; a set value applies to every run.
- The first call of a session, before any save to the build, runs one reasoning step higher than `SLASHOBSERVE_LLM_EFFORT`: `low` becomes `medium`, `medium` becomes `high`, and any other value stays.
- Every other call caps its output at half of `SLASHOBSERVE_LLM_MAX_TOKENS`, but at least 8192 and never above it.
  The agent sends a call that was cut off at that lower cap once more at the full value.
- While a run is in flight, the server renews its claim on the request every 5 seconds, so a second worker doesn't pick up a long run.
- A run that ends without an accepted save writes no version.
- A run shows its most recent 1000 steps per attempt.
- A step of `query_range` or `query_instant` that ran also holds the query: the datasource's `uid` and name, the query text as sent, the number of series, points, and rows it returned, and `empty` when it returned nothing, which is a result like any other.
  When the run saves a finding, each such step whose datasource and query text (spacing aside) match a query of an evidence panel names that panel in `evidence_id`, such as `evidence-1`, so you can find the reads behind each panel.

## What a save checks

Before the server stores a version, it runs the queries itself, whatever the model checked earlier.
Besides validating the document, the server runs queries over the dashboard's default time range and with each variable at its default, hidden queries included.
The server checks a default range longer than 400 days over its last 400 days, the longest range that the query routes accept, so the save isn't refused for the range and no check query reads more.

### Which queries run

Which queries run depends on the tool:

- `create_dashboard` and `update_dashboard` run every query of every panel and every query variable.
- `update_panels` runs only the queries that changed against the version it builds on.
  These are the panels whose query text, datasource, type, `timeFrom`, `timeShift`, `maxDataPoints`, or `interval` changed, the panels that use a variable whose query changed, and the variables that changed.
  A new panel counts as changed, but an edit of only a panel's title or position, or a change to `tags` or `links`, runs nothing.
  The server doesn't run a panel that the patch didn't touch again, so a query that has started failing since the last save doesn't block a patch that leaves it alone.
- `update_panels` runs every query when it changes the default `time` to a different `from` or `to`, because each panel's check depends on that range.
  A panel that returns nothing over the new range rejects the save.
  The tool runs every query too when it changes the title of a dashboard whose queries use `$__dashboard`.
  The prompt tells the model to keep such a panel and widen the range, not delete the panel to make the save pass.

### Rejections

The server rejects a save in these cases:

- A query fails, or a datasource `uid` isn't configured.
- None of the queries of a panel returns data, except on an `alertlist` panel, where no firing alerts is normal, and on a panel that reads only the audit trail.
  A signed-in person can keep such a panel from the [panel editor](../use/edit-panel.md#save-as-a-new-version), marked "Unverified", but the agent, MCP clients, and the CLI can't.
- The document breaks a rule of the format, such as overlapping panels or an undeclared variable.

The server doesn't reject a panel or variable that the save didn't change when it only times out, for instance a heavy panel over a longer time range.
The server saves it as "Unverified" with the timeout as its reason, and does the same for the panels that read a variable that timed out.
The server also saves a panel that the save didn't change as "Unverified" when it returns no data after the save lengthened the default time range, because the longer range didn't empty it.
A panel that the save changed still has to pass.

The rejection lists each problem with the path of the panel or variable and a code.
Every rejection in a run lists `failing_panels`, the IDs of the panels that the problems belong to, with a line that says how to repair them.
The step of a rejected save names the first problem's path, and a refused input names the reason.
The model fixes only the panels it names and saves again.
Three rejected saves in a row end the run with an error that names the last issue codes, and an accepted save into the build resets the count.

### Changes made meanwhile

When the dashboard changed while the agent was revising it, the server moves the build onto the latest version.
The server does so at the commit, or as soon as a new session would start on the older build.
That works as long as the build changed no dashboard setting and none of the panels that the newer versions changed.
The server checks the agent's panels again on the latest version, and retries at once a commit that hit the change.

Otherwise, the server discards the build and restarts the run once from the latest version.
If the dashboard changes again, the run fails with `conflict`.

### Revisions

A revision starts from the current document and keeps panel IDs, positions, and everything that the prompt doesn't ask to change, so [comments](versions.md#comments) stay attached to their panels.
A comment on a panel asks to change that panel unless it says otherwise.

The save tools reject a document that does any of the following:

- It creates or edits a placeholder panel.
- It writes HTML tags in a text panel.
- It adds or changes the actions of a canvas element, a panel's fields, or an override; see [Maps, canvases and actions](observespec.md#maps-canvases-and-actions).

The prompt tells the model not to delete an unverified panel or its queries to make a save pass; see [Import Grafana dashboards](../use/import-grafana.md).

## Whose permissions it uses

The agent acts as the person or key that asked.
The server checks the request when it queues the request and again when a worker starts it.
The saved version records the requester as its author and the request that asked for it, and the version menu on the dashboard shows "Agent" as the one who saved it.
The tool-level roles don't apply inside a run, because the server already checked the requester.

Each run carries an `intent`:

| Intent | Does |
| --- | --- |
| `ask` | Reads and answers. |
| `apply` | Changes a dashboard. |
| `suggest` | Proposes one panel. |

A new-dashboard request is an `ask` until it saves its dashboard, and then an `apply`.
Run listings show the `intent` and the run's `kind`, `build`, or `investigate`; a private ask lists as `investigate`.
Each run also carries `investigation`, which is true when someone started the run as an investigation that opens or writes into an observation, and false for an ask from the Chat tab, the canvas, a thread, or Ask this on an observation.
The server sets the field when it queues the run, and the field never changes: saving, sharing, showing on a page, or withdrawing an answer leaves it as it was.

### Where a new dashboard goes

A new dashboard goes to the requester's My Dashboards, where every person has Edit, or to General for a key.
A request can name a folder the requester can create in: the agent reads the folders with `list_folders` and passes one as `folder_id`.
The server refuses a folder that the requester can't create in, and never replaces it with another folder.

### Changing a dashboard from Home

The agent answers a request on Home that asks to change a dashboard that already exists with a finding, because a Home run only builds new dashboards.
The agent works in these steps:

1. The agent finds the dashboard with `list_dashboards` by the ID or exact title in the request.
2. When exactly one dashboard matches, the agent passes that dashboard's ID as `ask_on_dashboard_id` on `save_answer`, and the server stores it only if the requester can view the dashboard.
3. The finding then carries `ask_on`, the dashboard's `dashboard_id` and `title`, so the web app can start a revision there with the same prompt.
4. When none or several dashboards match, the finding lists the candidates and carries no `ask_on`.

A run never changes its own mode, and only a run on Home takes `ask_on_dashboard_id`.

### Who can ask

The rules for who can ask are:

- A follow-up, a revision, or a comment sent to the agent needs Comment on the dashboard's folder.
  A person who can comment but not edit can ask, and their change becomes a [proposal](proposals.md) that someone who can edit merges; see [Folders and access](../teams/folders.md).
- A [suggestion](../use/edit-panel.md) for one panel still needs Edit.
- An investigation that writes into an observation needs the Editor role.
  A private investigation, sent from a chat with no `observation_id`, opens no observation and needs what a private ask needs: Comment on the dashboard it is about, or only a signed-in member from Home.
  A question asked in a thread on an observation needs only Comment on it and gets its answer in the thread, writing nothing on the observation's page, whoever asks it.
- These runs count toward the same limit as any other run, at most 5 revisions queued or running on a dashboard.

### Private asks

A private ask is a question about one dashboard or one observation, asked in a chat of yours.
Start it with `observe investigate --private`, `start_run`, or `POST /observe` with `kind` `ask` (the default) and a `dashboard_id` or `observation_id`, or `observe --dashboard DASHBOARD_ID`.
In the last command, `DASHBOARD_ID` is the ID of the dashboard.
A private ask needs Comment on what it is about, and it doesn't count toward the investigation limits.

A private ask writes nothing that anyone else reads:

- The server opens or writes no observation, and saves no dashboard version.
- Only you and Admins see its activity events.
- Only you read the run and its answer, and Admins read them read only.

#### Share the answer

Once the run has an answer, you can share it with `observe share-answer REQUEST_ID`, `share_answer`, or `POST /observe/{id}/share`.
In the command, `REQUEST_ID` is the ID of the request.
Sharing works in these steps:

1. The server opens a comment thread on the dashboard or observation, at the same panel, block, or spot.
   Your question is your message, and the agent's answer is its reply.
2. On an observation, the server also writes the answer onto the page.
3. With a thread ID, the server adds the question and the answer to that thread instead, which must be on the same dashboard or observation.
4. Everyone who can read the thread then reads the answer and its evidence.
   They read the run itself, read only, with `GET /observe/{id}`, `get_run`, or `observe status`, while the chat stays yours.

A shared answer follows these rules:

- The audit trail records their reads like yours.
- Someone who can reply in the thread can apply the answer's suggested change there.
- The run names that thread as `shared_thread_id`, which only you see.
- You can share a run once, and sharing needs Comment there.
- An answer whose evidence reads a datasource that only Admins can query, or whose run read one, can be shared only on content in a folder that only Admins can read, and the server otherwise refuses it with `restricted_answer`.

#### Withdraw the answer

While nobody else has written in that thread, you can withdraw the answer back to only you.
Use `observe threads withdraw THREAD_ID` (observe v0.1.8 or later) or `DELETE /threads/{id}/share`.
In the command, `THREAD_ID` is the ID of the thread.
The withdrawal deletes the shared question and its answer, or the whole thread when the share opened it, and makes the run a private ask again, which you can share later.
On an observation, the run and its answer leave the observation's lists, unless someone saved the answer after the share (`POST /observe/{id}/observation`, `save_run_answer`, or `observe save-answer`, which answer `outcome` `kept`).
A saved answer stays in that observation, and the server takes back only the thread share.
The answer's text that the server wrote onto the page stays there as page content until an editor removes it.
No MCP tool withdraws, because none deletes.

### A revision ends in a proposal

Every revision ends in a [proposal](proposals.md), so nothing changes on the dashboard until a person applies it.
The server checks the requester once more when the build commits, and the requester must still be able to comment on the dashboard.
A proposal follows these rules:

- The proposal builds on the version the run started from, holds the whole build, and belongs to the run, so a second attempt of the same run adds a revision to it and doesn't open another.
- No query runs at the commit, because the server checked every save into the build, and applying the proposal checks the change again on top of the latest version.
- The run succeeds with `result_kind: proposal`, no `result_version`, and a `proposal_id` that names the proposal.
- When the requester can edit the dashboard and the run doesn't act in propose mode, the proposal's `awaits` is `requester`.
  The requester applies the proposal with **Apply as version N** (`POST /proposals/{id}/merge`), which saves exactly one version, or discards it.
- When the requester can only comment, or the run acts in propose mode, `awaits` is `editors`.
  The proposal waits for someone who can edit the dashboard to merge or discard it, and the requester can withdraw it by discarding it.
- The comment that asked for the revision stays open, because nothing was saved.
- **Save what was built** on a stopped revision still needs Edit, so the web app doesn't offer it to a requester who can only comment.

### Tools in a run

The server has 154 tools: MCP clients get 147, every one except `save_answer`, `list_more_tools`, and `read_series`, which only a run offers, and `claim_draft`, `finish_draft`, `claim_model_list`, and `finish_model_list`, which only the server's own agent calls to take query drafts and model list requests.
A run offers 96 of them in a new-dashboard or revision request, 97 in an investigation and 65 in a suggestion.
`read_series` is offered in an investigation only: it gives every point of a range query, up to 50 series, for the built-in agent's sweep before its first model call, where `query_range` gives only each series' minimum, maximum and last value.
With `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` on, `note_hypotheses` is a fourth tool that only a run offers, in an investigation only: the server has 155 tools, MCP clients outside a run still get 147 and an investigation offers 98.
Those are an Admin's counts: inside a run, each tool needs the same role as in MCP, except `save_answer`, and a run session doesn't list a tool above the requester's role.
The run offers tools by these rules:

- Reads are offered in every run.
- Writes are offered in every run except a suggestion, whose only result is one proposed panel in the editor.
- An investigation never gets the Spec writers `create_dashboard`, `update_dashboard`, `update_panels`, and `import_grafana_dashboard`.
- `list_mcp_sources`, `find_mcp_tools`, and `call_mcp_tool` are offered in an investigation and in a question asked in a chat, never when a dashboard is built or revised or a panel is suggested.
- With `SLASHOBSERVE_AGENT_CODE_MODE` on, the built-in agent adds its own `run_code` in the same runs; it isn't a server tool, so these counts don't change (see [Code Mode](investigate.md#code-mode)).
  A question asked from the home page starts as a new-dashboard run, so it offers 99 tools: the 96 and these three.
- An investigation, and a question asked about a dashboard or an observation, offers only the tools of its [task type](investigate.md#task-types) when the agent has decided one, and the full list otherwise.
  `list_more_tools` is offered only then, and calling it offers every investigation tool for the rest of the run.

The tools fall into five groups:

- observations: the RCA reads and every observation write, including `pin_observation`;
- dashboards: versions, pins, the home dashboard, viewers, the health list, `move_dashboard`, and the annotation writes;
- workspace: search, saved searches, activity, the inbox, comments, mentionable people, access requests, proposals, folders, and `recheck_datasource`;
- runs: `get_run`, `get_run_build`, `list_runs`, `list_chats`, `get_chat`, `open_chat`, `rename_run`, `pin_run`, `unpin_run`, and `archive_run`;
- audit: the six audit trail tools, for an Admin.

A write can change only what the run is about (its dashboard or observation), an object the run created, the dashboard its build committed, and, for the run list writes, a run of its own chat.
A write names its target: `pin_observation` inside a run needs `dashboard_id`, and the server refuses an empty ID.
Writes that change only the requester's own state (pins, the home dashboard, the inbox, the run list, and `request_comment_access`) are offered only in a chat run.
A private ask, a chat about a dashboard or an observation, writes nothing shared, and gets only those writes.
The server refuses anything else with `out_of_scope` and a message that names where the change is made, and records every call as a step of the run.
Reads of private or Admin-only content, such as another chat or the audit trail, keep what the run writes afterwards visible only to the requester and Admins.
Such a run can't create, rename, or move a folder, an observation, a dashboard, or a saved search into a place that others read, and the server refuses it with `restricted_answer`.

The other 53 tools are left out of every run, each for a reason:

- `claim_run`, `report_run`, `finish_run`, `release_run`, and `get_run_brief`: a run token works a run and never claims one.
- `claim_draft` and `finish_draft`: only the server's own agent takes query drafts, over its claim connection.
- `claim_model_list` and `finish_model_list`: only the server's own agent lists a provider's models, over its claim connection.
- `open_thread`, `post_message`, `reply_to_comment`, `edit_comment`, `resolve_thread`, and `reopen_thread`: the server answers and resolves threads after a run.
- `start_run`, `retry_run`, `rerun_run`, `continue_run`, and `cancel_run`: a new run would escape the cost and call limits of this one.
- `conclude_run`: concluding is the requester's control over a running investigation, and a run ends itself by saving its finding.
- `open_chat`: a chat is opened by the person it belongs to or the client acting for them, and a run opening one would start a conversation its requester never asked for.
- `set_chat_scope`: a chat's scope is its owner's choice for the turns to come, and a run that set it would widen what later runs read.
- `set_chat_state`: a chat's pin, archive, read and mute are its reader's own choice, and a run that set them would reorder or hide chats for the person it works for.
- `restore_dashboard_version`, `make_dashboard`, and `duplicate_dashboard`: only the finished build becomes a version, one per request.
- `merge_proposal`: merging writes a dashboard version outside the build.
- `draft_query` and `draft_agent`: they make model calls outside the run's cost.
- `share_answer` and `preview_share_answer`: only the requester shares a finished answer, and inside a run the answer is not finished.
- `apply_suggested_change`: the tool posts in a thread and starts a run.
- `save_run_answer`: a later turn of a chat could publish an earlier private ask's answer, so only the requester saves an answer.
- `run_dashboard_health`: the tool checks every dashboard of the workspace, far outside what one run is about.
- `show_panel`: the tool draws a chart in an MCP Apps host, which a run doesn't have.
- `create_public_link` and `list_public_links`: a public link shows work to people outside the team, which a person decides, or a client acting for them; an agent in a run never does.
- `list_models`: a run's model and effort are its requester's choice, and nothing in a run can change them.
- `list_agents`: the list of every agent with its owner, last run and spend is for people and the clients acting for them, and a run works inside the scope its requester gave it.
- `list_saved_agents`, `get_saved_agent`, `create_saved_agent`, `update_saved_agent`, `pause_saved_agent`, `resume_saved_agent`, and `run_saved_agent`: saved agents are set up and run by people or by a client acting for them, and an agent in a run that created, changed or ran another agent would escape the limits of this run.
- `list_agent_triggers`, `create_agent_trigger`, `update_agent_trigger`, `backtest_agent_trigger`, `list_agent_wakes`, and `list_agent_versions`: what wakes a saved agent is set by people or by a client acting for them, and an agent in a run that wired another agent to wake itself or its peers would escape the limits of this run.

[MCP](../use/mcp.md) lists each with its role.
The built-in agent gets `list_observations` and `get_observation` in every run, so it can read the observations that earlier answers were saved into, as the person who asked and only the observations that person can open.
An investigation cites what it used by the observation's title and `/o/OBSERVATION_ID`.

The tool descriptions and input schemas are the ones that MCP clients read, except where a run behaves differently:

- The run names the dashboard and its version, so the agent's `update_dashboard` and `update_panels` take no `dashboard_id` or `parent_version`.
  `get_panels` without `dashboard_id` reads the dashboard being worked on, its build included.
- The agent's saves take `finish`, `planned_panels`, and `row`, and its `update_panels` takes one panel.
- The agent's `create_dashboard` takes `folder_id` only on the first save of a build, which the server keeps with the build until it becomes a version.
- Inside a run `get_spec_guide` returns only the JSON Schema, because the guide and the example are already in the agent's system text.
  In MCP, the tool returns the guide with the sections of the configured types, the schema, and the example.

When a revision request comes from a comment, the server resolves that thread itself once a version is saved.
When a message that mentions an agent started the run, the server instead posts one status reply in that thread when the run ends, whatever the outcome, and leaves the thread as it is.
The server tries again every minute, for up to a day, to post a reply that it couldn't post because the dashboard was locked or the write failed.
The agent also reads the thread's earlier messages with the request.

### Data sent to the provider

The agent sends what its tools return to the LLM provider, including names, label values, sampled rows, and query results.
With `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF` on, the default, an investigation's first message also carries the preflight brief, which holds service names, rates, log patterns, flag keys, and annotation text that the sweep read.
See [LLM providers](../connect/llm-providers.md).

## The agent process

The server starts `slashobserve-harness` as a child process, which claims the built-in agent's runs and works them through the same MCP tools as a connected agent does.
The process keeps the run's guards itself: it routes an investigation, sweeps the datasources, writes the run's text, refuses and sends back calls, and checks the finding against what the run read, with the texts and limits that this page describes.
The server keeps the run's lifecycle, enforces the query limits, the cost limit, and the write scope, and stores the saved result.
The claim answer to the built-in agent carries the model settings, which no other claimer receives, so the sidecar needs no provider configuration of its own.
A claim that reaches the sidecar without the model settings is a setup fault.
The sidecar hands the run back to the queue with `release_run` and waits before it claims again, 1 second at first and doubling to 30.
The server ends a run that comes back without the model settings after 3 releases as failed with `harness received the run without model settings`, so the run doesn't stay queued with no reason shown.
The server counts the releases per run, so runs that the sidecar works in between don't reset the count.

The process also makes the model calls of a query draft, the `draft_query` tool, and **Ask** on the logs, traces, and metrics pages.
The server reads the datasource, writes the request, and checks each answer.
The process takes the draft with `claim_draft`, calls the model, and sends each turn back with `finish_draft`.
A draft waits in the memory of the server that received it, and only that server's process answers it.
While that process isn't running, a draft answers `agent_unavailable`, and a draft whose process stops before it answers ends with `agent_unavailable` too.

The process also lists a model provider's models for the server.
The server writes the request with the provider's kind, address, and key.
The process takes the request with `claim_model_list`, calls the provider's `GET /v1/models` (never a generation), and sends the models or the failure back with `finish_model_list`.
The server itself calls no provider, and the key goes to the process only with that request.
The server checks the address as for a run, and a request waits in the memory of the server that received it, like a draft.

The sidecar reaches the server only over the loopback address, with a token that is new for every start of the process.
The server refuses that token on any request that carries a forwarding header (`Forwarded`, `X-Forwarded-For`, `X-Forwarded-Host`, `X-Forwarded-Proto`, or `X-Real-Ip`).
A reverse proxy on the same host that adds none of them, such as nginx with a bare `proxy_pass`, still reaches the server from loopback.
Configure the proxy to send `X-Forwarded-For`, or keep `/mcp` off it.

When the server stops, it sends the sidecar `SIGTERM`.
The sidecar stops each run it holds and asks the server to requeue the run with `release_run`.
The sidecar then logs `harness stopped` with `shutdown` `drained` and exits with status 0.
`drained` means every run loop stopped in time, not that the sidecar handed back every run.
The same line counts the runs: `released` for the runs that the server took back, and `not_released` for the runs whose `release_run` failed or whose loop hadn't stopped.
A sidecar that hasn't finished 5 seconds after the signal logs `shutdown` `forced` and exits with status 124.
The server then hands back whatever the sidecar still held, so a run returns to the queue either way.
The server never requeues a run that already saved its dashboard version, proposal, or answer: once its lease expires, the run ends succeeded with what it saved.

When an LLM provider is configured, the server looks for `slashobserve-harness` on `PATH`.
The server doesn't start when the binary is missing or when `SLASHOBSERVE_HTTP_ADDR` names a host other than a loopback address or all addresses.
Without a provider, the server makes neither check.

## MCP clients use their own model

An MCP client such as Claude Code runs the loop itself, with its own model, against the same tools at `PUBLIC_URL/mcp`, where `PUBLIC_URL` is the public address of your server.
The server needs no LLM provider for that.
The server checks each call against the role of the key's service account and the folders it can see, and a save goes through the same validation and query check as above.
The client can also write and resolve comments, which the built-in agent can't, and the server answers a thread for the built-in agent after a run.
A version saved this way records `mcp` as its origin and the client's name.
See [MCP](../use/mcp.md) for the tools and the setup.

## Reference

### Failure codes

A failed run records one failure code beside its message, in `failure_code` on the request.
Every request records `trigger`, which says what started it: `person` when the requester asked, and `mention` when a mention of Observer in a comment did.
The following table lists the failure codes:

| Code | Meaning |
| --- | --- |
| `run_timeout` | The whole run ran out of time. |
| `call_timeout` | One model call didn't answer in time. |
| `rate_limited` | The provider answered 429 after its retries. |
| `provider_auth` | The provider answered 401 or 403, or named an authentication or permission error, so it refused the server's API key. The agent doesn't retry it. |
| `provider_error` | Any other provider or network failure. |
| `output_limit` | The model ran out of output tokens. |
| `no_tool_call` | The model finished without saving. |
| `refused` | The model refused. |
| `validation_exhausted` | Three rejected saves in a row, five findings in a row over the word limit, or eight rejected findings without an accepted one. |
| `restricted_answer` | Three saves in a row were refused because the run read data that only Admins can read. They don't count toward `validation_exhausted`. |
| `no_progress` | The run stopped making progress. |
| `budget_exhausted` | The run reached the server's cost limit. |
| `model_call_limit` | The run reached the server's limit of model calls. |
| `call_ceiling` | An investigation used every model call of its budget, grown to its ceiling, without saving a finding. |
| `conflict` | The dashboard changed twice while the agent was revising it. |
| `lease_expired` | The server lost track of the run, such as after a restart, or its save found its build taken over by a newer attempt. |

Runs from v0.1.0 might show `turn_limit`, a model-call cap that later versions removed.

### Usage fields

The request's `usage` reports these fields:

| Field | Meaning |
| --- | --- |
| `failed_calls` | Model calls that failed. |
| `retries` | Extra HTTP attempts inside model calls. |
| `tool_calls` | Tool calls made. |
| `model_ms`, `tool_ms` | Time spent in model calls and in tools. |
| `max_save_output_tokens` | The most output tokens of one save. |
| `build_saves` | Saves into the build. |
| `compactions` | Times the session history was shortened, including after an early stop with panels still planned. |
| `renewals` | Compactions after the history passed the renewal size. |
| `nudges` | Steering messages before reads are refused. |
| `save_now_refusals` | Reads refused for lack of a save. |
| `stalled_turns` | Turns in which every call was refused, and turns with only a hypothesis ledger call. |
| `one_panel_refusals` | Saves refused for changing more than one panel. |
| `hypotheses` | The last hypothesis ledger of an investigation, up to 6 entries, present only with `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` set to `true` and only for the requester and Admins. |
| `call_limit` | The model-call limit of an investigation when it ended, after any growth; present only with `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` set to `true`. |
| `stage_at_save` | The stage (`orient`, `hypothesize`, `test` or `conclude`) of an investigation when it saved its finding; present only with `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` set to `true`. |
| `cost_usd` | The estimated cost in US dollars of the attempt that finished the request, from the server's price table. The field is `null` when the model has no price. |

A run that fails on its first model call has `usage` with `model_calls` 0 and `failed_calls` 1.
See [Run cost](../connect/llm-providers.md#run-cost) for the price table.

### Settings that shape a run

The following settings shape a run:

| Variable | Default | Effect |
| --- | --- | --- |
| `SLASHOBSERVE_AGENT_WORKERS` | 8 | Requests one server runs at once. |
| `SLASHOBSERVE_AGENT_RUN_TIMEOUT` | none | Time limit of a run, at least `1m`. |
| `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` | none | Cost limit of one attempt. |
| `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` | none | Model calls of one attempt, from 20 to 2000. |
| `SLASHOBSERVE_AGENT_SESSION_RENEW_KIB` | 256 | Conversation size after which the agent shortens it, from 32 to 4096. |
| `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` | by task type, 12 to 30 | Model calls an investigation gets before only a save runs, from 6 to 60. |
| `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` | true | Gives an investigation a hypothesis ledger that the agent writes back into the brief when it shortens the conversation, stages, and a call limit that grows with progress. |
| `SLASHOBSERVE_AGENT_FINDING_GROUNDING` | enforce | Numbers what reads return as facts and checks a run's finding against what the run read, stores what didn't pass, and sends the finding back once; `off` turns it off. |
| `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX` | 40, or the investigation calls when higher | Ceiling of the growing call limit, up to 60. |
| `SLASHOBSERVE_AGENT_CODE_MODE` | false | Gives an investigation or a chat question of the built-in agent `run_code`, which runs a short TypeScript program over the run's read tools. |
| `SLASHOBSERVE_LLM_IDLE_TIMEOUT` | 180 seconds | Time without output after which the agent retries a call, `0` for none. |
| `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` | 10 minutes | Time limit of one model call, retries included, `0` for none. |
| `SLASHOBSERVE_LLM_EFFORT` | on Anthropic `high` for an investigation or a question about a dashboard or an observation and `medium` otherwise, nothing sent on OpenAI | Reasoning effort. |
| `SLASHOBSERVE_LLM_MAX_TOKENS` | 16000 | Output limit of a model call. |

[Configuration](../reference/configuration.md) describes every variable.

## Related resources

How-to guides:

- [Chat and follow-ups](../use/chat.md) to ask the agent for a dashboard and watch the build.
- [LLM providers](../connect/llm-providers.md) and [Local models](../connect/local-models.md) to connect a model.
- [Models and providers](../operate/models-and-providers.md) to offer more models.

Concepts:

- [ObserveSpec](observespec.md), the document a run saves.
- [Investigate](investigate.md), the run that ends in a finding.
- [Proposals](proposals.md), where a revision ends.
- [Versions](versions.md), what a save records.

Reference:

- [Configuration](../reference/configuration.md#llm) for the settings that shape a run.
- [MCP](../use/mcp.md) for the tools a connected agent calls.
