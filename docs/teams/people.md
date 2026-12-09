---
title: People
description: How people join, how an Admin invites, deactivates, reactivates and removes them, how teams share folders, and what happens to what they made.
---

The People page lists everyone who has signed in, and the people invited who have not signed in yet.
On a server with several workspaces, the page lists the members of the workspace that you are in; see [People in several workspaces](#people-in-several-workspaces).
Only Admins see the page.
The people table shows 50 people per page, newest first, and the pager under it sets 50, 100 or 250 (`page` and `page_size` in the address).
The pager under **Pending invites** pages the same way, without changing the address.
This page helps an Admin invite people with a role, stop someone from signing in, remove people, and group them into teams that share folders.

A person appears the first time that they sign in through the identity provider, when the sign-in rules allow their email (`SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`, see [OIDC](../connect/oidc.md)).
The person's role follows [Roles](roles.md).

## Before you start

Before you manage people, make sure that you have the following:

- The Admin role.
- Sign-in through an identity provider; see [OIDC](../connect/oidc.md).
- `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` listing the email domains of the people that you invite, because an invite lets no one in that the sign-in rules refuse.

## Invite people

An invite gives a person a role before their first sign-in.
SlashObserve sends no email, so you send the sign-in link yourself.

1. In the sidebar, select **People**, then **Invite people**.
2. Enter the email, select the **Role** that the person should have, and confirm.
   The dialog shows the sign-in link, which is the `/login` page of your server.
   On a server with several workspaces, the link is the server's sign-in address instead.
   That link always passes through your identity provider, even for a person who is already signed in, so the person accepts the invite, and the link returns them to your workspace.
3. Select **Copy** and send the link.
   The invite appears under **Pending invites**.
   There you can change its role, select **Copy sign-in link** again, or select **Withdraw** and confirm.

From the CLI, `observe people invite <email> --role <role>` does the same, `observe people invites` lists pending invites, and `observe people uninvite <invite id>` withdraws one.
See [`observe people`](../use/cli.md#people).

When someone first signs in with that email and the identity provider says that the email is verified, the person gets the invited role.
The role shows as set by the Admin who invited them, and the pending invite is gone.

### Limits of an invite

An invite lets no one in that the sign-in rules refuse.
These rules apply:

- You can't invite an email outside `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`.
  The API answers 422 `email_domain_not_allowed`.
- With `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS=*`, a sign-in whose email isn't verified gets the usual role and leaves the invite pending.
- Admin emails and identity-provider group roles still decide the role over an invite, as [Roles](roles.md) describes.

You can't invite an email that has already signed in.
The API answers 409 `already_member`; change that person's role in the table instead.
Only a first sign-in uses an invite.
Someone who signed in before keeps their role, even if the identity provider later gives them the invited email.
An invite that nobody uses, such as one that an unverified sign-in left pending, stays pending until you withdraw it.
When someone with the invited email has already signed in, for example a person whose email changed to it, **Pending invites** says "Signed in already; this invite will not apply. Withdraw it." on that row, and `GET /api/v1/invites` marks the invite `member: true`.
Change that person's role on the **People** page instead.

## Deactivate a person

Deactivating stops a person from signing in and ends what they have open.

1. On the **People** page, open the person's menu and select **Deactivate**.
2. Confirm.

At that moment, the server takes these actions:

- The server deletes every session of the person, so their open tabs return to the sign-in page and the `observe` CLI that they signed in to with `observe login --browser` is signed out.
- The server disconnects every agent that the person connected over MCP.
- The server refuses the person's next sign-in with "This account was deactivated by an Admin. Ask an Admin to reactivate it."

Everything that the person made stays where it is: dashboards, versions, observations, comments, proposals, and folder grants.
Agent runs that the person requested and that are still queued fail when an agent picks them up, and webhooks that the person owns stop.
Service-account keys that the person created keep working, because a key acts as its service account and not as the person.
Revoke those keys on the **API keys** page if they should stop.

You can't deactivate yourself.
You can't deactivate the last active Admin, and a deactivated Admin doesn't count as an Admin, so you can't lower the last active Admin's role either.
Deactivating someone who is already deactivated changes nothing.

Deactivation applies to the identity provider account that the person signed in with.
Remove the person at the identity provider too, so they can't come back with a new account.

## Reactivate a person

In the menu of a deactivated person, select **Reactivate**.
The person can sign in again at once, with the role that the rules give them.
The agents that the person had connected stay disconnected until they connect the agents again.

## Remove a person

Removing deletes the person for good.
You can remove only a deactivated person.

1. Open the deactivated person's menu and select **Remove**.
2. Read the dialog.
   The dialog says how many dashboards, observations, and saved searches are in the person's My Dashboards, because the server deletes them with the person.
3. Confirm.

The server also deletes the person's saved prompts, stars, views, inbox state, and folder grants.
What the person made in shared folders stays, under the name that it was saved with: dashboards and their versions, observations, comments, proposals, and activity.
Service accounts and API keys that the person created stay and keep working.

You can't undo a removal.
If the same identity-provider account signs in later, it joins as a new person with an empty My Dashboards.
Removing the first user hands the first-user Admin rule to nobody, so keep another Admin or set `SLASHOBSERVE_ADMIN_EMAILS` first.

## Share folders with a team

A team is a named group of people that an Admin keeps in SlashObserve, for when your identity provider sends no groups or not the ones that you need.

1. On the **People** page, under **Teams**, select **New team** and enter a name.
2. On the team's row, select **Add person** and select each member.
   The X on a member removes the member.
3. Open a folder's settings and add the team's name as a group entry; see [Folders and access](folders.md).
   Every member gets that level.

The list of teams shows 50 at a time, and the pager under it sets 50, 100 or 250.
`GET /api/v1/teams` takes `limit` (1 to 250), `offset` or `cursor`, and answers a `total_count`.

From the CLI, `observe teams` has the subcommands `list`, `create <name>`, `delete <team id>`, `add <team id> <person id>`, and `remove <team id> <person id>`.
See [`observe teams`](../use/cli.md#teams).

## Teams

A team's name works like a group from the identity provider in a folder's access list.
A change to a team applies at each member's next request, with no new sign-in.
A team never changes anyone's role, because roles come only from the identity provider's groups and the rules in [Roles](roles.md).

A team name is 1 to 100 characters without control characters.
Names are unique regardless of case, but a folder entry matches the exact name.
A team with the same name as an identity-provider group adds its members to that group's entries.
Deleting a team ends what its name gave its members.
Folder entries for the name stay and match no one until a team or an identity-provider group of that name exists again.
Removing a person also removes them from every team.

## People in several workspaces

With `SLASHOBSERVE_WORKSPACES=multi`, one server serves several workspaces, and the **People** page lists the members of the workspace that you are in.
A person signs in once for the whole install and holds a membership, with its own role, in each workspace that the person belongs to.

The following rules apply:

- An Admin of a workspace changes roles there, as described earlier, and **Invite people** opens **Invite to <workspace>**, so the invite is for this workspace.
- An Admin of a workspace removes a member from that workspace only: on the member's row, select **More**, then **Remove from workspace**, and confirm.
  The page doesn't offer this action for you, or for someone whose membership comes from `SLASHOBSERVE_ADMIN_EMAILS`, being the first person, or a group mapping, because the next sign-in would add the membership again.
  The API call is `DELETE /w/<slug>/api/v1/users/{id}/membership`; a key can't make this call, so it needs a signed-in Admin.
- Deactivating, reactivating, removing a person from the server, and signing a person out everywhere act on every workspace, so only an install Admin sees these actions.
  An install Admin sees **Remove from workspace** first and these actions after it.
  When the person isn't a member of the workspace that you are in, deactivate and reactivate answer 204 with no body.
- An install Admin also adds people to any workspace and removes them from it, as [Give people a membership](../operate/workspaces.md#give-people-a-membership) describes.

Removing someone from one workspace takes their team memberships, folder grants, and connected agents there, and keeps what they made.
The person keeps their sign-in and their other workspaces.

## Find who changed a role or an invite

The Audit log records role changes, invites, deactivations, reactivations, removals, and sign-outs everywhere.
In the sidebar, select **Audit**.
Only Admins can read the log; see [Activity](../use/activity.md#admin-changes).

## Reference

### Who can call what

`GET /api/v1/users`, the `/api/v1/invites` routes, and the `/api/v1/teams` routes take a signed-in Admin or an Admin service-account key.
An agent with an Admin key can therefore list and invite people through [`observe people`](../use/cli.md#people) and manage teams through [`observe teams`](../use/cli.md#teams).
Inviting a pending email again answers 200 and changes its role.

No MCP tool manages people or teams.
Who can sign in, with which role and with which access, is an Admin's decision, as it is for a webhook.

### Routes that need a signed-in Admin

These routes need an Admin signed in to the web app:

| Route | Use |
| --- | --- |
| `PATCH /api/v1/users/{id}` | Change a person's role. |
| `DELETE /api/v1/users/{id}/sessions` | Sign a person out everywhere, the `observe` CLI included. |
| `POST /api/v1/users/{id}/deactivate` | Deactivate. |
| `POST /api/v1/users/{id}/reactivate` | Reactivate. |
| `DELETE /api/v1/users/{id}` | Remove a deactivated person. |

In `multi` mode every route here except the role change needs an install Admin.
A service-account key can't call them, because keys never end another person's sessions or connected agents.
Each person in `GET /api/v1/users` carries `state` (`active` or `deactivated`) and `allowed_actions`, the changes that the caller can make now: `set_role` is missing while the role is locked, `deactivate` is missing on your own entry, and a key gets an empty list.
The [states reference](../reference/states.md#person) lists every state and move.
The `observe` CLI and MCP have no command for these routes.

### Errors

The 409 answers `role_locked`, `last_admin`, `cannot_deactivate_self`, and `not_deactivated` also carry the person's `state` and `allowed_actions`.
The people routes return these errors:

| Status and code | When |
| --- | --- |
| 409 `not_deactivated` | Removing an active person. A deactivated person's `personal_items` gives the counts the removal deletes: `dashboards`, `observations` and `saved_searches`. |
| 409 `cannot_deactivate_self` | Deactivating yourself. |
| 409 `last_admin` | Deactivating the last active Admin, or lowering that Admin's role. |
| 409 `already_member` | Inviting an email that has signed in. |
| 422 `email_domain_not_allowed` | Inviting an email that the sign-in rules refuse. |
| 404 `not_found` | An unknown person or invite. |

## See also

- [Roles](roles.md) for how a person's role is decided.
- [Folders and access](folders.md) for the folder entries a team can fill.
- [Sign-in with OIDC](../connect/oidc.md) for the sign-in rules an invite follows.
- [Run several workspaces](../operate/workspaces.md) for memberships across workspaces.
