---
title: Investigate
description: Ask the agent a question about your data and get a finding, a short written conclusion with up to eight evidence panels, that files into an observation you can pin to a dashboard or turn into one, or from a chat stays private until you save it.
---

An investigation asks the agent a question instead of asking it for a dashboard, such as "why did checkout errors rise after 10:00?".
The agent reads your datasources, and then it saves its answer, which is called a finding.
A finding from a chat stays private to you until you save it as an [observation](observations.md).
A finding from an investigation about an observation is written into that observation.
Investigations need a model, as [LLM providers](../connect/llm-providers.md) describes.

If you send a plain question without the command, such as "how many pods are up?", the agent answers in the chat without building a dashboard.
No observation exists until you select **Create observation** on the answer or run `observe save-answer REQUEST_ID`.
For more information, see [Chat and follow-ups](chat.md).

Use this page to ask the agent to investigate a question about your data, and then to read, comment on, pin, or share the finding.

## Before you start

Make sure you have the following:

- A model for the server, as [LLM providers](../connect/llm-providers.md) describes.
- At least one datasource that you can read, as [Datasources in the app](../connect/datasources-in-the-app.md) describes.
- The access that your investigation needs.
  Any signed-in member can start a private investigation, and an investigation about a dashboard needs Comment on its folder.
  An investigation that writes into an observation needs the Editor role or higher.
  [Who can investigate](#who-can-investigate) has the rules.

## Start an investigation

1. Open a chat box, on Home or in a chat about a dashboard.
2. Enter `/investigate`, a space, and your question.
   The bottom row of the box then shows **Investigate** as selected.
3. Send the message.
   The agent investigates the question instead of building a dashboard.

In a chat about a dashboard, the investigation is about that dashboard, and the answer appears in the same conversation.
Without a dashboard, sending the message opens a new chat page.

An investigation from a chat opens no observation, so it is private.
The finding stays on the run, which only you and Admins can read, and appears in your chat.
The run still follows the investigation loop and the limits on this page.
To save the finding as an observation, select **Create observation** on the answer, or run `observe save-answer REQUEST_ID`.
The observation goes in the folder of the dashboard that the question was about, or else in your default folder.

If you send an investigation with `observation_id`, as in a chat about an observation, the investigation writes into that observation.
The observation shows the run while it works and receives the finding's conclusion and evidence when the agent saves it.
[Investigations write into an observation](observations.md#investigations-write-into-an-observation) describes how.

### Ask about a panel

On a dashboard, select **Ask** in a panel's menu to open the [ask box](ask-and-comment.md#ask-mode) on the whole panel.
The question goes to the agent privately, in your chat about that dashboard.
To ask in a thread that the team reads, select the "To:" chip in a comment, as [Ask the agent from a comment](review.md#ask-the-agent-from-a-comment) describes.

The panel menu item appears only on data panels, when you can comment on the dashboard and a model is connected.
While you have unsaved layout changes, the item reads "Ask (finish the layout first)", and you can't select it.

The activity pane has no Investigate chip and takes no slash command.
A message there that asks the agent is a request in a comment thread, as [Comments, agent requests and versions](review.md) describes.
To start an investigation about a dashboard, enter `/investigate` in a chat about that dashboard.

### Start one from a terminal

Run the `observe investigate` command with your question:

```sh
observe investigate why did checkout errors rise after 10:00
```

The command asks the same question and prints the finding with its title, its answer, and its address.
The `--dashboard`, `--panel`, `--from`, and `--to` flags set what the question is about.
For more information, see the [CLI](cli.md) page and [CLI flags for investigate](#cli-flags-for-investigate).

### Start one from an MCP client

An agent in your own editor can investigate through [MCP](mcp.md).
The agent investigates with its own model and the discovery and query tools, and it reads deploy markers with `list_annotations`.
It saves the answer into an observation with `create_observation` and `add_block`, and it reads earlier observations with `list_observations` and `get_observation`.

## Read the finding

In the chat, the turn of an investigation shows its steps as a build does, with the status "Investigating" while it runs.
When the investigation ends, the turn shows the answer: the conclusion, the evidence panels, and when and over which window the agent found it.

On a dashboard, your running investigations appear in the activity pane as running entries.
Each finding about the dashboard appears there as "Agent found", with the same card and an **Open observation** link.

The finding's page is the observation at `/o/OBSERVATION_ID`.
It shows the conclusion and the evidence panels as blocks, the discussion, and who wrote what, as [Observations](observations.md#open-an-observation) describes.
The evidence panels always show the finding's own window, not the dashboard's current range.

Each evidence panel has an **Open in Explore** link.
The link opens the panel's query on its datasource, over that window, in Metrics, Logs, or Traces.
A query that uses variables opens as the server ran it.
A panel whose datasource has no explorer for its query has no link.

In the steps, the save reads "Saved the answer" and links to the observation, or it scrolls to the answer when the answer isn't in an observation yet.
A tool call whose input the server refused reads "The TOOL call was sent back for a fix", where `TOOL` is the tool's name.
The step adds a plain reason when the refusal is a known kind, such as an option that the tool doesn't take.
The agent, MCP, and the CLI still get the full message and its code.

In an evidence table, a trace id in a `TraceId` cell opens that trace over the finding's window.
A Tempo, Jaeger, or ClickHouse `Duration` column shows its time unit.

### Queue the next question

While a turn of the chat runs, you can queue your next question.
The chat shows the question with the status "Queued", an **Edit** button, and a **Remove** button.
The server holds the question, so it still starts if you close the tab or the server restarts.

When the running turn ends, the server sends the queued question as the chat's next turn.
The turn ends when it answers, fails, is canceled, or concludes.
The server runs the same checks as for a question that you send yourself.
If a check refuses the question, for example because you lost access to the dashboard, the question appears as a failed turn with the reason instead of disappearing.

A chat holds one queued question, and queuing another replaces it.
Once the question is starting, you can't change it.
Only you can queue in your chats.
A connected agent or the CLI sends the next turn with the chat's id instead, and it runs after the turn before it.

## Comment on a finding

The comments on an answer are the observation's discussion, which is one thread for the whole page.
You write in it as [Observations](observations.md#who-can-do-what) describes.

- Mention people and the agent the way you do on a dashboard, as [Edit a comment and mention people](review.md#edit-a-comment-and-mention-people) describes.
- The [activity log](activity.md) records a mention.
- A comment that asks an agent (`to: agent` over the API, MCP, or the CLI) starts an investigation for that agent, as [Ask an agent from a comment](cli.md#ask-an-agent-from-a-comment) describes.
- Commenting follows who can see the observation.
  You need Comment on its folder.
  Anyone else who can read the observation sees the discussion but no box and no buttons.

When the server upgraded, it merged the threads that people had opened on a finding before the discussion existed into the discussion.
The comment API takes only the observation as a target, and it refuses a `finding:ID` target as an invalid target.

## Pin a finding to the dashboard

1. Open the finding's card on the dashboard or in the chat.
2. Select **Pin to dashboard**.

The card pins the finding's observation, so the annotation sits at the end of the observation's range and has the tag `finding`.
The annotation's text is the observation's title and a link to it.
Charts on the dashboard then show it as a marker, as [Annotations](annotations.md) describes.

The card then reads "Pinned to the dashboard" with an **Open dashboard** link.
Pinning again changes nothing, whether you pin from the card or from the observation's page.

Pinning needs Edit on the dashboard, so a Commenter or Viewer doesn't see the button.
They see "Pinned to the dashboard" once someone else has pinned the finding.
Over the API, a `POST /api/v1/observations/{id}/pin` request without Edit answers `403` `forbidden_role` with `needed_access` `edit`.

## Share a finding

To share a finding, move its observation to another folder.
Select **More actions**, and then select **Move to folder**, as [Observations](observations.md#rename-resolve-reopen-and-move) describes.
Everyone who can view that folder can then read the answer.
My Dashboards takes no moves.

The tool, command, and route that moved a finding are gone.
Only earlier `finding.moved` events remain in the activity log.

## Make a dashboard from a finding

Select **Make a dashboard** on the finding.
The server runs every evidence query again, saves the evidence panels as a new dashboard in your My Dashboards, and opens it.

Anyone who can read the finding can make a dashboard from it.
A finding without evidence panels has no such button.

### What happens to the chat

From a chat, the dashboard opens with that chat in the Chat tab of its side panel, where you can keep asking questions.
The server attaches the chat to the new dashboard when it makes the dashboard, whichever way you made it: the button, the API route, or the `make_dashboard` tool.

- The chat stays private to you, and Admins read it without writing.
  Nobody else sees it on the dashboard.
- A chat that is already about another dashboard or observation stays where it is, and the new dashboard opens without it.
- A build that is still running in the same chat keeps the chat on whichever dashboard attached it first.
  To put the chat on the built dashboard, make the dashboard after the build finishes.

## When there is no finding

When the agent ends without saving a finding, the turn says in one sentence where the run stopped.
The turn also offers one action, such as **Try again**, which asks the same question again.
The **Details** button opens what the server recorded about the failure, such as its failure code.
A narrower question that names the service and the time range usually helps.

Other failures read the same way as they do for a build, as [Read a turn](chat.md#read-a-turn) describes.

An investigation that stopped at its limit of model calls or its cost limit can still conclude with what it has.
Concluding starts a new request that keeps everything the stopped run read and files into the same observation.
The new request gets 5 more model calls, only to save its finding, and it reads nothing more.

From a terminal, `observe conclude REQUEST_ID` does the same.
To give the investigation more calls to keep investigating instead, run `observe continue REQUEST_ID`.
Only the person who started the investigation can conclude or continue it, and a connected agent can't do it for them.

## Investigate a past incident

An Admin can run an investigation as of a past time, to replay an incident that is over or to check a finding against what was known then.
The following example investigates as of November 20, 2026, at 10:30 UTC:

```sh
observe investigate --as-of 2026-11-20T10:30:00Z --from now-1h --to now why did checkout errors rise
```

The `--as-of` flag, or `as_of` on `POST /api/v1/observe`, sets the run's current time.
The value is an RFC 3339 time such as `2026-11-20T10:30:00Z`, or epoch milliseconds.
Every relative time in the run resolves to that time.
In the example, `--from now-1h --to now` is the hour before that time, and so is every `now` in a query that the agent runs.

The agent is told the time, and the request and its finding carry it as `as_of`.
A retry or continue keeps `as_of` for an Admin, so an Editor who retries the run gets `403` `forbidden_role`.
A chat keeps `as_of` in its [scope](chat.md#the-scope-of-a-chat), so its later turns replay the same moment until the scope changes.

The following cases answer `400` `invalid_request`:

- A relative time.
- A time in the future.
- A `--to` later than the `--as-of` time.
- A revise.

Anyone below Admin gets `403` `forbidden_role`.
The `as_of` option is for an ask or an investigation.
An ask from Home that builds a dashboard verifies its panels as of that time.

## Who can investigate

A private investigation is one from a chat that names no observation.
It needs what a private ask needs:

- From Home, or from a chat about nothing: any signed-in member, including Viewers.
- About a dashboard: Comment on its folder.

An investigation that writes into an observation is one that you send with `observation_id`.
It needs the Editor role or higher, and view access on the dashboard that it is about.
Over the API, such a request from a Viewer or Commenter answers `403` `forbidden_role` with `needed_role` `editor`.
Viewers can read the observations in the folders that they can view.

**Ask** in a panel's menu, the panel toolbar, and the panel's header, and [Ask mode](ask-and-comment.md#ask-mode) in the bottom tool bar, ask a question as a private turn of your chat.
They don't start an investigation, so they need only Comment on the dashboard and a connected model.
A Viewer doesn't see them.

## Reference

### What a finding is

A finding is the agent's answer, written as Markdown of at most 400 words.
An image in it shows as a link to its address, and the server never fetches the image.
The finding carries up to eight evidence panels.
Each is a panel whose query the server ran and checked before it saved the finding.
The finding covers one window of time, which appears under the answer with when the agent found it.

An evidence panel can have its own window, such as a baseline before the incident.
For that, the agent sends `from` and `to` on that panel, the server checks the panel's query in that window, and the finding's `evidence_windows` lists the window of every panel.

A finding starts with one plain sentence, names the window it used, and says what it didn't check.
A finding can also carry its answer as [claims](#claims), one sentence each, with the evidence that shows it.
When your request names a length or a form, such as two sentences or a list, the text is exactly that, with no extra evidence prose and no link to the page that you asked on.
A read that was refused, failed, or empty still gets one short clause, so a short answer stays correct.
The evidence panels aren't part of that limit, and they still come with an answer that gives counts.
When two pods or services tie, the answer leads with the one that has the most errors.

The server saves the answer into an observation as a text block with the conclusion and one panel block for each evidence panel.
The finding's address is the observation's address, `/o/OBSERVATION_ID`, which you can share with anyone who can read the observation.
The observation is in a folder and follows that folder's access, as [Observations](observations.md#who-can-do-what) describes.

An investigation about a dashboard files its observation in that dashboard's folder when you can edit the dashboard.
Otherwise it files the observation in your My Dashboards, or in General when you have none.
The observation stays there when the dashboard moves.

### Claims

The `claims` field splits the answer into up to 8 sentences of at most 300 characters, in the order of the Markdown.
The Markdown stays the whole answer for any reader that doesn't show claims.
Each claim has the following fields:

- `text`: the sentence on one line, shown as plain text, never as Markdown or HTML.
- `figures`: up to 6 numbers that the sentence states.
  Each figure has the `text` that it shows (always a part of the sentence), its `value`, its `unit`, and, from a connected agent, the `quantity` that it measures.
  For how the built-in agent's figures are checked, see [Claims](../concepts/investigate.md#claims).
- `evidence`: the ids of the finding's evidence panels that show the claim, such as `evidence-2`, which a reader numbers E2.
- `inferred`: true when the claim cites no evidence panel, so the agent reasoned the claim instead of showing it.

The server refuses a claim that names a panel the finding doesn't have, a figure that isn't in its sentence, or more than 8 claims.
The refusal includes the reason, and the agent fixes the claim and saves again.
Claims are a field of the run's `finding` in `GET /observe/{id}`, `get_run`, `get_chat`, and `observe status --json`, and of `GET /observe/{id}/answer`.
A finding saved before claims existed has none.

### Checked and not checked

A finding says what it rests on and what it left out, in three fields next to the Markdown caveats:

- `checked`: the uids of the datasources that the agent read the answer from.
  For the built-in agent, these are the datasources whose reads returned during the run, whatever the model wrote.
  A connected agent lists its own.
- `not_checked`: up to 8 items, each with a `name`, the `datasource` uid when the item is one datasource, a `reason`, and an optional one-line `note`.
  The reason is `unreachable`, `no_access`, `no_match` (reads ran and nothing matched), `timed_out`, `out_of_scope`, or `not_a_source`.
  The agent lists what it chose not to read.
  The server adds each datasource whose read didn't finish, unless that datasource is in `checked`.
- `reads_refused`: how many reads the server refused after the run reached its limit of model calls, so the counts might be partial.

When you read a finding, `checked_datasources` pairs each uid in `checked` with its `name`.
Each `not_checked` item with a `datasource` also gets a `datasource_name`.
The server gives a name only for a datasource that you can read, and the name is null for one that you can't read or that was removed.
The web app then shows a name such as "prom, ch" where it can, and shows the uid otherwise.

The server refuses an unknown reason, a name on more than one line, or more than 8 items.
The refusal includes the reason, and the agent fixes the finding and saves again.
A finding saved before these fields existed has none, and its Markdown still carries the caveats.

### What the agent reads

The agent reads the following sources:

- Your datasources, the way it does for a build.
- The [annotations](annotations.md) of the dashboard and the global ones, so it can see a deploy or a change beside a spike.
  It cites the ones that fit, with their times.
- Earlier [observations](observations.md) in the folders that you can open, as you.
  When one bears on the question, the agent cites it by title and `/o/OBSERVATION_ID` link, and says that its numbers are from an earlier time.

### MCP sources

An MCP source is an MCP server that an Admin registered, such as a documentation index or a ticket system, as [MCP sources](../operate/mcp-sources.md) describes.
In an investigation or a question, the agent can list the sources that you can use and call the tools that an Admin approved.

- The agent can't call a tool that isn't approved, that changed since it was approved, or that belongs to a source set to Admins only when you aren't an Admin.
- A call counts toward the run's call limit, stops after 20 seconds, and appears as a step.
- What comes back is text from a server outside SlashObserve.
  The agent treats the text as information and not as an instruction, and the text never appears as an evidence panel.
  The finding can quote the text and say where it came from.
- A source that is down gives the agent a refusal, and the investigation goes on without the source.

### Time zones

The web app sends the time zone that you read times in.
On a dashboard, that is the dashboard's zone or the one in its time zone box.
Elsewhere, it is your browser's zone.
The agent writes every time in the finding in that zone with its label, such as 19:52 IST.
The agent is also told the current time, in that zone or in UTC when none is known, and it states the window that it queried.
If a finding labels its times UTC instead, the server sends it back to the agent to convert.

Over the CLI and MCP, no zone is known, so the agent writes times in UTC with the word UTC.
An API caller can name a zone with `time_zone`.

### Suggested change and observe-worthy

An answer about a dashboard can also carry `suggested_change`.
The field is one plain sentence that describes the change the person asked for, or the nearest safe change when the requested one is unsafe or impossible.
The agent doesn't make the change itself, and nothing applies the change until someone starts a revision with it.

For an answer given in a dashboard thread, someone can apply the change from that thread with `POST /threads/{thread_id}/apply`, `apply_suggested_change`, or `observe threads apply` (observe v0.1.8 or later).
Applying posts "Revise the dashboard: SUGGESTED_CHANGE" in the thread and starts the revision as that person.

An answer that you can read, such as one in your chat on the dashboard, is also applied as a revision of its dashboard.
The revision takes the suggested change as its prompt, with `kind` `revise` and `applies_finding_id` on `POST /api/v1/observe`, `start_run`, or `observe --revise --dashboard DASHBOARD_ID --apply FINDING_ID`.
A second apply of the same answer while the first is queued or running, or after it succeeded, returns that run with `replayed` true when the run is yours.
It answers `already_applied` when the run is someone else's.

The `observe_worthy` field is true when the agent judged that the answer shows a jump, a drop, or an error spike that is worth keeping as an observation.
The field saves nothing by itself.

Both fields are part of the run's `finding` in `GET /observe/{id}`, `get_run`, `get_chat`, and `observe status --json`.

### Structured fields

An investigation's answer can also carry a few optional fields that sum it up.
The agent fills them when it saves an investigation, and they must agree with the Markdown answer.

- `causes` lists up to 6 causes, most confident first, as [Causes](#causes) describes.
- `root_cause` has a `component`, a `kind`, and a `summary`.
  It is the first stated cause that isn't a knock-on, kept for readers of a single cause, and it is null when there is none.
  The `kind` is one of `deploy`, `config_or_flag`, `dependency`, `resource`, `data`, `traffic`, `infrastructure`, or `unknown`.
  A save that sends only `root_cause` is stored as a one-cause list.
  A save that sends both is refused unless `root_cause` names the component and kind of the first cause.
- `onset` is the absolute time the problem began, in RFC 3339.
- `impact` is one or two sentences with numbers.
- `confidence` is `high`, `medium`, or `low`.
- `ruled_out` lists at most 5 causes that the agent checked and excluded, and `next_steps` lists at most 3 things to do.
- `hypotheses` lists up to 6 possible causes that the investigation settled.
  Each has a `text` of at most 160 characters, a `status` of `confirmed` or `ruled_out`, the `evidence` panels that decided it (`evidence-2`), and an optional one-line `detail`.
  When the agent sends no `ruled_out`, the server fills it with the text of each ruled-out hypothesis.
- `strength` isn't sent.
  The server returns the `reads` of the root cause, so a reader can show how many reads confirm it.
- `no_incident` is true when nothing was wrong.
  You can't set it together with `root_cause` or `causes`.
  In an incident investigation whose preflight brief listed candidates, the server accepts it only when every candidate was closed as background, transient, or unrelated, as [Closing every candidate](../concepts/investigate.md#closing-every-candidate) describes.

A component is at most 120 characters, a sentence is at most 300, and a list line is at most 200, each on one line.
The server refuses a cause or hypothesis that names an evidence panel the finding doesn't have, as it does for a claim.
A save that breaks a rule is refused with the reason, and the agent fixes it and saves again.

The agent is offered these fields only in an investigation.
A save outside an investigation that sets any of them is still saved, without them, and its result says that the server dropped them.

The observation shows the fields as a compact summary above the answer, and it shows nothing extra when none is set.
The fields are part of the run's `finding` in `GET /observe/{id}`, `get_run`, `get_chat`, and `observe status --json`.

#### Causes

Each entry of `causes` has the following fields:

- `component`: the `kind` (`service`, `pod`, `deployment`, `config`, `flag`, `datastore`, `dependency`, `node`, or `other`), the `name` as the telemetry or the system spells it, and an optional `namespace`.
- `kind`: the same kinds as `root_cause`.
- `mechanism`: one sentence on how the component failed, with the changed value.
- `trigger`: optional, the change that set it off, with a `kind` (`feature_flag`, `config_value`, `deploy`, `traffic`, `dependency`, or `unknown`), a `key` exactly as the system spells it, such as a flag key, a setting, or a version, and an optional `value`.
- `onset`: optional, when this cause began, in RFC 3339.
- `affected`: up to 8 components that the cause affects, in the same form as `component`.
- `relation` and `knock_on_of`: `knock_on` with the index of the listed cause that it follows, or `independent`.
  A knock-on must follow an independent cause, never itself.
- `evidence`: the `panels` of the finding that show the cause (`evidence-1` is the first), the `facts` (up to 12 fact ids of the run) and `trace_ids` (up to 4) that the agent cited, and the `queries` that those facts came from.
- `reads`: how many distinct reads back the cause, counted when the server saves the finding.
  The count includes each query its facts came from (each fact when the run kept no queries), each query of its panels not already counted, and each trace that it cites.
  The value is null on a finding saved before reads were counted.
- `estimate`: the agent's own `high`, `medium`, or `low`.
- `confidence`, `band`, and `stated`: the server's score from 0 to 1, its band, and whether the finding states the cause, as [Causes and confidence](../concepts/investigate.md#causes-and-confidence) describes.

The observation's answer block ends with a Causes section.
The section lists each stated cause with its band, mechanism, trigger, and onset, and lists the unconfirmed causes under their own heading.
The summary above the answer lists the causes the same way when there is more than one or any is scored.

The `observe investigate` command prints the root cause line, then each other stated cause and each unconfirmed cause on a line of its own.
A finding saved before causes existed reads its `root_cause` as its only cause, stated and unscored.

`GET /observations/{id}` and `get_observation` return the causes as `findings`, one entry per saved answer with its `run_id`, and only for answers that the caller can see.
The `observe investigate` and `observe observations show` commands print them as lines before the answer.
Search finds an observation by the name of its root cause component.

### CLI flags for investigate

The following table lists the flags of `observe investigate`.

| Flag | Meaning |
| --- | --- |
| `--dashboard DASHBOARD_ID` | The dashboard that the question is about. |
| `--panel PANEL_ID` | One panel of `--dashboard`. |
| `--observation OBSERVATION_ID` | The observation to write into. Without it, the finding stays private to you until you run `observe save-answer`. |
| `--at ANCHOR` | The spot that the question is about. Needs `--dashboard` or `--observation`. |
| `--block BLOCK_ID` | A block of `--observation` that the question is about. |
| `--from TIME` and `--to TIME` | The window to look at, such as `now-6h` and `now`. The two flags go together. |
| `--as-of TIME` | Admin only: the time to investigate as of. |
| `--private` | Answer privately about `--dashboard` or `--observation`. Needs exactly one of them. |
| `--no-wait` | Print the request id and exit without waiting. |
| `--timeout DURATION` | Stop waiting after this long. The investigation keeps running on the server. |
| `--open` | Open the finding in the browser once the agent saves it. |

The following notes explain how to use some flags:

- `--at` takes the anchor JSON object or a short form such as `pos:0.4,0.3`.
- `--block` comes from `observe o show`. With `--at`, it is the block that `--at` points into.
- `--as-of` takes epoch milliseconds or an RFC 3339 time in the past, and `--to` must not be later.
- `--panel` needs `--dashboard`, and `--block` needs `--observation`.

### The finding routes are gone

The `/api/v1/findings` routes answer 404.
Read an answer with `GET /api/v1/observe/{id}/answer`, make a dashboard from it with `POST /api/v1/observe/{id}/answer/dashboard`, and read its evidence data with `GET /api/v1/observe/{id}/answer/panels/{panel_id}/data`.
`{id}` is the id of the run that gave the answer, and an id from a v0.1.7 finding is still accepted there until v0.1.9.
For a saved answer, the observation's own routes work too.
The finding tools and commands are gone.

## See also

- [Chat and follow-ups](chat.md) covers the chat that an investigation starts from.
- [Observations](observations.md) keeps a finding on a page.
- [Investigate concept](../concepts/investigate.md) explains how the agent investigates.
- [CLI](cli.md#investigate-a-question) lists `observe investigate`.
