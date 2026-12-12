---
title: Comments, agent requests and versions
description: Review a dashboard with comments, send changes to the agent, and compare or restore saved versions.
---

Every dashboard keeps its conversation in the **Discussion** tab of its side panel, and its changes in the **Activity** tab beside it.
Discussion holds the comments and the questions to the agent.
Activity holds the changes: saved versions, agent requests that edit the dashboard, proposals, annotations and the import.
Use this page to discuss a panel with the team, ask the agent a question, and compare or restore an earlier version.

Versions are immutable and linear.
Each save adds the next version number, and nothing edits or deletes an earlier version.

## Before you start

Make sure you have the following:

- To read the Discussion and Activity tabs and compare versions: permission to view the dashboard.
- To comment or ask the agent: Comment on the dashboard's folder, as [Who can comment](#who-can-comment) describes.
- To ask the agent: a model for the server, as [LLM providers](../connect/llm-providers.md) describes.
- To restore a version: Edit on the dashboard's folder.

## Comment on a panel and ask the agent

1. At the top right of a dashboard, select **Activity**, and then the **Discussion** tab.
   The side panel opens, and the button shows the number of open comments.
2. At the bottom of the card, in **Write on**, select a panel, or leave "On the whole dashboard".
3. In the box labelled "Message", enter your comment and press Enter.
   Your comment appears at the bottom of the discussion.
4. Optional: To ask the agent instead, mention it, for example `@observer why did the error rate rise at 09:12?`.
   The send button then reads "Send and ask Observer".
5. Wait for the answer.
   The answer arrives as a reply in the same thread, and the line under your message says "Observer is working on it" while the run continues.
6. When the question is settled, select **Resolve** on the thread.

A comment that mentions no agent goes to the team and starts nothing.
When you ask a question, the agent changes nothing: it reads the dashboard and its data and answers in the thread.
[Ask the agent from a comment](#ask-the-agent-from-a-comment) has the details, including how to turn an answer into a change.

From a terminal or an agent, `observe threads` (observe v0.1.8 or later) and the comment tools of [MCP](mcp.md) do the same work.

## Open the side panel

At the top right of a dashboard, select **Activity** to open the side panel.
The side panel has three tabs, **Chat**, **Discussion** and **Activity**, and the address keeps the open tab as `tab=chat`, `tab=discussion` or `tab=activity`.
[Chat with the agent](chat.md#in-the-dashboards-chat-tab) describes the Chat tab.
An address with `thread=<thread id>` and no `tab` opens the Discussion tab on that thread.

## Delete a dashboard

Deleting a dashboard deletes its versions, comments, agent requests, and import record with it, for everyone, and you can't undo it.
The comments on its proposals go too, while private chats about the dashboard stay and read "No dashboard".
**Delete dashboard...** is in the dashboard's **More** menu and in the row menu on the Dashboards page.
The command asks for confirmation and needs Edit on the folder.
The `observe dashboards delete` command does the same from the [CLI](cli.md).
Anyone who has the dashboard open sees a toast that says it was deleted.

## The discussion

The Discussion tab lists every comment thread of the dashboard in the order that the messages were written.
A message shows the author's name and what it did, such as "commented" or "replied", and, when the comment is about a panel, "On `<panel>`" with a **Show** button.
The name is the same label that versions use.
A comment written through an MCP client reads "Ada", with "Via Claude Code" in the tooltip on the name, and a thread that the agent resolved after a request reads "Resolved by Observer, asked by Ada".

- Selecting **Show `<panel>`** scrolls to the panel and highlights it.
- A comment on a panel that no longer exists shows no panel.
- Replies sit in the same list, each with its author's name and what it did.
  An agent's reply speaks as the agent, such as "Observer", and the tooltip on the name says "Asked by Ada".
- A message that arrives while the card is open slides in, and the messages already there stay put.
- Resolved threads fold away behind "N resolved threads".

An empty discussion says "No messages yet. Ask a question or leave a note."

## The activity timeline

The Activity tab holds the changes to the dashboard: agent requests that edit it, proposals, annotations, saved versions, saved answers, and the import.
It holds no comment.
When someone else's comments in the discussion are unread, a link at the top reads "N new in Discussion" and opens the Discussion tab.
The tab sorts entries by time and groups them under a heading for each day ("Today", "Yesterday", or a date).
Each entry shows its author's mark and the time of day, such as 14:32, or "Just now" for the first minute.
To see the full date, hover over the time.

The **Panel** menu narrows the list to one panel.
An empty list says "No activity yet."
A panel with no entry says "No activity matches these filters."

The entries come in these kinds.

### Agent requests

An agent request that someone sent from a comment appears inside its thread in the Discussion tab, as one status line per run under the message that asked.
The status line is one of the following:

- "Observer is working on it · View the run" while the agent works, with a Stop button beside it that only the person who asked sees.
  Stop cancels the run, and the line reads "Stopping." and then "Stopped.", or finishes normally if the run completed first.
- "`<name>` was asked" for a connected agent.
- The agent's reply once the run ends.

While the built-in agent runs an investigation, the line sits in a card with more detail:

- The kind of run.
- The stage it is in, such as "Testing".
- The step it is on, with its cost so far and time window.
- The question.
- The stage track (Orient, Hypothesize, Test, Conclude) and a mark for each step.

The card never shows the hypothesis ledger, which only the person who asked and Admins read in the run.

**View the run** opens the run's conversation at `/c/<id>`.
A reply of the built-in agent that carries no answer has the same link.

A request that someone did not send from a comment shows "`<name>` asked the agent" in the Activity tab, with one of these states:

- "Sent to the agent".
- "Resolved by version N".
- "Proposal opened, waiting for an Editor".
- "Finished, nothing changed".
- "The agent could not finish: `<reason>`".

A request from someone else's private chat reads "Asked in a private chat" in place of its message.

Every run that changes the dashboard ends in a [proposal](../concepts/proposals.md), whoever asked for it.
The request's status links to the proposal and follows it: "Proposal merged as version N" or "Proposal discarded".
The dashboard changes only when someone applies the proposal: its requester when they can edit the dashboard, or else someone who can.

While the agent works, the entry reads "Agent is working on it" with its latest step and the step number.
It reads "Queued, position N" while it is queued, and "Canceling" after its requester cancels it.
**Details** opens the full conversation at `/c/<id>` in a new tab.

### Versions

A version shows who saved it as their label and "saved", such as "Ada saved" or "Observer saved", and the tooltip on the name says who an agent acted for.
Then it shows "Version N" with its summary, or "No summary".
**See changes** opens the comparison with the previous version, on the dashboard's version history page at `/d/<dashboard id>/versions`, headed "Versions of `<title>`".
A version saved by merging a proposal adds "Proposed by `<name>`, merged by `<name>`".

The card loads the 50 newest versions and the 50 newest saved answers first.
When the dashboard has more, **Show more** at the top of the list adds the next 50 of each and moves focus to the oldest version that it added.
The button appears while the panel you chose keeps versions or saved answers in the list, so, for versions, it is hidden when you select a panel.
A saved answer that you cannot read or that was deleted is left out of the list.
The list shows saved answers from the activity log, so an answer older than the activity retention (`SLASHOBSERVE_ACTIVITY_RETENTION`, 180 days by default) and an answer kept only with Admins do not appear in it.
They stay in their observation and at their links.
While versions or answers still have pages to load, the list hides any version or answer older than the newest point that those loaded pages reach, so a page you have not loaded never leaves a gap in the middle of the list.

### Imports

An import shows "`<label>` imported this dashboard from Grafana", where the label is the importer's, such as "Ada" or "Observer".
The entry shows the conversion counts.
It lists the panels that are still unverified in the latest version, with the reason each failed, and an **Ask the agent to fix** button where you can send requests.
For more information, see [Import Grafana dashboards](import-grafana.md).

### Proposals

A proposal shows "`<name>` proposed a change" for each open proposal, with its title and a **Review** link to the proposal page.
A merged proposal appears on its version instead.

### Annotations

An annotation shows "`<name>` added an annotation", with its text and tags, and "on `<panel>`" when it belongs to a panel.
The card lists the 50 newest annotations of the dashboard.

## Comment on a panel or the dashboard

At the bottom of the Discussion tab, the form has a **Write on** menu with "On the whole dashboard" and "On `<panel>`" for every panel, and a box labelled "Write a comment".
The box keeps the text that you have not sent, and the panel you chose, while you move between tabs.
Write the comment and press Enter, or select **Send** (the up arrow).
Shift+Enter adds a line, and Cmd+Enter (Ctrl+Enter elsewhere) also sends.
On a touch device, Enter adds a line and **Send** sends.
The same keys work in an observation's discussion, in the Inbox, in replies, and in the edit box.

Under the text, an **Ask** tick, ticked at the start, and a menu of the agents that you can ask on this page sit beside the round button, which reads **Ask** while the tick is on and **Comment** while it is off.
With the tick on, the comment goes to the agent in the menu, which answers in the thread without an `@`.
With the tick off, the comment goes to the team and starts nothing, and an `@` of a person still notifies them.
While the agents load the button stays off until you untick **Ask**, and if they fail to load the box says so and only posts a comment.
A reply in a thread that an agent follows starts with that agent in the menu.

A comment is 1 to 4000 characters, counted without the spaces around it.
From 3600 characters, a counter such as "3650 of 4000" appears under the box.
Past 4000 characters, the counter turns red with "too long", and sending then says "Use at most 4000 characters."

The server attaches a comment to the latest version when you write it.
A comment with the **Ask** tick off and no mention of an agent never asks an agent to do anything.

### Start from a panel

To start from a panel, use any of the following methods:

- Hover over the panel and select **Comment** in its header.
- Press `c` while the pointer is over the panel.
- Open its menu ("Panel menu: `<title>`") and select **Comment**.
- Select **Comment** in the toolbar of the selected panel.

On the dashboard, each method opens a small composer on the panel, and the comment is saved as a thread on the whole panel.
In the full-size view and TV mode, the side panel opens on the Discussion tab, writing on that panel, with the cursor in the box instead.

In the full-size view and TV mode, press `c` outside a field to open the Discussion tab and put the cursor in this box.
Elsewhere on the dashboard, `c` turns on Comment mode, as [Ask and comment on a dashboard](ask-and-comment.md#comment-mode) describes.

**Ask** is available on a data panel when you can comment and a model is connected.
It is in the header, on the `a` key, and in the same menu.
It opens the [ask box](ask-and-comment.md#ask-mode) on the whole panel, which is a private question in your chat rather than a thread.
In the full-size view and TV mode, it opens the dashboard's Chat tab with the panel as the question's target.
A panel with open comments shows a badge, "N open comments on `<title>`", and selecting it opens the Discussion tab writing on that panel.

### Who can comment

Commenting needs the Comment level on the dashboard's folder: the Commenter role or higher, or a Comment entry or higher on the folder.
Without it, you see "You can view dashboards in `<folder>`. To comment, ask the people who manage this folder for Comment access."
**Request comment access** sends them that request, with an optional note, through their inbox.
For more information, see [Ask for comment access](../teams/folders.md#ask-for-comment-access).

With Comment but not Edit, you see "You can view and comment in `<folder>`. What the agent changes for you reaches the dashboard as a proposal that someone with Edit on this folder merges."
With Edit, what the agent changes for you is also a proposal, which you apply as the next version or discard.
For more information, see [Roles](../teams/roles.md) and [Folders](../teams/folders.md).

## Edit a comment and mention people

Each message that you can change has a menu, **Comment actions** (**Thread actions** on the first message of a thread).
The menu appears when you hover over or focus the message, and it always appears on a touch screen.
Your own comments and replies have **Edit** in the menu while you can still comment on the dashboard.

**Edit** opens the text in place.
**Save**, Enter, or Cmd+Enter (Ctrl+Enter elsewhere) keeps the change, Shift+Enter adds a new line, and **Cancel** or Escape drops the change.
An edited comment shows "edited" beside its time.
Saving the text unchanged does nothing.

An agent's reply, such as "Saved version 3 of this dashboard.", has no **Edit** for anyone, including the person who asked for it.
The server refuses an edit of an agent's reply with 403 `not_author`.
Editing never reopens a resolved thread and never changes who wrote the comment.

### Mention a person or an agent

The @ button next to a comment box opens a list.
Entering `@` at the start of the box or after a space opens the same list.
The list holds the built-in agent (Observer, `@observer`, and `@observe` still works), your own connected agents, and the people who can see what the comment is about.
It works in the Discussion box, in thread replies, in an observation's discussion, and in the edit box.

The button opens a search field for a name or an email.
When you enter `@`, the letters that you enter stay in the box and narrow the list.
The arrow keys move through the list, Enter selects the highlighted entry in place of what you entered, and Escape closes the list.
The first entry is highlighted once you enter a letter, so on a bare `@` the list doesn't take Enter.
The list closes when nothing matches.

A selected person appears in the box as `@Name`, and the server stores and shows the comment with the mention.
The list doesn't offer someone who can't see the dashboard, observation, or proposal.
The server refuses a mention of that person with 422 `invalid_mention`, and it refuses a mention of a person who doesn't exist in the same way.

The list of people comes from the server (`GET /api/v1/threads/mentionable`), at most 20 at a time.
The form at the bottom of the card offers the people who can see the dashboard as well as the agents.
An agent over MCP or the CLI lists them with `list_mentionable_people` or `observe threads people`.

The server stores a person as `@[Name](user:<id>)` and a connected agent as `@[Name](grant:<id>)`.
Both appear as "@Name" once the comment is saved, using the name that the server has.
A comment can contain at most 20 mentions, and a repeated mention counts each time.

A mention of a person is recorded, appears in the [activity log](activity.md), and reaches that person's [Inbox](inbox.md).
A mention of an agent starts a run only when you send the comment from a composer that asks the agent, as [Ask the agent from a comment](#ask-the-agent-from-a-comment) describes.

### How comments render

A comment that a person wrote renders Markdown: bold, italic, code, lists, quotes, tables, and links.
Links open in a new tab, and only `http`, `https`, and `mailto` links work.
The comment doesn't render raw HTML or images.
Text that an agent wrote, such as a reply from a run or a message from a connected agent or service account, always appears as plain text.

## Delete a comment

You can delete your own comment or reply while you can still comment.
**Delete** in the message's menu asks for confirmation.
The dialog reads "Delete this comment?", or "Delete this thread?" when the deletion removes the whole thread, and it says that you can't undo it.
**Delete** is in the menu of comments in the Discussion tab, in an observation's discussion, and in the Inbox pane.

The following rules apply:

- You can delete the first comment of a thread only while nobody else has written in the thread, and deleting it deletes the thread.
- Someone with Manage on the folder can delete any comment, including an agent's reply and the first comment of a thread that others have answered, which deletes the thread.
- Nobody else can delete an agent's reply.

If someone deleted an agent's reply, the server doesn't post it again when the run is retried.
The server refuses any other deletion with 403 `not_author`, and `observe threads delete` does the same from the [CLI](cli.md).
The [activity log](activity.md) records a deletion as `thread.deleted`.

## Ask the agent from a comment

Mention one agent in a comment and send it.
The send button then reads "Send and ask Observer" (or the connected agent's name), and the agent gets a run for that message.
Asking needs Comment on the dashboard's folder.

Only a thread on a dashboard or an observation can ask the agent.
A thread whose agent is someone else's connected agent saves your message and starts no run.
The agent answers in the thread and changes nothing: it reads the latest version, your message, the panel that you chose, and its data.
It saves no version and opens no observation.

When the box asks Observer, its model appears under the box.
When more than one model is offered, the model is a menu labelled "Model" that lists the server's default first, marked "default".
Models are offered when an Admin entered more in `SLASHOBSERVE_LLM_MODELS` (see [Configuration](../reference/configuration.md#details-of-slashobserve_llm_models)) or when the provider lists them (see [Models and providers](../operate/models-and-providers.md#fetched-model-lists)).
The choice is the same one that the chat box keeps, and the run of that message uses it.
A connected agent runs on its own model.

### From the form

Write your question, mention `@observer`, and send.
To tell the agent which panel you mean, select a panel in **Write on**.
The server attaches the comment to the latest version and the panel that you chose.

### From a thread

1. On a comment, select **Reply**.
   The box at the bottom of the card shows "Replying to `<name>`", and the reply goes in that thread whatever **Write on** says.
2. Write the instruction with the mention, and send.
   The box stays in the thread, so the next message goes there too until you remove the "Replying to" chip.

The agent gets the earlier messages of the thread as context, the last 20 and at most 8000 characters.
An earlier answer of the agent appears in full, with its title and text, not as the short reply that announced it.
The agent that you asked becomes the thread's agent, so a later reply in the thread asks it again without a mention.

A reply that mentions a person goes to the team and starts nothing, and the thread keeps its agent for the next reply.
A message that someone sent to everyone turns the thread's agent off until a message asks an agent again.
Someone sends a message to everyone by unticking **Ask**, or through the API, MCP, or the CLI.

### What you see while it runs

Under the form, the card says one of the following:

- "Observer is working on it", with a link to the run and, for the person who asked, a Stop button.
- "`<name>` was asked", for a connected agent.
- Why no run started.
  One reason is that the dashboard already has 5 runs waiting.

After you select Stop, the line reads "Stopping." and then "Stopped.", or it finishes normally if the run completed first.
The server saves the comment in every case, and a refusal never loses it.

When the run ends, its answer arrives as a reply in the same thread.
The reply comes from "Observer", with "Asked by `<your name>`" in the tooltip on the name, or, for a connected agent, from "`<your name>`" with "Via `<client>`".
A run never resolves or reopens the thread.
**Revise the dashboard** on an answer posts its result in the thread and leaves the thread as it was.

A discussion entry reads "asked the agent" only when the message started a run.
A message that mentions an agent but started none, such as a comment for everyone, reads "mentioned the agent".
A message can mention one agent when it asks for a run: with two agents, the form says "Mention one agent per message" and doesn't send.

### When a mention doesn't start a run

A mention doesn't start a run, and the form says why, in these cases:

- You are viewing an older version: "You are viewing an older version. Open the latest version to send this to the agent."
- You are editing the layout: "Finish editing the layout to send this to the agent."

When the server has no model, the box reads "Leave a comment for the team and Claude Code".
The server saves a comment that mentions `@observer` with a line that says no run started.
An external agent can pick up the comment over [MCP](mcp.md).

### Read and use the answer

When the run left an answer, the reply shows it as a compact answer card.
For the built-in agent, the card starts with the kind of run, such as Ask or Investigate, and its steps and time, such as "9 steps · 21s", once the run loads.
For a connected agent or a service account, the card starts with the kind, the run's calls, and who worked it, such as "14 MCP calls · connected agent".
A line under the claims names the tools that the agent read through MCP with each MCP source, such as "Read through MCP: query_traces, call_mcp_tool (source code)".
Someone who can't read the run sees none of this.

Then come the answer's title and its claims, each followed by the numbers of the evidence panels that show it.
Selecting a number shows that panel in place, and selecting it again hides the panel.
An answer without claims shows its text, and a chip such as "2 evidence panels" unfolds all its panels in place and folds them again.
A line under the claims reads, for example, "Window 20:19 to 20:52 · Checked prom, ch · Not checked loki".
**Open chat** opens the built-in agent's run at `/c/<id>`.

The reply's own text is "Answered.", which the thread shows only when you can't see the answer.
Otherwise, the answer card stands in its place, so everyone who can read the thread reads what the agent found without opening the run.

An answer that someone shared from their own chat shows "Shared from a private ask:" above their question, and its card reads **Shared ask** with "answer and evidence only, not the conversation".
It shows the claims and their evidence, with no steps, coverage line, or **Open chat**.

When the answer suggests a change to the dashboard, every reader sees "Suggested change: `<change>`".
Someone who can reply in the thread also gets **Revise the dashboard**.
The button posts "Revise the dashboard: `<change>`" in the thread as you and starts a run, which is yours and which the agent that answered takes.
That run ends in a proposal.
You apply the proposal as the next version when you can edit the dashboard, and the proposal waits for someone who can edit it when you can only comment.

Once someone asks for the change, or applied it from that answer, the button reads **Revision asked for** and is off until you reload the page.
Asking again while that run is waiting or running, or after it succeeded, posts nothing more.
A refusal, such as five revisions already waiting on the dashboard, shows the server's reason and leaves the button as it was.

The button is off in these cases:

- A message to the agent couldn't be sent because you are viewing an older version or editing the layout.
  The button shows the same reason as the form below.
- The server has no model and the built-in agent answered.
  The button shows "No model is connected to this server, so the agent cannot make this change."

On a [starter dashboard](activity.md#audit-folder), and for anyone who can no longer comment on the dashboard, the answer keeps its suggested change without **Revise the dashboard**.
A starter adds "This starter dashboard is kept current by SlashObserve releases, so it cannot be edited. Duplicate it to get a copy you can change." with **Duplicate**, which opens the same dialog as the dashboard menu.
A revision that the server still refuses as `provisioned` shows "This starter dashboard is kept current by SlashObserve releases, so it cannot be edited."

### Keep the answer as an observation

The person who asked gets **Create observation**, which saves the answer as an observation and opens it.
In the web app, it sits in the action row of every answer that you can save and that isn't yet in an observation, whether or not the agent marked the answer worth keeping.
The `observe save-answer` command and the `save_run_answer` tool save the answer the same way.

A question that someone asks in an observation's discussion writes nothing on that observation's page, so its **Create observation** files a new observation, and the reply in the discussion stays.
An answer that is already in an observation links to it with **Open the observation**.
When the asker later saves that answer as an observation, everyone who can read the thread still opens it from the thread, and someone who can't see the new observation reads the answer without it.

## Share a link

In the dashboard's top row, **Share** opens a Share pane in the same card.
The pane has three parts:

- "Link to this dashboard" copies the address of the dashboard.
  The address carries the time range and the variable values that you are looking at, and each has a checkbox to leave it out.
- "Link to one panel" selects a data or text panel by title and copies a link that opens the dashboard with that panel focused, expanding its row if the row is collapsed.
- "Who has access" says "Everyone, by role" for an open folder, or lists the people and groups of a restricted one, with the instance Admins who always have access.

A link grants nothing.
The person who opens it signs in, and sees "Dashboard not found" when the dashboard's folder isn't open to them, which is the same page as for a link with a wrong id.
People who can manage a folder other than General also get a **Manage folder access** button.
Everyone else sees who can add people and create public links, namely the people who manage that folder.
For more information, see [Folders](../teams/folders.md).

## See which threads are unread

A thread that holds something you haven't read shows a small dot before its author's name.
A thread is unread when someone else wrote in it, or the agent answered a request that you made in it, after you last opened it, answered in it, or joined.
Your own messages never make a thread unread, and threads written before your account existed don't count.

To mark a thread as read for you alone, select the dot, or select or focus anywhere in the thread.
Answering in a thread marks it read too.

Over the API, each thread and comment carries `unread`, and `list_threads` shows it on the first comment of each thread.
The `POST /api/v1/threads/{thread_id}/read` request marks one thread read for a person, and a service-account key never has unread threads.

## See who else is viewing

While a dashboard is open, the header shows "Also viewing" with the names of the other people who have it open.
It lists up to three names and a count for the rest, and it is empty when nobody else is there.
Anyone who can view the dashboard sees the names, and a person counts for 45 seconds after their open page last reported in.

Over the API, `GET /api/v1/dashboards/{id}/viewers` returns the list.
The `list_dashboard_viewers` tool returns it over MCP, and `observe dashboards viewers DASHBOARD_ID` prints it.
A service-account key never counts as a viewer.

## Resolve and reopen a thread

A thread has **Resolve** and, once resolved, **Reopen**.
A resolved thread folds to its first line with the number of replies, such as "2 replies".
**Show thread** unfolds it and **Hide thread** folds it again.
The buttons are hidden while a request tied to the thread is waiting or running.

A resolved thread reads "Resolved by version N" when the agent or an MCP client resolved it with the version that fixed it, and "Resolved by `<name>`" when a person did.
With no model on the server, an open thread reads "Open, waiting for `<client>`", so the person or tool that will act on it is clear.

Resolving and replying need the same access as commenting.
A Commenter sees **Resolve** only on a thread that they started, and the server refuses any other with 403 `not_starter`.
An Editor or an Admin resolves any thread, and every commenter can reopen one.

Over the API and MCP, each thread carries `allowed_actions`, the actions that the caller can take now (`reply`, `resolve`, or `reopen`).
The list is empty for someone who can't comment, and it leaves out `resolve` for a Commenter on a thread that they didn't start.
For more information, see [States](../reference/states.md).

A thread can also be on a [proposal](../concepts/proposals.md), written `proposal:<id>` as the target of the threads API.
It has no panel or version and follows the proposal's dashboard: View reads it and Comment writes to it.

## Switch between versions

The version button in the dashboard's top row reads "Live · v3" when you are on the latest version and "v2 of 3" when you have pinned an older one.
"Live" becomes "Connecting" or "Reconnecting" while the page has no connection for live updates.
A dashboard in a background tab lets go of that connection after 15 seconds and catches up with what changed when you return to it.
When someone moves the dashboard into a folder that you can't open, the page shows "Dashboard not found" as soon as that connection ends.

Select the button to see the five newest versions, each with its number, summary, author, and time, and "Latest" on the newest.
Selecting a version pins it in the page address as `version=2`, so a link shares exactly that version.

While a version is pinned, the dashboard is read-only: you can't edit the layout or a panel, and you can't send changes to the agent.
Open the latest version first.
When someone saves a newer version, a toast reads "Version N is available" with **View latest**.
On the latest version, the page switches by itself and says "Updated to version N".

### Open the version history

In the menu, **Compare versions** opens the history page, `/d/<id>/versions`, headed "Versions of `<title>`".
The page lists every version in a table with Version, Summary, Author, Saved, and Actions, 50 at a time, with a pager under it for the page, the rows per page (50, 100 or 250) and the count of all versions.
The page number is part of the address.
Badges mark "Latest" and, for a version that a restore created, "Restored from v2".
**View** opens the dashboard at that version.

## Compare two versions

1. On the history page, select **Compare** on a row.
   The page compares that version with the one before it, and version 1 compares against "an empty dashboard".
2. Optional: To pick another pair, use the **From** and **To** menus in the section "Changes from v2 to v3".
   "Empty dashboard" is available under **From**.

The page asks you to pick an older version on the left when From isn't earlier than To, and it says "No differences" when the two are equal.
The page groups changes by the dashboard, then each panel and variable.
A row is Added, Removed, Changed, or Reordered, and a changed value shows its Before and After.
**Show all** expands a long value.

## Restore a version

1. On any row except the latest, select **Restore**.
   Restoring needs Edit on the dashboard's folder.
2. Read the dialog "Restore version N?", which says "This saves a new version X with the dashboard exactly as it was in version N. Nothing is deleted."
3. Confirm.
   The server adds a new latest version with the summary "Restore version N", the toast reads "Restored version N as version M", and you return to the dashboard.

Restore is a copy, not a rewind.
The server checks that the old Spec is valid and that its datasource references still exist, but it doesn't run the panel queries again.
A restored panel can therefore show no data if its datasource has changed since, and panels that were already marked unverified stay unverified.

If someone saved a newer version while the dialog was open, the dialog says "Version M was saved meanwhile." and the button changes to "Restore on top of version P".

## See also

- [Ask and comment on a dashboard](ask-and-comment.md) covers comments on and questions about a spot of a panel.
- [Chat and follow-ups](chat.md) describes what the agent does with a request.
- [Edit a panel](edit-panel.md) shows how to fix a panel by hand, which also saves a version.
- [MCP](mcp.md) covers agents that read and resolve comments from outside.
- [Agents](agents.md) describes how to hand a comment to a connected agent and choose whether it saves or proposes.
- [Proposals](../concepts/proposals.md) describes a change that waits for someone to merge it.
