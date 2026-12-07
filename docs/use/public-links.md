---
title: Public links and TV mode
description: Share one dashboard read-only with people who have no account through a revocable link that can expire, and show a dashboard on a wall screen in TV mode.
---

A public link opens one dashboard read-only for anyone who has the link, with no sign-in.
Use it for a status screen, a vendor, or a wall TV that has no account.
TV mode shows a dashboard full screen on a wall display, for people who do have an account.
A folder manager can use a public link to share a dashboard with people outside the workspace, and anyone who can view a dashboard can show it on a wall screen.

## Before you start

Before you start, check the following:

- To create, list, or revoke a public link, you have Manage on the dashboard's folder, as [Who can create a link](#who-can-create-a-link) explains.
- To show a dashboard in TV mode, you sign in as someone who can view the dashboard, as [Sign-in for a TV](#sign-in-for-a-tv) explains.

## Share a dashboard with a public link

To create a public link, follow these steps:

1. Open the dashboard and select **Share**.
2. Under **Public links**, below "Who has access", select how variables behave.
   **Frozen: the values selected now** stores the variable values in the address that you're looking at.
   A variable that the address doesn't set uses the dashboard's default.
   **Free: viewers choose** lets viewers pick values.
3. In **Expires**, select **No expiry**, **1 day**, **7 days**, **30 days**, or **On a date**.
   With a date, the link stops working at the end of that day, local time.
4. Optional: In **Label**, enter a label of up to 80 characters, so that the list says what the link is for.
5. Select **Create public link**.
   The link's address shows once, with **Copy** and "Copy it now. It is not shown again."
6. Send the address to the people who need it.

The link always shows the dashboard's latest version, so an edit reaches every screen that has the link open at its next refresh.
A public link shows no snapshot of a past moment.
You can't frame a public link in another page, because every response carries `X-Frame-Options: DENY` and `frame-ancestors 'none'`.
Open the link in its own window or screen.

The Share pane lists each link with the following details:

- Its prefix and label.
- Its variables mode, and the values that a frozen link holds.
- Its expiry, or "No expiry".
- "Expired", or "Not usable:" with the reason, when the link no longer opens.
- Who created it and when, and when it was last viewed.

## Revoke a link

To revoke a link, follow these steps:

1. Open the dashboard's **Share** pane.
2. On the link, select **Revoke**, and then confirm.

Revoking deletes the link, so its address stops working at once.
The Share pane can't show a lost link again, because the server keeps only a hash of the token.
Create a new link and revoke the old one.

To revoke a link from a terminal, run `observe dashboards public-links revoke DASHBOARD_ID LINK_ID --yes`.
Replace `DASHBOARD_ID` and `LINK_ID` with the IDs of the dashboard and the link.
For more information, see [CLI](cli.md#share-a-dashboard-with-a-public-link).

## Choose how variables behave

Each link is **Frozen** or **Free**.
The two modes differ as follows:

- A frozen link always uses the selections stored with it, whatever the address says.
- A free link lets the viewer choose values of query, custom, and interval variables.
  The viewer can choose only among the options that the server lists for that variable, so nobody can enter a label value that the dashboard doesn't offer.
- Datasource variables are always frozen, on a free link too: they keep the datasource stored with the link, or the dashboard's default when none is stored, so a viewer can't point the dashboard's queries at another datasource.
  The link lists only that datasource as the variable's value, never the workspace's other datasources.
- Textbox, adhoc, group by, and constant variables keep the stored selections or the dashboard's defaults.
- When you create a free link, the server checks its stored selections against those options.
  The server refuses a value that isn't an option, instead of making every panel fail for the viewer.

The viewer can always change the time range and the refresh interval.
The limits of the query proxy bound every query, whatever the range.

## Who can create a link

Creating, listing, and revoking public links needs Manage on the dashboard's folder, the level that sets the folder's permissions.
For more information, see [Folders](../teams/folders.md).
A link lets people outside the folder's list see the dashboard, so the link needs that level.
Service-account keys with Manage can call the API too.

A connected MCP client that acts for you, or a key with Manage, creates and lists links with `create_public_link` and `list_public_links`, as [MCP](mcp.md#public-link-tools) describes.
No MCP tool revokes a link.
To create, list, and revoke links from a terminal, use `observe dashboards public-links`, as [CLI](cli.md#share-a-dashboard-with-a-public-link) describes.
An agent that works a run never creates or lists a link, because publishing outside the team is a person's decision.
A published RCA revision has its own links, as [Share a revision](observations.md#share-a-revision) describes.

A dashboard has at most 20 unexpired links, and an expired link stops counting.

### Dashboards that cannot have a link

The following dashboards can't have a link:

- A dashboard in My Dashboards is private until you publish it, so move it to a shared folder first.
- A dashboard whose queries read the viewer's identity through `${__user.*}` has nobody to read on a public link.
  The server refuses to create a link for it.
  An existing link stops working, and shows as not usable, once a new version starts using `${__user.*}`.
- A dashboard in a folder that only Admins can read stays inside the team, so you can't create a link for it.
  The same holds for an RCA revision of an observation in such a folder.

Admins-only folders follow these rules:

- A dashboard with an unexpired link, or an observation whose RCA has one, can't move into such a folder until you revoke the link.
- You can't make a folder Admins only until you revoke its links.
  Both cases return `409 admins_only_folder`.
- This way, a link never reaches content that reads an [Admins-only datasource](../connect/datasources-in-the-app.md#who-can-query-it).
- A link whose dashboard or observation is in such a folder anyway returns the same response as a link that doesn't exist.
  The public view and its panel data refuse such a dashboard as well.

## What a public view shows

A public view at `/p/TOKEN` (`/w/SLUG/p/TOKEN` on a server with several workspaces) shows the following:

- The dashboard's title and its panels.
- The time range and refresh pickers.
- The variables that a free link lets the viewer change, while the values of the other variables read as one line of text.

In the addresses, `TOKEN` is the link's token and `SLUG` is the workspace's slug.

A public view never shows query text, annotations, comments, version history, or the agent, and it has no link into the app.
Its dashboard, panel data, and variable requests all go to `/api/v1/public/`, so the viewer needs no account.

An address that is unknown, revoked, or expired reads "This link has expired or was turned off."
A page that is already open shows the same message as soon as a panel refresh finds the link revoked or expired, without a reload.

Some panels need the signed-in app.
The dashboard list, news, and geomap panels show "Not available on a public link" instead.
Remote images in text and canvas panels load through the signed-in assets route, so they don't show on a public view.
Panel data goes through the same query proxy as the app, which runs only the dashboard's saved queries, and each link can have 8 requests in flight.

## Show it on a wall

TV mode shows a dashboard on a wall screen with nothing but its panels.
TV mode hides the top row, the variables bar, the links, and the activity card.
To show a dashboard on a wall, follow these steps:

1. Open the dashboard.
2. In the dashboard's **More** menu, select **TV mode**, or press `d` and then `k`.
   Either one also puts the browser in full screen.
3. To leave TV mode and full screen, press `Esc`.
   A hint that says so shows for three seconds when TV mode starts and whenever the mouse moves.

When the browser leaves full screen on its own, TV mode ends with it.
A browser goes full screen only after a click or a key press, so TV mode opened from a link starts without full screen.
TV mode also starts without full screen when the browser refuses it.
The hint then also offers `f`, which puts the browser in full screen.

TV mode lives in the address, so a TV can open a bookmark straight into it.
[TV mode addresses](#tv-mode-addresses) lists the query keys.

### Cycle through dashboards

In the **More** menu, select **TV mode for this folder** to open each dashboard of the same folder in turn, ordered by title.
The menu doesn't offer it for a personal folder.
A folder cycle keeps the time range and the auto-refresh, and opens each dashboard with its default variable values.
A folder cycle reads up to 100 dashboards of the folder.

### Sign-in for a TV

TV mode is part of the signed-in app, so the screen signs in as someone who can view the dashboard.
A public link's view at `/p/TOKEN` has no TV mode and ignores the TV mode keys.
A screen without an account opens a public link and shows the whole public view.

## Reference

### TV mode addresses

The following table lists the query keys that control TV mode.

| Query key | Meaning |
| --- | --- |
| `kiosk=1` | TV mode. `kiosk` alone and `kiosk=true` work too. |
| `cycle=rows` | Bring each expanded row to the top of the screen in turn. |
| `cycle=folder` | Open each dashboard of the same folder in turn, ordered by title. |
| `interval=SECONDS` | Seconds between steps of a cycle. |

The `interval` key follows these rules:

- The range is 10 to 3600, and the default is 60.
- The page moves a value outside the range to the nearest limit and shows the new value in the address.
  `interval=5` becomes `interval=10`.

In `interval=SECONDS`, replace `SECONDS` with a number of seconds.

### Limits of a link

The following table lists the limits of a link.

| Limit | Value |
| --- | --- |
| Unexpired links per dashboard | 20 |
| Label length | 80 characters |
| Requests in flight per link | 8 |
| Dashboards in a folder cycle | 100 |

### API

Every route except the public ones needs a session or a service-account key with Manage on the dashboard's folder.
The following table lists the routes.

| Route | Does |
| --- | --- |
| `GET /api/v1/dashboards/{id}/public-links` | Lists the links. |
| `POST /api/v1/dashboards/{id}/public-links` | Creates a link, with an optional `label`, and returns its token and `url` once. |
| `DELETE /api/v1/dashboards/{id}/public-links/{link_id}` | Revokes a link, and returns 204. |
| `GET /api/v1/public/{token}` | Returns the dashboard for the link; the token is the only credential. |
| `GET /api/v1/public/{token}/panels/{panel_id}/data` | Runs one panel's saved queries for the link. |
| `GET /api/v1/public/{token}/variables/{name}/values` | Lists one variable's values for the link. |

Each link in the list has its prefix, label, variables mode, expiry, creator, last view, and whether it is usable.
A link that isn't usable carries `unusable_reason`, the first reason in the following table that applies, and the Share pane shows the text beside it.

| `unusable_reason` | When | Share pane |
| --- | --- | --- |
| `expired` | Its expiry has passed. | "Expired" |
| `admins_only_folder` | The dashboard is in a folder only Admins can read. | "Not usable: the dashboard is in a folder only Admins can read" |
| `user_scoped` | The dashboard's latest version reads the viewer's identity. | "Not usable: uses the viewer's identity" |
| `restricted_datasource` | The dashboard's latest version reads a datasource only Admins can query. | "Not usable: reads a datasource only Admins can query" |

`unusable_reason` is null while the link is usable.
The public address of a link that isn't usable returns 404.
A link also has a `state`, `active` or `expired`, as [States](../reference/states.md) describes.

The response of the public view holds the latest version's Spec with every query's text, the dashboard's tags, and its links left out, and the datasources that the dashboard uses (UID and type).

The following command creates a free link that expires at the end of November 2026:

```sh
curl -s -X POST "$OBSERVE_SERVER/api/v1/dashboards/$DASHBOARD_ID/public-links" \
  -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"variables": "free", "selections": {"env": ["prod"]}, "expires_at": "2026-12-01T00:00:00Z"}'
```

In the command, `OBSERVE_SERVER` is the address of your server, `DASHBOARD_ID` is the ID of the dashboard, and `OBSERVE_TOKEN` is a key with Manage.
The response is 201 with the link, its `token`, and its `url`, and the `url` is the address to share.

### API errors

The following table lists the errors that the API returns.

| Status and code | When |
| --- | --- |
| 400 `invalid_request` | `expires_at` is not an RFC 3339 time, or the mode or label is invalid. |
| 403 `forbidden_role` | You don't have Manage. |
| 404 `not_found` | The dashboard or link doesn't exist or you can't see it, or a public route got a token that is unknown, revoked, or expired. |
| 409 `personal_folder` | The dashboard is in My Dashboards. |
| 409 `admins_only_folder` | The dashboard is in a folder only Admins can read. |
| 422 `user_scoped` | The dashboard reads the viewer's identity. |
| 422 `invalid_expiry` | The expiry is not allowed. |
| 422 `unknown_variable` | A selection names a variable the dashboard lacks. |
| 422 `selection_not_allowed` | A free link's selection isn't one of the variable's options. |
| 422 `too_many_links` | The dashboard already has 20 unexpired links. |
| 502 `variable_options_unavailable` | The server couldn't read the options to check the selections. |

The `admins_only_folder` error has two messages:

- The message says to move the dashboard to a folder that isn't Admins only.
- When the dashboard reads an Admins-only datasource and so can't leave, the message says that public links aren't available for it and names the datasource.
  The response then also has a `datasource` field.

A free link also returns 400 `selection_not_allowed` on a public route when a request carries a value that isn't one of the variable's options.

A public route that fails returns the same status and code as the signed-in route, with a fixed message for that code.
The route never passes on a datasource's own error text, because that text can name tables, columns, or parts of the queries that the link hides.

## See also

- [Observations](observations.md#share-a-revision) shares a published RCA with its own links.
- [Folders](../teams/folders.md) explains the Manage level.
- [CLI](cli.md#share-a-dashboard-with-a-public-link) creates, lists, and revokes links from a terminal.
- [Addresses and viewing tools in the web app](web.md) covers the More menu.
