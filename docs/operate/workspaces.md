---
title: Run several workspaces
description: Serve several workspaces from one server, choose install Admins, give people memberships, see which workspace a request lands in, and suspend, delete and purge a workspace.
---

A workspace holds its own dashboards, folders, datasources, agents, keys, settings and activity.
One server can serve several workspaces, each with its own members and roles.
This page helps an operator serve several workspaces from one server, choose install Admins, give people memberships and suspend, delete and purge a workspace.
[Workspaces](../concepts/workspaces.md) explains what a workspace is.

Install Admins do this on the app's **Manage workspaces** page, from the `observe` CLI or through the API routes listed under [Reference](#reference).

## Before you start

- Access to the server's environment, to set `SLASHOBSERVE_WORKSPACES=multi` on every server and restart.
- An install Admin, who is a person signed in in the browser or with `observe login --browser`, because a service-account key is never an install Admin in `multi` mode.
- For a group mapping, the identity provider's group names.

## Turn on several workspaces

`SLASHOBSERVE_WORKSPACES` chooses the mode, and every server in a deployment needs the same value.

| Value | What the server does |
| --- | --- |
| `single` | The default. It serves the first workspace only and behaves as a server with one workspace always has. It refuses to start while another workspace exists that is not being deleted. |
| `multi` | It serves every active workspace and mounts the install Admin routes. |

1. Set `SLASHOBSERVE_WORKSPACES=multi` on every server.
2. Restart the servers.
3. Check that `GET /api/v1/instance` answers `"workspace_mode": "multi"`.

Switching to `multi` changes nobody's role.
Everyone keeps their membership and role in the first workspace, which is the workspace the server had before.

To go back to `single`, delete every other workspace and wait until the `workspace_purge` job has purged them, since a `single` server does not run that job.
Then set `single` and restart.

## Choose install Admins

An install Admin manages the whole install: its workspaces, their members and the people who have signed in.
Being an install Admin gives no role inside a workspace; an install Admin who wants to open a workspace adds themselves as a member.

A person is an install Admin when one of these holds:

- Their address is in `SLASHOBSERVE_ADMIN_EMAILS` and the identity provider reports it as verified.
  Removing the address from the list ends it at their next sign-in.
- `SLASHOBSERVE_ADMIN_EMAILS` is unset and they were the first person to sign in.
- An install Admin granted it with `PUT /api/v1/install-admins/{user_id}`.
- They were an Admin of the first workspace when the server was upgraded to a version with install Admins.

Only a grant made through the API can be revoked through it, and at least one active install Admin must remain.
Service-account keys are never install Admins in `multi` mode, so the install Admin routes need a person, signed in in the browser or with `observe login --browser`.
In `single` mode every Admin of the first workspace counts as an install Admin, so nothing changes there.

## Manage workspaces in the app

An install Admin opens **Manage workspaces** from the end of the workspace switcher at the top of the sidebar, or goes to `/workspaces` on the server's own address.
The page lists every workspace with its address, members, state and age.
Anyone else who opens it, and every visitor on a `single` server, sees "Only install Admins manage workspaces".

- **Create workspace** asks for a name and suggests the address from it; the address cannot change later.
- A workspace's menu offers what its state allows: **Members**, **Rename**, **Suspend** or **Resume**, and **Delete**.
  The first workspace offers only Members and Rename, and a deleting workspace offers nothing.
- **Delete** asks you to type the workspace's address, because deleting purges its data and cannot be undone.
- **Members** lists the workspace's members with their role and where it comes from.
  **Add people** picks anyone who has signed in to the server and gives them a role; picking someone who is already a member changes their role.
  A locked role shows its lock and offers no controls, and Add people does not offer that person; change the setting or the group instead.
  When a setting or a group sets the role of someone you add, they get that role, and the confirmation names it.
  **Remove** takes the person out of this workspace only.
  While a workspace is being deleted, its members are listed without controls.

The sections below describe what each change does and the API routes behind it.

## Give people a membership

In `multi` mode a new person gets no membership by default.
Someone who signs in with no membership reaches nothing: every workspace route answers 403 until they get one.
A membership comes from one of these:

- **A group mapping.** `SLASHOBSERVE_OIDC_GROUP_ROLES` takes `group=slug:role` entries alongside `group=role`, for example `payments-oncall=payments:editor`.
  An entry without a slug applies to the first workspace only.
  The server works group memberships out again at each sign-in, and the highest role mapped wins in each workspace.
  When a person leaves the group, the membership falls back to the role an install Admin chose, or ends; in the first workspace it falls back to Editor as before.
- **An invite.** An Admin of a workspace invites an email into that workspace with a role.
- **An install Admin.** `PUT /api/v1/workspaces/{id}/members/{user_id}` with `{"role": "editor"}` adds a person who has signed in, or changes their role.
  Use `GET /api/v1/install/users` to find their id.

A role that `SLASHOBSERVE_ADMIN_EMAILS`, being the first person, or a group mapping gives is locked.
Changing or removing it answers 409 `role_locked`, because the next sign-in would set it again; change the setting or the group instead.
Lowering or removing a workspace's last active Admin answers 409 `last_admin`; make someone else an Admin first.

Each change also shows inside the workspace: its activity feed and its own audit log record `user.role_change`, as a change made on the People page does.

### Remove a member

`DELETE /api/v1/workspaces/{id}/members/{user_id}` removes a person from one workspace.
An Admin of the workspace, signed in, can do the same there with `DELETE /w/<slug>/api/v1/users/{id}/membership`, which acts on the workspace in its address and needs no install Admin.
In the app it is **Remove from workspace** in the person's menu on the People page, or **Remove** on the workspace's Members page in Manage workspaces.
In one transaction the server deletes the membership, the person's team memberships and folder grants in that workspace, and disconnects the agents they connected to it.
Their dashboards, observations and the rest of what they made stay in the workspace.
Their access ends at their next request, because the server reads the role from the membership on every request.

Their memberships in other workspaces stay.
To stop someone everywhere, deactivate them; see [People](../teams/people.md#deactivate-a-person).

## How a request picks its workspace

Each request runs in one workspace, picked before the route runs:

- **A browser session** lands in the workspace whose pages the browser last opened, if the person is still an active member of it.
  Otherwise it lands in the first workspace if the person is a member of it, otherwise in their oldest membership of a workspace the server serves.
  The browser remembers the last workspace in the `so_last_workspace` cookie for a year, set when a member opens one of its pages from the server's own pages or the address bar, never from a link on another site.
- **A service-account key** lands in the workspace that holds the key.
  The server looks for the key in the first workspace and then in the served workspaces, at most 64 in all.
- **A person token** from `observe login --browser` lands in the first workspace; it reaches only routes that act on the whole install, so it needs no other.
- **No membership** lands in the first workspace with no role, so every workspace route answers 403.
  The app then names up to three install Admins, oldest first, whom the person can ask for an invite.

In the app, a member switches workspaces from the top of the sidebar, as [Addresses in a workspace](../use/web.md#addresses-in-a-workspace) describes.

## Suspend, delete and purge a workspace

A workspace moves through the states `active`, `suspended`, `deleting` and `purged`; [States](../reference/states.md#workspace) lists the moves.

- **Suspend** with `PATCH /api/v1/workspaces/{id}` and `{"state": "suspended"}`.
  The servers stop serving it within seconds: its members cannot reach it, and its jobs, triggers and webhooks stop.
  A member who opens it in the app sees "<name> is suspended", with links to their other workspaces.
  Its data stays and is still pruned.
  `{"state": "active"}` resumes it.
- **Delete** with `DELETE /api/v1/workspaces/{id}`.
  The workspace moves to `deleting` and stops being served at once.
  Deleting cannot be undone.
- **Purge** happens on its own.
  The `workspace_purge` job runs every minute and takes a workspace that has been `deleting` for at least 30 seconds, so every server has stopped serving it.
  It deletes the workspace's rows in batches, then its secret keys and the workspace itself.
  The workspace's audit events stay until audit retention removes them, and a `workspace.purge` event records the row counts.

After the purge the slug is free again.
Remove `SLASHOBSERVE_PROVISION_DIR/<slug>/` too: once no workspace has the slug, the server reads that folder as an ordinary folder of the first workspace's dashboards; see [Provisioning](provisioning.md#provision-each-workspace-from-its-own-folder).

The first workspace can be renamed but never suspended or deleted, because the server falls back to it when a request has no other workspace.

## Deactivate and reactivate across workspaces

Deactivating, reactivating, removing and signing out a person act on every workspace, so in `multi` mode they need an install Admin.
In `multi` mode they answer only at the server's own address, `/api/v1/users/...`, and answer 404 under a workspace's base.
There the request runs in no workspace, so deactivate and reactivate answer 204 with no body instead of 200 with the person.
They are recorded only in the install's audit trail, as the [audit events](#audit-events) below list, and in no workspace's activity log.

## Manage workspaces from the CLI

An install Admin signs the `observe` CLI in as themselves with `observe login --browser`, then uses these commands; [Workspaces, members and install Admins](../use/cli.md#workspaces-members-and-install-admins) describes them.

```sh
observe workspaces list
observe workspaces create payments --name Payments
observe workspaces rename <workspace id> "Payments EU"
observe workspaces suspend <workspace id>
observe workspaces resume <workspace id>
observe workspaces delete <workspace id> --yes
observe members list <workspace id>
observe members set <workspace id> <person id> --role editor
observe members remove <workspace id> <person id>
observe install-admins list
observe install-admins grant <person id>
observe install-admins revoke <person id>
```

## Limits

- A slug is 1 to 63 lowercase letters, digits and single hyphens, and never changes after create.
  It names the workspace in `group=slug:role` entries and in provisioning folders.
- A name is 1 to 80 characters without line breaks.
- A service-account key is found only in the first 64 served workspaces; the server logs a warning when it serves more.
- A list of members or people returns at most 500 entries a page.

## Reference

### Routes

Every route needs a signed-in install Admin and exists only in `multi` mode; a `single` server answers 404.

| Route | What it does |
| --- | --- |
| `GET /api/v1/workspaces` | Lists the workspaces that are not purged, with `state`, `member_count` and `allowed_actions`. |
| `POST /api/v1/workspaces` | Creates a workspace from `slug` and `name`. It starts active with no members. |
| `PATCH /api/v1/workspaces/{id}` | Renames (`name`), suspends or resumes (`state`). |
| `DELETE /api/v1/workspaces/{id}` | Deletes a workspace; the purge follows. |
| `GET /api/v1/workspaces/{id}/members` | Lists members, earliest first, with `limit` and `cursor`. |
| `PUT /api/v1/workspaces/{id}/members/{user_id}` | Adds a member or changes their `role`. |
| `DELETE /api/v1/workspaces/{id}/members/{user_id}` | Removes a member. |
| `PUT /api/v1/install-admins/{user_id}` | Makes a person an install Admin. |
| `DELETE /api/v1/install-admins/{user_id}` | Revokes a grant made through the API. |
| `GET /api/v1/install/users` | Lists everyone who has signed in, with `install_admin` and `workspace_count`. |

No MCP tool reaches these routes: workspaces and memberships are a signed-in install Admin's decision.
The `observe` commands above reach them only with a person token from `observe login --browser`.

### Errors

| Answer | When |
| --- | --- |
| 400 `invalid_request` | A slug, name, state or role that is not allowed. |
| 404 `not_found` | No such workspace, or no such person, or a person who is not a member. |
| 409 `slug_taken` | Another workspace, a deleting one included, has the slug. |
| 409 `first_workspace` | Suspending or deleting the first workspace. |
| 409 `workspace_deleting` | Changing the members of a workspace being deleted. |
| 409 `invalid_transition` | A move the workspace's state does not allow, such as renaming a deleting workspace. The answer carries `state` and `allowed_actions`. |
| 409 `role_locked` | Changing a membership or install Admin grant that a setting or group decides. |
| 409 `last_admin` | Revoking the last install Admin, or lowering or removing a workspace's last active Admin. |

### Audit events

These events go to the install's own audit table, `install_audit_events`, and not to any workspace's trail; see [Audit trail](audit.md#install-events).
An install Admin reads them with `observe audit search --install` and `observe audit show --install`.

| Action | Recorded when |
| --- | --- |
| `workspace.create`, `workspace.update`, `workspace.suspend`, `workspace.resume`, `workspace.delete`, `workspace.purge` | A workspace is created, renamed, suspended, resumed, deleted or purged. |
| `member.add`, `member.set_role`, `member.remove` | An install Admin adds a member, changes their role or removes them. `data` holds `user_id`, `user_name`, `role` and `from_role`, and for a removal the `teams`, `grants` and `folder_grants` taken away. |
| `install_admin.grant`, `install_admin.revoke` | An install Admin grants or revokes install Admin. |
| `user.sign_out_everywhere`, `user.deactivate`, `user.reactivate`, `user.remove` | An install Admin signs a person out everywhere, deactivates, reactivates or removes them. These write no row to a workspace's activity log. |

## See also

- [Workspace settings](workspace-settings.md) changes one workspace's settings and limits.
- [Provisioning](provisioning.md#provision-each-workspace-from-its-own-folder) gives each workspace its own folder of files.
- [Workspaces, members and install Admins](../use/cli.md#workspaces-members-and-install-admins) lists the CLI commands.
- [People](../teams/people.md) covers inviting and deactivating a person.
- [States](../reference/states.md#workspace) lists the workspace states.
