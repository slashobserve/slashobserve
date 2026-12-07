---
title: Proposals
description: How every change the agent makes to a dashboard, and a change from someone who cannot edit or from a connection in propose mode, waits as a proposal until it is merged as the next version or discarded.
---

A proposal is a change to a dashboard that the server saves for review instead of into the dashboard.
A proposal holds a whole [ObserveSpec](observespec.md) document and the version it builds on, and it changes nothing until a person who can edit merges it.
Merging saves the proposal as the next [version](versions.md) of the dashboard.
This page explains who gets a proposal and who it waits for, and how to review, resolve, make, change, merge, and discard one.

Every revise run ends in a proposal, whoever asked for it, so the agent never changes a dashboard by itself.
For example, Ana can edit the Checkout dashboard and asks the agent to add a p95 latency row.
The run ends with "Proposal ready", and the dashboard stays at version 7 until Ana selects **Apply as version 8** or discards the proposal.

Sam has Comment access to the Checkout dashboard but can't edit it, and asks the agent to add a latency panel.
The dashboard stays as it is, and a proposal titled "Add p95 latency panel" waits for the dashboard's editors and appears in the dashboard's top row as "1 proposal".
An Editor opens the proposal, reads the changes, and selects **Merge**, which saves the next version of the dashboard.

## Review a proposal

To review a proposal:

1. Open the dashboard.
   When the dashboard has open proposals, the top row shows "1 proposal" or "N proposals", with "N+" when more than one page of them is open.
2. Select that button, then select a proposal.
   The list shows each title, its author, when the author opened it, and "Behind" when the dashboard has moved on.
   You can also open a proposal from the [inbox](../use/inbox.md) and from `/proposals/PROPOSAL_ID`.
3. Read the page.
   The page shows the title, who proposed it and when, a line such as "Open, based on version 3. The dashboard is now at version 5.", the summary, and the list of changes by panel, "Variable NAME", and "Dashboard settings".
   Below that, a field-by-field difference from the version the proposal builds on shows each query or option before and after, as the [version history](versions.md) shows two versions.
4. Select **Merge**, or select **Discard** and optionally enter a **Reason (optional)**.
   A toast reads "Merged as version N" with **Open dashboard**.

In these steps, `PROPOSAL_ID` is the ID of the proposal, and `NAME` is the name of the variable.

A link on the page opens the dashboard at the version the proposal builds on, or at the merged version once the proposal is merged.
Before the merge, **Preview version N** opens `/proposals/PROPOSAL_ID/preview`, which shows the dashboard as the proposal would make it, with live data.
The preview draws the proposal's latest revision read only, outlines the panels the proposal adds or changes, and says how many panels it removes.
Anyone who can view the dashboard can open the preview, and nothing is saved until someone merges the proposal.
A discarded proposal keeps the link as **Preview the proposed dashboard**, and a merged proposal has none, because its version is on the dashboard.
The chat's proposal card has the same link next to the dashboard's name.

The proposal's discussion, a comment thread on the proposal, sits beside the page on a wide window and below the page on a narrow one.
The count in the top row follows the `proposal.updated` event of the dashboard's event stream.
The server sends the event when someone opens a proposal, adds a revision, merges the proposal, or discards it, so every open copy of the dashboard updates the count without a reload.
A discarded proposal's page shows its reason under the state line.

You can't merge when you lack Edit on the dashboard.
In that case, the page says "Only someone who can edit this dashboard can merge a proposal." in place of **Merge**.
The author still sees **Discard**, with the note "You can discard this one because you opened it."

## Resolve a conflict

A proposal can be behind: the dashboard has a newer version than the version the proposal builds on, the `behind` field is true, and `latest_version` names that newer version.
Behind isn't a problem by itself, because a merge puts the proposal's changes on top of the latest version.

A conflict exists when the proposal and a newer version changed the same panel, variable, or setting.
The server refuses the merge until you choose a side for each conflict.
To resolve the conflicts:

1. Open the proposal.
   Each conflicting row says in words which panel, variable, or setting changed on both sides, and shows the panel's title on the dashboard and in the proposal.
2. Select "Keep the dashboard's" or "Take this proposal's" for every row.
   **Merge** stays disabled with "Choose a side for each conflict first" until you choose a side for every row.
3. Select **Merge**.
   When you kept the dashboard's side of a conflict, the toast adds which panels, variables, or settings the proposed change was dropped for.

A change that fails the checks once merged onto the latest version says "This change cannot be merged as it is" and has no choice.
Discard the proposal or ask its author to fix it.

If the author added a revision while you were reading, the merge says "This proposal has a newer revision. Review it and merge again." and the page reloads the proposal.
A merge that saved nothing reads "Merged without a new version".
That happens when the result equals the latest version, for example when the proposal changed only units the dashboard already changed and you keep the dashboard's side of each.

## Make a proposal

You don't create a proposal with its own route.
You save, and the save becomes a proposal when you can't save directly.
To make a proposal:

1. Send the save with `propose_if_needed: true`.
   The following example sends a save and asks for a proposal if the save can't be direct:

   ```sh
   curl -fsS -X POST -H "Authorization: Bearer $OBSERVE_TOKEN" \
     -H "Content-Type: application/json" \
     "$OBSERVE_SERVER/api/v1/dashboards/$DASHBOARD_ID/versions" \
     -d '{"parent_version": 5, "summary": "Add p95 latency panel", "propose_if_needed": true, "spec": {...}}'
   ```

   In the example, `OBSERVE_TOKEN` is your API token, `OBSERVE_SERVER` is the address of the server, and `DASHBOARD_ID` is the ID of the dashboard.
2. When you have Comment but not Edit, or your connection is in propose mode, the answer is `202`.
   The body has `proposal_id`, `revision`, and `opened`, and the `Location` header names the proposal.
3. Read the proposal with `GET /api/v1/proposals/{id}`.

The server checks the save as it checks any other save.
It refuses a document that doesn't parse, or whose queries fail, with `422` and opens no proposal.

`POST /api/v1/dashboards/{id}/panels` takes `propose_if_needed` too.
The MCP tools `update_dashboard` and `update_panels` always propose when they must, and answer `proposed` with the `proposal_id`.

A revise run proposes on its own.
When the agent finishes, the run's build becomes a proposal on the version the run started from, the run succeeds with `result_kind` `proposal`, and its `proposal_id` names the proposal.
No query runs then, because the server checked the agent's saves into the build one by one, and a merge checks the change again on top of the latest version.
A revise run that the server retries adds a revision to the same proposal instead of opening another.

## Change a proposal you opened

Save again.
A person or key has at most one open proposal on a dashboard, and a run of the built-in agent has at most one as well.
A later save by the same author adds a revision to the open proposal and doesn't open another.

The new revision keeps what the earlier revisions changed when the server can combine them with the new save.
Where both changed the same panel, variable, or setting, the new revision takes the new save.
When the server can't combine them, the new revision holds the new save alone.

The server keeps each revision with the version it builds on.
`revision` on a proposal is the newest one, and a merge names the revision the caller read.
The proposal's `title` is the newest revision's summary, so the title and the summary under it agree.

## Merge or discard from the API, MCP, and the CLI

`POST /api/v1/proposals/{id}/merge` needs Edit on the dashboard and a connection that isn't in propose mode.
To merge a proposal:

1. Read the proposal and note its `revision` and its `conflicts`.
2. Merge, with one choice per conflict.
   The following example merges revision 2 and takes the proposal's side of one panel conflict:

   ```sh
   curl -fsS -X POST -H "Authorization: Bearer $OBSERVE_TOKEN" \
     -H "Content-Type: application/json" \
     "$OBSERVE_SERVER/api/v1/proposals/$PROPOSAL_ID/merge" \
     -d '{"revision": 2, "choices": [{"kind": "panel", "id": "p1", "take": "theirs"}]}'
   ```

   In the example, `PROPOSAL_ID` is the ID of the proposal.
3. The answer is `200` with the proposal's summary fields, without `spec`, `changes`, `diff`, or `conflicts`.
   `merged_version` holds the new version, and the `Location` header points at it.

The `take` of a choice is `ours` to keep the dashboard's newer version of the unit, or `theirs` to take the proposal's.
`POST /api/v1/proposals/{id}/discard` closes a proposal without saving it, with an optional body `{"reason": "..."}`.

From the command line, `observe proposals list`, `show`, `merge`, and `discard` do the same; see [the CLI](../use/cli.md#proposals).
The MCP tools `list_proposals`, `get_proposal`, `merge_proposal`, and `discard_proposal` are the routes above as tools; see [MCP](../use/mcp.md).

## Reference

### Who gets a proposal

The result depends on the caller's access and connection mode:

| Caller | Save with `propose_if_needed: true` | Save without it | Revise run |
| --- | --- | --- | --- |
| Editor, connection not in propose mode | A new version. | A new version. | A proposal that waits for the requester. |
| Commenter | A proposal, `202`. | `403`. | A proposal that waits for the editors. |
| Connection in propose mode | A proposal, `202`, even for an Editor. | `403`. | A proposal that waits for the editors. |
| Viewer | `403`. | `403`. | No run starts. |

### Who a proposal waits for

`awaits` on a proposal says who is expected to act on it, and the server decides it each time someone saves a revision.

| `awaits` | When | Whose inbox lists it |
| --- | --- | --- |
| `requester` | The author could have saved the change: a revise run of someone who can edit the dashboard, through a connection that is not in propose mode. | The author's alone, as a `proposal` item, until it is merged or discarded. |
| `editors` | The author can only comment, or saved through a connection in propose mode. | Everyone else who can edit the dashboard, as before. |

Anyone who can edit can merge either kind, and the author can discard either kind; `allowed_actions` says which actions the caller can take.
Discarding is how the requester of a revise run withdraws the proposal the run ended in.

`GET /api/v1/proposals/{id}` also names who that is in `waiting_for`, which is null once the proposal is merged or discarded.
The field takes one of three shapes:

- `{"kind": "requester", "person": AUTHOR}` for a proposal that awaits its requester, where `AUTHOR` is the person who opened it, which reads "Waiting for Ana".
- `{"kind": "editors", "person": PERSON}` for a proposal that awaits the editors, where `PERSON` is whoever saved the dashboard's most recent version and can still edit it, other than the author, such as "Waiting for Priya".
- `{"kind": "editors", "person": null}` when the server finds no such person, which reads "Waiting for an editor".

The server checks the person against current access on every read, and the field only says who is expected to act: everyone who can edit the dashboard still gets the proposal in their inbox.

A connection in propose mode has these limits:

- It can never write a version directly, even when its person is an Editor.
- It can't merge a proposal, and answers `403` with the code `propose_mode`.
- It can't remove panels or variables.
  Such a save answers `409` with the code `proposal_required` and a `removed` list that names them, and nothing is proposed.
  The agent asks its person to remove them.

### Merge and conflicts

`GET /api/v1/proposals/{id}` returns the proposal with these extra fields:

| Field | Holds |
| --- | --- |
| `spec` | The proposal's whole document. |
| `changes` | What the proposal adds, changes, removes or moves compared with the version it builds on. |
| `diff` | The same comparison field by field, in the shape of `GET /api/v1/dashboards/{id}/diff`, with the old and new value of each field. |
| `conflicts` | The units that a merge cannot combine, listed while the proposal is open and behind. |
| `mergeability` | What a merge would meet now: `current`, `behind_clean`, `behind_conflicting` or `blocked`; null once the proposal is merged or discarded. |
| `target_version` | The version a merge makes: `latest_version` plus one while the proposal is open, `merged_version` once merged, null once discarded; with `latest_version` it reads "version 7 → 8". |
| `panel_counts` | How many panels the proposal adds, changes, removes and only moves: `added`, `changed`, `removed` and `moved`. |
| `panel_changes` | One entry per changed panel with its `id`, `title`, `type`, `change` and `fields`, the panel's top-level fields the `diff` touches, such as `queries` or `title`. |

For a removed panel, `panel_changes` also counts in `comments` the comments on that panel.
They are not lost: they stay on the versions they were made on, where the [version history](versions.md) still shows the panel.

`mergeability` answers whether a merge can go through before you try it.
The field has four values:

| Value | Meaning |
| --- | --- |
| `current` | The proposal builds on the latest version. |
| `behind_clean` | The dashboard has newer versions, and a merge combines them without a choice. |
| `behind_conflicting` | A merge needs a choice for each entry in `conflicts`. |
| `blocked` | A conflict has the reason `invalid`: merged onto the latest version the change fails the checks, and no choice fixes that. |

`allowed_actions` lists `merge` in all four cases, because it says who can merge, not whether the merge would succeed.
A merge of a `blocked` proposal answers `409` with the code `version_conflict`, and the conflict in its `conflicts` list has the reason `invalid`.
The author saves a new revision, or someone discards the proposal.

A merge follows these rules:

- The body must name the `revision` the caller read, a positive 32-bit integer.
  `409` with the code `proposal_changed` and the newest `revision` says the author added a newer revision.
- `choices` takes at most 400 items, each with a `kind` of `panel`, `variable`, or `setting`, the unit's `id`, and a `take` of `ours` or `theirs`.
- A merge that leaves a conflict without a choice answers `409` with the code `version_conflict` and the `conflicts` list, and sending a choice for each conflict succeeds.
- The merge runs the same checks as any save, and the new version records the proposal it came from as `merged_proposal_id`.
- When the result equals the latest version, the server saves nothing, and the proposal closes as merged with no `merged_version`.
- The agent's `merge_proposal` step reads "Merged proposal as version N", or "Merged proposal; it saved no new version because the dashboard already had everything kept", and adds which proposed changes the server dropped because the dashboard's own was kept.

### Discard

Discarding follows these rules:

- The author and anyone who can merge can discard, so the requester of a revise run can withdraw the proposal even when they can't edit the dashboard.
- The `reason` is trimmed and at most 500 characters, and it must not contain the NUL character.
  A longer reason answers `400` with the code `invalid_request`.
- The proposal then shows the reason as `close_reason`.
- The server doesn't copy the reason into the activity log, which never carries free text.
  Read the reason from the proposal.
- A proposal that is already merged or discarded answers `409` with the code `invalid_transition` and the actions that are allowed.

### What a close tells people

When someone merges or discards a proposal, SlashObserve tells people in these ways:

- When someone other than the author merges or discards a proposal, an author who is a person gets a `proposal_closed` item in the [Inbox](../use/inbox.md), with the reason as its excerpt for a discard.
  A proposal opened with a service-account key notifies nobody.
- Merging or discarding posts a comment in the proposal's discussion, written as the person or key that closed the proposal.
  A merge posts "Merged as version N." or "Merged." when the server saved no version.
  A discard posts "Discarded." and adds "Reason: ..." when there is one.
- A failed post never undoes the close.

### States

A proposal is `open`, `merged`, or `discarded`.
Its `allowed_actions` list what the caller can do now.
`update` is a new save by the author, which has no route of its own.
[States](../reference/states.md) lists the moves and who can make them.

Each step is an entry in [Activity](../use/activity.md): `proposal.opened`, `proposal.updated`, `proposal.merged`, and `proposal.discarded`.
Deleting the dashboard deletes its proposals.

### Routes

The proposal API has four routes:

| Route | Does |
| --- | --- |
| `GET /api/v1/dashboards/{id}/proposals` | Lists the proposals of a dashboard. |
| `GET /api/v1/proposals/{id}` | Returns one proposal with its document, changes and conflicts. |
| `POST /api/v1/proposals/{id}/merge` | Merges it. |
| `POST /api/v1/proposals/{id}/discard` | Discards it. |

The list route follows these rules:

- It shows the open proposals unless `state` is `merged`, `discarded`, or `all`.
  Any other `state` answers `400`.
- `run_id` narrows the list to the proposal that one agent request opened, however many proposals the dashboard has.
  A run's status on the dashboard uses `run_id`, and shows plain "Proposal" until it knows the state.
- `limit` is 1 to 100 and defaults to 50, and `cursor` continues from `next_cursor`.

### MCP tools

The MCP tools for proposals work as follows:

- `update_dashboard` and `update_panels` save a proposal in the cases above and answer `proposed` with the `proposal_id`.
- A save on an older version merges onto the latest version when the save changed none of the panels, variables, and settings that the newer versions changed.
- `list_proposals`, `get_proposal`, `merge_proposal`, and `discard_proposal` are the routes above as tools.

## Related resources

How-to guides:

- [CLI](../use/cli.md#proposals) to list, show, merge, and discard proposals from a terminal.
- [MCP](../use/mcp.md) for the tools a connected agent uses.
- [Agents](../use/agents.md#direct-and-propose-mode) to choose whether a connected agent saves directly or proposes.
- [Inbox](../use/inbox.md) for where a proposal waiting for you appears.

Concepts:

- [Versions](versions.md), where a merged proposal lands.
- [ObserveSpec](observespec.md), the document a proposal holds.
- [How the agent builds a dashboard](agent.md#a-revision-ends-in-a-proposal) for the revise run that ends in one.
