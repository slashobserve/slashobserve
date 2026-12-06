---
title: Home
description: The page the web app opens on, where you ask Observe Agent about a scope as on the Ask page, start an observation, and see what needs you, what is running and what you opened last.
---

Home is the first page you see after you sign in, at `/`.
It starts a chat the way the Ask page at `/ask` does, with the same scope bar, suggestions and box; see [Chat and follow-ups](chat.md).
Below your recent chats it lists what needs you, what agents are running and what you opened last.
This page helps anyone signed in ask a first question, start an observation and pick up where they left off.

## Before you start

- Asking needs a model on the server, see [LLM providers](../connect/llm-providers.md), and at least one datasource you can read; the box is disabled without one.
- An observation lives in one folder and follows that folder's access; [Who can do what](observations.md#who-can-do-what) has the rules.

## Ask Observe Agent

1. Choose **Home** in the sidebar.
   The top bar reads "Home", and the box is docked at the bottom of the page.
2. Check the scope bar under the top bar: the window, the datasources and the services every run uses; see [Set the scope](chat.md#set-the-scope).
3. Type a question or a request for a dashboard, or choose one of the suggestions.
4. Send it.
   The chat opens at `/c/<request id>` with the answer, as it does from the Ask page.

The page is headed "What do you want to see?" and reads "Every answer here is for the scope above. Change it once, every run uses it."; a phone leaves that line out.
The box names the scope, such as "Ask about the last 1h".

**Suggested for this scope** lists the suggestions for that scope, one per row with its kind (Ask, Investigate or Revise); see [Start from what changed](chat.md#start-from-what-changed).
On a phone the list is headed "Start from what is happening".
An Ask or an Investigate starts the run at once with that scope, and a Revise opens the Ask page with the text and the dashboard as a chip.
Until the server has suggestions, or when it has none, the rows show the example prompts under "Try one of these".

On a wide window the **Changed** and **Datasources** panel sits beside the page, as on the Ask page.
**What changed** in the top bar closes the panel and opens it again.
On a narrower window or a phone, and while the panel is closed, the moves are listed under the suggestions.

**Your recent chats** lists your five latest chats, with **All chats**, which opens the Chats page at `/chats`.
It is hidden until you have a chat.

**Import from Grafana** in the box's bottom row opens [Import Grafana dashboards](import-grafana.md).

While the workspace has no datasource you can read, the box is disabled and reads "Add a datasource to ask. The agent will not answer from memory."
A "Nothing to observe yet" card offers the ways to set one up, as on the Ask page; see [Start with no datasources](chat.md#start-with-no-datasources).

Home differs from the Ask page in three ways.
Its top bar reads "Home" instead of "Chats / New chat", with no "Only you" mark, because no chat exists until you send.
It has **New observation** in the top bar.
It lists the sections in [See what needs you](#see-what-needs-you) below your recent chats.

## Start an observation

An observation is a shared note where a team keeps what it finds while it works a question; see [Observations](observations.md).

1. Choose **New observation** in the top bar.
   The **New observation** panel opens on the right.
2. Enter a **Title**.
3. Optionally enter a **First note** and pick a **Folder**.
4. Choose **Create**.
   The observation opens, and the note is its first text block.

Links in the note to a logs search, a trace or a dashboard panel on this app's own address become panel blocks.
[New observation](#new-observation) lists the limits and the rules for links.

### Have the agent start the investigation

Where [Observe Agent](chat.md) is set up, the panel shows **Ask Observe Agent to start**, off by default.
Turn it on before you choose **Create**.
The agent investigates from the note, or from the title when the note is empty.
You see what it finds as blocks you can keep or discard.
If the run cannot start, the observation still exists and a message says the agent did not start.

## See what needs you

Below **Your recent chats**, Home lists these sections.
Each shows only when it has something to list; **Start here** always shows.

**Needs you** shows the three newest items of your [inbox](inbox.md) that have a reason.
**Open Inbox** opens the Inbox panel on the right.
Each row has an action button, and the row itself opens the item and marks it read.
An item with no page of its own opens the Inbox panel with that item shown in full.

| Item | Button |
| --- | --- |
| A proposal or a suggested block | **Review** |
| A mention or a reply | **Reply** |
| A repair you started, or a proposal of yours that was closed | **Open** |
| A request for comment access | **Share** |
| A request for access to something in General | **Change role** |
| A failed run | **Try again** |

**Try again** starts the run again and opens the new chat.
A reply the agent wrote reads "Observe Agent answered" followed by the question, as in the inbox.

**Working now** lists agent runs that are queued, running or canceling.
It shows a run when you started it, or when it acts on a dashboard or observation you created, whoever started it.
**All agents** opens the [agents](agents.md) page.
The list refreshes every five seconds while a run is listed.

**Pick up where you left off** lists the five dashboards and observations you opened last in this browser.
A dashboard row adds its problem count from [dashboard health](dashboard-health.md), such as "1 problem".
An observation row says who changed it last and when, such as "you added a block yesterday".

**Start here** links the places a newcomer can read without asking the agent anything: **Dashboards**, **Logs**, **Traces**, **Observations** and **Docs**.
It shows for everyone, so a Viewer who has nothing to work on yet still sees where the team keeps its dashboards and notes.

A list that cannot load shows a line with **Retry**, and one that waits for the connection says so.

## Open a dashboard when you sign in

You can choose a dashboard to open on sign-in, as [Home dashboard](web.md#home-dashboard) describes.
That dashboard then opens in place of Home the first time you open `/` without a query string in a browser tab.
If that dashboard was deleted or you can no longer view it, Home opens instead and says so under its heading.
**Clear it** drops the choice.

## Reference

### Addresses

| Address | Opens | Command palette entry |
| --- | --- | --- |
| `/` | Home. | **Ask Observe Agent** |
| `/?tab=observe` | Home with the **New observation** panel open. | **New observation** |
| `/?tab=import` | [Import from Grafana](import-grafana.md) at `/import`. | **Import a dashboard** |

An address of `/` with any other query string opens the chat at `/ask` with that query string.

### New observation

The panel takes these fields.

| Field | Limit |
| --- | --- |
| **Title** | 1 to 200 characters. |
| **First note** | Optional, up to 4,000 characters. |
| **Folder** | The folder the observation lives in. |
| **Ask Observe Agent to start** | Off by default; shown only where the agent is set up. |

The panel closes while History is open and comes back when History closes, with what you typed kept.

Details of links in the note:

- A link to a logs search is `/logs/<datasource>?q=...`.
- A link to a trace is `/t/<trace id>?ds=<datasource>`.
- A link to a dashboard panel is `/d/<dashboard>?panel=<panel id>`.
- Only links on this app's own address become blocks, over the range the link carries.
  Any other link stays text.
- At most 10 links become blocks, and each link once.
- A trace link on a ClickHouse datasource becomes a block that reads the trace by its id, as one Tempo trace does.
- A link to a panel that uses variables keeps their definitions, with the values in the link's `var-` parameters, or the dashboard's defaults without them.

A link that cannot be added is skipped, and one message says how many were and why.
The observation still opens.
The reasons include a panel that no longer exists, a panel that uses a dashboard variable the dashboard no longer defines (`variable_missing`), and what the server answered, such as a datasource you cannot read.

### Lists on Home

| List | Shows | Limit |
| --- | --- | --- |
| **Your recent chats** | Chats you asked in, newest first. | 5 |
| **Needs you** | Inbox items that have a reason. | 3 |
| **Working now** | Queued, running and canceling runs. | 20 |
| **Pick up where you left off** | Dashboards and observations you opened. | 5 |

Details of **Working now**:

- Each row shows the agent's mark and "<agent> is working on <title>".
- It shows how long the run has run, or "Queued", then who asked, then the observation or dashboard it works in.
- A run you started opens its chat.
  Another person's or agent's run opens the dashboard or observation.
- A run on a dashboard or observation you cannot see is listed without its name.

Details of **Pick up where you left off**:

- The list lives in this browser's local storage, kept apart for each person who signs in, and never reaches the server.
- It keeps the last 20 dashboards and the last 20 observations you opened, and shows the five newest of them together.

## See also

- [Chat and follow-ups](chat.md) covers the scope bar, the suggestions and the chat itself.
- [Observations](observations.md) works a question on a shared page.
- [Inbox](inbox.md) lists everything that asks something of you.
- [Web app](web.md) covers addresses, the sidebar and the Home dashboard.
