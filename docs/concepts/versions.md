---
title: Versions
description: How every save becomes a version, how to see who made it and what changed, restore an old one, and how comments attach to panels.
---

Every save of a dashboard is a new version, numbered from 1 in a single line.
You use versions to see who changed a dashboard and what changed, and to go back to an earlier state.
A version holds the whole [ObserveSpec](observespec.md) document as you saved it, so no version depends on another, and nothing edits a version after the server writes it.

For example, Sam renames the dashboard and saves, and the dashboard goes from version 4 to version 5 with the summary `Rename to "Checkout latency"`.
Version 4 is still there.
If the rename was a mistake, you restore version 4, and the dashboard becomes version 6 with the contents of version 4.
This page explains what saves a version and what a version records, and how to compare, restore, and duplicate versions and comment on panels.

## Compare versions

To compare versions:

1. Open a dashboard and select **Compare versions** in the version menu.
   The History page lists the versions, newest first, each with **View**, **Compare**, and **Restore**.
2. Select **Compare** on a row to diff it with the version before it.
   To compare any two versions, select them in the **From** and **To** menus.
   You can compare version 1 with an empty dashboard.
3. Read the changes.
   The page groups them under the dashboard, each panel, and each variable, and marks each as Added, Removed, Changed, or Reordered.
4. Optional: Select **View** to open the dashboard at that version.
   The header then reads "v3 of 5" and not "Live".

SlashObserve matches panels by ID across versions.
A panel whose title or position changed shows as a change to that panel, not as a removal and an addition.

In the API, `GET /api/v1/dashboards/{id}/diff?from=3&to=5` returns the same changes as JSON pointers into the document.
The `from` value defaults to the version before `to`, `to` defaults to the latest version, and `from=0` diffs against an empty document.
In the CLI, use `observe dashboards diff DASHBOARD_ID --from 3 --to 5` and `observe dashboards versions DASHBOARD_ID`.
In MCP, use `list_dashboard_versions` and `diff_dashboard_versions`.
In the CLI commands, `DASHBOARD_ID` is the ID of the dashboard.

## Restore a version

To restore a version:

1. Open the History page.
2. Select **Restore** on any version except the latest, and confirm.
   The dashboard gets a new latest version that is a copy of the version you chose, marked "Restored from v3", with the summary "Restore version 3".

Nothing is deleted, so the versions in between stay in the history, and you can restore again to go back.
Deleting the dashboard is the only way to remove versions.
**Delete dashboard** in the **More** menu or a row menu, or `DELETE /api/v1/dashboards/{id}`, deletes every version with the dashboard, and you can't undo it.

A restore checks the document and that its datasources are still configured, but it doesn't run the queries again.
Restoring a known-good version therefore doesn't fail because a datasource is briefly down.
The restored version keeps the list of panels and variables that were unverified when you first saved it.

Restoring needs Edit on the dashboard's folder, so a Commenter or Viewer never sees a **Restore** button.
A provisioned starter dashboard refuses a restore with `409` and the code `provisioned`, and a connection in propose mode gets `proposal_required` from `restore_dashboard_version`.
See [Roles](../teams/roles.md) and [Folders and access](../teams/folders.md).
In the API, you restore with `POST /api/v1/dashboards/{id}/versions/{version}/restore` and the `parent_version` it builds on, and the call can answer `409` like any save.
In MCP, you use `restore_dashboard_version`, and in the CLI, you use `observe dashboards restore DASHBOARD_ID --version 4`.

## Duplicate a dashboard

To duplicate a dashboard:

1. Select **Duplicate...** in a dashboard's **More** menu, or in its row menu on the Dashboards page.
2. Enter a title, which starts as "TITLE copy", and select a folder you can create dashboards in.
   The folder starts as the dashboard's own folder when you can create dashboards there.
3. Confirm.
   The server saves the latest version as version 1 of a new dashboard, and the new dashboard opens.

In the title, `TITLE` is the title of the original dashboard.
Duplicating needs View on the dashboard and Edit in the folder you choose.
The copy starts its own history: earlier versions, comments, agent requests, and the import record stay with the original, and the copy's version 1 reads "Duplicated from "TITLE" version 7".
Like a restore, a duplicate checks that the datasources are still configured but doesn't run the queries again, and it keeps the list of unverified panels and variables.
In the API, you duplicate with `POST /api/v1/dashboards/{id}/duplicate` and a `title` and an optional `folder_id`.
In MCP, you use `duplicate_dashboard`, and in the CLI, you use `observe dashboards duplicate DASHBOARD_ID --title "Checkout copy"`.

## Save over a newer version

A save names the version it builds on.
If someone saved a newer version in the meantime, `POST /api/v1/dashboards/{id}/versions` refuses the save with `409` and the code `version_conflict`, and the response gives `latest_version`.

To merge instead, add `"merge": "auto"` to that request.
`POST /api/v1/dashboards/{id}/panels`, `observe dashboards panels`, `update_dashboard`, and `update_panels` have no such option and always try the merge.

The server merges a stale save when the save changed different panels, variables, or settings than the newer versions did.
The server saves the merged document on top of the latest version after its queries run.
The response carries `merged_from` with the version the save was based on and the version the server merged it onto.

Every answer to a save names what happened in `outcome`, in the API and in the results of `update_dashboard` and `update_panels`.
The `outcome` has four values:

- `created` means your save is the new version.
- `merged` means the new version is your save merged onto the latest version.
- `replayed` means the save repeats a version that already exists, so the server returns that version and makes no version.
- `proposed` means the change became a [proposal](proposals.md), and the server makes no version.

The [states reference](../reference/states.md) lists them.

When the newer versions changed the same panel, variable, or setting, the server refuses the save with `409` and lists them under `conflicts` in the response.
Read the latest version, redo your change on it, and save again.

## Comments

A comment is anchored to a panel ID and to the version it was written on, or to the whole dashboard.
The comment doesn't move when later versions change the panel.
Replies join the thread of the comment they answer and take the same version and panel.

Commenters, Editors, and Admins can comment, and Viewers can't.
A thread is open until someone resolves it.
When someone resolves a thread with a version, the thread shows "Resolved by version N", and a revision that the agent made from the thread records its own version there.

Because the anchor is the panel ID, keep the ID when you change a panel.
A panel with a new ID is a different panel to its comments.
If the latest version no longer has the panel, the comment stays, but its `panel_present` is `false`.
The agent and MCP clients keep IDs when they revise a dashboard.

MCP clients and the CLI can list, reply to, and resolve comments; see [MCP](../use/mcp.md) and [CLI](../use/cli.md).

## Reference

### What saves a version

The following table lists each action that saves a version and the summary the version gets:

| Action | Version summary |
| --- | --- |
| The first save, which is version 1 | The summary given, from the agent, the web app, the API, or a Grafana import. |
| Saving a layout, or a panel from the panel editor | The summary you give. |
| **Duplicate** or **Remove** in a panel's menu | `Duplicate "TITLE"` or `Remove "TITLE"`. |
| **Edit details** in the **More** menu | `Rename to "TITLE"` when only the title changed, otherwise "Edit dashboard details". |
| **Edit Spec JSON** in the **More** menu | The note you give, or "Edit the dashboard JSON". |
| **Add panel** in the **More** menu | `Add "TITLE"` unless you add a note. |
| The agent creating a dashboard | Written by the server from what the build changed. |
| Merging a proposal, which is how the agent's revision of a dashboard reaches it | The proposal's summary, which the server writes from what the build changed for a revision by the agent. |
| `update_dashboard` over MCP | The summary the client sent, or "Update dashboard". |
| `update_panels` over MCP | The summary the client sent, which is required. |
| `observe dashboards apply` | `Applied from PATH`. |
| A file provisioned from disk | `Provisioned from PATH`. |
| `POST /api/v1/dashboards/{id}/versions` | The `summary` in the request. |
| `POST /api/v1/dashboards/{id}/panels` | The `summary` in the request. |
| A restore of an older version | "Restore version N", or the summary given. |

In the table, `TITLE` is the panel or dashboard title, and `PATH` is the file path.
Editing the details asks for no summary.
Saving a layout or a panel asks for a short summary.

The agent's versions follow these rules:

- The agent saves one version per request, when it finishes, so the rows it builds along the way never appear in the history.
- Saving what a stopped run built is one version too.
- A build that comes back to an earlier version is recorded as a restore of that version.
- The server writes the summary from what the whole build changed; see [Chat](../use/chat.md).

MCP and API saves follow these rules:

- A save a connected agent makes this way carries the summary the agent wrote.
  The agent wrote that text, and nothing marks it as checked, so read it as the agent's claim.
- `POST .../panels` takes only the panels to add, replace, remove, or move.
  The call runs only their queries, like `update_panels` and `observe dashboards panels`.

Moving a dashboard to another folder saves no version.
A [proposal](proposals.md) saves none either until a person who can edit merges it.

### What a version records

Each version keeps a summary of 1 to 500 characters, the time, and who or what made it.
A version records these items:

- The author, which is a person or a service account.
  When the agent saves a version, the author is the person or key that asked for it.
- The origin, one of `web`, `cli`, `mcp`, or `api`, and for `mcp` the client's own name, such as `claude-code`.
  The client's name is what the client reports about itself, and the server doesn't verify it.
  The origin is a label and never decides what someone can do.
- The agent request that saved the version, if there was one.
  Together with the author label below, the agent request tells a version saved by an agent from a version a person saved.
- The version it was restored from, if the version is a restore.

### The author label

Every author appears with one label, the same in the web app, the CLI, and MCP.
The label depends on who saved the version:

| Saved by | Label |
| --- | --- |
| A person or a service account | Their name, such as `Ishan`. |
| An MCP client outside a run | The name, such as `Ishan`; the web app's tooltip on the name adds `Via Claude Code`, or `Via MCP` when the client sent no name. |
| An agent run | `Observer`; the web app's tooltip on the name adds whoever asked, such as `Asked by Ishan`. |

The version menu, the History page, and the activity feed show that label.
In the web app a mark sits before it: a person's initials in their colour, and Observer's filled mark.
An MCP client shows its own mark (Claude's burst for a Claude client, else its initials in an outline) with a small dot in the colour of the person it acted for.
Agent Studio gives a saved agent a soft bot mark, a service account a key and an A2A agent a network icon.
Versions and dashboards in the API carry the label as `actor.label`.
The Dashboards page's **Made by** column shows the label of version 1, then the channel (Web, CLI, or API) for a direct save, and its tooltip adds the email or "service account".
The **Made by** filter lists each person with their email, and the dashboard header names the client of a dashboard made through MCP.

### Routes, commands, and tools

The following table lists the HTTP route, CLI command, and MCP tool for each task:

| Task | HTTP | CLI | MCP |
| --- | --- | --- | --- |
| List versions | `GET /api/v1/dashboards/{id}/versions` | `observe dashboards versions` | `list_dashboard_versions` |
| Read one | `GET /api/v1/dashboards/{id}/versions/{version}` | `observe dashboards show` | `get_dashboard` |
| Compare | `GET /api/v1/dashboards/{id}/diff` | `observe dashboards diff` | `diff_dashboard_versions` |
| Save | `POST /api/v1/dashboards/{id}/versions` | | `update_dashboard` |
| Save some panels | `POST /api/v1/dashboards/{id}/panels` | `observe dashboards panels` | `update_panels` |
| Restore | `POST /api/v1/dashboards/{id}/versions/{version}/restore` | `observe dashboards restore` | `restore_dashboard_version` |
| Duplicate | `POST /api/v1/dashboards/{id}/duplicate` | `observe dashboards duplicate` | `duplicate_dashboard` |

The diff follows these rules:

- `to` must be at least 1, and `from` must be at least 0.
- `from` must be lower than `to`, or the answer is `400` `invalid_request`.
- Each change has an `op`, a `path`, and the `from` and `to` values where they apply.

A restore follows these rules:

- The summary is at most 500 characters in the API and at most 200 characters in MCP.
- The restore answers `201` with the new version, and `Location` points at it.

## Related resources

How-to guides:

- [Comments, agent requests and versions](../use/review.md) to review a dashboard in the web app.
- [CLI](../use/cli.md) and [MCP](../use/mcp.md) to read and restore versions from a terminal or an agent.

Concepts:

- [ObserveSpec](observespec.md), the document every version holds.
- [Proposals](proposals.md), where a change waits before it becomes a version.
