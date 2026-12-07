---
title: Annotations
description: Mark deploys, incidents and maintenance on a moment or a range of time, see them as markers on charts, and add, edit and delete them from the dashboard, the CLI, MCP or the API.
---

An annotation is a note pinned to a moment or a range of time, such as a deploy, an incident, or a maintenance window.
Charts draw it as a marker, so you can see a deploy beside the spike that it caused.

The server stores annotations beside your dashboards and never inside a dashboard's [ObserveSpec](../concepts/observespec.md).
Adding an annotation saves no version.
You add, edit, and delete annotations from the dashboard, the CLI, and the HTTP API, and an MCP client can add, list, and edit them.
An Editor or an Admin can mark events on charts, and anyone who can see a dashboard can read and filter its markers.

## Before you start

Before you add an annotation, check the following:

- To add an annotation on a dashboard, you have Edit on the dashboard's folder, as [Folders](../teams/folders.md) describes.
- To add an annotation on every dashboard, you have the Editor role or higher, as [Roles](../teams/roles.md) describes.
- To add an annotation from a terminal or a pipeline, you installed the [CLI](cli.md) and set a [service-account key](../operate/service-account-keys.md) in `OBSERVE_TOKEN`.
- To add an annotation from an MCP client, you connected the client, as [MCP](mcp.md) shows.

## Add an annotation on a dashboard

To add an annotation, follow these steps:

1. Open the dashboard and, in the top row, select **Add annotation**.
   A form opens with the fields **What happened**, **From**, **To (optional)**, and **Tags**.
2. In **What happened**, enter what happened.
3. In **From**, enter a time, such as `2026-11-18 14:22` in the dashboard's time zone, or `now-15m`.
   Leave **To (optional)** empty to mark one moment, or fill it in to mark a range.
4. Optional: In **Tags**, enter tags, separated by commas or spaces, such as `incident, db`.
5. Optional: In **Shown on**, select the scope: **This dashboard**, or **Every dashboard** for a global annotation.
   Only an Editor or an Admin sees **Every dashboard**.
6. Select **Add**.
   A toast says "Annotation added", and the marker appears on the charts.

The server refuses a time before 1970 or after 2099.
The web form lowercases the tags that you enter.

### Add one from a chart

On a time series panel, hold `Cmd` (`Ctrl` on Windows and Linux) and click to add an annotation at that moment, or drag to cover a range.
The form opens with the time filled in and the panel as the scope, so the marker appears on that panel only.
To show the marker on every panel, under **Shown on**, select **This dashboard**.

A state timeline has no chart gesture, so use the button there.
TV mode and a viewer without Edit hide **Add annotation** and the `Cmd`-click gesture.

## See the markers

Time series and state timeline panels draw every annotation in their time range.
A moment is a vertical line in the info color, and a range is a light band between two lines.
A small flag at the bottom of each line opens a card when you hover over, focus, or tap the flag.
To read a card, follow these steps:

1. Hover over or tap a flag.
   The card shows the time, who added the annotation, the text, and the tags.
2. For a global annotation, the card also says `Every dashboard`.
3. To close the card, move the pointer away, scroll, or resize the window.

A key at the top right of the chart names the flag, as Annotation or Annotations, while the chart shows any.
Markers closer than 8 pixels share one flag, and its card lists all of them newest first and scrolls when they don't fit.
The card opens above the flag and the panel's edge never cuts it off.
Times carry the zone that they are shown in, such as `2026-11-18 14:22:00 UTC`.

A link in the text becomes a link in the card: an `http` or `https` address, or a path on this server such as `/d/DASHBOARD_ID`.
Other text, `javascript:` and `mailto:` addresses included, stays plain text.

An annotation with a `panel_id` appears only on that panel.
An annotation without a panel appears on every panel of its dashboard, and a global annotation appears on every dashboard.

## Edit or delete an annotation

The card of an annotation that you added has **Edit** and **Delete**.
An Admin sees them on every card.
The two buttons do the following:

- **Edit** changes the text and the tags.
  The time, dashboard, and author stay.
- **Delete** asks you to confirm first and can't be undone.

## Show only some markers

When the markers in the time range that you're looking at have tags, the top row shows an **Annotations** menu.
A dashboard that doesn't exist or that you can't read shows no menu.
To show only some markers, follow these steps:

1. Open the **Annotations** menu.
   It reads `Annotations: All` until you select a tag.
2. Select one or more tags to keep only the markers that have any of them.
3. Select **All annotations** to show every marker again.

The menu lists the tags of the ranges that you opened in this session.
A tag whose markers all lie outside those ranges appears once you widen the range to include one of them.
The address keeps the choice as `ann=deploy,incident`, so a shared link shows the same markers.

## Add an annotation from the CLI

`observe annotate` adds an annotation from a shell or a CI job.
The command needs a [service-account key](../operate/service-account-keys.md) in `OBSERVE_TOKEN`:

```sh
observe annotate "Deploy checkout v1.4.2" --tags deploy,checkout
observe annotate "Database failover" --dashboard DASHBOARD_ID --at now-15m
```

Replace `DASHBOARD_ID` with the ID of the dashboard.
The command prints `Added annotation ID at TIME on every dashboard`, or `on dashboard ID` when you pass `--dashboard`.
The flags work as follows:

- Without `--dashboard`, the annotation is global, which needs the Editor role.
  `--dashboard` puts the annotation on one dashboard instead, and needs Edit on that dashboard.
- `--at` places the annotation in the past, as `now`, `now-15m`, or an RFC 3339 time.
  Without `--at`, the server places the annotation at its current time.
- `--tags` takes comma-separated lowercase tags.

For the output and the exit codes, see [CLI](cli.md#annotations).

## Add a deploy marker from your pipeline

If you don't use the CLI, create a [service-account key](../operate/service-account-keys.md) with the Editor role for your CI system.
Then add a global annotation from the deploy job:

```sh
curl -fsS -X POST "$OBSERVE_SERVER/api/v1/annotations" \
  -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"text": "Deploy checkout v1.4.2", "tags": ["deploy", "checkout"]}'
```

In the command, `OBSERVE_SERVER` is the address of your server and `OBSERVE_TOKEN` is the key.
The response is `201 Created` with the annotation and a `Location` header.
Without `time_from`, the server places the annotation at its current time.
To mark a range instead of a moment, send `time_from` and `time_to` as RFC 3339 times, such as `2026-11-01T10:00:00Z`.
To pin the note to one dashboard or panel, add `dashboard_id`, and optionally `panel_id`.

In GitHub Actions, store the key as a repository secret named `OBSERVE_TOKEN`, and add a step after the deploy:

```yaml
- name: Post a deploy marker
  env:
    OBSERVE_SERVER: https://observe.example.com
    OBSERVE_TOKEN: ${{ secrets.OBSERVE_TOKEN }}
  run: |
    curl -fsS -X POST "$OBSERVE_SERVER/api/v1/annotations" \
      -H "Authorization: Bearer $OBSERVE_TOKEN" \
      -H "Content-Type: application/json" \
      -d "{\"text\": \"Deploy ${GITHUB_REPOSITORY} ${GITHUB_SHA::7}\", \"tags\": [\"deploy\"]}"
```

A pipeline that needs a key before anyone signs in can get one from the [service-accounts file](../operate/service-account-keys.md#declare-service-accounts-in-a-file).

## List annotations

`GET /api/v1/annotations` lists annotations newest first:

```sh
curl -fsS -H "Authorization: Bearer $OBSERVE_TOKEN" \
  "$OBSERVE_SERVER/api/v1/annotations?dashboard_id=DASHBOARD_ID&from=2026-11-01T00:00:00Z&to=2026-11-02T00:00:00Z&tags=deploy,incident"
```

Replace `DASHBOARD_ID` with the ID of the dashboard.
The response is `{"annotations": [...], "next_cursor": ...}`.
To read the next page, pass the `next_cursor` of a page as `cursor`, until `next_cursor` is null.

From the CLI, `observe annotations list` prints the same list as the columns `ID`, `TIME`, `DASHBOARD`, `TAGS`, and `TEXT`, with the text cut at 60 characters:

```sh
observe annotations list --dashboard DASHBOARD_ID --from 2026-11-01T00:00:00Z --tag deploy
```

[Parameters of the list](#parameters-of-the-list) has every filter, and [CLI](cli.md#annotations) has the flags.

## Fix the text or tags of an annotation

Change the text or the tags without deleting the annotation, so that its author and time stay:

```sh
curl -fsS -X PATCH "$OBSERVE_SERVER/api/v1/annotations/ANNOTATION_ID" \
  -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"text": "Deploy checkout v1.4.3", "tags": ["deploy"]}'
```

In the command, replace `ANNOTATION_ID` with the ID of the annotation.
Send `text`, `tags`, or both.
A field that you leave out stays as it was, and `tags` replaces the old tags.
An empty `tags` list removes them all.
Sending neither returns 422 `invalid_request`.

Only the person or key that added the annotation, or an Admin, can edit it.
The time, dashboard, and panel of an annotation never change.
The [activity](activity.md) log records the change as `annotation.updated`, without the text.
A change that leaves the text and tags as they were records nothing.

`observe annotations update ID --text TEXT --tags TAGS` does the same from the CLI.
Replace `ID`, `TEXT`, and `TAGS` with the annotation's ID, the new text, and the new tags.
`--tags ""` removes every tag.

## Delete an annotation

The following command deletes an annotation:

```sh
curl -fsS -X DELETE -H "Authorization: Bearer $OBSERVE_TOKEN" "$OBSERVE_SERVER/api/v1/annotations/ANNOTATION_ID"
```

Replace `ANNOTATION_ID` with the ID of the annotation.
The response is `204 No Content`.
Only the person or key that added the annotation, or an Admin, can delete it, and the deletion can't be undone.
`observe annotations delete ID` does the same from the CLI, as [CLI](cli.md#annotations) describes.

## Use annotations from an MCP client

An MCP client such as Claude Code lists annotations with `list_annotations`, adds an annotation with `create_annotation`, and changes the text or tags of an annotation that it added with `update_annotation`.
The agent that made the deploy can then post and correct the marker itself.
No tool deletes an annotation.
For more information, see [MCP](mcp.md).
The three tools work as follows:

- `create_annotation` takes the fields of `POST /api/v1/annotations`.
  It needs Edit on the dashboard, or the Editor role for an annotation on every dashboard.
- `update_annotation` takes an `id` and `text`, `tags`, or both, like `PATCH /api/v1/annotations/{id}`.
- `list_annotations` takes `dashboard_id`, `from`, `to`, `tags`, `limit`, and `cursor`, and returns `next_cursor`.
  `limit` is 1 to 100 and defaults to 50, which is smaller than the 500 of the HTTP list.
  Each annotation carries `created_by_label`, the label that the web app shows.

The built-in agent reads annotations with `list_annotations` in every run, as the person who asked and only on dashboards that person can open.
The agent can see a deploy beside a spike or say when the last deploy was, and it never adds an annotation.

## Reference

### Global and dashboard annotations

A global annotation has no dashboard and belongs on every dashboard.
Deploy markers are usually global, because a deploy can move any chart.

A dashboard annotation belongs to one dashboard, and optionally to one panel of it through `panel_id`.
Deleting the dashboard deletes its annotations.

### Who can do what

The following table lists what each action needs.

| Action | What it needs |
| --- | --- |
| Add a dashboard annotation | Edit on the dashboard's folder. |
| Add a global annotation | The Editor role or higher. |
| Read a dashboard's annotations | That you can see the dashboard. |
| Edit or delete | Being the person or key that added it, or an Admin. |

A dashboard that you can't see returns 404, as if it didn't exist.
That includes reading, editing, and deleting the annotations of a dashboard that you can't see.

### Tags

Tags group annotations so that a dashboard can show only the kinds that it cares about.
An annotation has at most 10 tags, each 1 to 40 lowercase letters, digits, `_`, `.`, or `-`, starting with a letter or digit.
The web form lowercases what you enter, while the API, the CLI, and MCP refuse an uppercase tag with 422 `invalid_tags`.

### Fields of an annotation

The following table lists the fields of an annotation.

| Field | Holds |
| --- | --- |
| `id` | The annotation's ID. |
| `dashboard_id` | The dashboard, or null for a global annotation. |
| `panel_id` | The panel, or null. |
| `time_from` | When it happened or started. |
| `time_to` | When a range ended, or null for a moment. |
| `text` | What happened, 1 to 2000 characters. |
| `tags` | Up to 10 tags. |
| `created_by` | The ID of the person or key that added it. |
| `created_by_name` | Their name, or their email or the service account's name, or null once they're deleted. |
| `actor` | Who added it, with the `label` the web app shows, such as `deploy-bot (via Claude Code)`, or null once they're deleted. |
| `created_at` | When it was added. |

### Parameters of the list

The following table lists the parameters of the list.

| Parameter | Matches |
| --- | --- |
| `dashboard_id` | That dashboard's annotations together with the global ones. Without it, only the global ones. |
| `from` | Annotations that end at or after this RFC 3339 time. |
| `to` | Annotations that start at or before this RFC 3339 time. |
| `tags` | Comma-separated tags, keeping annotations with any of them. |
| `limit` | 1 to 500, 100 by default. |
| `cursor` | The `next_cursor` of the previous page. |

The list includes a range that starts before `from` and ends inside the window, because `from` and `to` keep the annotations that overlap it.
A moment counts as a range of one instant.
`to` before `from` returns 400.

### Limits and errors

The following table lists the limits.

| Limit | Value |
| --- | --- |
| Text | 1 to 2000 characters. |
| Tags | At most 10. |
| Times | From 1970-01-01 to 2099-12-31. |
| Request body | 16 KiB. |

The following table lists the errors.

| Status and code | When |
| --- | --- |
| 400 `invalid_request` | `dashboard_id` isn't a UUID, a `from`, `to`, or `cursor` doesn't parse, or the list's `tags` are invalid. |
| 403 | You lack Edit on the dashboard's folder, or the Editor role for a global annotation. |
| 403 `not_creator` | You're neither the person or key that added the annotation nor an Admin. |
| 404 `not_found` | The dashboard or annotation doesn't exist, or you can't see it. |
| 422 `invalid_time` | A time isn't RFC 3339, lies outside 1970 to 2099, or `time_to` is before `time_from`. The server never replaces it with the current time. |
| 422 `invalid_text` | The text is empty or breaks the [text rules](../reference/text-rules.md). |
| 422 `invalid_tags` | More than 10 tags, or a tag outside the pattern. |
| 422 `invalid_panel_id` | `panel_id` isn't 1 to 64 characters without NUL, or has no `dashboard_id`. |
| 422 `unknown_panel` | `panel_id` isn't a panel of the dashboard's latest version. |
| 422 `invalid_request` | An update gives neither `text` nor `tags`. |

## See also

- [Comments, agent requests and versions](review.md#annotations) shows annotations in the dashboard's Activity tab.
- [Activity](activity.md) records each annotation event.
- [CLI](cli.md#annotations) lists the annotation commands.
- [MCP](mcp.md) lists the annotation tools.
