---
title: Chat and follow-ups
description: Ask the agent for a dashboard or an answer in plain words, watch the build, read each turn, follow up, share answers, and find, rename, pin and delete your chats.
---

The chat on Home and on the Ask page at `/ask` turns a sentence into a saved dashboard or a written answer.
The server runs the agent against your configured datasources and checks every query it writes.
A request for a dashboard saves a new dashboard, and a question gets an answer in the chat.
The chat needs a model; see [LLM providers](../connect/llm-providers.md).
For a first run, follow [Your first dashboard](../get-started/first-dashboard.md).

The same chat works from the CLI (`observe "<prompt>"`), over MCP (`start_run`) and over HTTP (`POST /api/v1/observe`); [Use the chat from the CLI, MCP or HTTP](#use-the-chat-from-the-cli-mcp-or-http) shows each.

This page helps anyone who wants a dashboard or an answer from the agent ask for it, follow the build, share the answer and manage their chats.

## Before you start

Before you ask the agent, check the following:

- The server needs a model; see [LLM providers](../connect/llm-providers.md).
- Connect at least one datasource you can read; the agent does not answer from memory, and the box is disabled without one.
  See [Datasources in the app](../connect/datasources-in-the-app.md).
- Any signed-in role, Viewers included, can ask from Home or the Ask page; a chat about a dashboard needs Comment on its folder, and a change from an answer needs the access [Change a dashboard from an answer](#change-a-dashboard-from-an-answer) names.
- To use the chat from a terminal, install the [CLI](cli.md) and sign in.

## Set the scope

A bar above the box holds the chat's scope as three pills: the window, the datasources with their health, and the services, such as "Last 1h 20:19 to 21:19 IST", "Datasources 5 of 5" and "Services checkout +2".
Every run in the chat uses it, so you set it once instead of writing it into each question.

- The window pill names the window and its times, with the date only when the window is not today.
  It opens the same picker as a dashboard's time range, and next to it you pick the time zone the answers write times in.
- The datasources pill shows a dot per datasource in scope, colored by its health, and how many of them are healthy, such as "3 of 5".
  It opens the list with each one's health, such as "healthy", "slow" or "unreachable".
  "slow" means its last check took 2 seconds or more, and hovering a datasource shows how long that check took.
  Choose datasources from the list to limit the agent to them; none chosen means every datasource you can read.
  A datasource in scope that does not answer is also named in red after the pills, such as "loki unreachable".
- **Services** lists the services your datasources saw in the window, read from [Signals for the scope](#signals-for-the-scope), and shows the choice briefly, such as "checkout +2".
  The agent focuses on them and can still read others when the question needs them.
- For an Admin the window pill also holds **Replay as of a time**, which replays a past moment: enter a time and every run reads data up to it.
  The window pill then reads "As of 14 Nov 09:00 08:00 to 09:00 IST", an amber **As of** pill follows the others, and a banner under them reads "Replaying as of 14 Nov 09:00 IST. Every query reads data up to that moment; nothing after it exists for this chat." with **Back to now**.
  On the chat page the banner spans the whole width of the page.

On Home and the Ask page at `/ask` the scope is part of your first question and becomes the new chat's scope.
On the chat page the bar stays pinned under the top bar while the turns scroll, and a turn the page scrolls to, from a link or a step, stops below it.
A chat opens at the start of its finished latest turn, so a long answer shows its question and first lines, and stays at the top when that start is already in the upper half of the window; while that turn still runs, the page follows its end.
In a chat, a change saves at once and applies to the next run; only the chat's owner can change it, and anyone else sees the pills as text.
On a phone the pills sit on one row, such as "Last 1h", "5 datasources" and "checkout +2", and each opens the same choices.
[The scope of a chat](#the-scope-of-a-chat) has the details.

### Start from what changed

Home and the Ask page put the scope bar at the top, above "What do you want to see?" and the line "Every answer here is for the scope above. Change it once, every run uses it.", which a phone leaves out.
The box sits at the bottom of the page, and its placeholder names the scope, such as "Ask about checkout, payments and frontend in the last 1h"; on a phone it reads "Ask about the last 1h".

Under the heading, **Suggested for this scope** lists [Suggested questions](#suggested-questions) built from the services and signals the scope found, one per row with its kind (Ask, Investigate or Revise), such as "Investigate Why did payments errors rise at 20:41?".
On a phone the list is headed "Start from what is happening".
Choosing an ask or an investigation starts it at once with the scope; choosing a Revise opens the box with the text, **Revise** picked and a "Dashboard: `<title>`" chip, so you check it and press Enter.
Until the server has suggestions, or when it has none, the rows show the [example prompts](#controls-chips-and-examples) instead.

On a wide window a side panel beside the page has two tabs.
**Changed** lists the biggest [moves per service](#what-changed) in the window against the window before it, such as "payments errors per minute, up 6x", under a line such as "The biggest moves in the last 1h, against the hour before. Read from prom and ch every 5 minutes."
A rise in errors is marked red, and a rise in latency or a drop in traffic amber.
An errors-per-minute move draws a sparkline of the current window from its `points`, with a dashed line where the rise started; a move without points draws none.
Each move has **Investigate**, which starts an investigation of why it moved, and **Ask**, which asks how it changed; both start a new chat with the scope.
**Datasources** lists each datasource in the scope with its health and when it was last checked.
**What changed** in the top bar closes the panel and opens it again; closed, and on a narrower window or a phone, the moves are listed under the suggestions.

Suggestions and changes show for a window that ends now and lasts from 5 minutes to 24 hours.
While an Admin replays a past moment with **As of**, they read the data as of that moment and say so.

**Your recent chats** lists your five latest chats with **All chats**; see [Find, rename, pin and delete your chats](#find-rename-pin-and-delete-your-chats).

## Ask for a dashboard

To ask for a dashboard, follow these steps:

1. Open Home or `/ask`.
2. In the box at the bottom of the page, which names the scope, enter a request and press Enter.
   For example: `checkout p99 latency, last 6h`.
   Shift+Enter adds a line.
3. The chat opens at `/c/<request id>`.
   The status line reads "Working on your request", and the steps list what the agent is doing, such as "Listed 14 metrics on prom".
4. When the agent saves the first panel of a new dashboard, the page moves to the build page at `/b/<request id>`.
   Each accepted panel appears as soon as it is saved, and the status line reads "Building, 12 of 40 panels".
5. When the build ends, the page opens the dashboard with the chat in the Chat tab of its side panel, also when the agent saved an answer along with it.
   The chat shows a result card with the title, "N panels from `<datasources>`" and "Saved as version 1".
   On the chat page the same card offers **Open dashboard**.

The dashboard goes to your My Dashboards, where only you see it until you publish it from its Share pane; see [Folders](../teams/folders.md).
Name a folder in the request and the agent builds the dashboard there when you can create dashboards in that folder.
If you cannot, or no folder has that name, the agent builds it in My Dashboards and the version summary says so.
Move it from the dashboards list; see [Roles](../teams/roles.md).

A dashboard has 2 to 8 panels unless you ask for another number.
The agent adds variables only when the request asks for a breakdown people filter on.
It uses the time range you state ("last 6h" becomes `now-6h` to `now`), and otherwise the last hour.

### When it already exists

Before it builds anything, the agent checks the dashboards and observations you can read for one that already covers the request.
When it finds one, it builds nothing and the chat ends with an answer that lists up to 5 matches, each with its title, folder, owner, when it last changed and whether it covers the request or part of it.
Each title opens the dashboard or observation, and a match you cannot view is left out.
Choose **Build a new one anyway** under the answer to send the same words again, with the same datasources, services, window, model and effort, and with the check turned off; the run then records the step "Built without checking what already exists, as the requester chose".
Over HTTP the same choice is `build_new: true` on `POST /observe`, allowed only on a request for a new dashboard; any other request with it answers 400 `invalid_request`.

If the run stops early, the chat ends with "The dashboard could not be built" and a **Try again** button; [Read a turn](#read-a-turn) lists the causes.
To bring a dashboard over without a model, use the **Import from Grafana** link in the box's bottom row on Home or the Ask page.
It opens [Import Grafana dashboards](import-grafana.md).
With no model connected, the link sits under the "No model is connected to this server." note.

## Ask a question about your data

A message that is not a request for a dashboard gets an answer instead.
The agent reads the data and saves a short written answer in the chat.
The agent answers these messages:

- a question about your data, such as "what logs are available?";
- a request to explain a dashboard or a panel, and a why question;
- something outside the server's data;
- the meaning of an observability term, such as "what does p99 mean", which gets a definition of two or three lines tied to your data.

A request the server cannot do, such as an alert, a notification or a schedule, gets an answer that says so and what to ask for instead.
The agent builds nothing.

An answer stays in the chat, and no [observation](observations.md) is created, until you choose **Create observation** on it.
An `/investigate` request in a chat about an observation writes into that observation.
Anywhere else it is private: it opens no observation, and its answer stays in the chat, read only by you and Admins, until you choose **Create observation** on it.
When the observation it names is full, the run's first step reads "No observation to write into; the answer stays on this run", and the answer stays in the chat like any other.

An answer, the observation saved from it and a dashboard saved from it take a short title the agent writes, three to eight words.
An answer without one is titled `Answer`, or `Finding` for an investigation, and never takes words from your message.
A chat takes its title from the start of your message instead: its first line, cut at a word to 60 characters.

For why a dashboard or a window looks wrong, use [Investigate](investigate.md).

### Claims and what was checked

When the agent lists its answer as claims, the answer opens with its first line as a lead sentence, then shows the claims one sentence each instead of a block of text.
The figures in a claim are set in bold.
Each claim ends with the evidence that shows it, as numbered chips 1 to 8, or with "Inferred" when the agent reasoned it from what it read rather than showing it.
A chip unfolds the evidence and marks that panel, and each panel is labelled with its number, its title, its datasource and its window on one line; a panel the agent read in a window of its own, such as a baseline before the incident, says "its own window".
On a wide screen the evidence sits in a rail beside the chat instead, and a chip marks its panel there; see [The evidence rail](#the-evidence-rail).
**Show the answer as written**, in the **Answer actions** menu, opens the whole answer as the agent wrote it.
An answer without claims shows the written answer as before.

Under the claims the answer draws its lead chart: the panel its cause cites, else the first panel a claim cites.
When the answer names when the problem started, a line marks that moment on the chart, such as "deploy 2.14.0 at 20:41".
Drag across the chart to select a range, shaded in the accent color, then choose **Ask about 20:19 to 20:45** to ask a follow-up about that range in this chat, the way [Ask about a chart](#ask-about-a-chart) does.

Every answer then ends with one line on what it rests on, such as "✓ Checked prom, ch, tempo · ◎ Not checked loki (unreachable)":

- **Checked** names the datasources the answer was read from.
- **Not checked** names what it left out and why, such as "loki (unreachable)", "es-payments (no access)" or "per-request causality (holds nothing about this)".
  When reads were refused at the call limit, a line says the counts might be partial.
- **Strength**, on an investigation, says how many reads back its cause, such as "Confirmed by 3 reads".

An investigation's answer reads as a table instead:

- **Cause**: the root cause and how it happened, with its evidence.
- **Strength**: how many reads back the cause, and what confirmed it.
- **Ruled out**: the possible causes it tested and ruled out, each with the evidence that decided it.
- **Not checked**: what it left out and why.
- **Next step**: what to do about it.

The lead chart follows the table.
An investigation from a chat that names no observation stays "Only you": its answer offers **Create observation**, which says what the observation starts with, such as "The observation starts with the cause, E6 and the ledger.", and **Share into a thread**, and nobody else sees it until you choose one.
**Share into a thread** opens the same **Share this answer** panel as an answer's share (see [Share an answer](#share-an-answer)): the thread gets your question and the answer with its evidence, and the rest of the chat and the hypothesis ledger stay with you and Admins.

### What an answer offers

An answer's actions sit in one row, each where it applies:

- **Revise the dashboard**, on an answer about a dashboard;
- **Create observation**, and once the answer is in an observation, **Pin to dashboard** and **Make a dashboard**, which shows only when the answer has evidence panels;
- **Pin evidence**, while the rail is open; see [Pinned evidence](#pinned-evidence);
- the evidence chip, which unfolds the panels behind the answer other than its lead chart;
- **Re-run**, which opens the form of [Ask again in another window](#ask-again-in-another-window) under the answer;
- **Investigate 20:41**, in your own chat when the answer names when the problem started, which asks the agent in this chat to investigate what started then, over the answer's window, as your own message;
- the **Answer actions** menu, with **Ask again**, **Show the answer as written** and **Copy answer**.

On a phone the row puts **Create observation** first, across the full width, then **Evidence N**, which opens the evidence sheet, **Re-run** and the menu.

Each evidence panel has an **Evidence actions** menu, inline and in the rail:

- **Pin to dashboard…** adds the panel, full width under the last row, to a dashboard you can edit, as a new version; it then shows the dashboard's time range, not the answer's.
- **Add to observation…** adds it as a block to an open observation, or to a new one, in the evidence's own window.
- **Open in Explore** opens the panel's first query in Metrics, Logs or Traces over the evidence's window, as the chart's own link does.
- **Copy query** puts the panel's first query on the clipboard.
- **Ask about this chart** asks a follow-up about that panel in this chat; see [Ask about a chart](#ask-about-a-chart).

In your own chat, a panel you put on a dashboard or an observation is remembered as pinned, and its menu shows where it went; see [Pinned evidence](#pinned-evidence).

**Copy answer** puts the answer's Markdown on the clipboard, and **Copy message** next to your own message copies the whole message, also when it is folded.
**Ask again**, in the menu of the latest answer of your own chat, sends the same question once more, in the same chat or on the same dashboard.
**Ask again** is off while a run goes on.
While a run works you see its live text, but the answer is written in one piece when the agent saves it, so there is nothing to copy until then.

**Create observation** is on every answer you can save, whether or not the agent judged it worth keeping.
**Create observation** files the answer in the folder of the dashboard the chat was about, or in your My Dashboards, and the chat then links to the observation.
Saving twice files it once.
The answer keeps its card afterwards: the chip still unfolds the evidence, and the link under it reads **Open the observation**, or sits in the row when there is no evidence.
An investigation's answer shows as the observation's answer instead, with its evidence open.

## Change a dashboard from an answer

A message in a dashboard's chat is a question about that dashboard.
It gets an answer in the chat and leaves the dashboard as it is, even when it asks for a change.
The dashboard changes only when you choose **Revise the dashboard** on an answer, or send with **Revise** picked in the box.

1. Ask about the dashboard, for example in its **Chat** tab: "Add a latency row".
2. When a change fits, the answer offers it with **Revise the dashboard**.
3. Choose **Revise the dashboard**.
   The chat starts its next turn as a revision that applies that answer, so the server takes the answer's suggested change as its prompt.
4. The revision ends in a [proposal](../concepts/proposals.md): nothing on the dashboard changes yet.
   The turn reads "Proposal ready" and shows the panels added, changed, removed and moved, with the dashboard and "version 7 → 8".
   **Preview** draws the dashboard in small: one tile per panel, a dashed outline and **Added** on a new panel, **Changed** on a changed one, and a struck-through tile marked **Removed**.
   A tile notes what changed, read from the change itself, such as "Threshold 20 added", "Renamed from “Errors”" or "Queries changed".
   A removal is spelled out in an amber box, such as "This removes the panel “Error spans” and its 2 comments. They stay in version 7."
   **Spec diff** shows what the proposal changes in the dashboard's Spec, field by field, against the version it builds on, in the [evidence rail](#the-evidence-rail) where the page has one and in the turn otherwise.
   Under the diff, a line such as "Every new query ran once before the proposal was made: 2 of 2 returned data." counts the added or changed data panels whose queries returned data, from the proposal's `query_check`.
   The difference is the server's, as on the proposal page.
5. Choose **Apply as version N** to save it as the next version, **Discard** to drop it, or **Edit the request** to send a changed prompt as a new run.
   "Nothing changes until you apply." stands beside the buttons: nothing is applied until you choose **Apply**.
   The card then reads "Applied as version N" or "Discarded"; **Open proposal** opens its page with the field-by-field difference.
   When the dashboard changed since, in a way that needs a choice, **Apply** stays off and the card sends you to the proposal page.

Once the change is asked for, or was already applied from that answer, the button reads **Revision asked for**, in the chat and in any thread the answer is in.
The button stays off until you reload the page.
Asking again while that run is waiting or running, or after it succeeded, starts nothing more.
When the server refuses the revision, the reason shows in red under the button and the button stays available, for example when the answer read Admin-only data and the dashboard is in a folder everyone reads.
While no model is connected, the button is off with "No model is connected to this server, so the agent cannot make this change."
On a [starter dashboard](activity.md#audit-folder) the answer keeps its suggested change without the button and offers **Duplicate**.
On an answer about a dashboard, the evidence chip and **Revise the dashboard** work as in a [comment thread](review.md#ask-the-agent-from-a-comment).

You need Comment on the dashboard's folder, which Commenters, Editors and Admins have by default.
With Comment but not Edit, the proposal waits for someone with Edit: the turn's state reads "Waiting for Priya" with a clock, naming the editor who saved the latest version, or "Waiting for an editor", and the proposal goes to their Inbox.
The card says why, as in "You can comment on Payments but not edit it, so the proposal went to Priya, its editor, and to their Inbox.", with **Open proposal** and **Withdraw**.
The dashboard doesn't need to be yours.
See [Roles](../teams/roles.md).

A revise works on the latest version of that dashboard.
A revise keeps panel ids, positions and everything else you did not ask to change.
A revise doesn't delete panels marked unverified unless you ask.
A revise saves only after the same checks as a new dashboard.
If someone saves a version while it works, the revise restarts once from the newest one.

With **Revise** picked in the box, which a chat about a dashboard offers, the box shows a "Dashboard: `<title>`" chip and reads "Describe another change to `<title>`".
Your message is then the revision's prompt, and the turn ends in a proposal like the one above.

### Change an existing dashboard from Home

A request on Home builds a new dashboard; an existing dashboard is changed from its own chat.
When the agent finds exactly one dashboard you meant, its answer is followed by **Ask this on `<title>`** and **Open dashboard**.
**Ask this on `<title>`** asks the same prompt about that dashboard and opens it as a new chat.
The agent answers there without changing the dashboard, and the change is made only when you choose **Revise the dashboard**, which shows when you can comment on the dashboard.
Without Comment on that dashboard you get only **Open dashboard**, with the line "This request is about the dashboard `<title>`, where you cannot ask the agent."
With Comment the line reads "This request is about the dashboard `<title>`. Ask there and the agent answers about it; a change it suggests is made only when you choose Revise the dashboard."
When the agent finds none or several, the answer lists the candidates, and you open the one you mean and ask in its activity pane.

## Share an answer

The **Answer actions** menu of your own answer has these choices:

- **Show to everyone**, when the menu offers it, opens a thread on the dashboard with your question and the answer.
- **Share to thread** adds both to an open thread you pick.
- **Copy answer** copies the answer as Markdown.

Only you see the two share choices; anyone else who reads the chat gets **Copy answer** alone.

**Share** in the chat page's top bar does the same for your latest answer in the chat, to a question or an investigation.
Either share choice first opens a **Share this answer** panel at the side of the page, which shows where the answer goes and what people there read.
**Share into** names the place, such as "Observation: Checkout errors after 20:41".
**What people there will see** shows the answer as the thread will: "Ask" with its window, the question, the first line, a line such as "4 claims · evidence E1 to E3 · Checked prom, ch, tempo · Not checked loki", and "Shared by" you, "answered by Observer".
**Not shared** lists, each with a lock, what stays with you and Admins, such as "Your earlier run and follow-ups in this chat", and any evidence some readers of the thread cannot read, such as "E4 from es-payments: 2 people in the thread cannot read it".
**Note (optional)** takes one line for the thread, up to 500 characters, posted before your question in the same message.
**Share answer** at the foot of the panel shares it, and **Cancel** or the close button closes the panel with nothing shared.
On a dashboard's chat pane, which has no side panel, the same preview opens under the answer.

Once you share the answer, the menu has **Shared in the thread**, which opens that thread on the dashboard, and **Withdraw**.
**Withdraw** makes the answer private again: it removes your question and the answer from the thread.
**Withdraw** deletes the thread only when sharing opened it, so a thread you shared into keeps its other messages.
Withdraw works only while every message in the thread is yours or the agent's reply to you.
Once someone else wrote in it, the answer stays shared.
After a withdraw you can share the answer again, which opens a new thread.
Sharing an answer that is already shared, from another tab for example, adds nothing and says "This answer is already shared in its thread".

An answer to a question asked on Home is about no dashboard or observation, so you share it into an observation you can comment in: its page thread, or another thread on it.
In the web app, **Share** in the top bar opens the panel with **Share into** listing the open observations you can comment in, and shows what people there read for the one you pick.
An observation the answer could not go into is listed as "cannot take this answer" and cannot be picked, with a line saying why.
`GET /observe/{id}/share-targets` returns the same list: only observations in folders where you have Comment or more, each with `refused` set when the share would be refused there.
The answer joins the thread only, and the server never writes it onto the observation's page.

### What a share shows

Before you share, `GET /observe/{id}/share-preview`, with the same `thread_id` or `observation_id` the share would take, returns exactly what would leave your chat:

- The question, the answer's window, its title, its first line and its [claims](investigate.md#claims).
- Every evidence panel with its title, the datasources it reads and its window; a reader runs its queries under their own access.
- What the answer [checked and did not check](investigate.md#checked-and-not-checked).
- The thread it would join, or that it would open a new one, and whether the answer would also be written onto an observation's page.
- What never leaves your chat: the rest of the chat, the run's steps and reads, the hypothesis ledger, the grounding check's list and the run's usage.

When the answer reads a datasource only Admins can query, the preview names the evidence that does, says whether the share would be refused, and counts the people who wrote or were mentioned in the target thread and are not Admins.
Such an answer is shared only where only Admins read, with `restricted_content` or `restricted_answer` refused anywhere else.
The panel lists that evidence under **Not shared**, and when the share would be refused it says so in red and keeps **Share answer** off.
Leaving the restricted panels out does not lift the refusal, because the answer's text and claims might carry the figures those panels read.
Keep the answer in your chat, or share it in a folder only Admins can read.

In a chat about an observation the same menu shares into that observation's threads.
**Show to everyone** also shows the answer on the page in a run block, **Shared in the thread** opens the observation, and a withdraw takes the answer out of the observation again, so it is no longer read or listed through it.
The withdraw also removes that run block, while text and panel blocks that a share wrote before v0.1.8 stay on the page until the observation's editors remove them like any other block.
Saving the shown answer keeps it in that observation: a later withdraw then removes only your question and the answer from the thread, and the answer stays saved there.

Once the answer is in an observation, the web app no longer offers to share it to a thread from the chat, because the observation is where the team reads it.
An answer you shared before saving it keeps **Shared in the thread** and **Withdraw**, and the withdraw then takes back only the thread share.
The exception is an answer to a question about an observation that you saved into another one: its menu still offers **Show to everyone** and **Share to thread** into the discussion of the observation it was about, and **Withdraw** after it.

A saved answer to a question about a dashboard or an observation is read by the readers of the observation it was saved in, not by the readers of the dashboard or observation it was about.
Sharing it afterwards adds its run block to the page of the observation it was about and posts it in that discussion.
The answer stays in the observation it was saved in, also after a withdraw.
Retrying it asks the same private question again in the same chat.

## Ask a follow-up

Once the first dashboard exists, the box under the conversation reads "Ask about `<title>`".
A follow-up there with **Ask** picked, and **Ask again**, are questions about the dashboard: they get an answer and save no version.
In a chat about an observation, a follow-up and **Ask again** ask about that observation the same way.

Before that, when the agent answered a question instead of building, the box reads "Ask a follow-up about the same scope" in a chat with a scope, and "Ask a follow-up, or describe a dashboard to build" without one.
After an investigation's answer it reads "Ask about this answer", and while an Admin replays a past moment, "Investigate inside the replay window" with **Investigate** picked.
The follow-up continues the same chat, below the earlier turns.
In the box's bottom row, the **Run kind** chip shows the kind of the next run, **Ask**, **Investigate** or **Revise**, and lets you pick another; [Run kind](#run-kind) has the details.

An empty follow-up says "Describe the change you want first." on a dashboard and "Ask a question or describe a dashboard first." without one.
A message that got no answer, because the connection dropped or the server failed, is safe to send again, edited or not: the box sends it with the same message id, so the server never starts a second run for it.
When you edited it and the first message had in fact arrived, the box keeps your edit, shows the first message in the conversation and says "Your first message was sent. Send again to post this edit."
The same holds for a comment in a thread.
What a follow-up is about comes from the chat, so while the chat cannot be read the page shows "Could not load this request" with **Retry** and no box.

A follow-up starts a fresh run that sees the datasources, your new message and the earlier turns of the conversation as context.
Say what you want in the message itself all the same, for example "only 5xx" or "and yesterday?".
The context helps with "and the same for latency", but it does not replace the dashboard definition.
[Follow-ups](#follow-ups) has the exact context rules and the API fields.

On a dashboard you can also ask from the side panel.
[In the dashboard's Chat tab](#in-the-dashboards-chat-tab) and [From the dashboard's activity pane](#from-the-dashboards-activity-pane) describe the two places.
[Ask mode](ask-and-comment.md#ask-mode) asks about one spot of a panel as a turn of the chat open in the Chat tab, or of a new chat when none is open.
Its answer and follow-ups show both in the box at that spot and in the Chat tab, and each follow-up there carries the same spot.

### Queue a follow-up

While the latest turn still runs, the box stays open: it reads "Queue a follow-up", shows a stop button, and its bottom row reads "Run in progress. You can queue a follow-up; it starts when this run ends."
Sending then queues your message on the server with the kind picked in the box and the model and effort you chose, and the server starts it as the next turn of the chat once the run ends, whether the run answered, failed or was stopped.
A chat holds one queued follow-up: while one waits, the box reads "Replace the queued follow-up", the bottom row reads "Run in progress. Sending replaces the queued follow-up.", and sending replaces it.

The queued follow-up shows under the running turn as a row with its kind, "Queued" and its text.

- **Edit** opens its text in the row; **Save** replaces it, and **Cancel** or Escape keeps it as it was.
- **Remove** takes it off the chat, so nothing starts after the run.
- Once the run ends the row reads "Starting" and "It can no longer change.", and a moment later the follow-up shows as the chat's next turn.
- When the run ended before your change arrived, the row or the box says so in one line and the page reads the chat again; a message the box could not queue stays in the box, so you can send it again as a turn.

A queued follow-up that cannot start, because you lost access, reached a request cap or no model is connected, shows as a failed turn of the chat with the reason, never silently.

Through the API, a chat's threads hold a queued follow-up of their own.
`PUT /api/v1/chats/{id}/queued-turn` with a `thread_id` queues the question in that thread, where it waits only for the thread's turns and starts as the thread's next turn; the chat's own queued follow-up is not replaced.
`DELETE /api/v1/chats/{id}/queued-turn?thread_id=` removes it, and `GET /api/v1/chats/{id}/pins?thread_id=` lists only the pins of answers in that thread.

## Watch the build

A large dashboard is not written in one model call.
The agent builds it panel by panel.
Every message opens its chat page at `/c/<request id>` first, because the agent decides only while it works whether the message is a question or a dashboard.
The moment it saves the first panel of a new dashboard, the page moves to the build page at `/b/<request id>`.
A question never shows the build page.
A chat page you open yourself while the build runs, from **Open the chat page** or your chats, stays where it is.

Until the first panel is saved, the status line reads "Working on your request" and the steps list what the agent is doing.
Opening `/b/<request id>` of a request that has not saved a panel yet, from a bookmark or a reload, takes you to its chat page instead of an empty canvas.
While the agent works, the message box queues a follow-up; see [Queue a follow-up](#queue-a-follow-up).

While the agent works, the Working row shows what it is writing: one short sentence before a group of tool calls, saying what it is about to do and why.
The running entry in a dashboard's activity pane shows the same text.
That text is live only: the server keeps the last 2,000 characters in memory while the run works and drops them when the run ends, so only the saved dashboard or answer stays.
Between two messages of the agent's live text there is a blank line.
Outside the browser, `observe status` prints it as a `Live text` section and `get_run` over MCP returns it as `live_text`; see [CLI](cli.md#follow-ups-and-waiting) and [MCP](mcp.md).

Only you, and read only an Admin, can watch your build.
Nothing appears in the dashboards list, a folder or the version history until the agent finishes.
Anyone else, and anyone who can no longer view the dashboard you are revising, gets "Only the person who asked can watch this build."
[Who reads a chat](#who-reads-a-chat) lists the other messages a reader can see in its place.

The build page shows the chat beside the build.
On a screen wider than 1200 px the chat is a pane on the right, which you can widen or narrow by dragging its edge or with the arrow keys on the handle.
On a smaller screen the chat sits below the build.
The pane holds the conversation with the status line, **Cancel run**, and, when the agent stops, **Save what was built** and **Continue**.
Its **Open the chat page** link opens the full chat page at `/c/<request id>`.

The dashboard is saved once, as one version.
The build page then opens it with the chat in the Chat tab of its side panel, and keeps the build on screen until the dashboard opens.
The same happens when the agent saved an answer along with the dashboard.
A run that ends with only an answer opens its chat page instead.
A run that stops or is canceled without saving stays on the build page, where the chat offers **Save what was built**, **Continue** and **Try again**.

On the chat page, a card above the steps shows the same status line with thumbnails of the most recent rows and panels built so far, and an **Open build** link.
When the agent stops, the card keeps the thumbnails and offers **Save what was built** and **Continue**.
In the pane beside a build, the card leaves out the link and the thumbnails, because the build is already on screen.
On the dashboard page, the running entry shows the same status line and, for you, an **Open chat** link that opens the request's chat in the Chat tab of the side panel.
Every turn of the conversation keeps its card and buttons for as long as the build is kept, not only the latest ones.

### Queue position

While a request waits for the agent, its status line reads "Queued, position 3".
The position counts the requests ahead of it in the order the agent picks them up.
The position can change if a request is skipped, because a dashboard runs one revision at a time and a request whose dashboard is busy waits for it.
The line is the same everywhere a queued request is shown: in the conversation, in the chat pane of its build page and in the dashboard's running entry.

### Cancel a run

While a request is queued or running, **Cancel run** stops it.
Only the person who asked sees it; an Editor or Admin cannot cancel someone else's request.
From the CLI, `observe cancel <request-id>` does the same, and over MCP it is `cancel_run`.

A queued request stops at once.
A running one shows "Canceling" and stops within a few seconds, once the call the agent is making returns.
If its worker is gone, the request ends canceled at once instead.
The request ends as failed with the code `canceled` and keeps what was built, so you can save or continue it.
If the agent had already saved the finished dashboard, the request counts as succeeded and the cancel changes nothing.

A running investigation also shows **Conclude now** next to **Cancel run**, when the run offers it.
**Conclude now** asks the agent to stop reading and save its answer from the evidence it already has, so you still get an answer; the button then reads "Concluding" until the run ends.
See [Conclude now](../concepts/investigate.md#conclude-now).

The chat shows a canceled run as "You stopped this run" with what to do next, not as a failure.
The chat lists, History included, say "Stopped" with "Canceled before anything was built" or how far it got, instead of a red error.

Other people's follow-ups on the same dashboard wait behind a run until it ends.
A run that goes nowhere holds them back until its owner cancels it or one of its limits stops it.

### Save what was built

If the agent stops before it finishes, the build page keeps what was built for 7 days.
Choose **Save what was built** to keep it:

- for a new dashboard it becomes version 1 in the folder the request named, or in your My Dashboards;
- for a follow-up it becomes the next version of the dashboard when nobody has saved a version since the build started.

When someone has, the build cannot be saved as it is.
The card says "Someone saved a newer version after this build started, so it can't be saved as it is. Continue carries it onto the newer version." and offers only **Continue**.
You need Edit access to the target, and the request stays marked as failed.
Once the build is saved, the build page opens the dashboard.

The chat keeps the result card with "5 of 8 panels, saved before the run finished" when the plan is known.
The status line says "Saved part of the dashboard" instead of "Stopped".
**Add the missing panels** asks the agent for the rest as a follow-up on that dashboard.
The button shows only on the newest turn of the chat, so once you have asked for the rest, or anything else, the earlier card no longer offers it.

### Continue a stopped build

**Continue** on a stopped build starts a new run that picks up from the panels already built.

To continue a stopped build, follow these steps:

1. Choose **Continue**.
   A form opens with an optional note for the agent, such as "skip the network rows" or "use the prod datasource".
2. Write the note, or leave it blank to send none.
3. Choose **Continue build**.

The new turn appears below the old one, marked "Continues an earlier run" with your note under it, and the stopped turn says "Continued in a new run".
The agent sees the note in every start of that run, including a restart after a server shutdown.
A new dashboard continues on its own page, and a follow-up continues in the same conversation.
From the CLI, `observe continue <request-id>` does the same.

The note follows the prompt rule: 1 to 4000 characters, with no control or bidirectional-text characters.
The form shows "Use at most 4000 characters." when it is too long.

Only the person who asked can continue a build, and it needs the same access as starting a run.
A build can be continued once, and not after you saved it.
**Save what was built** and **Continue** exclude each other: whichever you choose first wins, and the other says it can no longer be done.
A follow-up whose dashboard got a newer version since the build started is continued on that newer version.
The new run first moves the build onto it, and when your build and the newer version changed the same panels, it starts again from the newer version with your note.
A continued run counts toward the same limits as a new request.
When the agent lowers the number of panels it planned after you continue, the finished turn says so, for example "Planned 6 panels, built 3."

## Read a turn

Each run is a record, not a message bubble.
Its first line names the kind of run (**Ask**, **Investigate**, **Revise** or **Build**) and its state with an icon, such as "Running", "Testing", "Concluded", "Proposal ready", "Partial answer", "Stopped at the limit", "Stopped at the ceiling" or "Run failed"; an ask that answered shows only its kind.
While the run works, **Stop** sits at the right of that line, and on a phone the round stop button in the box does the same.
Once it ends, **Steps** there opens every step, and the run's menu holds **Copy request ID**.
The question follows as the record's title, with who asked and a line such as "step 7 · 1m 12s · about $0.04 so far · 20:19 to 21:19 IST" while the run works, and "12 steps · 22s · under $0.01 · 20:19 to 21:19 IST" once it ends.
The window shows only times when it is today, the date as well when it is not, and the zone's short name, or its offset such as GMT+5:30 where the browser has no name for it.
A finished run that came before the latest one folds to one line, such as "Ask · Which services are reporting right now? · 3 steps · 4s · 3 claims", and **Expand run** opens it again.
A run you just read stays open until two newer runs follow it, and a failed run, a proposal and the run a link opened always stay open.

Under the title, a read-only row of chips shows the references the message carried: each dashboard, panel, datasource, service, saved search, observation and time range, named as the server read it.
A run with no references shows no row.

While a run works, a row of ticks shows each step so far, green when it returned data, gray when it returned nothing, red when it failed, and teal for the step in progress, with a summary such as "4 done · 1 failed · testing H2 · 1 returned no rows".
Under it, the current step reads what the agent is doing now and how long it has been at it.
An ask notes that the answer is written once the steps finish, so every claim can point at evidence, and how many pieces it has so far.

Each step is one line, such as "query Prometheus · Errors per minute", with its datasource and how long it took in seconds, such as "0.4s".
Choose a query's line to see the query itself with **Copy** and **Open in Explore**, and what it returned, such as "11 rows", "2 series, 60 points" or "no data".
**Open in Explore** opens the Metrics, Logs or Traces page for that datasource with the query and the run's window filled in; an instant query opens as a table.
The step leaves out **Open in Explore** for a datasource no explorer reads, and for a query that names a dashboard variable such as `$service`, which only the agent's run could fill in.
An empty result is a result, not an error.
A query whose result became a piece of evidence in the answer says so, such as "became E1", and that link moves to the evidence.
A step that failed says why in one sentence, with at most one thing to do about it:

- An unreachable datasource: "logs-eu is unreachable, so this answer leaves it out.", with **Retry with logs-eu**.
- A read that timed out: "Timed out after 30 s.", with **Narrow to 15m**.
- A datasource only Admins can read: "You cannot read audit-logs (Admins only). Answered without it.", with **Ask an admin**, which asks the Admins for read access with an optional reason and then reads "Request sent to Admins" (see [Ask for read access to a datasource](../teams/roles.md#ask-for-read-access-to-a-datasource)); an Admin does not see it.
- A read that matched nothing: "Nothing matched in this window. That is a result, not an error.", with **Widen to 6h**.
- A read refused because its datasource is outside the chat's scope says so in words.

The actions ask the question again, as **Re-run** does, over the same window or the narrower or wider one, and show only on your own runs that can be asked again.
An answer that could not read a datasource, because it was unreachable, closed to you or timed out, is a "Partial answer", and its failed and empty steps stay in view under the question.
While an investigation works, the record shows its last 4 steps, and an ask shows all of them; once a run ends they sit behind **Steps**.

An investigation also shows its stage track (Orient, Hypothesize, Test, Conclude) with the current stage marked.
While it runs, a budget track shows the model calls used against the current limit and the ceiling, such as "18 of 24 calls" and "ceiling 40", and when the agent earned more calls, a line such as "Budget raised from 12 to 24 calls after H1 moved forward. It stops at the ceiling of 40."
**Leading hypothesis** names the one the agent is testing, such as "H2 A deploy raised the error rate", with counts such as "1 testing, 1 open, 2 ruled out", and **Open the ledger** opens the evidence rail on the ledger, where only you and Admins see it, as the server returns it.
On a phone, **Ledger** and **Evidence** buttons under the current step take its place.

A build, a revise, and a run that ended without an answer list their steps as a timeline instead, one line per phase in a row.
The phases are Discovering, Checking queries, Running queries, Saving and Repairing.
Each line names the tools the phase used, with a count when a tool ran more than once, such as "list_metrics 3, get_schema 1".
A phase with more than one step has a **Show N steps** button that lists each step's message.
Saving always lists its messages, because they name the panels, such as "Saved panel 3 of 8: p95 latency".
A phase that needed a fix is marked with a warning icon.
Under the timeline, "Running for 1m 12s" counts the time since the run started.

When the run ends, the timeline collapses into a line such as "Ran 14 steps in 1m 12s for about $0.12, retried 1 time".
Open it to see every step again.
The cost is the server's estimate from its price table, and it shows only when the model is priced.
Only the server's step messages and errors are shown, and the answer the agent saved, which an investigation also writes into its observation.

**Edit the request**, in the run's menu on a run of your own chat that has ended, including one that never started such as a run stopped by the daily spend limit, opens the question in a box.
A revise that proposed a change offers it with the proposal instead.
Change it and choose **Send as a new run**: the edited request runs as the chat's next turn, of the same kind (an ask, an investigation, or a revise of the same dashboard), and the run you edited stays as it was.
**Edit the request** is off while another run of the chat is queued or running, and while no model is connected.

Every request has an id, shown as "Request" and its first eight characters at the bottom of the conversation.
Quote it when you report a problem.

The page keeps polling the server, also while its browser tab is in the background, so a finished run leaves "Running" without a reload.
The page shows "Reconnecting..." after two failed polls, and "Progress stopped updating." with a **Retry** button when polling stalls.
The run itself goes on server-side either way.

### When a run fails

A failed request says in one sentence where it failed, such as "The model returned an error at step 5 (rate limited by the provider).", then what to do next, with its action beside it.
A failed build or follow-up starts with "The dashboard could not be built." or "The dashboard could not be updated."
**Details** opens the reason the server stored and the failure code.
The advice to save or continue a build shows only while a build is left to save or continue.
Otherwise the last column reads "Try again." or "Try again with a narrower prompt.", and for `budget_exhausted` and `model_call_limit` "Ask an admin about the limit, or try again."
An investigation that can resume or continue, or a question that can resume, says "Evidence so far is kept." in place of the advice.
A run you stopped shows "You stopped this run." instead.

| Code | What it means | What to do |
| --- | --- | --- |
| `run_timeout` | The run reached the server's time limit. | Try again with a narrower prompt, or continue the build. |
| `call_timeout` | A model call took too long to answer. | Try again. |
| `rate_limited` | The model provider is limiting requests from this server. | Wait a minute, then try again. |
| `provider_auth` | The model provider refused the server's API key; it might have expired or been revoked. | An Admin replaces the key in **Settings**, **Agents and models** for a provider added there, or in the server's `SLASHOBSERVE_LLM_*` environment for the server's own provider; the card says which, and names both when the run has no recorded model; an Admin also gets **Open settings** unless the key is in the environment. Then try again. |
| `provider_error` | The model provider answered with an error. | Try again, and ask an admin to check the provider if it keeps failing. |
| `output_limit` | The model's answer was cut off at its output limit. | Try again and ask for fewer panels. |
| `no_tool_call`, `no_progress` | The agent stopped making progress. | Try again and name the metric, service or table you want. |
| `validation_exhausted`, `check_failed` | The agent could not get its queries past the checks. | Try again and name the metric, service or table you want, or ask for those panels one at a time. |
| `restricted_answer` | The run read data only Admins can read, so what it built cannot be saved where people who are not Admins read. | Ask again without the audit trail or an Admins-only datasource, or save it in a folder only Admins can read. |
| `refused` | The model declined the request. | Rephrase the prompt. |
| `conflict` | Someone saved a newer version while the agent worked. | Open the dashboard and ask again. |
| `canceled` | The run was canceled. | Save what was built, continue it, or try again. |
| `requester_forbidden`, `requester_gone` | You no longer have access to this dashboard. | Ask an admin for Edit access. |
| `crashed`, `lease_expired` | The server stopped while it ran this request. | Try again. |
| `no_finding` | The agent ended without writing an answer. | Ask a narrower question, with the service and the time range. |
| `budget_exhausted` | The run reached the server's cost limit. | Save what was built or continue it, or ask an admin about the limit. |
| `model_call_limit` | The run reached the server's limit of model calls. | Save what was built or continue it, or ask an admin about the limit. |
| `call_ceiling` | Stopped at the 30-call ceiling in Test. H1 is still open; 4 pieces of evidence are kept. | Continue it with more calls, or ask a narrower question. |
| `daily_spend_limit` | The workspace reached its daily agent spend limit. An admin can raise it in Settings. | Try again after midnight UTC, or ask an admin to raise the limit. |
| `daily_spend_unread` | The server could not check today's agent limits, so the run did not start. | Try again. |
| `daily_run_limit` | The workspace reached its limit of agent runs for the day, so the run did not start. | Try again after midnight UTC, or ask an admin to raise the [limit](../operate/workspace-settings.md#limits-on-a-workspace). |
| `too_many_requests` | Your queued follow-up did not start, because too many of your runs were queued or running. | Ask it again when one of them ends. |
| `agent_unavailable` | No outside agent took this run within 10 minutes. | Check that the agent is connected and asking for work, then try again. |
| `agent_off` | An Admin turned the built-in agent off for this workspace while the run was queued, so it did not start. | Ask an Admin to turn it back on in Settings, or ask an outside agent. |
| `agent_failed` | The outside agent said it could not finish the run. | Read its message, then try again. |

For `validation_exhausted` and `check_failed`, the reason names the panels that kept failing.
For `call_ceiling`, the sentence names the ceiling, the stage and the open hypotheses, and counts the evidence lines of the ledger, each when the run has it; with none it reads "Its evidence and hypotheses are kept."
For `daily_spend_limit`, an Admin reads the limit in the sentence, such as "($20.00)", and also gets **Open settings**, whose Agent card shows today's spend against the limit, and anyone else reads "or try again after midnight UTC" at the end.
A code not in the table shows the server's reason alone.

An investigation stopped by `call_ceiling`, `model_call_limit` or `budget_exhausted` shows **Continue with 20 more calls** in place of **Try again**, with **Conclude with what it has** before it when the run offers `conclude`, and one stopped by `rate_limited`, `provider_error` or `call_timeout` shows **Resume** (`provider_auth` shows **Try again**, because a resume fails the same way until the key is replaced); both keep its evidence and ledger, as [Investigate](../concepts/investigate.md#continue-with-more-calls) describes.
**Conclude with what it has** starts a new run in the same chat that reads nothing more and saves the answer from the evidence the stopped run kept, with 5 more model calls; the chat shows that run as it starts.
A question asked in a chat with no dashboard that left no build shows **Resume** after it read something and then stopped on the provider (`rate_limited`, `provider_error`, `call_timeout`) or at a limit (`model_call_limit`, `budget_exhausted`, `run_timeout`): the new run keeps the question, the scope, the window and what it read, and starts with fresh limits.
A question that stopped before its first read, was refused, or whose requester lost access shows **Try again** instead.
Each failure offers one action, and the buttons come only from the run's `allowed_actions`.

A read the agent tried on a datasource outside the chat's scope fails as a step (`out_of_scope_datasource`) and the run goes on; the step says "This datasource is outside the scope of this chat, so the agent did not read it. Add it to the scope to let the next run read it."
A run can also fail with `check_failed` before the agent starts, when the server could not check the run's saved version, load its requester or check the requester's access three times in a row; the reason names which.
`GET /api/v1/observe/{id}` counts those failures in `check_failures`, with the limit in `check_failures_max`, so a run that keeps going back to the queue can be told from one waiting for a worker.
The states a run moves through, and what each allows, are in [States](../reference/states.md).

### Try a failed run again

**Try again** starts a new request with the same prompt.
When the request already has a dashboard, an **Open dashboard** button is shown next to it.
The button shows only while the run's `allowed_actions` include `retry`, because the server decides whether you can try this run again (`POST /observe/{id}/retry`).
The new run is yours, whoever started the one you retry.

You can try your own failed or stopped run again once.
The old turn then reads "Tried again in a new run" with a link to the new one, its `retried_by`.
A second retry is refused with 409 `invalid_transition`, and a **Continue** of the old build with 409 `not_continuable`, instead of starting a duplicate.
Every refused cancel, continue or retry carries the request's `state`, the `allowed_actions` you still have, and a `reason` such as `retried`, `continued`, `kept` or `no_build` when the state alone does not explain it.
Someone else who retries your run starts a request of their own, which leaves your turn and your retry as they were.
When the person who asked retries, the new request stays in the same chat, so the chat lists keep one row for it.

Anyone who can see a finished request and can start that kind of request can run it again, over the API with `POST /observe/{id}/retry` or with `observe retry`.
The exception is a request they read `redacted`: its words stay the requester's, so it offers them no retry and the call answers 409 `invalid_transition`.
A retry points at the same panel, spot or block as the request it retries.
Someone else's retry of a private ask, and a retry of a thread question by someone who cannot comment in that thread, points at nothing.
A retried investigation writes into the same observation when the person retrying can comment on it, and otherwise into a new one; see [Observations](observations.md#investigations-write-into-an-observation).

A run that a server shutdown interrupts goes back to the queue and starts again, and one that a crash interrupts gets one more attempt.

## Find, rename, pin and delete your chats

**Your recent chats** on Home and the Ask page lists the five chats you asked in most recently, and **All chats** opens the Chats page at `/chats`.
A chat is one row however many turns it has, with its title, an icon for an investigation, a chat about a dashboard or a question, its window (such as "1h", or "1h · 19:02" for a window that ends at 19:02), the state of its last run ("Answered", "Running" or "Stopped") and the time of its last message.

On the Chats page:

To manage your chats, follow these steps:

1. Open `/chats`.
   A table lists all your chats with the columns Chat, Dashboard, Turns and Last message.
   The chats you pinned come first, then the rest, each part with the chat asked in most recently first.
2. Search to find chats whose title or any of whose prompts contains the text, ignoring case.
   **Dashboard** keeps the chats about one dashboard.
3. Open a row's menu to **Rename**, **Pin** or **Delete** the chat.
   The menu shows when you point at the row or focus it, and always on a touch device.

The table pages 50 chats at a time, and the pager under it sets 50, 100 or 250 per page and shows which chats are on the page out of all that match.
The page number is part of the address, and changing the search, **Dashboard** or **Mine** and **Everyone** returns to page 1.
An address that names a page past the last one says "Page N has no rows." and links to the last page.
A chat about no dashboard, or about one that was deleted, reads "No dashboard".
One about a dashboard you cannot see reads "A dashboard you cannot see".
That includes one in another person's My Dashboards in the Everyone list.

Admins also get **Mine** and **Everyone**.
**Everyone** lists every person's chats with who started each one, by their last message only.
A chat there opens read only, with no composer and no actions, and its rows have no menu.

The actions apply to the whole chat:

- **Rename** changes the chat's title.
  It turns the row into a title box, on the Chats page and in the History list: Enter saves, Escape cancels, and an empty title goes back to the short title taken from the prompt.
  A title is at most 120 characters.
- **Pin** keeps the chat ahead of the rest, and **Unpin** puts it back.
- **Delete** archives the chat with every turn in it, and keeps the rows, marked archived.
  The dialog asks "Delete this chat?" and says how many messages go.
  After **Delete chat**, the chat leaves your chat lists for good.
  The chat page still opens from its link.

The Delete dialog says what stays, depending on what the chat left:

- "The dashboard it made stays."
- "The answer stays in the observation "`<title>`", which is not deleted."
- "The answer stays on the chat page, which still opens from its link." for an answer not saved as an observation.
- "The panel suggestion stays." or "The proposal stays."
- "Nothing else is removed."

A conversation of several messages says how many messages go and names what they saved, such as `What they saved stays: the dashboard "Checkout health" and the observation "Slowest routes".`.
The dialog says "Nothing else is removed." when they saved nothing.

The Delete dialog also shows an unchecked **Also delete the observation "`<title>`"** for each observation the chat saved that you can delete.
Deleting the observation needs Manage on its folder, or Edit if you started the observation.
Checked, the dialog says the observation is deleted for everyone, with its blocks, discussion and published RCA revisions, and **Delete chat and observation** deletes it first and then deletes the chat.
The two differ: the chat only leaves your lists and still opens from its link, while the observation is gone for good and cannot be undone.
If the observation cannot be deleted, the chat is kept and the dialog says why.

Only the person who started a chat can rename, pin or delete it, or ask in it.
An Admin who can read the chat gets 403 with the code `chat_read_only` from those actions and from a request naming its `chat_id`.
Anyone who cannot read it gets 404.

The **History** button beside a chat lists older chats and Grafana imports.
Its search box finds chats whose title, prompt or answer contains the text, ignoring case.
Chats you pinned come first under "Pinned", most recently pinned first.
The rest are grouped by the dashboard they are about, with "No dashboard" for chats that never got one and "A dashboard you cannot see" for one you lost access to.
History says for each chat its state (Running, Stopped or Done) and then what it left behind:

- "Saved `<dashboard>`" or "Revised `<dashboard>`";
- "Saved part of `<dashboard>`" for a build that stopped and was saved in part;
- "Answered, no dashboard" when you asked for a dashboard and the agent only answered;
- "Answered, dashboard unchanged" for a question about a dashboard;
- "Suggested a panel" for a run that ended on a suggested panel;
- "Proposal for `<dashboard>`" for a revise, which ends in a proposal, or "Proposed a change" when you cannot see the dashboard;
- "Answered in `<title>`", with the observation it was saved to, for an investigation, as long as you can open that observation's folder;
- "Saved an observation" for the same case when you cannot see its title;
- "Answered, no observation" for an investigation whose answer stayed in the chat;
- "Nothing saved".

## Use the chat from the CLI, MCP or HTTP

Send a prompt from a terminal with `observe`:

```sh
observe "checkout p99 latency, last 6h"
```

The command prints a line for each panel the build adds, as `Panel 3 of 8: Checkout p99 (timeseries)`, and ends with `Saved version 1  https://observe.example.com/d/<dashboard id>/<slug>`.
When the output is not a terminal, `Saved version 1` goes to the error stream and only the address to the output.
With `--quiet`, only the address is printed.
[CLI](cli.md#send-a-prompt) has the flags, such as `--dashboard`, `--revise`, `--chat` and `--new-chat`.

Over MCP, `start_run` asks the agent and returns the run at once, and `get_run` follows it.
Over HTTP, `POST /api/v1/observe` answers 202 with the request, and `GET /api/v1/observe/{id}` shows its state:

```sh
curl -fsS -X POST "$OBSERVE_SERVER/api/v1/observe" \
  -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"prompt": "checkout p99 latency, last 6h"}'
```

The request shows the saved version and its dashboard as soon as the version is saved, with `settled: saved`, while its `state` still reads `running` for the moment the run takes to finish.

The CLI and MCP also manage chats and requests:

| Task | Web app | CLI | MCP |
| --- | --- | --- | --- |
| List chats | Chats page | `observe chats list` | `list_chats` |
| Open an empty chat | - | `observe chats new [subject]` | `open_chat` |
| Read a chat | Chat page | `observe chats show <chat-id>` | `get_chat` |
| Read a chat's messages | Chat page | `observe chats messages <chat-id>` | `read_chat` |
| Read one thread | Thread pane | `observe threads show <thread-id>` | `read_thread` |
| Post a message | Chat page | `observe chats post <chat-id>` | `post_message` |
| Pin or unpin | Chat menu | `observe chats pin`, `observe chats unpin` | `set_chat_state`, `pin_run`, `unpin_run` |
| Mark read or unread, mute or unmute | - | - | `set_chat_state` |
| Rename | Chat menu | `observe requests rename` | `rename_run` |
| Delete (archive) | Chat menu | `observe chats archive`, `observe requests archive` | `set_chat_state`, `archive_run` |
| Create observation | **Create observation** | `observe save-answer <request-id>` | `save_run_answer` |
| Cancel | **Cancel run** | `observe cancel` | `cancel_run` |
| Retry | **Try again** | `observe retry` | `retry_run` |

The MCP tools and `observe requests rename` act on one request.
Pass the id of the chat's first request to act on the whole chat.
`observe chats pin`, `unpin` and `archive` take the chat id, and `set_chat_state` takes it too; `set_chat_state` also brings an archived chat back and marks a chat read or muted.
To list single requests rather than chats, use `observe requests list` or the MCP tool `list_runs`.
See [CLI](cli.md#your-requests) and [MCP](mcp.md).

## Reference

### Start a chat in detail

Enter text in the box and press Enter.
Its visible hint is "Ask a question or describe a dashboard, like: checkout health by pod, last 6h", and its accessible name is "Message the agent".
Shift+Enter adds a line, and on a touch device Enter adds a line and the arrow button sends.
Screen readers hear the box described as "Enter sends. Shift+Enter adds a new line. Up arrow recalls an earlier prompt. Type a slash for commands."; on a touch device it is left out.
Pressing `/` outside a text field moves the cursor to the box.

#### Prompt rules

A prompt follows these rules:

- A prompt is 1 to 4000 characters, at least one of them visible, and cannot contain control or bidirectional-text characters; see [Text rules](../reference/text-rules.md).
- The box shows "Ask a question or describe a dashboard first." when it is empty and "Use at most 4000 characters." when it is too long.
- From 3600 characters a counter such as "3650 of 4000" appears in the box's bottom row, and turns red with "too long" past 4000.
- A long message of yours, over 600 characters or 6 lines, is shown cut to 6 lines in the conversation with a **Show the whole message** button.
- The up arrow, with the cursor at the start of the box, recalls your earlier prompts, newest first, and the down arrow steps back toward what you were writing.
  The last 20 prompts are kept in this browser only, never on the server.

#### Links that fill the box

An address of `/ask?prompt=<text>` opens the box with that text already in it, up to 4000 characters, and sends nothing until you do.
`/?prompt=<text>` redirects there.
Links inside the app that ask the agent about something use it.

Adding `dashboard=<id>` (a dashboard id) to a link that has `prompt` puts that dashboard in the box as a chip, so the send asks about it.
The agent answers without changing the dashboard, and when a change fits, the answer offers it with **Revise the dashboard**.
The chip appears for a dashboard you can comment on, because asking about one needs Comment.
The box stays closed for a moment while the dashboard is looked up, so a prompt is never sent before the chip is there.
For a dashboard you cannot comment on, the box says "You cannot ask about `<title>`, because you cannot comment on it; this message asks without it."

#### Run kind

The box holds its text over one row of controls: the **Run kind** chip, who reads the message, the model and effort menu and a round send button.
The chip shows what the next send starts, **Ask**, **Investigate** or **Revise**, and opens a menu of the three.
A kind this box does not offer is grayed out in the menu, and hovering it or moving to it with the arrow keys shows the reason in a tooltip, such as "Starting an investigation here needs the Editor role." or "Revise changes a dashboard, so it needs a chat about one."
  A screen reader reads the reason as the item's description.

- **Ask** asks a question, or on the Ask page and in a chat about nothing can build a dashboard.
- **Investigate** starts an investigation, the same as `/investigate`; see [Investigate](investigate.md).
  It is not offered where `/investigate` is not offered.
- **Revise** revises the dashboard the chat is about and ends in a proposal; it is offered only in a chat or on the Ask page with a dashboard.
- The box starts on the kind of the latest run: **Investigate** while an investigation runs or an Admin replays a past moment, **Revise** after a revision, and **Ask** otherwise.
- From the third word on, the chip follows your words with the same word rules the agent uses to route a question.
  Words about an incident, such as "why did checkout break", "what caused the outage" or "why is this panel empty", pick **Investigate**.
  A message that starts with a change word, such as "add a panel for errors" or "could you remove the cpu panel", picks **Revise** where it is offered; a question that only mentions a change, such as "explain the change in error rate", does not.
  Other words leave the kind the box started on.
  The chip's title says "Inferred from your words. Choose another kind."
- A kind you pick from the menu stays for that message, whatever you enter next, and its title says "The kind you chose for this message".
  After a send the box goes back to the kind it started on.
- Where only one kind is allowed, and while the Import chip is on, the box shows no chip.
- On a phone the row keeps the chip, the **Model** menu (when there is a model or an effort to choose) and the send button, and leaves out who reads the message.
- The send and stop buttons are round, 32 pixels across, and 44 on a phone.

#### Slash commands

A slash command at the start of the box changes what the send does.
Enter the command and a space, and the command takes effect.

| Command | Shows as | What the send does |
| --- | --- | --- |
| `/investigate` | **Investigate** picked in the box | Asks a question and answers in an observation, see [Investigate](investigate.md). |
| `/import` | An Import chip | Imports a Grafana dashboard from a link or its JSON. |

- While you enter a command, a line under the box lists the matching commands and says "Type a space after the command to use it."
- Remove the Import chip with its button, or press Backspace in the empty box.
- In a chat that already has a dashboard, a send without a command asks about that dashboard.
- `/import` works only in the chat, and no command works in a dashboard's activity pane.
- `/investigate` in a chat about an observation needs the Editor role, because it writes into the observation; a private one needs only what a private ask needs.
  On Home and the Ask page the box offers `/investigate` to every role, Viewers included, and the investigation stays private until you choose **Create observation**.
- In a chat about a dashboard, a second chip names that dashboard.

#### Name things in the box

Enter `#` to name a thing in the workspace, and `@` in a comment box to mention a person or an agent.

- `#` opens a list above the box of the services, dashboards, panels, datasources and saved searches whose names hold what you enter after it, at most eight.
  Services come from your Tempo and Jaeger datasources, dashboards and saved searches from the workspace search, and panels from the dashboard the chat is about.
- Up and Down choose, Enter or Tab inserts the name, and Escape closes the list and keeps what you entered.
  A screen reader hears how many match and which one is chosen.
- An inserted name, or a mention, shows as a token: a tinted name that Backspace or Delete removes whole.
  Copying it copies its name.
  Editing inside a token turns it back into plain text.
- A `#word` that matches nothing stays plain text, and Enter then sends the message.
  A `#` followed only by digits, such as `#123`, opens no list.
- The message still sends as text, with each token as its name.
  It also sends each chip and token as a typed reference with its id, so the agent works from the dashboard, panel, datasource, service or saved search itself and not only from a name in the text.
  A token that a chip already names counts once, and the scope's time window goes as one `time_range` reference.
  Only a message that starts a run carries them, never a comment to the team, and at most 20 go, keeping the things you named before the page's chips.
  The server checks that you can read each reference before the run starts and leaves out one you cannot, or that no longer exists, without saying which; the box notes "1 reference left out: you can't read it or it no longer exists".
- A token you cannot read shows amber, with "You can't read `<name>`.", **Remove it** and, for a datasource or a service, **Ask for access**, which sends the same read-access request as **Ask an admin** on a turn.
  The box sends nothing while such a token is in it.
  The box checks a datasource or a service against the datasources you can read, and a dashboard by opening it; a panel or a saved search is not checked.

#### Times in your words

A time phrase in the box sets the time of the question.

- The box understands "last hour", "past 15 minutes", "last 6 hours", "since 13:40", "since 9am", "today", "yesterday" and "yesterday 9 to 11".
- The first phrase gets a dotted underline and a chip, such as "Last 1 hour", that takes the place of the page's time chip.
- Select the phrase, or the chip's name, for a menu that changes it to another time or keeps it as plain text.
  The chip's remove button also keeps it as plain text, and the page's time chip comes back.
- The message still sends as text, and the run looks at the phrase's window in place of the page's: "last hour" sends `now-1h` to `now`, and a clock time is read in your time zone.
  On a chart point, the phrase also takes the place of the point's window.
  A follow-up queued behind a running turn sends only its text, so it runs over the chat's window.

The box's context, its chips and tokens together, is read to a screen reader after the box's label, with a token that a chip already names counted once.

#### Controls, chips and examples

The box has these controls:

- The row under the text reads "Observer · Only you", and beside the send button a quiet control names the model and its effort, for example "Sonnet 5.5 · High".
  It is a menu labelled "Model" with the current model and effort in its name, such as "Model: Sonnet 5.5, effort High".
  The menu groups the models by provider and, under them, shows an **Effort** slider with one stop for each effort the chosen model takes, named as Settings names them, such as "Low", "Medium", "High", "Extra high" and "Max".
  The chosen effort is named at the top right of the slider, the lowest and highest efforts under its ends, and a line under it says what the chosen effort means, such as "Balanced speed and depth.".
  Select a stop or the track, drag the handle, or press the arrow keys, Home or End on it; Tab moves to it from the model list.
  A model without a price shows "No price"; it can still be picked, and its runs show no cost.
  When the server sets no default effort for a model, the slider starts on **Default** with no stop chosen, which sends no effort and leaves the choice to the server; **Use default** next to the effort's name goes back to it after you pick an effort.
  A model that takes one effort and has no default shows no slider, only a **Use** button named for that effort, such as **Use High**.
  Move through the models with the arrow keys and pick with Enter; Escape closes the menu.
  Picking a model keeps the effort when the new model takes it and otherwise uses that model's default effort.
  What you pick runs your next turns, queued follow-ups and replies that ask the agent, and a retry, re-run, continue or resume of a turn keeps the model and effort it ran on.
  The browser remembers your pick for you, and sends it even while the model list has not loaded, leaving the server to check it; when an Admin no longer allows the model, or the model no longer takes the effort, the box goes back to the server's default.
  Until you pick, nothing is sent and the server's default model and effort run.
  The menu lists every model each provider's key can use, which the server fetches from the provider, besides the ones an Admin types in `SLASHOBSERVE_LLM_MODELS`; an Admin can hide models (see [Models and providers](../operate/models-and-providers.md#fetched-model-lists)).
  With one model that takes no effort the control is not shown.
- The send button turns teal once the box has text.
- While one of your runs in the chat is queued or running, a round stop button, labelled "Stop the run", sits next to the send button, which stays off until you enter text, and cancels it; see [Cancel a run](#cancel-a-run).
- The scope bar above the box shows the datasources and their health.
  The agent can only query datasources the server has configured; see [Prometheus](../connect/prometheus.md), [ClickHouse](../connect/clickhouse.md), [Loki](../connect/loki.md), [Tempo](../connect/tempo.md) and [Jaeger](../connect/jaeger.md).
- On Home and the Ask page the row also holds the **Import from Grafana** link; a chat's box does not, and on a phone it is left out.
- Without a model the box is replaced by "No model is connected to this server."
  On Home and the Ask page the note holds the **Import from Grafana** link.
- Under the example prompts, Home and the Ask page list your saved prompts and those shared with everyone.
  Typing `/` at the start of an otherwise one-line box opens a picker for them; see [Saved prompts](../teams/saved-prompts.md).

The example prompts under the box are built from your datasources and dashboards, at most four of them.
Editors and Admins are offered dashboard prompts, and everyone is offered up to two questions, such as "Which services had the most errors in the last hour?" or "Which routes are slowest right now?".
With Prometheus and a dashboard you can edit, the first dashboard prompt adds a latency row to one you changed, or else to the first one you can edit.
The others start a new dashboard, such as "Service health by pod, last 6h" with Prometheus or "Error logs by service, last hour" with Loki or ClickHouse.
Choosing a new-dashboard example sends it at once, with the scope on the Ask page.
Choosing the latency-row example sends nothing: it opens the box with the text and the dashboard's name as a chip, so you can check or remove the target, edit the text and press Enter.
A dashboard you can only view is never offered.

#### Limits on requests

Each person can have 3 chat requests queued or running that are not about a dashboard or an observation, and the instance 20.
These are a new dashboard, a question, and a follow-up in a chat with no dashboard.
Revisions and questions about a dashboard do not count.
Past that the server answers `429` with `too_many_requests` or `agent_busy`; wait for a request to finish.
For `agent_busy` the box shows "The agent is busy with other requests; try again in a moment."
An investigation has its own cap of 3 per person and 10 on the instance, with the same codes.
Requests that change one dashboard run one at a time, and up to 5 can be queued or running.
A sixth is refused with `429 too_many_revisions`.

### What the agent does

The agent is a loop of model calls and tool calls run by the server.
It does not see your browser, and it can only act through its tools.
Its instructions hold the Spec guide, the schema and an example.
They tell it to use only the datasources it is given and only the metric, label, table and column names it discovered, so it does not invent names.
If the prompt itself contains a Grafana dashboard JSON, the agent imports it with the importer instead of rewriting it, which ends the run like a save.
This works for a new dashboard only, and the JSON has to fit in the 4000 characters of the prompt.

Its order of work is:

1. Check with `find_existing` whether something already covers the request, then pick a datasource and discover its data: list datasources, metrics, labels and label values on Prometheus, and tables, schemas and sample rows on ClickHouse.
   For Loki, Tempo, Jaeger, Elasticsearch and OpenSearch the discovery tools list label names and values, services and span names, tables and fields.
2. Draft the dashboard as an ObserveSpec document.
3. Lint every new or changed query against its datasource.
4. Optionally run a query to see its data.
5. Save.

The conversation shows these as phases, each with a message from the server:

| Phase | Examples of what you see |
| --- | --- |
| Discovering | "Listed 14 metrics on prom", "Read the otel_logs schema on ch" |
| Checking queries | "Checked a query on prom: 0 errors" |
| Running queries | "Ran a query on prom: ..." |
| Saving | "Saved version 1" |
| Repairing | "Save rejected: 2 issues (...)" |

#### Saves and repairs

A save is the real check.
A full save runs every panel query, and an `update_panels` save runs only the panels and variables it changed, unless it changes the time range, which runs every query.
Either rejects a panel whose query is invalid or returns no data, except for alert list panels and panels over the built-in audit datasource, which can be quiet.
A panel or variable whose queries the save did not change and that only times out, such as a heavy panel over a longer time range, is saved as "Unverified" with the timeout as the reason instead of blocking the save, and so are the panels that read a variable that timed out.
An untouched panel that returns no data after you lengthen the default time range is saved as "Unverified" too.
The rejection comes back to the agent with the problem for each panel, and the agent fixes the draft and saves again.
The agent can repair after a rejection, but the third rejected save in a row stops the run and the request fails.
A save that finishes the dashboard ends the run.

The server writes the version summary from the finished build, not from the agent's last save:

- A new dashboard reads `Built the dashboard with 6 panels: "A", "B", "C", "D" and 2 more.`
- A revision lists what changed since the version it started from, such as `Added "p99 latency"; renamed "Orders" to "Orders (agent)"; changed the description.`
- When the build ends up identical to an earlier version, such as after "undo that", the version is a restore.
  Its summary reads `Restored version 3 (removed "p99 latency").` and the history marks it as restored from that version.
- A build that changed nothing keeps the sentence the agent wrote.

#### Limits on a run

Queries the agent runs while drafting are capped at 15 seconds, 200 series, 100,000 points and 1,000 rows, so a heavy query might fail where the saved panel would work.

A run has no cap on model calls and no time limit by default.
It stops after three rejected saves in a row, when it stops making progress, or when the person who asked cancels it.
Reading past the limit of model calls without a save, or repeating a save, are examples of no progress.
An administrator can set a time limit, a cost limit (`SLASHOBSERVE_AGENT_RUN_MAX_COST_USD`) and a limit of model calls (`SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS`), and a run stops when it reaches any of them.
When a run stops early, the conversation ends with "The dashboard could not be built" and a **Try again** button, or with one sentence saying where it stopped when you asked a question in a chat and no dashboard was started; when it kept a build, you can also continue it.

When the agent answers a question after its reads were refused at its limit of model calls, the answer ends with a line saying reading stopped early and the counts might be partial.
The limit is twelve calls for a message in a chat with no dashboard or observation until it saves its first panel, and for an investigation or a question about a dashboard or an observation it depends on the kind of question, from twelve to thirty, unless `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` (6 to 60) sets one number for all of those.
The limit is six calls for a revision and for each panel once a chat message has started building a dashboard.

When a read timed out, its datasource did not answer or the server was too busy to ask it, and no later read of the same kind on that datasource succeeded, the answer ends with a line naming each datasource it could not check and why.
A timeout is never read as no data.

An answer reads deploy markers as you before it says there was no deploy, so a question such as when checkout last deployed is answered from them.
Times in an answer are in your browser's time zone with its label, such as 19:52 IST, because the chat sends that zone with each request.

### Follow-ups

A follow-up is a continuation of the chat.
The agent starts a fresh run that sees the datasources, your new message and, as context, the earlier turns of the conversation.
Each earlier turn is the question with the answer it got, or "Saved version N of the dashboard: ..." for a turn that saved a version.
The agent gets the last 6 earlier turns of the chat that succeeded, each prompt cut to 600 characters and each answer to 1200, and at most 8000 characters in all, dropping the oldest first.
For a chat about a dashboard these are the earlier turns of that dashboard chat.
For a chat with no dashboard they are the earlier turns of that chat.

Turns of one chat run one at a time in the order they were sent.
The earlier turns are read when a turn starts running, so a follow-up sent while the last one still runs sees its answer.

#### Chat fields in the API

These fields and routes control a chat in the API:

- `POST /observe` takes `chat_id` to ask the next turn of one of your chats.
- `thread_id`, the id of a top-level message of one of your chats, asks in that message's thread and defaults `chat_id` to its chat.
  A `chat_id` of another chat, `new_chat`, or an id that is not a top-level message of a chat answers 400 `invalid_request`.
- `kind` `revise` with `dashboard_id` changes that dashboard; an `ask`, the default, only answers about it.
- Every request carries its `chat_id`, the id of the chat's first request.
- Without `chat_id` a new chat starts, except a `revise` on a dashboard, which joins your latest chat on that dashboard unless `new_chat` is true.
  `new_chat` matters only for a `revise` on a dashboard, because a private ask already starts its own chat.
- `context` lists the things the message is about, up to 20 references, each with a `kind` (`dashboard`, `panel`, `observation`, `saved_search`, `datasource`, `service`, `time_range`, `person` or `agent`) and an `id`.
  A panel names its dashboard as `parent_id`, a service can name its datasource there, and a `time_range` carries `from` and `to` instead of an id.
  A `person` is a user id and an `agent` is `observe`, one of your connections or a service account that takes runs, as an `@` mention names them; both are only pointers, and a person is kept only on a dashboard or observation they can also view.
  The server merges repeats, takes one `time_range` at most, and leaves out a reference you cannot read or that does not exist, the same way for both, and says how many in `context_dropped`.
  A malformed reference, such as an unknown `kind`, an id that is not a UUID, a bad time or more than 20 references, still answers 400 `invalid_request`.
  The run's datasources and services are those of the scope together with the references, and a `time_range` sets the window only when the run has none and is not a `revise`; a relative window is resolved once when the run is accepted, so the run view shows the window it read.
  Retry, continue, re-run and a queued follow-up keep the references, checked again for the person who starts the new run, who loses any they cannot read; an ask again or an edit does not.
- `client_id`, a UUID the client picks once per message, makes a resend safe.
  The same `client_id` answers with the request it started and `replayed: true`.
- A request an ask in a thread started belongs to no chat: its `chat_id` is null and `GET /chats/{id}` has nothing to open for it.
  A further ask in the same thread is another request in that thread, which sees the thread's earlier messages.
- `GET /chats` lists your chats, `GET /chats/{id}` reads one with every turn, and `DELETE /chats/{id}` archives it with its turns.
- A chat is pinned with `PATCH /observe/{id}` on its first request, which MCP `pin_run` and `unpin_run` call.

### Signals for the scope

The chat reads what your datasources hold before you ask, so its scope can name services and its start page can suggest questions.
These reads run no model and only read datasources you can query; a datasource only Admins can query is read only for an Admin.

#### Services across datasources

`GET /api/v1/signals/services` lists the services every datasource you can read has seen over a window (`window`, 1 minute to 6 hours, default 1 hour), merged by name.
Each service names the signals it was seen in (`metrics`, `traces`, `logs`) and the datasources that hold it, and the services seen in the most signals come first.
The route asks each source the way `GET /datasources/{uid}/services` does and shares that route's cache of about a minute, so asking again within a minute reads nothing new.
A source that does not answer within 8 seconds, or fails, is listed under `unavailable` with a fixed `code` and `message`, and the other sources still answer.
At most 500 services come back, and `truncated` says when there were more.
`signal` reads only logs, traces or metrics.
You can have 2 of these reads in flight at once; a third answers 429.

#### What changed

`GET /api/v1/signals/changed` lists the biggest moves per service in a window (`window`, 5 minutes to 24 hours, default 1 hour) against the window of the same length before it, such as `payments`, errors per minute, `up 6x`.
The route reads OpenTelemetry server spans from every source that can count them:

- the Collector's span metrics in Prometheus (`traces_span_metrics_calls_total` and its duration histogram, with the `service_name`, `span_kind` and `status_code` labels),
- the `otel_traces` table in ClickHouse,
- Tempo, through TraceQL metrics over `{ kind = server }` by `resource.service.name`, which lists at most the 20 busiest services in each window,
- and an Elasticsearch or OpenSearch index configured as an index of Jaeger spans, by `process.serviceName`.

Jaeger answers no span counts by service, so it is listed under `unavailable` as `unsupported`; its span metrics in Prometheus are read instead.
When a source cut its list of services in one window, a service missing from that window is left out rather than shown as new or stopped.
Each move is one of three measures, and each has a floor so noise is not reported:

| Measure | Reported when |
| --- | --- |
| Errors per minute | The busier window holds at least 10 error spans, and the change is at least 2 times. |
| p95 latency | Both windows hold at least 50 calls, and the change is at least 1.5 times. |
| Requests per second | The busier window holds at least 60 calls, and the change is at least 1.25 times. |

Error and request counts are smoothed by a few on both sides before they are compared, so 1 error against none is not a move.
Moves are ranked by the size of the change, and an error rise carries `since`, about when it started, when the source is Prometheus or ClickHouse.
A service and measure found in several sources is taken from the first of Prometheus, ClickHouse, Tempo, Elasticsearch and OpenSearch.
`change` says the move in words: `up 6x`, `up 30%`, `down 30%`, `down to 0` or `new`.

The server builds every query itself, under a 15 second timeout and fixed series and row limits, and calls no model, so the same data always gives the same moves.
Each datasource's reading is kept for 5 minutes, so the start page reads each datasource at most once every 5 minutes per window.
`read` names the datasources the moves came from and when each was read, and `unavailable` names the rest: a type or index it does not read (`unsupported`, with a message that says why), a datasource with no span metrics or spans (`no_span_data`), a partial answer (`refused`), or one that failed or took longer than 20 seconds.
`service` and `datasource`, each repeatable, narrow the answer to the chat's scope, and `limit` (1 to 20, default 5) sets how many moves come back.

#### Suggested questions

`GET /api/v1/signals/suggestions` returns a few questions for a scope, each with the run kind to start it as: `ask`, `investigate` or `revise`.
They are built from what changed and the services found, with fixed wording and only names, times and dashboard titles filled in; no model writes them.
In order, and up to `limit` (1 to 8, default 4):

1. An Investigate for the biggest error rise, such as "Why did payments errors rise at 20:41?".
2. An Ask for the newest rollout, such as "What changed in checkout after version 1.4.2 rolled out at 20:41?".
3. An Ask for the biggest p95 latency rise, such as "Which checkout routes are slowest right now?".
4. A Revise that adds a panel for what moved to a dashboard whose title names the service, such as "Add a p95 latency panel to Checkout overview", only on a dashboard you can comment on.
5. An Ask for the biggest traffic move, such as "Why are frontend requests per second down 30% against the hour before?".
6. Questions about the scope's first service and about errors across services, and "Which services are reporting right now?" when you can read any datasource.

A rollout is a version of a service that served at least 10 server spans in the window and none in the window before it, while another version served before.
The version comes from what the data holds: the `service_version` label on the span metrics in Prometheus, or the `service.version` resource attribute in the ClickHouse `otel_traces` table.
When no source carries versions, the question is left out.

`tz` sets the time zone the times are written in, such as `Asia/Kolkata`, and `at` carries the same time in UTC.
`window`, `service` and `datasource` take the chat's scope, as for what changed.

#### As of a past moment

An Admin can pass `as_of` to any of the three reads, as epoch milliseconds or an RFC 3339 time in the past, and the window then ends at that time, aligned down to the minute, instead of now.
What changed compares the window ending there with the window before it, and the suggestions come from what the data held then.
A replayed time keeps its own cached readings, apart from the live ones.
Anyone else gets 403 `forbidden_role`, and a relative time such as `now-1h` or a time in the future answers 400.

While an Admin replays a past moment with **As of** on the Ask page, the page passes that time, so the suggestions and **What changed** still show, read as of it.
The suggestions then read "Built from what the data held as of 14 Nov 09:00 IST", and the changes "The biggest moves in the 1h before 14 Nov 09:00 IST, against the hour before."

Home shows the same suggestions as the Ask page for its scope, with the example prompts until they come.
The suggested follow-ups above a chat's box take the questions among them, the suggestions of kind `ask`, and fall back to the example questions the same way.
They are read for that chat's own scope, its window, datasources, services and **As of**, so they ask about what the chat is about; a chat with no scope set reads the last hour across everything, as Home does.

### The scope of a chat

A chat holds one scope that every run in it uses: a window, the time zone you read times in, an optional replay time for Admins, and optional sets of datasources and services.
Change it once and every later run in the chat uses it.

- The window is a `from` and `to` pair, relative like `now-1h` or epoch milliseconds, at most 400 days long.
  It is kept as you gave it and resolved again when each run starts, so `now-1h` always means the hour before that run.
- `time_zone` is the IANA zone the answers write times in, such as `Asia/Kolkata`.
- `as_of` replays a past moment: every relative time resolves to it, and only Admins can set it, as for a single request.
- `datasource_uids` limits the agent to those datasources.
  Each must be one you can read, and the agent's data tools refuse any other with `out_of_scope_datasource`.
  `list_datasources`, `list_services` and the run's brief list only these, so the agent never sees the others.
  Empty means every datasource you can read; datasources only Admins can query stay refused for everyone else as before.
- `services` names the services the agent is told to focus on; the run's brief carries them, and the built-in agent reads their data first.
  The agent can still read others when the question needs them, and says so.

A question on Home, or in a chat about nothing, takes the window too: the agent reads data in it and states it in its answer, and a dashboard it builds keeps its own default time range.

Set or clear the scope with `PUT /api/v1/chats/{id}/scope`; the body replaces the whole scope, and an empty object clears it.
Only the chat's owner can change it.
The first request of a new chat gives the chat that request's scope.
A later request takes, for each part it does not send itself, the chat's value, except that a `revise` takes no window and no `as_of`.
Each run records the scope it ran with as `scope`, so a reader sees what it was about even after the chat's scope changes, and the chat returns its own as `scope`.

### Ask again in another window

A finished question in a chat can be asked again over another window, at another replay time or in another time zone, so you can compare the answers side by side.

In the chat, **Re-run** under a finished run opens a small form with one row of choices: **Last 1h**, **Same window yesterday**, **Last 6h** and **Custom…**, and for an Admin **As of… (admins)**, which asks for a replay time.
**Custom…** also sets the time zone its window is read in; otherwise the re-run keeps the run's time zone.
**Re-run** starts it, and the re-run stacks on the card as a version of the question.

The latest run of a question then carries one switch in its card's header, with a choice per run, named by the end of the window it read, such as "14:05 today" and "14:05 yesterday", and **Compare**, and its card reads "2 runs of this question".
Once the latest run has finished, the older runs fold into its card instead of showing as cards of their own.
Choosing another run shows that run's claims, and choosing it or **Compare** shows them in place of the latest run's answer.

Compare shows a table with a column per run, newest window first, headed by the day and window, such as "Yesterday · 13:05 to 14:05 IST".
Each row pairs the claims that state the same figure, such as checkout 5xx per minute, wherever each answer put them, so a claim only one run made gets a row of its own.
A row is tinted when one of its figures changed by a fifth or more, or changed unit, with a line such as "2 claims' numbers moved."
Each cell keeps its claim's evidence buttons.
When both runs kept an evidence chart with the same single query, Compare draws both runs on one chart, such as "Checkout 5xx per minute, today against yesterday", the newer as a solid line and the older dashed, each from that run's own evidence read.
The button shows only when the run offers `rerun`.

Call `POST /api/v1/observe/{id}/rerun` with a new `from` and `to`, `as_of` or `time_zone`; whatever you leave out keeps the original's value, and its datasources and services always stay.
`as_of: null` runs the question on the live clock, and only Admins can set a replay time.

- Only the person who asked can re-run, once the run has finished, and only an ask from Home or a chat, or an investigation; a revise, a suggestion and an ask in a comment thread cannot be re-run.
  The run's `allowed_actions` lists `rerun` when it can.
- The re-run is a new run in the same chat with the same prompt and kind, and it counts against the same limits as any other request.
- Every re-run names the question's first run as `rerun_of`, so a question has one root however many times you re-run it or its re-runs.
- Reading any of them with `GET /api/v1/observe/{id}` returns `versions`: each run of the question in this chat, oldest first, with its `id`, `state`, resolved `from` and `to`, `as_of` and `created_at`.
- A re-run is not a retry: the original stays retryable, and retry keeps working as before.

### In the dashboard's Chat tab

A dashboard's side panel has a **Chat** tab next to **Activity**, which shows your own chats about that dashboard.
The tab opens your latest chat about the dashboard and names it in the address as `tab=chat&chat=<chat id>`, so the chat stays open when a turn in another chat makes that one the latest.

- The select at its top lists up to 50 of your chats on this dashboard, newest first, each with the time of its last message and its number of turns.
- **All your chats** opens the Chats page filtered to this dashboard.
- **New chat** clears the conversation and shows an empty box, with `chat=new` in the address, so the browser's Back returns to the chat you left.
  The chat your first message lands in then takes its place in the address.
- The first message after **New chat** is a question about the dashboard and starts a new chat, which the tab then shows.
  The note under the box says "Only you and Admins can see this chat."
- A chat that is about another dashboard, or about none, opens read only, with a link to continue it on its chat page.

While the chat has one turn, yours and finished, above the box the tab offers up to two suggested follow-ups.
They are the questions Home suggests for your datasources, such as "Which routes are slowest right now?".
Choosing one asks it about the dashboard in the same chat, without leaving the dashboard, and the suggestions go once the chat has a second turn.
They show when you can ask the agent and are not shown on the chat page.

### From the dashboard's activity pane

You can also send a follow-up from the dashboard's activity pane.

To send a follow-up from the activity pane, follow these steps:

1. Write the change in "Comment or request".
2. Either mention `@observer`, or choose the "To: everyone here" chip at the top of the box so it reads "To: Observer".
3. Send.

To ask inside a comment thread, choose **Reply** on it.
The same box shows "Replying in" and the panel or dashboard, and the send goes to that thread.
The up arrow recalls your earlier prompts there too, and the model shows under the box.
These requests carry on in the activity pane; see [Comments, agent requests and versions](review.md).
In the conversation, a turn sent from the dashboard shows "Sent from the dashboard".

While a request runs, its entry in the activity pane shows the latest three phases of its timeline, with **Show all steps** for the rest, how long it has been running, and **Cancel run** for the person who asked.
While your own request runs, the same stop button sits next to the send button.
A revise ends in a proposal: in the Chat tab the turn shows the proposal card with **Apply as version N**, and in the activity pane the reply reads "Opened a proposal" and the proposal is listed until it is merged.
When a version is saved, its entry reads "Saved as version N" with a link to the change between that version and the one before, and says how long the run took.
The dashboard reloads the new version, and panels the version added fade in once.

### Who reads a chat

Most requests you send are turns of a chat that only you and Admins can read; the exceptions are the shared requests listed below.
These are private, so only you and Admins read them, and for anyone else they do not exist:

- a request with neither a dashboard nor an observation;
- a question about a dashboard or an observation asked in a chat, in the dashboard's Chat tab or with [Ask mode](ask-and-comment.md#ask-mode).

For a chat on a dashboard, you read the answer only while you can still open that dashboard.

These are shared work that anyone who can see the dashboard reads:

- a request in a dashboard's comment thread;
- an investigation on a dashboard;
- a request that revises the dashboard.

An investigation or an ask in the thread of an observation is read by anyone who can read the observation.
Readers of shared work read that one request only.
Its `chat_id` is null for them, the first request of a chat shows them its own title rather than the chat's name, and the rest of the chat stays yours.
That includes the earlier questions the agent was given.

An Admin reads another person's chat read only.
For anyone who is not an Admin, a chat that does not exist, or that someone else asked, shows one message on `/c/<request id>` and on `/b/<request id>`: "You can't open this chat. It does not exist, or only the person who asked and workspace admins can open it."

An Admin who opens someone else's chat whose answer sits in an observation in a folder the Admin cannot see, such as that person's My Dashboards, reads "The answer is saved in an observation in a folder you cannot see."
An answer that was never saved as an observation is hidden the same way when the chat is about a dashboard you cannot open.
The chat then reads "The answer is about a dashboard you cannot open."

#### Redacted requests

Unless it is an investigation, a question asked in a thread, which belongs to no chat, or an answer you shared into a thread they can read, a reader of shared work also reads it without your words.
Its `title`, `prompt`, step messages, `live_text`, `continue_note` and `error` are empty and `redacted` is true.
Its state, times, your name, its kind, its `failure_code` and the version it saved stay.
The dashboard's revision list shows its `prompt`, `continue_note` and `error` empty the same way.

In the web app such a run reads "Asked in a private chat" where its message would be, in its page and browser tab title and in the dashboard's activity.
Its steps show without their messages, and while it runs the dashboard's activity names its current phase instead of its latest step.
Its page is read only: it offers nothing to copy, retry or ask again, and has no message box.

#### Audit events for reads

Every read of a chat or a request, yours included, is recorded in the audit trail, in the web app, over MCP and with the CLI.
The server records it as `chat.view` or `run.view` with the owner's id as `owner_id`.
A list of chats or requests is recorded as one `chat.list` or `run.list` with `scope` (`mine` or `all`, and `dashboard` for the list of a dashboard's requests) in its data, never one event per row.
Each is recorded once per reader and chat, request or list in 10 minutes, so a page that polls adds no events.
A refused read is recorded every time.

### Answers that read Admin-only data

A run reads a datasource only Admins can query, such as the [audit trail](../reference/audit-queries.md), only when everyone who reads what the run writes is an Admin.
That is an Admin's private chat, or a thread, dashboard, observation or build in a folder only Admins can read.
Any other run, an Admin's included, is not offered those datasources, and a query on one answers `admins_only_datasource` with where the data can be read.

The same holds for what is stored in a folder only Admins can read.
A run that writes where others read sees no such folder, so its dashboards, panels, annotations and observations answer `not_found`, and they are left out of its lists.
A run that can read them is marked when a tool returns one: reading a dashboard, its panels or its annotations, or reading an observation.

`list_services` with no `datasource` leaves out the datasources only Admins can query, so it marks nothing.
Naming one of them reads it and marks the run.

Reading the dashboard or observation the run is about is not counted, for an ask and an investigation as for a revision or a suggestion.
What the run learns there goes wherever that dashboard or observation goes.
Its panel data still counts when it comes from a datasource only Admins can query.
The observation an ask's answer was saved into is not what that ask is about, so a later attempt of the ask that reads it there is counted.

Lists of dashboards, folders and observations show titles only.
In an Admin's run they leave out what is in folders only Admins can read, with this exception:

- the built-in Audit folder and its starter dashboards, what the run is about, and what is in the folders it writes to.

The Audit exception applies to the dashboards and folders lists only, because the observations list has no built-in Audit exception.
The lists say how many they left out and mark nothing.
`include_restricted: true` lists those too and marks the answer.

A run that writes where others read lists none of them and refuses `include_restricted`.

#### What is marked restricted

An answer whose run read such a datasource or such content is marked `restricted`.
So is a run that starts from one, because it carries that answer as context:

- a later turn of the same chat;
- an ask in a thread that holds one;
- an apply of one;
- a continuation of a restricted run;
- a run about a dashboard or observation that holds one.

#### Where a restricted answer can go

A restricted answer stays where only Admins read it.
These are each refused with `409 restricted_answer` unless the place is in a folder only Admins can read, and the message says why:

- sharing it in a thread or onto a page;
- saving it as an observation;
- pinning it, or making it a dashboard;
- applying its suggested change;
- saving its build, and proposing its build as a change.

The same refusal reaches MCP tools and the CLI.

#### Answers about Admin-only content

An answer about a dashboard or observation that sits in a folder only Admins can read is kept the same way when the answer is placed, even when its run read nothing only Admins can query.
The answer can go into that dashboard's or observation's own threads and page, or into a folder only Admins can read.
The server refuses it with `409 restricted_answer` anywhere else, and saving it as an observation files it in that folder.
The observation an ask's answer was saved into is not what the ask is about, so its folder keeps nothing.
The observation an investigation opened for itself does keep its answer.

A run that starts from such an answer in any of those ways is marked `restricted` too, unless it is about that same dashboard or observation, for example a later turn of the chat on a dashboard in General.
What it was placed in then holds it as it would hold a restricted answer.
That content moves, is copied and has its folder opened only as [Folders](../teams/folders.md) describes, except the dashboard or observation the answer is about, which moves freely.
Once the dashboard or observation has moved to a folder others read, nothing is refused.

Deleting the dashboard or observation while it is in a folder only Admins can read, or deleting a run whose answer is kept this way, does not free what was placed from the answer.
Each dashboard and observation it was placed in keeps holding it.
A run about a dashboard that files into an observation, both in folders only Admins can read, makes each of them hold the other's answer, so neither moves out on its own.
To free them, delete that run's reply, block or pin from one of them, then move that one out first and the other after it.

#### Who can read a restricted run

A run asked in a thread that ends with a `restricted` answer, when people who are not Admins read that thread, replies there with a fixed text that says the answer is not shown.
Only whoever asked and Admins read it, in the run.

A `restricted` run, and a run whose answer is kept for what it is about, answers `404 not_found` to anyone who is neither its requester nor an Admin.
That holds wherever a run is returned, and the revision history leaves it out for them, until nothing keeps it any more.
Its answer says `restricted` for as long.

Saving a restricted answer as an observation files it in the first folder only Admins can read among these:

1. the folder of the dashboard it was about;
2. the folder of the observation its run files into;
3. the folder of the observation it was asked about.

Else it files in the built-in Audit folder (see [Audit folder](activity.md#audit-folder)).
When the Audit folder is not Admins only either, the save is refused.
Withdrawing a share works as for any other answer, and who can read a chat does not change.

### One title for a chat and its observation

A chat with no dashboard and exactly one observation made from it shares its title with that observation.
The observation is made by **Create observation** or by an investigation that opened it.
Renaming the chat renames the observation, and renaming the observation renames the chat.
This holds in the web app, the API, the CLI and MCP alike, and both lists show the new title at once.

- When you can't edit the observation, the chat is still renamed and a note says "The observation made from this chat keeps its title, because you cannot edit it."
  An observation you cannot open is left alone and never named.
- When someone other than the person who started the chat renames the observation, the chat keeps its title and the note says so.
- Titles stay apart for a chat with two or more observations, a chat on a dashboard, a later turn's own title, and an observation not made from a chat.

Over MCP, `chat_rename` in the result of `update_observation` is `renamed`, or `kept` when the chat's title was left as it is.
`rename_run` on that chat's first run renames the observation and answers `observation_rename` the same way.

### What the agent cannot do

The agent can't do the following:

- **Use a datasource that is not configured or not healthy**, or names it did not discover.
- **Change a dashboard you cannot edit.** It cannot reach folders you have no Edit access to.
- **Change an existing dashboard from Home.** A request on Home builds a new dashboard; [Change an existing dashboard from Home](#change-an-existing-dashboard-from-home) says where to ask instead.
- **Add panels with no data.** The save refuses them, and the agent does not create placeholders.
- **Make the same choices every time.** Results depend on the model; a clearer prompt with the metric, service or time range you want gives better dashboards.

To work on a dashboard in your own editor and model, use [MCP](mcp.md) or the [CLI](cli.md).
To change one panel by hand, see [Edit a panel](edit-panel.md).

### The chat page's top bar

A chat page's top bar reads "Chats / `<chat title>`", and the Ask page's reads "Chats / New chat"; **Chats** opens the Chats page.
Home's reads "Home", with **New observation** beside **History** while the built-in agent is on and no "Only you" chip; see [Home](home.md).
On the right, beside **History** and **Evidence**, a chip says who reads the chat, "Only you" for your own (Admins can read it too), and **Share** opens the share panel for your latest answer in the chat, to a question or an investigation, as described in [Share an answer](#share-an-answer).
**Share** stays off, with the reason, while the chat has no answer of yours to share, once that answer is shared, or once it is saved in an observation.
On a phone the top bar is a back arrow to Chats, the title with "Only you" under it, and a share button; **History** is reached from the Chats page there.

### The evidence rail

On a chat page with room for the chat's column, 820 px wide and at least 760 px, and a 384 px side panel beside it, which takes a window about 1440 px wide with the sidebar open, the evidence of an answer moves out of the answer into a rail on the right.
The rail is a side panel headed by up to four tabs and a close button, and opens on **Ledger** for an investigation and on **Evidence** otherwise:

- **Evidence** shows the panels of one answer, the latest with evidence unless you pick another.
  When the chat has more than one answer with evidence, a list at the top of the tab picks the answer.
  The panel you picked comes first, tinted, with an accent edge on its left, and open, with its query, what the read returned and how long it took, its chart and a footer of **Open in Explore**, **Copy query** and **Pin**; the first panel is open when you picked none.
  The caption names the panel once, so the chart under it has no title of its own.
  A table shows five rows, as in "5 of 11 rows · 0.2s", until you choose **Show all 11**.
  Every other panel folds to its caption, with a sparkline for a time series; choose it to open it.
- While an answer is running, **Evidence** shows that run's reads as they arrive, each with its datasource, query and result, and "Waiting on the next read" below them; once the answer is saved, the reads it cites become its evidence.
- **Ledger**, on an investigation, lists the hypotheses H1, H2 and on, under "Ruled-out rows stay: what it is not is part of the answer."
  Each is Testing, Open, Supported, Confirmed or Ruled out, struck through, with the evidence lines the agent wrote and a chip for each panel of the answer that decided it; a chip moves to that panel.
  While the run works it follows the live ledger, which only you and Admins see, as the server returns it; for anyone else it lists the hypotheses the saved answer names, each Confirmed or Ruled out.
- **Spec diff**, while a revise's proposal is ready, shows what it changes in the dashboard's Spec, field by field, under a line such as "ObserveSpec · checkout-overview · v7 → v8"; **Spec diff** on a proposal opens this tab with that proposal's diff, so with two ready proposals in a chat each opens its own.
- **Pinned** lists the evidence of this chat that was put on a dashboard or an observation, newest first; see [Pinned evidence](#pinned-evidence).

Each tab shows its count, such as "Evidence 4", "Ledger 3" and "Pinned 1".

- A claim's chip, a hypothesis's chip and a query's "became E1" link mark their panel in the rail, open the **Evidence** tab and move to it.
  Picking a claim's chip also tints that claim in the answer.
- While the rail is open the answer draws only its lead chart, so no other chart is drawn twice, and its "N evidence panels" button is left out.
- **Evidence** in the top bar closes the rail and opens it again; closed, the evidence is inline under each answer as on a narrow screen.
- **History**, saving a prompt, the share panel, the add panels of **Evidence actions** and **Ask about this chart** take the side panel while they are open, and the rail comes back when they close.

On a window narrower than that but wider than a phone, the evidence stays inline under each answer, and **Evidence** in the top bar opens the same tabs in the side panel; a claim's chip opens it too.
In a dashboard's Chat tab, the evidence stays inline under each answer.

On a phone the evidence opens as a sheet over the chat, from a claim's chip, a hypothesis's chip, a query's "became E1" link and the **Evidence** and **Ledger** buttons.
The sheet has the rail's tabs, such as "Evidence 4" and "Pinned 1", and the panel you picked comes first, tinted, with its query, its rows and **Open in Explore** and **Pin**; every other panel folds to its caption, with a sparkline for a time series.
**Copy query** and the other actions are in the panel's **Evidence actions** menu.
Close the sheet with its close button, by swiping it down or with Escape.

### Start with no datasources

While the workspace has no datasource you can read, the scope bar on Home, the Ask page and in a chat reads "Datasources none yet", and a card reads "Nothing to observe yet": the agent answers only from your datasources, and connecting one fills in the scope bar.
On Home and the Ask page the card sits under "What do you want to see?".
The card offers each way in that you can take, side by side:

- **Add a datasource**, the main button, opens Datasources, for an Admin; anyone else is told to ask an Admin.
- **Import** opens [Import from Grafana](import-grafana.md), for Editors and Admins; the dashboard's datasources are matched by name once they are added.
- **Connect an agent** opens Agents to connect Claude Code, Cursor or another MCP client, which acts as you.

The card also points to `make demo`, which starts the Astronomy Shop with every datasource wired (see [Demo](../operate/demo.md)).
Until then the Ask box is closed, with the placeholder "Add a datasource to ask. The agent will not answer from memory.", and the example prompts are hidden.
The card goes away and the box opens as soon as one datasource is listed.

### Pinned evidence

When you put a piece of evidence from your own chat on a dashboard with **Pin to dashboard…** or on an observation with **Add to observation…**, the chat remembers it as pinned once the panel is saved there.
Nothing else is written: the panel is the new dashboard version or observation block the add made, and the pin only records where it went, who pinned it and when.
A save that becomes a proposal instead of a version is not pinned.

- The panel's **Evidence actions** reads "Pinned to Checkout overview on 2 Dec" under its title, with the dashboard or observation linked.
- While the rail is open, the answer's row offers **Pin evidence**, a list of its panels, or **Pin E6** when one panel stands out: the only one, or the first one a cause of the answer cites.
- After a pin the row says which, such as "E1 pinned to Checkout overview".
- The rail's **Pinned** tab lists every pin of the chat, newest first; a pin's label opens its panel in the **Evidence** tab.

Only you pin in your own chat: an Admin who reads it sees its pins, read only, and offers no pin.
The list shows only pins whose dashboard or observation you can view, so a pin to a dashboard later moved into a folder you cannot see drops out of it, and a pin to a block still waiting for an editor shows only to you and the observation's editors.
A pin goes away with its chat, its answer, its dashboard version, its observation or its block.
Pins are made in the web app only; over HTTP, `GET /api/v1/chats/{id}/pins` lists them and `POST /api/v1/chats/{id}/pins` records one, both for signed-in people, and no key, MCP tool or CLI command pins.

### Ask about a chart

**Ask about this chart** in a panel's **Evidence actions** opens a side panel where you write a question about that panel.
**Ask** sends it as your next turn in this chat, starting with the panel's label, title, window and first query, so the agent knows which evidence you mean, such as `About evidence E1 "Checkout 5xx per minute" of your answer above`.
**Ask about this chart** is offered in your own chat while no turn is running, and the answer arrives in the chat like any follow-up.

## See also

These pages cover related tasks:

- [Home](home.md) and [Ask and comment on a dashboard](ask-and-comment.md) start a chat from the app.
- [Investigate](investigate.md) asks a question and keeps the answer.
- [Comments, agent requests and versions](review.md) shows what the agent did to a dashboard.
- [Observations](observations.md) holds a saved answer.
- [Your first dashboard](../get-started/first-dashboard.md) walks a first run.
