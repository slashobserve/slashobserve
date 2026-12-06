---
title: Workspaces
description: What a workspace holds, single and multi mode, memberships and roles per workspace, install Admins, workspace addresses, and what every workspace on a server shares.
---

A workspace is one team's own space on a SlashObserve server: its dashboards, folders, datasources, agents, keys, settings and activity, and the people who are members of it.
A server always has at least one, the first workspace, and can serve several when it runs in `multi` mode.
Nothing in one workspace shows in another, and a member of one workspace sees no other unless they are a member there too.

## Single and multi mode

`SLASHOBSERVE_WORKSPACES` sets the mode for the whole server.

- **`single`**, the default, serves the first workspace only, at the server's own address, as a server with one workspace always has.
- **`multi`** serves every active workspace, each under its own address, and adds the install Admin pages and routes that create workspaces and manage their members.

Switching to `multi` changes nobody's role: everyone keeps their membership in the first workspace.
[Run several workspaces](../operate/workspaces.md#turn-on-several-workspaces) has the steps.

## Memberships and roles

A person signs in once for the whole server.
In each workspace they belong to, they hold a membership with its own role, Admin, Editor, Commenter or Viewer, so the same person can be an Admin in one workspace and a Viewer in another.
A role only ever applies inside its own workspace.

In `multi` mode a membership comes from a group mapping (`group=slug:role`), an invite from that workspace's Admin, or an install Admin adding the person.
A person who signs in with no membership reaches no workspace until they get one.
[Roles in several workspaces](../teams/roles.md#roles-in-several-workspaces) says which rule decides a role in each workspace.

Removing someone from a workspace ends only that membership.
Their team memberships, folder grants and connected agents in it go, what they made stays, and their sign-in and other memberships stay.

## Install Admins

An install Admin manages the whole server: its workspaces, their members and the people who have signed in.
Being an install Admin is not a role inside a workspace.
An install Admin who wants to open a workspace adds themselves as a member.

In `multi` mode only an install Admin deactivates, reactivates or removes a person, or signs them out everywhere, because those act on every workspace.
In `single` mode every Admin of the first workspace counts as an install Admin.
[Choose install Admins](../operate/workspaces.md#choose-install-admins) lists who is one.

## Addresses

In `multi` mode each workspace has a base, `/w/<slug>`, in front of its pages, its API and its MCP server:

| What | Address |
| --- | --- |
| Pages | `/w/<slug>/`, so Home is `/w/<slug>/` and a dashboard `/w/<slug>/d/<id>/<title slug>` |
| API | `/w/<slug>/api/v1/...` |
| MCP | `/w/<slug>/mcp` |

Links the server and the app hand out carry the base, so they open in the same workspace.
Routes that act on the whole server, such as sign-in, `/me/workspaces` and the install Admin routes, stay at the server's own address.
A workspace that does not exist, is suspended or that you are not a member of answers 404 under its base.

The slug in the base never changes after the workspace is created; the name can.

## What each workspace keeps and what the server shares

| Kept per workspace | Shared by the whole server |
| --- | --- |
| Dashboards, folders and their versions | People: their sign-in, name and email |
| Datasources and MCP sources | Sessions, so one sign-in reaches every workspace the person belongs to |
| Connected agents, observations and findings | Install Admins |
| Service-account keys | The install's audit trail of workspace, membership and person changes |
| Teams, invites and roles | The server's settings, such as sign-in and the role rules |
| Settings, the activity feed and the audit log | |

A service-account key belongs to one workspace and answers 401 under another workspace's base.

## Related resources

- [Run several workspaces](../operate/workspaces.md)
- [People](../teams/people.md#people-in-several-workspaces)
- [Roles](../teams/roles.md#roles-in-several-workspaces)
- [Addresses in a workspace](../use/web.md#addresses-in-a-workspace)
- [Call a workspace's API](../reference/api-behavior.md#call-a-workspaces-api)
- [`SLASHOBSERVE_WORKSPACES`](../reference/configuration.md), [`SLASHOBSERVE_ADMIN_EMAILS`](../reference/configuration.md#details-of-slashobserve_admin_emails) and [`SLASHOBSERVE_OIDC_GROUP_ROLES`](../reference/configuration.md#details-of-slashobserve_oidc_group_roles)
