---
title: Roles
description: The four instance roles and how a person's role is decided.
---

Every person and every service account has one of four instance roles, from the most to the least permitted: Admin, Editor, Commenter, and Viewer.
The role says what someone can do across the whole server.
A folder can give a person more on that folder; see [Folders and access](folders.md).
This page helps you find out what a role can do, and helps an Admin decide, map, and change roles.

## Before you start

Before you decide or change roles, make sure that you have the following:

- The Admin role, to change someone's role on the **People** page.
- Sign-in through an identity provider, and for a group mapping an identity provider that reports groups; see [Sign-in with OIDC](../connect/oidc.md).
- Access to the server's environment and the right to restart the server, to set `SLASHOBSERVE_ADMIN_EMAILS` or `SLASHOBSERVE_OIDC_GROUP_ROLES`.

## Find out what a role can do

The following table summarizes each role:

| Role | Can |
| --- | --- |
| Admin | Do everything an Editor can, plus use the Admin pages and settings. |
| Editor | Build and change dashboards, create folders, comment, and ask the agent. |
| Commenter | View dashboards, comment, and send requests to the agent. |
| Viewer | View dashboards and versions, and ask for comment access. |

Details of each role follow.
A Commenter or Viewer also has a private My Dashboards folder, where the person can build; see [Folders, keys and actions](#folders-keys-and-actions).

### Admin

An Admin can do everything an Editor can, in every folder except other people's My Dashboards.
An Admin also has these capabilities:

- The **People** and **Datasources** pages: change roles, sign people out, disconnect their agents, invite, deactivate, reactivate, and remove people, and manage teams (see [People](people.md)).
- Service accounts and keys, the outbound allowlist, Grafana connections, and webhooks.
- The Audit pages, which hold the audit log and the Audit folder (see [Activity](../use/activity.md#audit-log)).
- Read-only access to every chat with Observe Agent.

### Editor

An Editor can do the following:

- Create, edit, import, duplicate, restore, and delete dashboards.
- Run canvas actions.
- Create folders.
- Chat with the agent and send it requests.
- Comment.
- Keep their own saved prompts.
- Read the outbound allowlist.

### Commenter

A Commenter views dashboards and versions, adds comments, and sends requests to the agent.
The agent's changes arrive as proposals.
In their own My Dashboards only, a Commenter also creates, imports, and edits dashboards and chats with the agent to build them.

### Viewer

A Viewer views dashboards and versions only, and can ask for comment access (see [Ask for comment access](folders.md#ask-for-comment-access)).
In their own My Dashboards only, a Viewer also creates, imports, and edits dashboards and chats with the agent to build them.

## Folders, keys and actions

A restricted folder's list can give a person more than their role on that folder, and never less.
Edit lets them change, create, and start dashboards there, and Admin lets them manage the folder.
Every person also has a private My Dashboards folder where they always have Edit, so a Viewer or Commenter can ask the agent for dashboards there.
Those runs spend model tokens and let the agent query every configured datasource for them.

The exception is a datasource that only Admins can read.
The datasource is built into SlashObserve, or its audience is set to `admins` in the [datasources file](../reference/datasources-file.md) or the app.
Every other role, key, and public link gets the same answer for the datasource as for a datasource that doesn't exist, and the server never lists, queries, or health-checks it for them.
An MCP client that a person connects has the same reach: the client can do over MCP what the person can do in the web app.

A key is never on a folder list, so a key has what its role gives.
Creating folders, managing saved prompts, and the Admin pages follow the role only.
A service-account key can never create or revoke keys, whatever its role.
A canvas action sends a request to another site on a person's behalf (see [Actions](../operate/outbound-access.md#actions)).
The action needs Edit on the dashboard and a person, so a service-account key can't run one, whatever its role.
Starting an investigation needs the Editor role, so `/investigate` is offered only to Editors and Admins.

## Ask for read access to a datasource

When an answer couldn't read a datasource that only Admins can read, **Ask an admin** on that step asks the Admins for read access, with an optional one-line reason.
The step then reads "Request sent to Admins", and every Admin gets the request in their [inbox](../use/inbox.md).
You can hold at most one open request per datasource, and the request stays open until an Admin decides it, or for 30 days.

An Admin grants the request with **Grant** and then **Open to everyone**, or declines it with **Decline**, in the inbox, in the list on **Home** of what needs them, or under **Access requests** on the **Datasources** page.
A datasource has no per-person access, so granting makes the datasource readable by everyone and grants every other open request on it; selecting **Everyone** in the datasource's settings does the same.
A declined request leaves the datasource for Admins only, and you can ask again.
You can't open a datasource that is defined in the datasources file or built into SlashObserve from the app, so the server refuses a request for one with `409 datasource_read_only`.

Only a signed-in person can ask, grant, or decline: a key gets 403, and no agent or MCP tool does any of it.
The [activity log](../use/activity.md) and the audit trail record each step.
The API is `POST /api/v1/datasources/{uid}/access-requests` to ask, `GET` on the same path for an Admin's list of open requests, and `POST /api/v1/datasource-access-requests/{id}/grant` or `/decline` to decide.

## How a role is decided

SlashObserve decides a person's role in this order, and the first rule that applies wins:

1. **`SLASHOBSERVE_ADMIN_EMAILS`.**
   An email address in this list (compared regardless of case) is an Admin, when the person signed in with an address that the provider reports as verified.
2. **The first user.**
   When `SLASHOBSERVE_ADMIN_EMAILS` isn't set, the earliest person to have signed in is an Admin.
   This stays with that person: if the server removes them, nobody else becomes the first user.
3. **`SLASHOBSERVE_OIDC_GROUP_ROLES`.**
   The highest role mapped to a group that the person belongs to.
   When two mapped groups give the same role, the one listed first wins.
4. **A role an Admin chose** on the **People** page.
5. **Editor**, the default for everyone else.

The server fixes the first three, so the **People** page can't change them.

### Admin emails and verification

An entry that you add to `SLASHOBSERVE_ADMIN_EMAILS` takes effect at that person's next verified sign-in, not at the next restart.
The restart only keeps Admin for people who already got the role from this list.

A provider that never sends `email_verified`, such as Microsoft Entra ID, makes no one an Admin through this list.
The server logs `admin email signed in unverified` with the person's id at each such sign-in.
Map an admin group with `SLASHOBSERVE_OIDC_GROUP_ROLES` instead.

Releases before the verified check granted Admin from this list to an unverified address too, and the restart keeps that Admin.
After you upgrade, check the **People** page for Admins whose role comes from the list, and remove any address that you don't trust from the list.

## Map OIDC groups to roles

1. Choose a group for each role that you want to set, as your identity provider names the group.
2. Set `SLASHOBSERVE_OIDC_GROUP_ROLES` to a comma-separated list of `group=role` entries:

   ```text
   SLASHOBSERVE_OIDC_GROUP_ROLES=platform-admins=admin,engineering=editor,support=commenter,contractors=viewer
   ```

3. Restart the server.
   A person gets the mapped role at their next sign-in.

The list holds up to 100 entries, and each entry splits on its last `=`.
The role is `admin`, `editor`, `commenter`, or `viewer`.

With `SLASHOBSERVE_WORKSPACES=multi`, an entry can name a workspace by its slug, as `group=slug:role`.
For example:

```text
SLASHOBSERVE_OIDC_GROUP_ROLES=platform-admins=admin,payments-oncall=payments:editor,payments-leads=payments:admin
```

- `group=slug:role` gives the group's members that role in the workspace with that slug, and makes them members of it.
- `group=role` applies to the first workspace only.
- In each workspace, the highest role mapped wins.
- A slug that no workspace has maps nobody.
- When a person leaves a group, the membership that the group gave falls back to the role that an install Admin chose, or ends; in the first workspace, the membership falls back to Editor.

See [Details of `SLASHOBSERVE_OIDC_GROUP_ROLES`](../reference/configuration.md#details-of-slashobserve_oidc_group_roles) and [Run several workspaces](../operate/workspaces.md#give-people-a-membership).
A group name is 1 to 256 bytes without control characters, and can't contain a comma.

Groups come from the `groups` claim of the ID token, a JSON array of strings.
The server asks for the `groups` scope only when the provider lists it in `scopes_supported` in its discovery document (Dex does; Google rejects unknown scopes), and the server reads the claim whenever the token has one.
The server keeps at most 200 groups, each 1 to 256 bytes without control characters, and drops the others.
Without a `groups` claim, a person has no groups.

## Roles in several workspaces

With `SLASHOBSERVE_WORKSPACES=multi`, a role belongs to one membership in one workspace, so a person can be an Admin in one workspace and a Viewer in another; see [Workspaces](../concepts/workspaces.md).
The order in [How a role is decided](#how-a-role-is-decided) runs for each workspace, with these differences:

- `SLASHOBSERVE_ADMIN_EMAILS` and the first user make a person Admin of the first workspace only, and an install Admin.
- A `group=role` entry applies to the first workspace, and a `group=slug:role` entry to the workspace with that slug.
- Nobody gets Editor by default: a new person has no membership until one of the rules, an invite, or an install Admin gives one.
  When no rule applies any more, a membership falls back to the role that an Admin chose, or else to Editor in the first workspace and to no membership in any other.

Being an install Admin gives no role in any workspace; an install Admin who wants to open a workspace adds themselves as a member.
See [Choose install Admins](../operate/workspaces.md#choose-install-admins).

## Change someone's role

An Admin chooses a role for the person on the **People** page; see [People](people.md).
The choice applies only to someone whose role isn't set by `SLASHOBSERVE_ADMIN_EMAILS`, the first-user rule, or a group.

A change applies to the person's next request, not at their next sign-in.
An open web app learns of the change when its tab becomes visible again, or when the server refuses an action with `forbidden_role`, and then the app reloads what the person can see and do.
A client that uses a key sees the change on the next call, and `GET /api/v1/auth/session` returns the current role.

## Know when a role changes

SlashObserve recomputes a role every time the person signs in, and for everyone when the server starts.
These rules apply:

- Changing `SLASHOBSERVE_OIDC_GROUP_ROLES` applies at the next restart.
  A group change reaches a person at their next sign-in.
- Removing an entry from `SLASHOBSERVE_ADMIN_EMAILS` applies at the next restart.
  Adding an entry applies at that person's next verified sign-in.
- Existing people become Editors when you upgrade, and the server applies the rules above at the first start.

## Reference

### Refusals

The server refuses a request that the role doesn't allow with `403` and the code `forbidden_role`.
On dashboards, folders, runs, pins, annotations, and the public links of a dashboard or of an observation's RCA, the body says what would let the request through:

- `needed_access` is `view`, `comment`, `edit`, or `manage`, with the `folder_title` it applies to.
- `needed_role` names the role, for a route that needs a role.

The web app shows the refusal as "it needs Edit on Payments".
A refusal anywhere else carries only the code and the message.

### Role order

The roles rank Viewer, Commenter, Editor, and Admin, from lowest to highest.
A route that needs a role accepts that role and every higher one.

## See also

- [People](people.md) to change a person's role and invite people.
- [Folders and access](folders.md) for what a folder can give beyond a role.
- [Sign-in with OIDC](../connect/oidc.md) for the settings that decide who can sign in.
- [Configuration](../reference/configuration.md#details-of-slashobserve_oidc_group_roles) for the group mapping rules.
