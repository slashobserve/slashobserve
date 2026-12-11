---
title: Inbox
description: See what asks something of you, a proposal to merge, a block to keep, a mention, a reply, a failed run, a saved health repair or a request for comment access, with the reason it is there and an unread count that follows you across browsers.
---

The inbox lists what asks something of you now: a proposal to merge, a block to keep, a mention, a reply, a failed run, a saved health repair or a request for comment access.
Each item shows the reason it is there, and an unread count follows you from one browser to the next.

The inbox is a read over the [activity log](activity.md), not a second store of events, so it can't show something that didn't happen.
Anyone who is signed in can use the inbox to work through what is waiting for them and mark items read or done.

## Before you start

Before you use the inbox, check the following:

- You have the Viewer role or higher and you're a signed-in person.
- A service-account key gets 403 `user_session_required`, and the `observe` command line signs in with a key, so it has no inbox commands.

## Work through your inbox

To work through your inbox, follow these steps:

1. At the top right of any page, select the bell to open the Inbox panel on the right.
   A badge on the bell shows the unread count, "99+" from 100, and the badge updates as activity arrives.
   On a dashboard, a build, or a dashboard's versions, the badge and the open panel refresh every 15 seconds.
   On a phone, the bell is in the bar at the top, and on a narrow screen, the panel opens as a sheet from the bottom.
2. Read the **Needs you** group.
   Each item there is marked with its reason: "Proposal", "Suggested block", "Mention", "Reply", "Run failed", "Repaired", "Proposal closed", or "Access request".
3. Select an item to open it.
   Opening an item marks it read, takes you to its dashboard, observation, proposal, or chat, and closes the panel.
   Opening an item in a new tab or window, with `Ctrl`, `Cmd`, or `Shift` held, marks it read and leaves the panel open.
   An item with no page of its own, such as a note on a dashboard that was deleted, opens in place instead: the row grows to show its whole text and is marked read, and selecting it again folds it back.
4. Act on the item there: merge a proposal, reply to a mention, or open a failed run's chat to ask again.
5. Select **Mark done**.
   A "Marked done" toast offers **Undo**.

Opening the panel marks nothing read.
`Esc` or **Close Inbox** closes the panel and puts focus back where you opened it from, or on the bell when that is gone.
The command palette's **Inbox** and Home's **Open Inbox** open the panel too.
Pressing `g` then `i` opens or closes the panel from any page, except while you enter text in a field or a menu or dialog is open.
The old address `/inbox` opens Home with the panel open, keeping its `view` and `filter`.
With `item=SEQ`, the panel also scrolls to that item, loading further pages until it finds the item, focuses and highlights it, and opens it in place when it has no page of its own.
In the address, replace `SEQ` with the item's `seq`.
When no page holds the item, the panel says so above the list.

When something in **Needs you** arrives while the panel is closed, a toast appears at the top right under the bell for eight seconds.
The toast's **Open** action does what selecting the item does, and for an item with no page of its own, it opens the panel on that item.
More than three items at once give one "N new in Inbox" toast whose **Open** opens the panel.
Items that arrive while the tab is hidden toast when you come back to the tab, by the same rule.
Workspace activity never makes a toast, and neither do items that arrived before you opened the app.

One right panel shows at a time, and the newest one wins.
Opening the Inbox hides the page's own panel, such as a dashboard's Chat and Activity, Inspect, or a History panel, and the panel comes back as it was when the Inbox closes.
Opening another panel while the Inbox is open closes the Inbox, and so does moving to another page.
While the Inbox hides a page's panel, that panel's button, such as **Activity** or the discussion button, shows as not pressed.
Pressing that button, or selecting **Inspect** again, closes the Inbox and shows the panel as it was.

Each row names who did what and the real title of the dashboard, observation, or proposal.
A mention or a reply shows the start of the comment, and a row has a dot while it's unread.
A reply that the agent wrote reads "Observer answered" followed by the question that it answered, in place of "replied on" and the title.
A connected agent's reply shows the person it acts for and its client, such as "Ada, via Claude Code".

The list refreshes when new activity arrives.
Scrolling to the end fetches the next page, and the arrow keys move through the rows.
When a page fails to load, the panel stops fetching and shows **Retry** below the list.

## Choose what the list shows

The view menu at the top of the panel has **For you**, **Proposals**, **Mentions**, and **Everything**, the [views](#views).
**For you** is the default.
**Everything** also lists "Workspace activity", the events that have no reason.

The **Show** menu beside it has **Open**, **Unread**, and **Done**, as [Done and the unread filter](#done-and-the-unread-filter) describes.
The panel keeps the view and the filter until you reload the page.

## Mark items read or done

Two buttons at the right of a row, which show when you hover over or focus the row, mark that one item read or unread, and done or, on the Done filter, back in the inbox.

**Mark all read** marks the newest item in the list and everything older as read.
The button shows only in **For you** and **Everything**, and only while something is unread.

## What opens when you open an item

Each kind of item opens a different page:

- A proposal item reads "proposed" followed by the proposal's title, and opens the proposal.
- A mention or a reply opens the thread that it's in.
  On a dashboard, that is the dashboard with the activity pane open on the thread (`thread=THREAD_ID` in the address).
  On an observation and on a proposal, it is the page with its discussion open and the thread marked (`thread=THREAD_ID` in the address).
- A closed proposal reads "merged your proposal" or "discarded your proposal" with its title, shows the reason given for a discard, and opens the proposal.
  The server posts the same notice as a comment in the proposal's discussion.
- A failed run reads "Your run failed on" followed by the dashboard or observation that it was about and the question that you asked, shows the error, and opens its chat.
  A run that answered in a thread is one item, not also a reply with the failure text.
- A repaired item reads "repaired", the number of panels, and the dashboard's title, and opens the versions compare of the version that the repair saved.
  An item recorded before the server stored the title and panel count reads "Your repair saved version N".
- An access request reads "asked for comment access to" followed by the title, and shows the note.
  The request opens the dashboard's Share pane, or for an observation its folder's settings.
  For something in General, which takes no folder entry, the request says to raise the person's role or move the item to a folder first.
  The request then opens People, or API keys for a service account.
  Marking the request done declines it for every recipient.

## Read the inbox from an agent or the API

A connected agent signed in as a person reads the same list with the MCP tool `list_inbox`, which marks nothing read.
The agent marks an item done with `set_inbox_item_done`, which takes a `seq` and `done`.

Over HTTP, use the following routes:

- `GET /api/v1/inbox` lists the items, newest first.
- `POST /api/v1/inbox/read` marks the inbox read up to one item.
- `PUT /api/v1/inbox/items/{seq}` marks one item read, unread, or done.

The HTTP routes answer only to a signed-in person's session, so a service-account key gets 403 `user_session_required`.

## Reference

### What asks something of you

Each item has a `reason`.
An item that matches several rules has the first reason in the following order.
Items are from the last 30 days, in folders that you can see, and never your own action unless the rule says so.

| Reason | The item is |
| --- | --- |
| `proposal` | A [proposal](../concepts/proposals.md) that someone else opened on a dashboard in a folder you can edit, or that a revise run you asked for opened for you to apply, still open. |
| `requested_block` | A block someone requested on an observation you created and can edit, still waiting. |
| `mention` | A comment by someone else that mentions you by name. |
| `reply` | A reply in a thread you wrote in, or a reply an agent run wrote for your run. |
| `run_failed` | A run you requested that failed and that nobody has continued. |
| `repaired` | A health repair you started that saved a version; a repair now ends in a proposal, which is a `proposal` item until you merge it. |
| `proposal_closed` | A proposal you opened that someone else merged or discarded. |
| `access_request` | An open request for [comment access](../teams/folders.md#ask-for-comment-access). |
| `saved_agent_wake` | A refused wake of a saved agent whose Tell list you are on and whose observation's folder you can view, with the reason. |
| `saved_agent_finding` | A finding of a run that a trigger of a saved agent started, when you are on its Tell list, you can view its observation's folder and the finding reports something. |
| `datasource_access` | An open request for [read access to a datasource](../teams/roles.md#ask-for-read-access-to-a-datasource) only Admins can read, with **Grant** and **Decline**. |

The reasons follow these rules:

- A `proposal` item is one whose proposal is still open: a proposal whose `awaits` is `requester` is its author's item alone, and one whose `awaits` is `editors` is the item of everyone else who can edit the dashboard.
- A `requested_block` item is one whose block is waiting to be kept or discarded.
- A `reply` by someone else counts when you wrote earlier in the thread, or when an agent run wrote it for a run you requested; the failure reply of a run you requested that failed is left out while the `run_failed` item stands for it, but an answer the run posted before it failed stays.
- A `repaired` item comes from a health repair you started from a dashboard or the dashboards list.
- An `access_request` item is for a dashboard or observation in a folder you manage, or as an instance Admin when nobody manages it.
- A `datasource_access` item is every Admin's, until an Admin grants or declines it or 30 days pass; **Grant** makes the datasource readable by everyone.
- A `saved_agent_wake` item is for each person the agent tells, whether or not they can read the agent's observation: it holds only the agent's name, what woke it and why the wake was refused.
  A wake that woke the agent tells nobody, though wakes from before v0.1.8 keep their items.
- A `saved_agent_finding` item holds the agent's name and the finding's title; a run that ends with no finding, or with one that says nothing was wrong (`no_incident`), tells nobody, and so do Run now and a person's Continue of a woken run.
- An item leaves the inbox when its reason stops being true, for example when the proposal is merged or the failed run is continued.
- A comment that mentions you and also replies in a thread you wrote in is one `mention` item, not two.

### Views

`view` chooses what the list holds, and `for_you` is the default.
The following table lists the views.

| View | Holds |
| --- | --- |
| `for_you` | Every item with a reason. |
| `proposals` | The `proposal` and `proposal_closed` items. |
| `mentions` | The `mention` and `reply` items. |
| `everything` | Every visible event from others, and every item with a reason. |

In `everything`, `reason` is null on the events that have none.
An invalid `view` returns 400 `invalid_view`.

### Paging and the item shape

`limit` is 1 to 100 and defaults to 50, and an invalid one returns 400 `invalid_limit`.
`cursor` takes the `next_cursor` of the previous page, and an invalid one returns 400 `invalid_cursor`.

An item is the event as `GET /api/v1/activity` returns it, plus the fields in the following table.

| Field | Holds |
| --- | --- |
| `reason` | The reason, or null in the `everything` view for an event without one. |
| `unread` | Whether the item is unread. |
| `state` | `done` when you marked it done, else `unread` or `read`; see [States](../reference/states.md). |
| `target_title` | The title of the dashboard, observation, or proposal that the item is about. |
| `excerpt` | A short plain-text extract, as the following list describes. |
| `question` | The question that an agent reply answered, or the prompt of a failed run, as the following list describes. |
| `chat_id` | The chat that a `mention`, `reply`, `run_failed` or `repaired` item happened in, or null. |
| `thread_id` | The thread inside that chat, the id that `GET /api/v1/threads/{thread_id}/messages` reads, or null. |

On a `run_failed` item, `target_title` is the dashboard or observation that the run was about.
`target_title` is null when the item has no target, the target was deleted, or the target is in a place that you can no longer read.

`excerpt` follows these rules:

- It is the start of the comment for a `mention` or `reply`, with each mention shown as `@Name`.
- It is the error of a failed run (null when the run stored none), the reason a proposal was discarded, or the note of an access request.
- It is plain text of at most 200 characters.
- It is null for other items, and for a comment in a thread you can no longer read.

`question` follows these rules:

- It is the first line of the thread message that an agent run answered, cut to a title of at most 60 characters, on the `thread.replied` item that run wrote.
- On a `run_failed` item, it is the first line of the question that the run was asked, cut the same way: the thread message for a run asked in a thread, null once that message is deleted or you can no longer read the thread, and the prompt for any other run.
- On a `run_failed` item for a health repair, it is "a panel repair", not the generated prompt.
- It is null on every other item, once that message is deleted or withdrawn, and when you can no longer read the thread.

`chat_id` and `thread_id` are null on an item that did not happen in a chat, and `thread_id` is also null for a run in a chat's main line.
Both are null when the chat is private to someone else.

The rest of an item carries no comment, message, or finding text, as in the log.

### Done and the unread filter

`filter` chooses which of the items of the view the list holds, and `open` is the default.
An invalid filter returns 400 `invalid_filter`.
The following table lists the filters.

| Filter | Holds |
| --- | --- |
| `open` | Every item you haven't marked done. |
| `unread` | The open items that are unread. |
| `done` | The items you marked done. |

`PUT /api/v1/inbox/items/{seq}` takes one of `{"done": true}`, `{"done": false}`, `{"unread": true}`, and `{"unread": false}`, and returns 204.
Send exactly one of `unread` and `done` in a body.
The bodies do the following:

- `{"done": true}` marks an item done.
  The item leaves the `open` and `unread` lists, counts as read, never counts in `unread_count`, and stays done when you read the inbox.
- `{"done": false}` brings the item back to the open list as read.
- Marking a done item unread brings it back as unread.

The MCP tool `list_inbox` takes the same `filter`.
An item that is done stays done until it leaves the 30 days of the inbox.

### What you have read

The server keeps one read position per person, so it follows you from one browser to the next.

- `POST /api/v1/inbox/read` takes `{"seq": N}`, the `seq` of the newest item that you saw.
  That event and everything older is read, and the response is 204.
- The position only moves forward, so marking an older `seq` changes nothing.
  An unknown `seq` returns 422 `unknown_seq`.
- `PUT /api/v1/inbox/items/{seq}` with `{"unread": true}` or `{"unread": false}` marks that one item, whatever its place relative to the position.
- Marking a later `seq` read with `POST /api/v1/inbox/read` sets every item up to it to read again, including those you marked unread.
- Until you read once, every item in the last 30 days is unread.

Every list returns `unread_count`, the number of unread `for_you` items whatever the view is.
The count stops at 100, so 100 means 100 or more.

## See also

- [Activity](activity.md) is the log the inbox reads.
- [Observations](observations.md) holds the blocks you keep or discard.
- [Proposals](../concepts/proposals.md) explains the proposals you merge.
- [Comments, agent requests and versions](review.md) covers mentions and replies.
