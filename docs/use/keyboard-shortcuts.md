---
title: Keyboard shortcuts
description: The keys that view, edit and inspect a panel, move the time range, refresh a dashboard, start TV mode and open the Inbox, where to see them in the app, and the keys of the logs page and the trace search.
---

This page lists the keys of a dashboard, an observation, the logs page, the metrics page, the trace search and the trace view, and explains how focus moves through the app.
The dashboard keys are the same ones that Grafana uses.

## Dashboard keys

The following table lists the keys that work on a dashboard.

| Keys | What they do |
| --- | --- |
| `v` | View the panel at full size, or go back to the dashboard. |
| `e` | Edit the panel, when you can edit the dashboard. |
| `i` | Open Inspect for the panel, or close it. |
| `a` | Ask the agent about the whole panel. |
| `c` | Comment on the whole panel. |
| `Esc` | Close the topmost open item, in the order that [Panel keys](#panel-keys) lists. |
| `t` then `z` | Zoom the time range out to twice its length. |
| `t` then `←` | Move the time range back by half its length. |
| `t` then `→` | Move the time range forward by half its length. |
| `d` then `r` | Refresh every panel. |
| `d` then `k` | Enter TV mode in full screen. |
| `f` | Go full screen in TV mode opened from a link. |
| `g` then `i` | Open or close the Inbox. |
| `?` | Show the keyboard shortcuts. |
| `⌘O` or `Ctrl+O` | Change how chart hover is shared between panels. |
| `⌘K` or `Ctrl+K` | Open the command palette, which searches the workspace as you type. |
| `⌘\` or `Ctrl+\` | Collapse or expand the sidebar. Under 1200 pixels wide, it opens the full sidebar over the page. |

To see the list in the app, open a dashboard and press `?`, which opens a dialog named **Keyboard shortcuts**.
On any other page, press `⌘K` or `Ctrl+K` to open the command palette, and then select **Keyboard shortcuts**.

### Panel keys

`v`, `e`, `i`, `a` and `c` act on the panel under the pointer.
With no panel under the pointer, they act on the panel that holds the keyboard focus.

When you hover over a panel, its header also shows **Ask** and **Comment** buttons, which do what `a` and `c` do.
With a mouse or trackpad, the buttons fade in.
On a touch screen, and while the keyboard focus is in the panel, the header always shows them.
A panel narrower than 240 pixels leaves out the buttons and the datasource name so that the title keeps the room.
The keys and the panel menu still work in a narrow panel.
**Ask** has the same requirements as `a`, and the panel menu applies the same rule to both.

The `a` key behaves as follows:

- It opens a box on the panel when the panel is a data panel, you can comment on the dashboard, and a model is connected.
- In the full-size view, in TV mode and on a copy of a repeated panel, it opens the Chat tab on that panel instead.
- With no panel, it turns Ask mode on, and in Ask mode it turns Ask mode off.

For more information, see [Ask and comment on a dashboard](ask-and-comment.md).

The `c` key behaves as follows:

- It opens a composer on the panel when you can comment on the dashboard.
- With no panel, it turns Comment mode on, and in Comment mode it turns Comment mode off.

Each press of `Esc` does the first of these that applies:

1. Closes an open comment or ask box, and leaves the mode on.
2. Closes Inspect.
3. Closes the full-size view.
4. Leaves TV mode and full screen.
5. Leaves Comment or Ask mode for Select.
6. Clears the selected panel.

### Key pairs

A key pair is `t` followed by a key, `d` followed by a key, or `g` followed by `i`.
Press the first key, and then press the second key within one second.
Any other key in between cancels the pair.

The time range keys turn the time range into fixed times, so the address of the page keeps the range you moved to.
A range that would end in the future ends now instead, and keeps its length.
The time range keys do nothing on a dashboard that hides the time picker.

On every page after sign-in, `g` then `i` opens the [Inbox](inbox.md) panel, and pressing the pair again closes it.
On a dashboard, `i` after `g` opens the Inbox instead of Inspect.

### When keys are ignored

The keys do nothing while you enter text in a field, while a menu or dialog is open, or while you hold `⌘`, `Ctrl` or `Alt`.
While you have unsaved layout changes, `v`, `e`, `i`, `a` and `c` also act on no panel.
In that case, `c` only opens the Discussion tab.

In the full-size view and in TV mode, `c` comments on the panel in the Discussion tab instead, and with no panel it opens the Discussion tab.
On a copy of a repeated panel, `c` also comments in the Discussion tab.

## Observation page keys

An observation page answers `c`, `a` and `Esc` for the canvas, as [Comment and ask on the blocks](observations.md#comment-and-ask-on-the-blocks) describes.
The keys behave as follows:

- `c` and `a` open the composer or the ask box on the whole block under the pointer, or on the one that holds the keyboard focus.
  With no block there, they turn Comment or Ask mode on, and in that mode they turn it off.
- `a` skips a panel block whose panel shows no data.
- `Esc` first hides the **Comment** and **Ask** buttons under selected text.
  It then closes an open composer or ask box, and then leaves Comment or Ask mode for Select.
  When you have entered text, it asks "Discard your draft?" before your text goes.
- The keys do nothing while you move or resize blocks, while you enter text in a field, or when you can't comment.

## Logs page keys

The logs page answers keys of its own, which [Logs and traces](logs-and-traces.md) describes.
The `?` key opens the same list in a dialog named **Keyboard shortcuts**.
The `/` and `?` keys do nothing while you enter text in a field or while a dialog is open.
The following table lists the keys of the logs page.

| Keys | What they do |
| --- | --- |
| `/` | Focus the query. |
| `⌘Enter` or `Ctrl+Enter` | Run the query, from the query editor. |
| `⌘I` or `Ctrl+I` | Switch between Write a query and Query, from anywhere on the page. |
| `Ctrl+Space` | Complete a field, label or keyword, in the query editor. |
| `j` | Move to the first line when nothing has the focus, then to the next line. |
| `k` | Move to the previous line, while a line has the focus. |
| `Enter` | Open the line that has the focus. |
| `Esc` | Close the open line and return to it. |
| `?` | Show this list. |

## Metrics page keys

The metrics page answers three keys, which [Metrics](metrics.md) describes.
The following table lists them.

| Keys | What they do |
| --- | --- |
| `/` | Focus the query. |
| `⌘Enter` or `Ctrl+Enter` | Run the query, from the query editor. |
| `⌘I` or `Ctrl+I` | Switch between Write a query and PromQL, from anywhere on the page. |

## Trace search keys

The trace search also answers keys of its own, which [Logs and traces](logs-and-traces.md) describes.
The following table lists them.

| Keys | What they do |
| --- | --- |
| `⌘I` or `Ctrl+I` | Switch between Write a query and Query, from anywhere on the page. |
| `⌘Enter` or `Ctrl+Enter` | Run the search, from the Service, Span name and duration fields or from the SQL editor. |
| `Enter` | Write the query from the question, or run the search from Service, Span name or a duration field. |
| `Shift+Enter` | Add a line to the question. |

## Trace view keys

The waterfall of a trace answers keys of its own while a span row has the focus, which [Logs and traces](logs-and-traces.md) describes.
The following table lists them.

| Keys | What they do |
| --- | --- |
| `j` or `↓` | Move to the next span. |
| `k` or `↑` | Move to the previous span. |
| `Enter` | Open the span's details, or close them when they are open. |
| `Escape` | Close the open span's details. |
| `←` | Collapse the span's children. |
| `→` | Expand the span's children. |
| `/` | Jump to the **Find in trace** field. |

## Focus and navigation

The first Tab stop on every page after sign-in is **Skip to the page**, which appears at the top left.
Press Enter on it to move the focus to the page's heading and skip the sidebar.

Suppose a page opens because you pressed Enter or followed a link, and the focus was on something that went away with the old page.
Then the focus moves to the new page's heading.
The focus stays where it is when you open a page from the sidebar, and when the new page puts the focus in a field itself.

### Panes of a dashboard

When you open the Share, Activity, Chat or Dashboard JSON pane, the focus moves to the pane's heading, on a phone as well.
A screen reader then reads the heading, and the keys work inside the pane.
A pane that was already open when the page loaded doesn't take the focus.

`Esc` closes the pane when the focus is inside it or on the button that opened it.
The focus returns to the button that opened the pane, which on a phone is the **Controls** button.
The pane's **Close** button also returns the focus there.
A pane that was already open when the page loaded returns the focus to its own button in the header: **Activity** for the Activity and Chat panes, **Share** for Share, and **More** for Dashboard JSON.

## See also

- [Ask and comment on a dashboard](ask-and-comment.md) covers `a` and `c`.
- [Logs and traces](logs-and-traces.md) and [Metrics](metrics.md) describe the pages that those keys belong to.
- [Observations](observations.md#comment-and-ask-on-the-blocks) describes the observation canvas keys.
- [Inbox](inbox.md) is what `g` then `i` opens.
