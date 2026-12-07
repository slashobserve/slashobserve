---
title: Workspaces
description: What a workspace holds, single and multi mode, memberships and roles per workspace, install Admins, workspace addresses, and what every workspace on a server shares.
---

A workspace is one team's own space on a SlashObserve server.
It holds the team's dashboards, folders, datasources, agents, keys, settings, and activity, and the people who are members of it.
A server always has at least one workspace, the first workspace, and can serve several when it runs in `multi` mode.
Nothing in one workspace shows in another, and a member of one workspace sees no other workspace unless they are a member there too.

## Single and multi mode

`SLASHOBSERVE_WORKSPACES` sets the mode for the whole server.
The setting has two values:

- `single`, the default, serves the first workspace only, at the server's own address, as a server with one workspace always has.
- `multi` serves every active workspace, each under its own address, and adds the install Admin pages and routes that create workspaces and manage their members.

Switching to `multi` changes nobody's role, and everyone keeps their membership in the first workspace.
[Run several workspaces](../operate/workspaces.md#turn-on-several-workspaces) has the steps.

## Memberships and roles

A person signs in once for the whole server.
In each workspace they belong to, they hold a membership with its own role: Admin, Editor, Commenter, or Viewer.
The same person can be an Admin in one workspace and a Viewer in another.
A role applies only inside its own workspace.

In `multi` mode a membership comes from one of three sources:

- A group mapping (`group=slug:role`).
- An invite from that workspace's Admin.
- An install Admin who adds the person.

A person who signs in with no membership reaches no workspace until they get one.
[Roles in several workspaces](../teams/roles.md#roles-in-several-workspaces) says which rule decides a role in each workspace.

Removing someone from a workspace ends only that membership.
Their team memberships, folder grants, and connected agents in that workspace go.
What they made stays, and their sign-in and other memberships stay.

## Install Admins

An install Admin manages the whole server: its workspaces, their members, and the people who have signed in.
Being an install Admin isn't a role inside a workspace.
An install Admin who wants to open a workspace adds themselves as a member.

In `multi` mode only an install Admin can deactivate, reactivate, or remove a person, or sign them out everywhere, because those actions affect every workspace.
In `single` mode every Admin of the first workspace counts as an install Admin.
[Choose install Admins](../operate/workspaces.md#choose-install-admins) lists who is one.

## Addresses

In `multi` mode each workspace has a base, `/w/SLUG`, in front of its pages, its API, and its MCP server.
The address of each part is:

| What | Address |
| --- | --- |
| Pages | `/w/SLUG/`, so Home is `/w/SLUG/` and a dashboard is `/w/SLUG/d/ID/TITLE_SLUG` |
| API | `/w/SLUG/api/v1/...` |
| MCP | `/w/SLUG/mcp` |

In these addresses, `SLUG` is the workspace slug, `ID` is the dashboard ID, and `TITLE_SLUG` is the dashboard title as a slug.
Links that the server and the app hand out carry the base, so they open in the same workspace.
Routes that act on the whole server, such as sign-in, `/me/workspaces`, and the install Admin routes, stay at the server's own address.
Under its base, a workspace answers 404 when it doesn't exist, is suspended, or you aren't a member of it.

The slug in the base never changes after you create the workspace, but you can change the name.

## What each workspace keeps and what the server shares

The following table shows which data belongs to one workspace and which data the whole server shares:

| Kept per workspace | Shared by the whole server |
| --- | --- |
| Dashboards, folders, and their versions | People: their sign-in, name and email |
| Datasources added in the app or from a workspace's provisioning folder, and MCP sources | Sessions, so one sign-in reaches every workspace the person belongs to |
| Connected agents, observations and findings | Install Admins |
| Service-account keys | The install's audit trail of workspace, membership and person changes |
| Teams, invites, and roles | The server's settings, such as sign-in and the role rules |
| Settings, the activity feed, and the audit log | Datasources from the top-level datasources file, which every workspace sees |

A service-account key belongs to one workspace, and it answers 401 under another workspace's base.

## Related resources

- [Run several workspaces](../operate/workspaces.md)
- [People](../teams/people.md#people-in-several-workspaces)
- [Roles](../teams/roles.md#roles-in-several-workspaces)
- [Addresses in a workspace](../use/web.md#addresses-in-a-workspace)
- [Call a workspace's API](../reference/api-behavior.md#call-a-workspaces-api)
- [`SLASHOBSERVE_WORKSPACES`](../reference/configuration.md), [`SLASHOBSERVE_ADMIN_EMAILS`](../reference/configuration.md#details-of-slashobserve_admin_emails) and [`SLASHOBSERVE_OIDC_GROUP_ROLES`](../reference/configuration.md#details-of-slashobserve_oidc_group_roles)
