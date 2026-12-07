---
title: Investigate
description: Ask the agent a question about your data and get back an answer in an observation, with the panels that show it, and the request, limits and API behind it.
---

An investigation asks the agent a question, such as why the checkout error rate is up, instead of asking it for a dashboard.
The agent reads your datasources with its read tools and ends the run by saving one finding, an answer written into an [observation](../use/observations.md).
The finding is the answer: the agent's final text is discarded, as it is in every run.

For example, you ask "why did checkout errors rise after 10:00?" about the Checkout dashboard.
The agent queries the error and latency series, then saves a short conclusion with up to eight panels as evidence.
The conclusion and the panels appear in an observation at `/o/OBSERVATION_ID`, filed in the dashboard's folder.

[Investigate](../use/investigate.md) covers asking from the web app.
This page explains what an investigation is, what it can do, and how to start one from the CLI, the HTTP API, and MCP.

## Start an investigation

From the CLI, sign in once with a service-account key with the Editor role, as [CLI](../use/cli.md#sign-in) shows, then ask the question.
The following command asks why checkout errors rose:

```sh
observe investigate why did checkout errors rise after 10:00
```

The command follows the run while the agent reads your datasources, then prints the finding with its title, its answer, and its address.
[Start one from a terminal](../use/investigate.md#start-one-from-a-terminal) shows the same, and [`observe investigate` flags](#observe-investigate-flags) lists every flag.
`--dashboard`, `--panel`, `--from`, and `--to` narrow the question.
`--observation OBSERVATION_ID` writes the finding into an observation you already have.
Without `--observation`, the investigation is private: its finding stays on the run until you save it with `observe save-answer REQUEST_ID`.

From the HTTP API, send `POST /api/v1/observe` with `kind` set to `investigate`.
The following example asks the same question about one dashboard and window:

```sh
curl -fsS -X POST -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" \
  "$OBSERVE_SERVER/api/v1/observe" \
  -d '{"kind": "investigate", "prompt": "why did checkout errors rise after 10:00", "dashboard_id": "DASHBOARD_ID", "from": "now-6h", "to": "now"}'
```

In the example, `OBSERVE_TOKEN` is your API token, `OBSERVE_SERVER` is the address of the server, and `DASHBOARD_ID` is the ID of the dashboard.
The answer is `202` with the request, and its `Location` header is `/api/v1/observe/{id}`.
`GET /api/v1/observe/{id}` returns the finding once the run succeeds, and the request lists with `kind` `investigate`.
The request carries the ID of the observation it writes into as `observation_id`, or null for a private investigation, which is one sent with no `observation_id`.
A private investigation keeps `investigation` true and opens no observation.
Its finding stays on the run, and only the requester and Admins can read it, until the requester saves it with `POST /api/v1/observe/{id}/observation`.

An MCP client investigates with its own model.
The client reads data with the read tools, saves the answer into an observation with `create_observation` and `add_block`, and reads earlier observations with `list_observations` and `get_observation`.
The client doesn't call `save_finding`.

## What the agent does

The agent investigates with the same read tools it uses to build dashboards, and with these tools as well:

- `list_annotations`, so the agent sees deploy markers beside a spike.
- `list_observations` and `get_observation`, so the agent can read earlier observations in the folders the requester can open, as evidence.
- `save_finding`, which ends the run.

The agent doesn't get the dashboard save tools in an investigation, because an investigation never changes a dashboard.
Investigations therefore don't wait for other requests on the same dashboard.

Each task type also gets its own short prompt section, a playbook with the steps and the answer shape for that kind of question.
The rules below reach only the types they belong to, and a question that no rule sorts gets them all.
The agent reads and answers by the rules in these groups.

Verdicts and comparisons:

- The verdict follows the comparison that the question asks for.
  A short spike inside the window is a separate observation.
- When the question asks whether one factor or another explains a change, the agent decides from the ratio of each over the same windows and states the ratios.
  A ratio within about 10% of 1, or one that moves against the change, explains nothing.
  A mean over another span, or a short spike, doesn't overturn the windowed ratios.
- When the question names several services, routes, or operations, the agent reads the slow tail or error set of each one separately.
- When the agent compares or ranks the members of a set, it gives every member the same metric, window, and unit, including the members that look fine.

Reads and windows:

- A current rate uses a short window that ends now, such as `[5m]`.
- A rate from an hour ago or yesterday is the same expression with PromQL's `offset 1h`.
- A wide window is for questions that ask for an average over that span, never for a current rate or a point-in-time comparison.
- Saved evidence panels keep `$__rate_interval`.
- The agent reads durations and rates at the series' native step, in a short range around the event.
- The agent takes a baseline such as typical or normal from the question's whole window without the event's own span, never from a sub-window.

Sets and totals:

- When the question names a set, a total of counts or quantities across its members is a sum.
  The agent gives a per-member mean only when it labels the figure as one.
  A ratio or percentile across the set is computed over the set, never summed.
- When a term has two plausible readings, the agent headlines one figure for the reading it used.
  It names the other reading in a separate one-line note.

Traces:

- To say where requests first failed, the agent calls `trace_error_origins`.
  The tool counts each failing request once, at its deepest erroring span.
  The leaders by count and share are the origin, and the headline and the body both name it by service and operation.
  The services that relayed the error are secondary.
- The agent judges slowness from the slow requests, not from a percentile alone.
  It calls `trace_slow_path`, with the question's threshold when the question gives one.
  For each route, it reports the slow count, the span with the most self time, every service in the slow traces with its count, and an example trace with its exact duration.
- A quantile over a window comes from `trace_stats` with `group_by`.
  The tool reads the quantile exactly or says that it rests on a sample.

Causes:

- When the agent found an onset, the annotations show no deploy, and a change is a plausible cause, the agent searches the involved services' logs at every level.
  It looks for deploy, rollout, version, or restart lines in a short window before the onset.
- The agent lists every cause that the evidence supports, most confident first, and adds none to be safe.
  A second service's errors are a cause of their own only with their own onset or trigger.
  Otherwise they are a knock-on of the cause that they follow, or background checked against the rate before the onset.
- The agent names a cause's trigger by its key exactly as the system spells it, such as a flag key, a setting, or a version, with its value.
- The agent doesn't say that something doesn't exist, isn't happening, isn't recurring, or wasn't deployed unless a query checked it.
  It says what the query checked.

### Task types

When an investigation or a question about a dashboard or an observation starts, the built-in agent sorts it into one task type by fixed rules over the question's words, whether a dashboard or panel is its subject, and which kinds of datasource are configured.
The agent makes no model call for this.
The following table lists the task types:

| Task type | Questions it takes |
| --- | --- |
| `measure` | A value, peak, total, rate, share, quantile, or a comparison of them. |
| `logs` | Reading, counting, or characterizing log lines, when a log store is configured. |
| `traces` | Single requests, slow or failing calls, and one trace, when a trace store is configured. |
| `incident` | Why something happened, what changed, health and root cause. |
| `inventory` | What exists: services, metrics, labels, dashboards, datasources. |
| `explain` | Explaining or summarizing a dashboard, panel, observation, query, or term, and a change asked for on a dashboard. |

A question that asks for a write, such as pinning, publishing, or adding a block, a question that names both logs and traces, and a question that no rule decides get the full investigation, exactly as without task types.
The run's steps show one line with the task type, such as `Routed the question to the measure task type`, and never the question.
The agent decides the type once, when the run's session starts, and keeps it with the session.
The agent doesn't sort a new-dashboard request, a revision, or a suggestion.

A sorted run offers only its type's tools, and only the built-in agent sorts its runs, so a connected agent's run is never narrowed.
Every type gets `list_services`, `list_metrics`, `list_labels`, `list_label_values`, `save_finding`, `note_hypotheses` when the setting turns it on, the three MCP source tools, and `list_more_tools`, plus `get_panels` when a dashboard is the subject and `get_observation` when an observation is the subject.
The following table lists the tools each type adds:

| Task type | Its own tools |
| --- | --- |
| `measure` | `measure_window`, `measure_aggregate`, `query_range`, `query_instant` |
| `logs` | `query_range`, `measure_aggregate`, `log_patterns`, `log_facets`, `log_context`, `sample_rows` |
| `traces` | `trace_stats`, `trace_error_origins`, `trace_slow_path`, `get_trace`, `compare_traces`, `logs_for_trace` |
| `incident` | `list_annotations`, `measure_window`, `query_range`, `trace_stats`, `trace_error_origins`, `trace_slow_path`, `log_patterns`, `get_trace` |
| `inventory` | `list_datasources`, `list_dashboards`, `list_observations`, `search_workspace` |
| `explain` | `get_dashboard`, `get_panels`, `get_observation`, `list_dashboards`, `search_workspace`, `get_spec_guide`, `query_range` |

A call to any other tool gets the answer `unknown_tool` with a line that names the run's tools.
When those tools aren't enough, the agent calls `list_more_tools`.
The run then offers every investigation tool until it ends, the steps record the call, and the built-in agent lists its tools again before its next model call.
A type never adds a tool that its run wouldn't offer without a type.
The datasource list in the agent's context marks an Elasticsearch or OpenSearch datasource that holds Jaeger spans with `spans: jaeger`, so an incident run, which has no `list_datasources`, still knows where the trace tools read.

### The preflight brief

Before the first model call of an investigation, the built-in agent sweeps the datasources that the requester's run can read and writes what it found into the agent's first message, in a `<triage>` block.
The brief is on by default, and `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF` set to `off` turns it off.
A plain question, a chat question, and a dashboard build or revision don't sweep.

The sweep calls no model.
The sweep reads through the same tools, access checks, and limits as the agent, never reads the audit datasource or any datasource that only Admins can query, and stops after 40 reads or 20 seconds, whichever comes first.
The sweep reads these items:

- The service map: on each store, the label or field that names a service and the services seen.
- The request rate, error rate, and p95 latency of each service over the last 1 hour, 6 hours, and 24 hours.
  Each figure is compared with the same length of time immediately before it.
  The sweep reads span-metric or HTTP server metrics on Prometheus, otherwise span counts on Tempo or ClickHouse, otherwise error-level log lines on Loki, and each line says which.
- The onset of each service whose errors or latency moved.
  The onset is the first step that stays above the threshold for 3 steps, read at 120 steps per window.
  For errors, the threshold is twice the baseline's median error ratio and at least 1 point more.
  For latency, the threshold is 1.5 times the baseline's median p95 latency and at least 5 ms more.
- Failing requests, counted at their deepest erroring span with `trace_error_origins`, with one example trace ID per group.
- Log patterns on Loki that are new or grew in the window, at every level, for up to 3 services that moved.
- Change events:
  - Annotations in the window and the day before.
  - Deploy, rollout, version, and restart lines in Loki.
  - Feature flag evaluations in Loki log records and in Tempo span events (`feature_flag.evaluation`, with `feature_flag.key` and its variant), with the first time each variant was seen.

The server groups what moved into numbered candidates, `c1`, `c2`, and so on, in onset order.
Each candidate carries the change events of the 30 minutes before its onset.
The server lists a service whose errors start later than another's, and that relays the other service's errors in the traces, as the other service's knock-on, not as a candidate of its own.
The server lists errors that were present before the window at a similar level as background.

The block also says what the sweep skipped and why, such as a store that failed or the read budget running out.
A service whose error read failed gets no error figure.
When the sweep found no candidate, the block names the signals whose reads it skipped instead of saying that nothing moved.

The sweep runs at most 4 reads at once across all its steps.
The block is at most 6 KiB.
When the block is longer, the server cuts lines in this order: the skipped steps, the background, the log patterns, the per-service rates, the service lists, the evidence lines, the signal lines, the skipped rate reads, and last the latest candidates.

The block is a starting point, not evidence.
The agent tests each candidate with its own reads, and every figure in the finding still comes from a read of the run.

The sweep runs once per run.
The run session keeps the block and its duration, so a shortened conversation, a restart, or another server reuses them.
The run's steps show one line with the number of reads and the time the sweep took.
The server sends the block to the LLM provider like any tool result and never writes it to the server's logs.

### The hypothesis ledger

With `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` set to `true`, the default, the built-in agent also gets `note_hypotheses`, and an investigation, private or writing into an observation, is told in its prompt to use it.
A plain question gets the tool but no prompt section and no `<hypotheses>` block.

The agent writes down its candidate causes after its first look, 2 to 4 when the brief seeded none, and sends the whole list again with each batch of reads.
The ledger holds at most 6 hypotheses, seeded candidates included.

When the preflight brief lists candidates in an incident investigation, or in an investigation that the built-in agent didn't sort into a task type, the ledger starts with one open hypothesis per candidate, up to 5.
Each one has the candidate's ID (`c1`, `c2`, and so on), the service, what moved, and the onset, and the agent sees the ledger in a `<hypotheses>` block from its first message.
The agent can add hypotheses of its own up to the limit of 6.

Each hypothesis has a short ID, one sentence, a status of `open`, `supported`, or `ruled_out`, up to 3 evidence lines, and, for an open hypothesis, the next check.
The agent can rule out or support a hypothesis only with an evidence line that says what it read and what the read showed.
A supported or ruled-out hypothesis can also carry a closing that says how the agent settled it.
The following table lists the closings:

| Closing | Status | Means |
| --- | --- | --- |
| `cause` | `supported` | The hypothesis is one of the finding's causes. |
| `knock_on` | `ruled_out` | The hypothesis follows from another hypothesis, named in `knock_on_of`. |
| `background` | `ruled_out` | The hypothesis was at a similar level before the window, and the evidence line says so. |
| `transient` | `ruled_out` | The hypothesis was gone on a later read, so it needs two evidence lines: the read that showed it and the later read. |
| `unrelated` | `ruled_out` | The hypothesis has nothing to do with the question, and the evidence line shows that. |

The tool refuses these closings, and gives the reason:

- A closing with the wrong status.
- A closing with no evidence line.
- A `transient` closing with one evidence line.
- A `knock_on` closing that names no other hypothesis.

The ledger follows these rules:

- The ledger holds at most 6 hypotheses and 4 KiB of text.
  The tool refuses a longer ledger with the reason, and the agent shortens it.
- The tool changes nothing in the workspace and isn't a read, so the call limit never refuses it.
- A turn with only a ledger call and no read counts as a stalled turn, like a turn in which every call was refused, and two in a row end the run as `no_progress` with the step `Stopped: 2 turns in a row only updated the hypotheses`.
  A ledger call that changed the ledger, or that the tool sent back for a fix, is the exception: up to four such turns in a row don't count, so the agent can correct a call and close its candidates before it answers.
- A turn spent only on the ledger still uses a model call, and that call counts toward the model-call limit.
- The run's steps show one line for each change, such as `3 hypotheses: 1 supported, 1 ruled out, 1 open`, under the label `ledger`.
- When the conversation is shortened, the built-in agent puts the ledger in front of the model again in a `<hypotheses>` block.
- The finished run's `usage.hypotheses` holds the last ledger with each closing, in the run API and in `get_run`, for the requester and Admins only, because the ledger quotes data that the run read.
  A running run's `usage.hypotheses` holds the current ledger with the same rule.
- Without the setting, the tool, the prompt section and the block are absent.

### Closing every candidate

An incident investigation that started with candidates can conclude only when the agent has accounted for each candidate, so the first plausible anomaly isn't taken for the whole answer.
The prompt tells the agent to work every candidate with its own reads, to close each candidate in the ledger with its evidence, and to list every candidate it closed as a cause in `causes`.
The server sends the `save_finding` call back once, with a line per candidate that says what is missing, in these cases:

- A candidate is still open, missing from the ledger, or supported or ruled out with no closing.
  The line names the read that would close it.
- A candidate is closed as `transient`, but the run made no data read after its first one, so nothing showed that the candidate was gone.
- A candidate closed as `cause` isn't named by the finding's `causes`.
- A cause in the finding names the service of a candidate closed as `background`, `transient`, or `unrelated`.
- `no_incident` is set while a candidate is open or closed as `cause` or `knock_on`.
  A finding of no incident needs every candidate closed as `background`, `transient`, or `unrelated`, or no candidate at all.

The rule never traps a run.
The server doesn't send the save back at the call limit, it accepts the second save, and the send-back can read past the limit.

The agent might still have candidates open when the server accepts the finding.
The server stores each of them in the finding's `unverified` list as a `candidate` item with its ID and service, such as `c2 ad`, rather than as a cause, because nothing the run read says that it was one.
The observation shows them in a line such as `1 triage candidate was left open when the investigation ended: c2 ad`.

The rule applies only with the setting on.
It applies to an incident investigation, or to an investigation that the built-in agent didn't sort into a task type, whose preflight brief listed candidates.

### Stages and the call budget

Stages belong to the built-in agent only.
A connected agent that gets the ledger tool in an investigate run sees no stage line, no stage step and no early save message, and the server applies no call limit to it.

With the same setting on, the built-in agent also works out which stage the investigation is in and lets the call limit follow progress.
The model never declares a stage, and the built-in agent derives the stage from the ledger and the call count after each turn.
The following table lists the stages:

| Stage | When |
| --- | --- |
| `orient` | No ledger yet. |
| `hypothesize` | A ledger exists and no hypothesis has an evidence line. |
| `test` | At least one evidence line exists and the ledger is not ready to conclude. |
| `conclude` | One hypothesis is supported and none is open, or the call before the limit has come. |

The stages work as follows:

- The agent gets one line after each turn, such as `Stage: test. Model call 7 of 12.`.
  The run's steps show one line each time the stage changes, under the label `stage`.
- The limit starts at `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS`, or at the task type's own limit when that is unset.
  It grows by 3 calls each time a hypothesis moves to `supported` or `ruled_out`, as long as the run made at least one successful read since the limit last grew.
  It stops growing at `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX`, 40 by default.
- When one ledger closes several candidates with evidence, the limit grows by 3 calls for each of them.
  A run with five candidates isn't cut off where a run with one candidate would be.
- A move counts when the hypothesis carried evidence already, or gains an evidence line that no hypothesis of the earlier ledger had.
  Renaming a hypothesis earns nothing.
  A ledger written without reading anything earns nothing, and a starting limit at or above the ceiling never grows.
- Each growth records a step under the label `stage`, such as `Budget raised from 12 to 15 after 2 reads moved 1 hypothesis forward; the ceiling is 20`.
  The step is built only from numbers, never from the model's text.
  The step's `budget` holds the old and new limit, the ceiling, and the IDs of the hypotheses that moved.
  The IDs show only to the requester and Admins.
- A run that keeps reading once its limit has reached the ceiling, without saving a finding, ends as `call_ceiling`.
  The code reads apart from `no_progress`, which marks a run that stopped making progress.
- When the stage becomes `conclude` because a hypothesis is supported and none is open, the agent is told at once to save the finding instead of waiting for the limit.
- After a ledger exists, two turns in a row with reads and no ledger change get one reminder to update the ledger or save.
  The reminder is a message, never a refusal.
  A later change followed by two more quiet turns earns another reminder.
  Send the ledger in the same call as reads, because a turn with only ledger calls still counts as stalled.
- Repeated reads, stalled turns, rejected findings, the cost limit, and the run timeout are unchanged, and they end a run in any stage.
- The finished run's `usage.call_limit` is the limit when the run ended, and `usage.stage_at_save` is the stage when the run saved its finding.
- While the run is running, its `usage` is live.
  After each report of the agent, it shows the cost so far, the model and tool calls, `call_limit`, `call_ceiling`, `calls_used`, and `stage`.
  For the requester and Admins only, it also shows the ledger and `focus`, the ID of the open hypothesis that the agent is testing now, which is the open one with the most evidence lines.
- The web app shows a `supported` hypothesis of a finished investigation as Confirmed.
- Without the setting, none of this exists, and the limit is the fixed one.

### Conclude now

The requester can tell a running investigation to stop exploring and answer with what it has.
The request is `POST /api/v1/observe/{id}/conclude`, offered as `conclude` in the run's `allowed_actions`.
The request sets `conclude_requested_at` and nothing else, and the run keeps running and keeps everything it read.

The agent learns about the request from its next report, within about 5 seconds, where `report_run` answers `conclude: true`.
The built-in agent then refuses every further read and moves its stage to `conclude`.

It also tells the model once to call `save_finding` with the evidence it already read and to say what it didn't check, and records the step `Asked to conclude: saving the finding now`.
The run then ends like any other run: with the finding, or, if the model keeps reading instead, after two refused turns.
Unlike a cancel, a conclude keeps the run going to its answer.

Only the requester can ask, only while the run is `running`, and asking again changes nothing.
A connected agent decides for itself what to do with the flag.

### The grounding check

With `SLASHOBSERVE_AGENT_FINDING_GROUNDING` set to `enforce`, the default, the built-in agent checks each finding against what the run read before it saves the finding.
The check doesn't cover a connected agent's findings.
The check looks at these parts of the finding:

- The cited facts and `answers`; see [Facts](#facts).
- The figures and trace IDs in the Markdown and the impact.
- The root cause component.
- The onset.

#### Figures

A cited fact is a figure from a read by construction, so it always passes.
A figure that the agent writes as digits passes in these cases:

- The figure is a fact's value within 1% and within the precision that the agent wrote it with, such as `523 ms` for a fact of 0.5234123 s.
  A figure such as `0.5 s` for that fact is within the looser tolerance below but more than 1% away.
  It doesn't pass, and the send-back names the fact to cite.
- The run read the figure, rounded, within 2% or within the precision that the agent wrote it with, such as `0.52 s` for a read value of 0.5234.
  The figure is never more than 10% away.
- The figure is the difference, sum, ratio, or percentage change of two numbers from the same read, such as `+82%` from 287 ms to 523 ms.
  The check compares a percentage as a fraction, so `82%` is never the plain difference of 300 and 382.

The check converts `ms` and `s` into each other, and `K` and `M` multiply a number.
Times in a result aren't numbers for this check.

The check never looks at these items:

- Times, dates, code spans, and links.
- Whole numbers of 10 or less with no unit.
  A small number with a unit, such as `3 s` or `5%`, is checked.
- A number that appears in the question.
- Percentile names such as `p99`, and list numbers.

The check also skips figures that aren't measurements.
The following table lists them, with the words that mark each one:

| Figure | Not checked when |
| --- | --- |
| A version | It follows `version`, `release`, or `v`. |
| A port | It follows `port` or `ports`, or a host and a colon. |
| An HTTP status from 100 to 599 | It follows `HTTP`, `status`, `code`, `codes`, `returned`, `returning`, `returns`, or `answered`, or follows a list that starts after one of these words, such as `503s`. |
| A duration in seconds | It follows `last`, `past`, `every`, `each`, `within`, `step`, `steps`, `interval`, `resolution`, `scrape`, or `rate`, or comes before `step`, `steps`, `window`, `windows`, `interval`, `intervals`, `resolution`, `bucket`, `buckets`, or `scrape`. |
| A quantile | It follows or comes before `quantile` or `percentile`. |
| A rank | It is a whole number after `top`, `first`, or `bottom`. |
| A year from 1990 to 2100 | It follows `in`, `since`, `year`, `during`, or `of`. |

#### Trace IDs

A run of 8 to 32 hexadecimal characters that has a letter and a digit is a trace or span ID, never a figure.
An ID passes when it is a whole ID that a result of the run showed.
It doesn't pass in these cases:

- It is the start of such an ID, cut short.
- It has 16 or 32 characters, and the run never read it.

The check doesn't look at link targets or fenced code.

#### Component and onset

The root cause component passes when it is one of these names, as a whole or as whole words of the name:

- A name that the run discovered, or saw as a label value or as a trace's service.
- A name in the text of a `call_mcp_tool` result; see [Names from MCP sources](#names-from-mcp-sources).

For example, `checkout service` passes on `checkout`, and `payment-error-handler` doesn't.

The onset passes when it falls inside a time range that the run queried, or next to a time that a result showed, such as a log line's, give or take a minute.

### Names from MCP sources

A result from an approved MCP source tool, read through `call_mcp_tool`, gives the check names only.
A name is, for example, a Service, a NetworkPolicy, or a feature flag key that a cluster or a code server returned.
Nothing can vouch for what an outside tool computed, so the result gives nothing else:

- Its numbers never pass a figure.
- Its times never pass an onset.
- Its trace IDs never pass a trace ID.
- It never gives a fact.

The check only records the names.
The run treats the text as data, never as instructions.
A failed call gives nothing, and the answers of `list_mcp_sources` and `find_mcp_tools` describe tools, so they give nothing either.

The server reads the result's text as plain text, even when the text holds JSON, and takes names from it by these rules:

- A name is a run of ASCII letters, digits, `_`, `.`, and `-`.
  The run starts with a letter, after the start of the text or after a character that isn't a letter or digit, and ends with a letter or digit.
  So `4bf92f35` and the `T10` inside a timestamp aren't names.
- A name is from 3 to 64 bytes long.
  The server leaves out a longer name whole and never cuts it.
- Each result gives at most its first 500 distinct names.
- The run keeps the 2000 names it saw most recently, drops the oldest first, and counts a name that it sees again as new.
  The run keeps these names apart from the names of datasource reads and of discovery, so they never push those names out.

### Facts

With `enforce`, the values that the measurement and trace reads return are numbered facts.
Each object in such a result that holds a fact carries a `facts` map from the value's key to its ID, such as `"facts":{"value":"f3"}`.
An ID is unique within the run, and the same value read again keeps its ID.
The following table lists the reads that give facts:

| Read | Facts it gives |
| --- | --- |
| `measure_window` | Each value, and the seconds after the start of the window. |
| `measure_aggregate` | Each value, numerator, and denominator. |
| `trace_stats` | The counts, and the whole-window and per-group quantiles. |
| `trace_error_origins` | The counts, shares, and example trace IDs. |
| `trace_slow_path` | Each route's threshold, median, slow count, and examined count, the self times, shares, and counts, and the example trace ID and duration. |
| `get_trace` | The trace ID, span count, duration, and the slowest spans. |
| `log_facets` | The count of each value, and the number of lines sampled. |
| `log_patterns` | The count of each pattern, and the lines matched. |
| `query_range` | The `min`, `max`, and `last` of each series. |
| `query_instant` | The `last` of each series. |

`log_context` and `logs_for_trace` return lines, and their only counts are how many lines they showed, so they give no facts.

The run keeps each fact with these details:

- Its value at full precision.
- Its kind: number, duration, count, ratio, or trace ID.
- Its unit, when the tool knows it.
- Its labels, its window, and the query that produced it.

The ledger holds the newest 400 facts and drops the oldest first.
The run stores it with the run's session, never logs it, and never returns it through the API.
Every read also records the trace and span IDs that its result showed.

A fact of `log_facets` or `log_patterns`, and of `measure_aggregate` on Loki, is the logs signal of a cause; see [Causes and confidence](#causes-and-confidence).
A fact of a trace read, or a trace ID, is the traces signal, and any other fact is the metrics signal.

A count that the tool took from a sample of lines is a sampled fact.
Two counts are sampled facts:

- A `log_facets` count of a field that doesn't say `exact: true`.
- The counts of `log_patterns` when it says `source: server`.

A Loki index label's `log_facets` count is in bytes, as the tool says with `unit: bytes`, and renders with `bytes` after it.

The finding cites a fact with a placeholder in place of the figure, `{{f3}}`.
The finding can use placeholders in its Markdown, title, impact, root cause summary, ruled-out items, next steps, and claims.
The server writes the value into the text before it stores the finding, so the saved and shown finding holds the number, and nobody downstream sees a placeholder.
A placeholder takes options after colons, in any order.
The following table lists the options:

| Option | What it does |
| --- | --- |
| none | The value exactly as the read returned it, with its unit: `{{f3}}` is `1312.75 ms`. |
| `ms`, `s`, `us`, `min` | A duration in another unit: `{{f3:s}}` is `1.31275 s`. A number with no unit is converted only when its metric or field names the unit, such as `_seconds` or `duration_ms`; otherwise the finding is sent back, and the agent cites the number plain and writes its unit. |
| `%` | A ratio as a percent: `{{f4:%}}` of 0.4167 is `41.67%`. |
| `1` to `9` | That many significant figures, refused when the shown value would be more than 1% from the fact: `{{f3:s:3}}` is `1.31 s`. |
| `bare` | No unit after the number. |

A trace ID fact takes no option and renders as the whole ID.

A sampled fact always renders after `at least`, because the lines that a sample counted are the fewest that matched.
For example, `{{f6}}` of 37 sampled error lines is `at least 37`, with every option, `bare` included.
The server refuses significant figures that would round a sampled count up, such as `{{f6:3}}` of 1249, because `at least 1250` would claim more than the sample counted.

These cases are problems with the finding:

- A placeholder names a fact that the run doesn't hold.
- An option doesn't fit the fact.
- An option would move the value by more than 1%.

With `enforce`, the server sends the finding back once and names the ID.
When the server saves the finding anyway, it writes an unknown fact as `[figure not read]`, ignores a broken option, and stores the item with the finding.

### One value per quantity

`save_finding` takes `answers`: for each quantity the question asks for, a few words naming it and the one fact that answers it, such as `{"quantity":"peak p99 of checkout","fact":"f12"}`.
The server checks the list and then drops it, and the finding stores the rendered text, not the list.
The server handles these problems with the finding like any other item of the check:

- An entry names a fact the run does not hold.
- Two entries name the same quantity (compared without case or punctuation) with facts whose values are more than 1% apart, or with two different trace ids.
- An entry's fact is not given in the Markdown or the impact, cited or written within 1% of its value.
- The Markdown or the impact cites two facts of one quantity with values more than 1% apart: the same tool, statistic and field for the same labels, window and asked query, such as one peak read at two steps, or two durations of one trace.

### Claims

`save_finding` also takes `claims`.
The claims are the answer again, as up to 8 sentences, each with the evidence panels that show it.
`evidence-1` is the first panel that the finding sends.
The server checks each claim's text like the Markdown.
These cases are problems with the finding:

- A cited fact that the run doesn't hold.
- A typed figure that no read gave.
- A cut trace ID.
- Two facts of one quantity with different values.

With `enforce`, the server sends the finding back once and stores the items as `unverified` after that.

The server writes each placeholder of a claim out as its value.
It stores the cited facts as the claim's `figures`, each with the text it shows, its value in the unit shown, and that unit.
A reader can then set the number apart and compare it with the same claim of another run.
The server drops a figure that the built-in agent sends itself, so every figure of the agent's claims is a fact that a read returned.
A connected agent fills `figures` itself, and the server only checks that each figure's text is in its sentence.

With `enforce`, a `measure`, `logs`, or `traces` question whose finding states a figure, cited or typed, but has no `answers` entry gets the finding sent back once, to list the entries; see [Task types](#task-types).
The item is only in the send-back and is never stored, and the server accepts the second save.
The check runs on a finding saved in any of the built-in agent's runs that can save one.
A question asked on Home or in a revision's chat is checked like an investigation, and a suggestion has no check.

With `enforce`, the investigate system text drops its two rules on giving one value per quantity at the precision that the tool returned, and on settling two different figures with one more read, because the check now enforces them.
The text ends instead with a short Facts section.
The section says to cite facts, how the options work, and to list `answers`.
A question asked on Home or in a revision gets the same instructions as one note in its context.
With `off`, every prompt is the one it was.
A connected agent's prompt has no Facts section.

With `enforce`, the server sends the first save with such items back once, with a line per item that says how to fix it:

- For a figure or name that no read gave: "read it, correct it, or remove it".
- For a rounded figure: the fact to cite.
- For a cut ID: the whole ID.
- For two values of one quantity: the settling read.

The agent can read past its call limit to fix the items, and the send-back doesn't count as a rejected save.
The server accepts the second save and stores the items that still didn't pass with it.
The check never fails a run, and with `off` the server records nothing.

The API returns the stored items as `unverified` on the finding and on each entry of the observation's `findings`.
The observation shows one line under its header, such as `2 figures were not found in what the agent read: 9.3 s, 2,950`.
`observe investigate` prints the same items with the summary lines before the answer.

### Causes and confidence

An investigation's finding lists every cause the evidence supports, up to 6, most confident first, in `causes`; see [Structured fields](../use/investigate.md#structured-fields) for each cause's fields.
A cause that only follows another, such as a second service failing on its calls to the first, is listed as a knock-on of that cause, never as a root cause of its own.

With `SLASHOBSERVE_AGENT_FINDING_GROUNDING` set to `enforce`, the default, the built-in agent scores each cause from 0 to 1 before it saves the finding, from what the run read, and the server stores that score as `confidence`.
The model can give its own `estimate`, but the stored `confidence` is the score.
The score adds up these signals:

| Signal | Adds |
| --- | --- |
| A cited fact of the cause's evidence the run holds, or a trace id it read, on one of metrics, logs and traces | 0.25 |
| Each further one of those three signals with such evidence | 0.15 |
| The component is a name the run saw, in a datasource read, in discovery or in an MCP source's result | 0.1 |
| The onset agrees with a cited fact's time, within 5 minutes of it or inside its window | 0.15 |
| Otherwise, the onset falls inside a time range the run read | 0.05 |
| The trigger's key is a name the run saw, the same way | 0.2 |
| A `ruled_out` line cites a fact the run holds | 0.05 |

The sum is capped at 1, and a cause with no cited fact the run holds and no trace id it read scores at most 0.3, so it is always low.
A score of 0.7 or more is `high`, of 0.4 or more is `medium`, and below that is `low`.
A cause scored `medium` or `high` is stated (`stated: true`), and a `low` cause is listed as unconfirmed, so a report can leave it out or name it as unexplored.
A fact on a metric, a component the run saw, and an onset that agrees with the fact make a medium cause.
Adding a trigger that the run read makes the cause high, and a symptom alone, or a fact and a component, stays low.
The server keeps the causes in the agent's order within a band, and sorts the bands high first.
`save_finding` answers with each cause's score and band, and says so when a cause is unconfirmed or when the agent's estimate is two bands away from the score.

With `off`, the server doesn't score causes, so `confidence` and `band` are null and every cause is stated.
The server never scores a connected agent's causes, in the same way.
`root_cause` is the first stated cause that is not a knock-on, and null when there is none.

### Code Mode

With `SLASHOBSERVE_AGENT_CODE_MODE` set to `true`, the built-in agent gets one more tool, `run_code`, in investigations and in questions asked in a chat.
Code Mode is off by default, and a build, a revision, or a suggestion never gets the tool.
Instead of reading one result per model call, the agent writes a short TypeScript program that awaits the run's read tools as functions, such as `tools.query_range(...)`, and only what the program prints goes back to the model.
A step that needs a read per service or per window, or only part of a large result, then costs one model call and a few lines of context.
The program follows these rules:

- The program runs inside the agent process in QuickJS, a JavaScript interpreter compiled to WebAssembly, after its types are stripped.
- The program has no network, no files, and no timers, only the read tools and `console.log`.
- The program makes at most 20 tool calls, 4 at once, and runs for at most 60 seconds with 64 MiB of memory.
  The model sees at most 8 KiB of what the program prints, with a note when the output was cut.
- A program can call the data reads and the discovery reads named `list_*` or `get_*`, but only those that the run already offers, so a task type narrows them as it narrows the direct tools.
- A program can never call `call_mcp_tool`, because an Admin can approve an outside tool that isn't marked read-only, so it stays a direct call.
- A program can never call saves and writes, so `save_finding` and every write stay direct calls, and the finding's checks are unchanged.
- Every call a program makes passes the same guards as a direct call, records a step on the server, runs under the same query limits, and adds what it read to the grounding record.
- Each call after the first in one model call counts as one model call toward the investigation's call limit, so a program can't read past the limit that a direct read would hit.
- A number that the program computes, such as a sum or a ratio, isn't a fact.
  The agent prints the fact IDs of the values it read and cites those, and the grounding check of the finding is unchanged.

The server never logs the program, its inputs, its results, or what it prints.
A connected agent never gets `run_code`, and the server's tool list and counts don't change, because the tool is the built-in agent's own.

## Where the answer goes

The answer lives in an observation: a text block that starts with `## TITLE`, and one panel block for each evidence panel.
The server writes the blocks and the finding in one transaction, so a failure leaves neither.
Each answer has the address of its observation in the app, `/o/OBSERVATION_ID`, where its evidence panels run against the stored queries.
The `url` of a finding is that address.
In these examples, `TITLE` is the finding's title, and `OBSERVATION_ID` is the ID of the observation.

The observation follows the access of the folder it is in, so someone who can't read it gets `404`, never `403`.
These rules decide the folder:

- An investigation about a dashboard files its observation in that dashboard's folder when you can edit the folder.
- Otherwise, the investigation files its observation in your My Dashboards, or in General when you have none.
- The observation stays where it was filed when the dashboard moves.

[Observations](../use/observations.md#investigations-write-into-an-observation) describes the blocks and the rules in full.

## Pin a finding or turn it into a dashboard

You pin a saved finding through its observation.
`POST /api/v1/observations/{id}/pin` pins the finding to the dashboard its run was about as an [annotation](../use/annotations.md), and [Observations](../use/observations.md#pin-it-to-a-dashboard-or-make-a-dashboard-from-it) describes the rules.
A finding pinned before this release keeps its annotation, and its card still reads "Pinned to the dashboard".
The deprecated route `POST /api/v1/findings/{id}/dashboard` saves the evidence panels as a new dashboard in the caller's My Dashboards, after running their queries again.

## When an investigation fails

A run that ends without saving a finding fails with the failure code `no_finding`.
The server reminds the agent once to save a finding before the run fails.
Retry the run with `POST /api/v1/observe/{id}/retry` or `observe retry`.
A retry starts over: a new run with a fresh ledger that reads everything again.

### Continue with more calls

An investigation that stopped at its budget can go on from where it stopped instead.
When the run failed with `call_ceiling`, `model_call_limit`, or `budget_exhausted`, its requester sees `continue` in `allowed_actions` and sends `POST /api/v1/observe/{id}/continue` with `extra_calls`, from 1 to 20, and an optional `note`.
Without `extra_calls`, the run gets 20 more calls.
The continuation is a new run with `continues_id` set to the stopped run and `extra_calls` set to the calls requested, filed into the same observation.
The continuation starts from the stopped run's last agent state and ledger, so it keeps every evidence line and doesn't route or sweep again.
The built-in agent raises its call limit to the calls already made plus `extra_calls`, past the usual ceiling when needed, and records a `stage` step with `budget`, such as `Continued with 10 more model calls: the budget went from 20 to 30`.
`extra_calls` is a model call budget, not a cost budget, and the run's cost limit still applies to the continuation on its own.
A run continues once, a continued or retried run offers neither action again, and only the requester can continue it.

### Resume

An investigation that failed on the model provider, with `rate_limited`, `provider_error`, or `call_timeout`, offers `resume` to its requester: `POST /api/v1/observe/{id}/resume` with an optional `note`.
A run that failed with `provider_auth`, because the provider refused the server's API key, offers no `resume`, because it would fail the same way until an Admin replaces the key.
A resume is a continuation with no extra calls.
The new run starts from the failed run's agent state and ledger, keeps the call limit it had, and records the step `Resumed where the earlier run stopped; the ledger and the reads so far are kept`.
A question asked in a chat with no dashboard resumes the same way, as [Chat](../use/chat.md) describes.
Retry stays open for a fresh start.
Continue and resume refuse a run that isn't the requester's with 403.
For any other run they answer 409 with `allowed_actions` and a `reason`: `failure_code` when the run failed for another reason, and `continued` or `retried` when the run already has a successor.

## Reference

### Request fields

The request takes these fields:

| Field | Meaning |
| --- | --- |
| `kind` | `investigate`. |
| `prompt` | The question. |
| `dashboard_id` | The dashboard the question is about. |
| `panel_id` | One panel of that dashboard. Needs `dashboard_id`. |
| `observation_id` | An existing observation to write into. |
| `from`, `to` | The window the agent looks at. Both or neither. |
| `as_of` | Admin only. Runs the investigation as of a past time. |

The `from` and `to` fields follow these rules:

- Each is a relative time such as `now-1h`, epoch milliseconds, or an RFC 3339 time.
- `from` must be before `to`, and the two can be at most 400 days apart.
- Without them, the agent starts from the last hour and widens it when the question needs more.
- With `as_of`, `to` must not be later than `as_of`.

The `observation_id` field follows these rules:

- The answer is `404` `not_found` when you can't see the observation.
- The answer is `403` `forbidden_role` when you can't comment on it.
- Without `observation_id`, the investigation is private and opens no observation.

The `as_of` field follows these rules:

- It is an RFC 3339 time or epoch milliseconds in the past, and the server refuses a relative time.
- Every relative time in the run, such as `now-1h`, resolves to it.
- `observe investigate --as-of TIME` sets it, where `TIME` is the time to investigate as of; see [Investigate a past incident](../use/investigate.md#investigate-a-past-incident).

### Who can start one, and limits

The following rules say who can start an investigation and which limits apply:

- An investigation that writes into an observation needs the Editor role or above, and view access on the dashboard when one is named.
- A private investigation needs Comment on the dashboard when one is named, and otherwise only a signed-in member.
- Private or not, an investigation counts toward the limits below.
- A caller can have 3 investigations queued or running at once.
  The fourth answers `429` `too_many_requests`.
- The instance can have 10.
  Beyond that, the answer is `429` `agent_busy`.
- The answer is `503` `agent_unavailable` when no model is configured.
- A question asked privately with `kind` `ask` and a `dashboard_id` or an `observation_id`, or `observe investigate --private`, is a different request.
  It needs Comment access, counts toward none of these limits, and keeps its answer on the request until its asker files it as an observation.
  Use `POST /api/v1/observe/{id}/observation`, `observe save-answer`, or `save_run_answer`.
- A `panel_id` that isn't a panel of the dashboard's latest version answers `422` `unknown_panel`.

### The finding

A finding has these parts and limits:

| Part | Limit |
| --- | --- |
| Markdown | At most 400 words and 4,000 characters, as plain Markdown with no HTML. |
| Evidence | Up to 8 data panels, with ids `evidence-1` to `evidence-8` in the order the agent sent them, each in the finding's window or its own. |
| Window | The window the finding was made for. |

The evidence follows these rules:

- The server runs every evidence query when the agent saves the finding.
- The server refuses a panel whose query fails or returns no data, and the agent repairs or drops the panel.
- When a datasource didn't answer in time, the agent drops those panels and says in the text that it didn't read their data.

The Markdown follows these rules:

- The server appends a note when it refused reads after the run reached its limit of model calls (the task type's limit by default, set for every investigation by `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS`), or when a datasource didn't answer.
- That note counts toward the 400 words and the 4,000 characters.

A finding has the ID of its observation when the save creates the observation, and its own ID when the run already had an observation.
Its `observation_id` names the observation either way.

### The finding API is deprecated

The server no longer has the finding tools `create_finding`, `list_findings`, and `move_finding`, the command `observe findings`, the route `POST /api/v1/findings/{id}/move`, the comment target `finding:FINDING_ID`, or the search kind `finding`.
The routes that list and read findings, make a dashboard from a finding, and read its evidence data remain under `/api/v1/findings` as adapters over observations that the web app still reads.
Every finding route answers with a `Deprecation` header, and a finding carries its `observation_id`.
For a saved finding, use `/api/v1/observations`, `create_observation` with `add_block`, `list_observations`, and `observe o` instead.
A chat-only answer has no observation, so the finding routes stay for it.

### `observe investigate` flags

The command takes these flags:

| Flag | Meaning |
| --- | --- |
| `--dashboard`, `--panel` | The dashboard, and one of its panels, that the question is about. |
| `--observation` | The observation to write into, by ID. |
| `--from`, `--to` | The window, both or neither. |
| `--at`, `--block` | The spot or block of an observation the question is about. |
| `--as-of` | Admin only. The time to investigate as of. |
| `--private` | Answer privately about `--dashboard` or `--observation`. |
| `--no-wait` | Print the request ID and exit. |
| `--timeout` | Stop waiting after this long. The run keeps going. |
| `--open` | Open the finding in the browser once it is saved. |

### Tools of the built-in agent

The agent also gets `save_finding` in a new-dashboard or revision request that only asks a question.
There the answer stays on the request, where its asker and Admins can read it, until the asker files it as an observation.

## Related resources

How-to guides:

- [Investigate](../use/investigate.md) to ask from the web app and read a finding.
- [Chat and follow-ups](../use/chat.md) to continue an investigation in a chat.
- [Observations](../use/observations.md) for the page a finding is written into.
- [CLI](../use/cli.md) and [MCP](../use/mcp.md) to start one from a terminal or an agent of your own.

Concepts:

- [How the agent builds a dashboard](agent.md) for the tool loop, limits and guards every run shares.

Reference:

- [Configuration](../reference/configuration.md) for the settings that bound an investigation.
