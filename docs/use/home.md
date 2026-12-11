---
title: Home
description: The page the web app opens on, where you ask Observer about a scope as on the Ask page, start an observation, and see what needs you, what is running and what you opened last.
---

Home is the first page you see after you sign in, at `/`.
Home starts a chat the way the Ask page at `/ask` does, with the same scope bar, suggestions, and box, as [Chat and follow-ups](chat.md) describes.
Below your recent chats, Home lists what needs you, what agents are running, and what you opened last.
Anyone who is signed in can use Home to ask a first question, start an observation, and pick up where they left off.

## Before you start

Before you use Home, check the following:

- To ask a question, the server has a model, as [LLM providers](../connect/llm-providers.md) describes, and you can read at least one datasource.
  The box is disabled without a datasource.
- An observation lives in one folder and follows that folder's access.
  [Who can do what](observations.md#who-can-do-what) has the rules.

## Ask Observer

To ask Observer a question from Home, follow these steps:

1. In the sidebar, select **Home**.
   The top bar reads "Home", and the box is docked at the bottom of the page.
2. Under the top bar, check the scope bar, which shows the window, the datasources, and the services that every run uses.
   For more information, see [Set the scope](chat.md#set-the-scope).
3. In the box, enter a question or a request for a dashboard, or select one of the suggestions.
4. Send the question.
   The chat opens at `/c/REQUEST_ID` with the answer, as it does from the Ask page.

In the address, `REQUEST_ID` is the ID of your request.

The page is headed "What do you want to see?" and reads "Every answer here is for the scope above. Change it once, every run uses it."
A phone leaves that line out.
The box names the scope, such as "Ask about the last 1h".

**Suggested for this scope** lists the suggestions for that scope, one per row with its kind (Ask, Investigate, or Revise).
For more information, see [Start from what changed](chat.md#start-from-what-changed).
On a phone, the list is headed "Start from what is happening".
An Ask or an Investigate starts the run at once with that scope, and a Revise opens the Ask page with the text and the dashboard as a chip.
Until the server has suggestions, or when it has none, the rows show the example prompts under "Try one of these".

On a wide window, the **Changed** and **Datasources** panel sits beside the page, as on the Ask page.
In the top bar, **What changed** closes the panel and opens it again.
On a narrower window or a phone, and while the panel is closed, the moves are listed under the suggestions.

**Your recent chats** lists your five latest chats, with **All chats**, which opens the Chats page at `/chats`.
Home hides the list until you have a chat.

**Import from Grafana**, in the bottom row of the box, opens [Import Grafana dashboards](import-grafana.md).

While the workspace has no datasource you can read, the box is disabled and reads "Add a datasource to ask. The agent will not answer from memory."
A "Nothing to observe yet" card offers the ways to set one up, as on the Ask page.
For more information, see [Start with no datasources](chat.md#start-with-no-datasources).

Home differs from the Ask page in three ways:

- The top bar reads "Home" instead of "Chats / New chat", with no "Only you" mark, because no chat exists until you send.
- The top bar has **New observation**, unless the built-in agent is off.
- Home lists the sections in [See what needs you](#see-what-needs-you) below your recent chats.

## Start an observation

An observation is a shared note where a team keeps what it finds while it works a question.
For more information, see [Observations](observations.md).
To start an observation, follow these steps:

1. In the top bar, select **New observation**.
   The **New observation** panel opens on the right.
2. In **Title**, enter a title.
3. Optional: In **First note**, enter a note, and in **Folder**, select a folder.
4. Select **Create**.
   The observation opens, and the note is its first text block.

Links in the note to a logs search, a trace, or a dashboard panel on this app's own address become panel blocks.
[New observation](#new-observation) lists the limits and the rules for links.

### Have the agent start the investigation

Where [Observer](chat.md) is set up, the panel shows **Ask Observer to start**, which is off by default.
Turn it on before you select **Create**.
The agent investigates from the note, or from the title when the note is empty.
You see what the agent finds as blocks that you can keep or discard.
If the run can't start, the observation still exists, and a message says that the agent didn't start.

## See what needs you

Below **Your recent chats**, Home lists the sections in this part.
Each section shows only when it has something to list, except **Start here**, which always shows.

**Needs you** shows the three newest items of your [inbox](inbox.md) that have a reason.
**Open Inbox** opens the Inbox panel on the right.
Each row has an action button, and selecting the row opens the item and marks it read.
An item with no page of its own opens the Inbox panel with that item shown in full.
The following table lists the button for each kind of item.

| Item | Button |
| A proposal or a suggested block | **Review** |
| A mention or a reply | **Reply** |
| A repair you started, or a proposal of yours that was closed | **Open** |
| A request for comment access | **Share** |
| A request for access to something in General | **Change role** |
| A wake of a saved agent | **Open** |
| A request for read access to a datasource | **Grant** and **Decline** |
| A failed run | **Try again** |

**Try again** starts the run again and opens the new chat.
A reply that the agent wrote reads "Observer answered" followed by the question, as in the inbox.

**Working now** lists agent runs that are queued, running, or canceling.
The list shows a run when you started it, or when the run acts on a dashboard or observation that you created, whoever started it.
**All agents** opens the [agents](agents.md) page.
The list refreshes every five seconds while a run is listed.

**Pick up where you left off** lists the five dashboards and observations that you opened last in this browser.
A dashboard row adds its problem count from [dashboard health](dashboard-health.md), such as "1 problem".
An observation row says who changed the observation last and when, such as "you added a block yesterday".

**Start here** links the places that a newcomer can read without asking the agent anything: **Dashboards**, **Logs**, **Traces**, **Observations**, and **Docs**.
The section shows for everyone, so a Viewer who has nothing to work on yet still sees where the team keeps its dashboards and notes.

A list that can't load shows a line with **Retry**, and a list that waits for the connection says so.

## Open a dashboard when you sign in

You can choose a dashboard to open on sign-in, as [Home dashboard](web.md#home-dashboard) describes.
That dashboard then opens in place of Home the first time you open `/` without a query string in a browser tab.
If that dashboard was deleted or you can no longer view it, Home opens instead and says so under its heading.
To drop the choice, select **Clear it**.

## Reference

### Addresses

The following table lists the addresses that Home answers.

| Address | Opens | Command palette entry |
| --- | --- | --- |
| `/` | Home. | **Ask Observer** |
| `/?tab=observe` | Home with the **New observation** panel open, or Home alone while the built-in agent is off. | **New observation** |
| `/?tab=import` | [Import from Grafana](import-grafana.md) at `/import`. | **Import a dashboard** |

An address of `/` with any other query string opens the chat at `/ask` with that query string.

### New observation

The panel takes the fields in the following table.

| Field | Limit |
| --- | --- |
| **Title** | 1 to 200 characters. |
| **First note** | Optional, up to 4,000 characters. |
| **Folder** | The folder the observation lives in. |
| **Ask Observer to start** | Off by default; shown only where the agent is set up. |

The panel closes while History is open and comes back when History closes, with what you typed kept.

Links in the note follow these rules:

- A link to a logs search is `/logs/DATASOURCE?q=QUERY`.
- A link to a trace is `/t/TRACE_ID?ds=DATASOURCE`.
- A link to a dashboard panel is `/d/DASHBOARD?panel=PANEL_ID`.
- Only links on this app's own address become blocks, over the range that the link carries.
  Any other link stays text.
- At most 10 links become blocks, and each link once.
- A trace link on a ClickHouse datasource becomes a block that reads the trace by its ID, as one Tempo trace does.
- A link to a panel that uses variables keeps their definitions, with the values in the `var-` parameters of the link, or the defaults of the dashboard when the link has none.

In the link shapes, replace `DATASOURCE`, `QUERY`, `TRACE_ID`, `DASHBOARD`, and `PANEL_ID` with the values of your own link.

The page skips a link that it can't add, and one message says how many links it skipped and why.
The observation still opens.
The reasons include a panel that no longer exists, a panel that uses a dashboard variable that the dashboard no longer defines (`variable_missing`), and what the server answered, such as a datasource that you can't read.

### Lists on Home

The following table lists what each list shows and its limit.

| List | Shows | Limit |
| --- | --- | --- |
| **Your recent chats** | Chats you asked in, newest first. | 5 |
| **Needs you** | Inbox items that have a reason. | 3 |
| **Working now** | Queued, running and canceling runs. | 20 |
| **Pick up where you left off** | Dashboards and observations you opened. | 5 |

**Working now** behaves as follows:

- Each row shows the agent's mark and "AGENT is working on TITLE".
- The row shows how long the run has run, or "Queued", then who asked, then the observation or dashboard that the run works in.
- A run that you started opens its chat.
  The run of another person or agent opens the dashboard or observation.
- A run on a dashboard or observation that you can't see is listed without its name.

**Pick up where you left off** behaves as follows:

- The list lives in this browser's local storage, kept apart for each person who signs in, and never reaches the server.
- The browser keeps the last 20 dashboards and the last 20 observations that you opened, and the list shows the five newest of them together.

## See also

- [Chat and follow-ups](chat.md) covers the scope bar, the suggestions and the chat itself.
- [Observations](observations.md) works a question on a shared page.
- [Inbox](inbox.md) lists everything that asks something of you.
- [Web app](web.md) covers addresses, the sidebar, and the Home dashboard.
