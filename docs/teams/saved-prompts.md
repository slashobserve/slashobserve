---
title: Saved prompts
description: Save a prompt once, keep it private or share it, and run it again from the chat home, the picker or the CLI.
---

A saved prompt is a name and the text of a request to the agent.
Save the prompts that you send often, such as "build a latency dashboard for checkout", and run them again with one click.
Each prompt belongs to the person who saved it and is either private or shared with everyone on the server.
This page helps Editors and Admins save, share, and run prompts, and helps everyone else run the shared ones.

Running a prompt sends its text to the agent as a new request, exactly as if you had entered it.

## Before you start

Before you save or run a prompt, make sure that you have the following:

- The Editor or Admin role, to save a prompt.
  Any role can run a shared prompt.
- The built-in agent turned on; see [LLM providers](../connect/llm-providers.md).

## Save and run a prompt

1. Open the chat home or any conversation and select **History**.
2. Point at one of your chats and select the bookmark button (**Save prompt**).
   On a device without hover, the button is always visible.
3. Check the name and the text, select **Only me** or **Everyone on this server**, and select **Save prompt**.
   The panel starts with the first three words of the prompt as the name and the whole prompt as the text.
4. Open the chat page: go to `/ask`, or open **Home** and select **Ask Observe Agent**.
   The page lists your prompt under the example prompts.
5. On the prompt's row, select **Run**.
   The app sends the prompt at once and opens the conversation.

The bookmark button appears on a chat whose request came from the chat box and wasn't about an existing dashboard.
A chat that you started by running a saved prompt has the button too.
A comment revision, an investigation, and a follow-up message on an existing dashboard have no button.

## Run a prompt from the keyboard

Enter `/` as the only line in the prompt box of **Home** or of the chat page.
The picker lists the prompts that match what follows the slash.
The picker responds to these keys:

- The arrow keys move through the list.
- **Enter** fills the box with the prompt, and doesn't send it.
  Edit the text if you want, then press **Enter** again to send.
- **Esc** closes the picker.

## Run a prompt from the CLI

`observe run` lists the prompts shared with everyone, and `observe run <name>` runs one.
The name matches regardless of case, and its words can be unquoted.
A key sees only shared prompts, so share a prompt in the web app first.
A key can run a prompt when its service account is an Editor or Admin.
See [CLI](../use/cli.md).

## Change, share, or delete a prompt

A prompt that you can edit has a menu (the three dots) on its row in the chat page list, with **Edit**, **Share with everyone** (or **Make private**), and **Delete**.
Deleting a shared prompt removes it for everyone, and `observe run` stops finding it.

Only the owner can edit a prompt.
An Admin can also edit and delete any shared prompt, but can't see another person's private prompts.

## See who changed a shared prompt

The [audit trail](../reference/audit-queries.md#event-data) records when someone saves, changes, makes private, or deletes a shared prompt, and when someone shares a prompt.
Each event names who did it and which of the name, text, and sharing changed, and never holds the text.
The trail doesn't record a successful change to a prompt that is private before and after.
The trail does record a refused or failed request on a private prompt, with the route and the prompt's id but never its name or text.

## Reference

### Who can use saved prompts

The following table shows what each role can do with saved prompts:

| Role | Saved prompts |
| --- | --- |
| Admin | Create, run, and change their own, and change or delete any shared prompt. |
| Editor | Create, run, and change their own, and run shared prompts. |
| Commenter | See and run shared prompts. The API refuses a change. |
| Viewer | See and run shared prompts. The API refuses a change. |

Running a prompt starts a new dashboard, which needs Edit on some folder, and every person has Edit on their own My Dashboards (see [Roles](roles.md) and [Folders and access](folders.md)).
A Commenter or Viewer therefore sees and runs every shared prompt, which starts a dashboard in their own My Dashboards, and keeps no prompts of their own.
Only Editors and Admins can create and edit prompts.

### Limits

The following limits apply to saved prompts:

| Item | Limit |
| --- | --- |
| Name | 1 to 64 characters. |
| Text | 1 to 4000 characters. |
| Prompts per person | 100. |
| Prompts in a list | 500, your own first. |

A name holds letters, numbers, spaces, `-`, and `_`, and starts and ends with a letter or number.
Runs of spaces collapse to one.
The text needs at least one visible character.
The text can't contain control characters other than newlines and tabs, or the bidirectional override characters; see [Text rules](../reference/text-rules.md).
A name is unique among your own prompts and among shared prompts, regardless of case, so you can't share a prompt whose name another shared prompt already has.

### What the chat page shows

The list sits under the example prompts and the dashboards.
Each row shows the name, a preview of the text, and who can use the prompt:

- **Only me** is your private prompt.
- **Everyone** is your prompt shared with everyone.
- **By** and the owner's name is someone else's shared prompt.

The list shows 5 rows and a **Show all** button, labeled with the total, for the rest.
The page hides the list when there are no prompts to show or the agent is off.
The **Home** page (`/`) has no list, only the picker.

### What the picker shows

The picker orders matches as follows: names that start with the text after the slash, names that contain the text, then prompts whose text contains it.
The picker shows the first 50.

### HTTP API

The prompts API has these routes:

| Route | Role | Use |
| --- | --- | --- |
| `GET /api/v1/prompts` | Viewer | List your prompts and the shared ones. |
| `POST /api/v1/prompts` | Editor, signed in as a person | Create one from `name`, `body`, and `shared`. |
| `PATCH /api/v1/prompts/{id}` | Editor, signed in as a person | Change at least one of `name`, `body`, and `shared`. |
| `DELETE /api/v1/prompts/{id}` | Editor, signed in as a person | Delete one. |

A service-account key can't create, change, or delete a prompt.

## See also

- [Roles](roles.md) for what each role can do.
- [CLI](../use/cli.md) for `observe run`.
- [LLM providers](../connect/llm-providers.md) to turn the agent on.
- [Audit queries](../reference/audit-queries.md#event-data) for the events a shared prompt records.
