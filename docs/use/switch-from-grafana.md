---
title: Switch from Grafana
description: Move a Grafana team over in order, from connecting a Grafana and importing every dashboard to repairing, checking health, sharing, keeping dashboards in Git and opening old links.
---

Use this page to move a Grafana team over to SlashObserve in the order that works.
Each step leaves the dashboards in a better state for the next one.
The page is for an Admin and their team.

The steps are:

1. [Connect](#connect) the server to a running Grafana.
2. [Import](#import) every dashboard with its folders in one run.
3. [Repair](#repair) the panels whose queries didn't verify.
4. [Check health](#check-health) to find what still returns no data, and what nobody uses.
5. [Share](#share-with-public-links-and-tv-mode) dashboards with people outside the team and on wall screens.
6. [Keep dashboards in Git](#keep-dashboards-in-git) once they are right.
7. [Open old links](#open-old-links) to Grafana dashboards at their new address.

[What maps, what changes, and what waits](#what-maps-what-changes-and-what-waits) compares the two products in one table, and [The API](#the-api) shows how to do every step without the web app.
The screenshots on this page come from an earlier build of the app, so the sidebar and some labels differ from what you see now.
None of them shows the connection form, the import report, or the repair queue.

## Before you start

You need the Admin role to connect and import, and you need to set up one thing on each side:

1. On the server, set `SLASHOBSERVE_SECRET_KEY`, as [Configuration](../reference/configuration.md#stored-secrets) describes.
   The server encrypts each token with a key derived from it, and adding a connection without it fails with `409 secret_key_missing`.
2. In Grafana, create a service account with the Viewer role on the folders that you want to bring over, and create a token for it.

The server only reads from Grafana.
It calls `/api/health`, `/api/folders`, `/api/search`, `/api/datasources`, and `/api/dashboards/uid/UID`, where `UID` is a dashboard's Grafana uid.

The chat page at `/ask` lists the dashboards that you can see below the chat composer, with **Import from Grafana** beside the composer's datasources.

![The chat composer with an Import from Grafana button beside its datasources, above a list of dashboards](images/switch-from-grafana/01-home.png)

## Connect

An Admin stores a Grafana URL and a service-account token once, and the server then imports every dashboard from that Grafana, instead of one file at a time.
Each dashboard goes through the same importer as [Import Grafana dashboards](import-grafana.md), with the same datasource matching, the same report, and one import record per dashboard.

1. Open Settings and select **Grafana connection** in its section list.
   Only Admins see it.
2. Select **Add connection**.
3. In the panel that opens, enter a name for the connection, the Grafana URL, and the service-account token, and select **Add connection**.

The server stores the token encrypted and never shows it again, in the web app or in the API.
The server tests the connection as soon as you save it, and a message says whether the test passed or what failed.
A failed test still keeps the connection, so you can fix it with **Edit** instead of adding it again.

Only a signed-in Admin manages connections, because a connection stores a credential.
A service-account key, the CLI, and MCP can't add, change, test, or remove a connection, and a key that tries gets `403 forbidden`.
An Admin key can still list the connections, read them, and run imports with `observe grafana import`, as [CLI](cli.md#import-from-a-grafana) describes.

### Test a connection again

On the connection, select **Test**.
The outcome names how many top-level folders and dashboards the server found, for example `Connected: 12 top-level folders, 340 dashboards.`
A Grafana that can't be reached or that refuses the token shows a fixed message such as `Grafana refused the token (status 401).`

### Change or delete a connection

In the row's menu, select **Edit** to change the name, the URL, or the token.
To keep the stored token, leave the token field empty.
A new URL needs the token again, so a stored token never reaches another host.
Saving tests the connection again.

Deleting a connection from the same menu keeps the dashboards that it imported.

### Who can connect, and why private hosts are allowed

Only Admins can add, change, test, list, or delete a connection, or start an import from one.
A key needs the Admin role too.
The server never returns the token in the API, never logs it, and sends it only to the host of the connection's URL.

Other outbound fetches, such as news feeds and images, reach only `https` on port 443 and refuse private addresses, as [Outbound access](../operate/outbound-access.md) describes.
A Grafana connection is the one exception.
Its URL can be `http` or `https` on any port, and its host can resolve to a private or loopback address, because Grafana usually runs inside the same network as SlashObserve.
The server never connects to a link-local or cloud metadata address.
Allowing this is safe only because the person who adds the URL is an Admin, who already controls the server's datasources and settings.

The host must still be a domain name, not an IP address, and it must be on the outbound allowlist.
When you manage the list in Settings, adding a connection allows its domain.
When `SLASHOBSERVE_OUTBOUND_DOMAINS` locks the list and doesn't name the domain, the server refuses the connection with `403 outbound_domain_not_allowed`.
Deleting the connection removes that entry again unless something else still uses the host.
Every request to Grafana keeps the outbound timeout and an 8 MiB size cap, and the server never follows a redirect.

## Import

1. On a connection, select **Import**.
2. Select **All folders**, or select **Choose folders** and select the folders that you want.
   A folder brings its subfolders with it, and General stands for the dashboards outside any folder.
3. Check the datasource matches.
   The importer flags a datasource with no match, and dashboards that use it fail until you pick one.
4. Select **Start import**.

While the import runs, the page shows how many dashboards are done out of the total, and how many failed or were skipped.
The page keeps showing the run after a reload.
When the import ends, the page groups the results:

- Failed: the dashboards that couldn't be imported, each with its Grafana uid and the reason.
- Need repair: the dashboards that were imported with unverified or placeholder panels, with their counts and a link to each.
- Imported: the dashboards that imported cleanly.
- Skipped: the dashboards that were already imported at the same Grafana version.

To stop a running import, an Admin selects **Stop import** on its progress card.
The dashboards that it already imported stay.

From a shell, `observe grafana import CONNECTION_ID --all` does the same, as [CLI](cli.md#import-from-a-grafana) describes.

### How datasources are matched

The page lists each Grafana datasource of a type that SlashObserve queries (Prometheus, ClickHouse, Loki, Tempo, Elasticsearch, or OpenSearch) with a choice of your datasources of the same type.
The importer's automatic rules prefill the choice, so the page never offers a datasource of the wrong type.
A datasource whose type has no configured datasource here is listed without a choice, and its panels import as placeholders that say which type is missing.
The page counts datasources of other types in one line, and their panels import as placeholders.

### How an import runs

The server fetches at most 4 dashboards from Grafana at a time and saves them one after another, and a dashboard that fails never stops the run.
A connection runs one import at a time.
Any server can answer the progress of an import, and each connection keeps its last 20 imports.
The connection's last import is the newest finished one.

When a server stops, it hands a running import on, and the next server continues it by skipping the dashboards that were already handled.
An import whose server stops twice ends failed, and when you start it again, it skips what it already imported.

## Repair

The repair queue is the **Imported, not verified** problem filter on the dashboards list, at `/dashboards?kind=imported`.
The old address `/import/repair` opens it too.
The queue lists, in the folders that you can see, every dashboard whose latest version still has unverified panels or variables or placeholder panels.
Editors and Admins can open the queue from **Import from Grafana**, and from the Need repair group of an import's results.

Each row shows the dashboard's folder, its unverified panels and variables, its placeholders, when it was imported, and its latest repair.
A dashboard leaves the list once nothing in it fails.

1. On a row, select **Repair** to queue one revision by the agent on that dashboard.
2. Optional: To queue every listed dashboard in the chosen folder, select **Repair all**.
3. When the revisions finish, open the dashboards, and send a repair again where a panel is still failing.

Every repair uses the following fixed prompt:

```text
Repair every panel and variable listed as unverified so its query runs and returns data; keep every other panel unchanged and never delete an unverified panel.
```

A repair that ran but left failures shows as repaired and still failing, and you can send it again.
The repair skips a dashboard in these cases:

- The dashboard already has a revision queued or running.
- The dashboard has only placeholders, because the agent never edits a placeholder.
  Replace those by hand.

A dashboard has one repair at a time, and it is the run of whoever asked first.
Anyone else who asks while that run is queued or running sees the dashboard skipped as `active`.
There is no limit on how many dashboards one person repairs at once.

From an MCP client, read the dashboard with `get_dashboard`, whose `unverified` list names the failing panels and variables, and fix those panels with `update_panels`.

## Check health

Repair fixes what failed at import time, but a query that runs can still return nothing, and a move is a good time to drop dashboards that nobody opens.
The server checks every dashboard about once a day, and the dashboards list marks each one that has any of the following:

- A panel that fails or returns no data over the last 7 days.
- A variable that resolves to nothing.
- A duplicate title in its folder.
- No opens in 90 days.

After a large import, an Admin can select **Check now** instead of waiting for the hourly run, and an Editor can select **Repair** on a row to queue the agent on its failing panels.
Delete or merge the duplicates and the unopened dashboards before the next step, so nobody shares or commits them.
For the rules and the API, see [Dashboard health](dashboard-health.md).

![The dashboards list with a Health column that marks some dashboards as failing a query and others as Healthy, a Problem filter and Run now above the list](images/switch-from-grafana/05-health.png)

## Share with public links and TV mode

Grafana's public dashboards and kiosk mode have counterparts here.

![A dashboard with stat and time series panels, the Share button in its top row and the Activity pane with comments and a saved version beside the panels](images/switch-from-grafana/06-shop-overview.png)

### Give someone without an account a public link

A [public link](public-links.md) lets someone without an account, such as a vendor or a status screen, open one dashboard at `/p/TOKEN`.

1. Open the dashboard and select **Share**.
   You need to manage the dashboard's folder.
2. Create the link, choose whether viewers can change the variables, and, optionally, set an expiry.
3. Send the `/p/TOKEN` address.
   You can revoke the link from the same pane at any time.

A public view runs only that dashboard's saved queries and never shows query text, annotations, comments, or the agent.
A dashboard in My Dashboards, or one whose queries read the viewer's identity, can't have a link.
[Public links](public-links.md#dashboards-that-cannot-have-a-link) lists the cases.

### Show a dashboard on a wall screen

TV mode shows a dashboard full screen without the top row, the variables bar, the links, or the activity card, and Esc leaves it.
To use it, add the following parameters to the dashboard's address:

- `kiosk=true` starts TV mode.
- `cycle=rows` scrolls through the dashboard's rows.
- `cycle=folder` moves through the dashboards in its folder, which takes the place of a Grafana playlist.
- `interval=SECONDS` sets the pace, 60 by default.

For more information, see [Show it on a wall](public-links.md#show-it-on-a-wall).

## Keep dashboards in Git

Once a folder is right, export it and commit the files, so a change goes through review like code.
The following commands export a folder and apply it back:

```sh
observe dashboards export Payments --dir dashboards
observe dashboards apply --dir dashboards
```

Apply saves each file into the dashboard that it came from, adopts a dashboard with the same title in the folder, and never deletes one, so a CI job can run it on every merge.
It takes the place of Grafana's provisioning files when you would rather not mount a directory on the server.
The server's own [provisioning directory](../operate/provisioning.md) reads the same layout.
For the layout, the matching rule, and a GitHub Actions workflow, see [Dashboards as code](dashboards-as-code.md).

## Open old links

A Grafana dashboard link keeps working with its host changed to SlashObserve's.
The address `/d/GRAFANA_UID/SLUG` redirects with `302 Found` to `/d/ID` of the imported dashboard, keeping the slug and the query string, as [Old addresses](web.md#old-addresses) describes.

The `GET /api/v1/grafana/resolve/{uid}` request answers the `dashboard_id` and the web `url` of the dashboard that was imported from a Grafana uid.
Any signed-in person can call it, and a uid whose dashboard is in a folder that they can't see answers `404`, like a uid that nobody imported.

## The API

Everything in the Grafana connection section is also in the HTTP API for Admins, and so is the repair queue for Editors and Admins.
A key reads connections and runs imports, but only a signed-in Admin changes a connection.
The health list and apply have their own APIs, described in [Dashboard health](dashboard-health.md#api) and [Dashboards as code](dashboards-as-code.md#api).

### Manage connections

Creating, changing, testing, and deleting a connection need a signed-in Admin session, and a service-account key gets `403 forbidden`.
Creating a connection takes `name`, `url`, and `token`.
The answer is `201` with the connection, its `id`, and a `Location` header.

The following table lists the requests for a connection.

| Request | What it does |
| --- | --- |
| `GET /api/v1/grafana` | Lists the connections, oldest first, never with a token, with `limit` (1 to 250), `offset` or `cursor`, and a `total_count`. |
| `GET /api/v1/grafana/{id}` | Reads one connection. |
| `PATCH /api/v1/grafana/{id}` | Changes `name`, `url`, or `token`. A new `url` needs `token` in the same request, and a change to either clears `last_test`. |
| `DELETE /api/v1/grafana/{id}` | Deletes the connection and its stored token, and answers `204`. The dashboards that it imported stay. |
| `POST /api/v1/grafana/{id}/test` | Reads Grafana's health, its top-level folders, and the first page of its dashboards, and stores the outcome in `last_test`. |

A test of a Grafana that can't be reached or that refuses the token still answers `200`, with `last_test.ok` false.
Every connection also carries `test.state`, which is `untested` while `last_test` is null, `failing`, or `ok`.
A `failing` test names who can fix it in `test.failure_kind`:

- `transient`: Grafana didn't answer, or answered 429 or 5xx, so test again.
- `credentials`: Grafana refused the token.
- `configuration`: the URL, the outbound allowlist, or what answers at the address.
- `unsupported`: an answer that the server can't take.
- `unknown`: none of the above.

The name is 1 to 100 characters, the URL is at most 2048 bytes, and the token is at most 4096 bytes.
The URL needs a domain name and no user info, query, or fragment.

### Match datasources and list folders

The `GET /api/v1/grafana/{id}/datasources` request lists Grafana's datasources, sorted by name.
Each one has the following fields:

- `matched_uid`, which names the datasource of yours that it matches by the importer's automatic rules.
- `kind`, the type of yours that it maps to (`prometheus`, `clickhouse`, `loki`, `tempo`, `elasticsearch`, or `opensearch`).
- `candidates`, the uids of your datasources of that kind, which are the only mapping targets that an import keeps.

Read the fields as follows:

- A null `matched_uid` means the datasource needs a mapping.
- A datasource of a type that SlashObserve doesn't query has a null `kind`, and its panels import as placeholders.
- A `kind` with empty `candidates` means that no datasource of that type is configured here.
  It needs no mapping, and its panels import as placeholders.

Give the open matches in the `mapping` of the import, keyed by the Grafana datasource uid or name.
Alternatively, add the Grafana uid to `grafanaUids` in the [datasources file](../reference/datasources-file.md) so every later import matches it too.
An import ignores a mapping entry that a dashboard doesn't use, for that dashboard.

The `GET /api/v1/grafana/{id}/folders` request lists Grafana's folders, sorted by title, with how many dashboards each holds.
It answers an object with every folder in `folders`, a `next_cursor` that is always null and a `total_count`, so one request reads them all.
The value `general` stands for the dashboards outside any folder.

### Start, follow, and stop an import

Start the import with every folder, or with the folders that you choose (each with its subfolders).
The following example imports every folder:

```sh
curl -X POST "$SERVER/api/v1/grafana/$ID/imports" -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"folders":"all","mapping":{"Prometheus EU":"prom-eu"}}'
```

Set `SERVER` to the address of your server, `ID` to the connection's id, and `OBSERVE_TOKEN` to a service-account key with the Admin role.
The `mapping` value maps the Grafana datasource name `Prometheus EU` to your datasource uid `prom-eu`.

The answer is `202` with a `Location` header, `/api/v1/grafana/{id}/imports/{sync_id}`.
The `folders` value is `"all"` or 1 to 1000 Grafana folder uids, and `mapping` has at most 200 entries.

The following table lists the requests to follow and stop an import.

| Request | What it does |
| --- | --- |
| `GET /api/v1/grafana/{id}/imports/{sync_id}` | Follows `total`, `done`, `failed`, and `skipped`, and the `results` with each dashboard's uid, title, outcome, dashboard id, unverified and placeholder panel counts, and error. |
| `POST /api/v1/grafana/{id}/imports/{sync_id}/cancel` | Stops a running import. It ends `canceled` at once, and the dashboards that it already imported stay. A dashboard that is being saved at that moment might still be saved. |

The connection's `last_sync` keeps the summary of the last finished run.
A second start while one runs answers `409 import_running`, and canceling an import that isn't running answers `409 invalid_transition`.
The `allowed_actions` value on an import is `cancel` while it runs.

### Fetch a dashboard from its link

The `POST /api/v1/grafana/link` request takes a Grafana dashboard link as `url`, fetches the dashboard through the stored connection whose address the link is under, and returns it as `json`.
The `POST /api/v1/imports` request takes that value as it is.
It needs an Admin, and [Import Grafana dashboards](import-grafana.md) lists its answers.

### Read and queue repairs

The `GET /api/v1/repairs` request lists every dashboard, in folders that you can see, whose latest version still has unverified panels or variables or placeholder panels, most recently updated first.
It shows their counts, when each was imported, and its latest repair.
Editors and Admins can call it.
The `folder_id` parameter limits the list to one folder, and a folder that you can't see returns 404 `not_found`.
The `limit` parameter is 1 to 100, 50 by default, and `cursor` reads the next page.
A dashboard leaves the list once nothing in it fails.

The `POST /api/v1/repairs` request queues the agent on the dashboards that you name in `dashboard_ids` (1 to 100), or on every listed dashboard with `all`.
The following example queues every listed dashboard in one folder:

```sh
curl -X POST "$SERVER/api/v1/repairs" -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"all":true,"folder_id":"FOLDER_ID"}'
```

Replace `FOLDER_ID` with the folder's id.
The `folder_id` field works only with `all`.
Each dashboard gets one ordinary revision with the prompt shown under [Repair](#repair).
The answer is `202` with the `queued` request ids and the `skipped` dashboards, each with a reason.
Without a configured model provider, the call returns 503 `agent_unavailable`.

## Reference

### What maps, what changes, and what waits

The following table compares Grafana with SlashObserve.
The last column says whether the feature maps, changes, or waits.

| In Grafana | Here | Status |
| --- | --- | --- |
| Folders, nested folders | Folders keep their Grafana titles, and a nested folder becomes one folder titled `Parent / Child`. The import creates a missing folder, and reuses an existing one with the same title, in any case. | Maps |
| Dashboards outside any folder | General, not your own My Dashboards. | Maps |
| Tags and dashboard links | Imported with the dashboard, as they are for a single import. | Maps |
| Dashboard uid and version | Kept on the import record as `grafana_uid` and the Grafana `version`, so old links resolve. | Maps |
| A dashboard changed in Grafana after the import | Run the import again. The import saves a dashboard whose Grafana `version` is newer as a new version of the same dashboard, and skips the others. A new version runs every query like any later save, so the import reports a dashboard whose queries now fail as failed, and it keeps its last version. | Changes |
| A folder titled `My Dashboards` | Lands in the importing Admin's own My Dashboards, because that title names the default folder here. To keep it shared, rename it in Grafana before the import. | Changes |
| A dashboard imported from a file earlier | Holds its Grafana uid, since only the first import of a uid holds it, so the run updates that dashboard instead of making a copy. | Changes |
| Panels whose queries fail | Imported as unverified, then repaired by the agent from the dashboards list or the dashboard. | Changes |
| Public dashboards | [Public links](public-links.md) from the Share pane. | Changes |
| Kiosk mode and playlists | TV mode, which cycles through a dashboard's rows or a folder's dashboards. Playlists themselves stay in Grafana. | Changes |
| Provisioning files | The server's provisioning directory, or `observe dashboards apply` from Git. | Changes |
| Alerting rules, contact points, and silences | Not imported, and there is no replacement here. Keep Grafana alerting, or Prometheus rules with Alertmanager. An alert list panel over a Prometheus `ALERTS` query imports as a list, and any other alert list as a placeholder. | Waits |
| Library panels and plugin panels | A library panel imports as a normal panel when the export carries its definition, and as a placeholder when it doesn't. A plugin panel imports as a placeholder. Each dashboard holds its own copy of a panel, and there is no plugin mechanism. | Waits |
| Dashboard snapshots, embedded panels, and scheduled reports | Not built. A public link always shows the latest version and can't be framed in another page, and nothing emails a dashboard on a schedule. | Waits |
| Datasource permissions | Every signed-in person can query every datasource in the [datasources file](../reference/datasources-file.md). | Waits |
| Users, teams, and folder permissions | Stay in Grafana. After the import, set [folder permissions](../teams/folders.md) here. | Waits |

### Reasons a repair skips a dashboard

The following table lists the reasons.

| Reason | Meaning |
| --- | --- |
| `active` | A revision is already queued or running on the dashboard. |
| `nothing_to_repair` | It holds only placeholders, which the agent never edits. |
| `not_found` | It doesn't exist, or it is in a folder that you can't see. |
| `forbidden_role` | You can see it but not edit it. |
| `provisioned` | It is a starter dashboard that the server keeps current with each release. Duplicate it to repair a copy. |

### Answers of the Grafana API

The following table lists the error answers.

| Answer | When |
| --- | --- |
| `403 forbidden_role` | The caller isn't an Admin. |
| `403 outbound_domain_not_allowed` | `SLASHOBSERVE_OUTBOUND_DOMAINS` is set and doesn't name the host, or an Admin removed the host from the allowlist. |
| `409 secret_key_missing` | `SLASHOBSERVE_SECRET_KEY` isn't set. |
| `409 token_unreadable` | The server can't read the stored token with its key. |
| `409 import_running` | An import from this connection is already running. |
| `409 invalid_transition` | The import isn't running, so it can't be stopped. |
| `422 too_many_domains` | The host isn't allowed yet, and 100 outbound domains are already allowed. |
| `502 grafana_unavailable` | Grafana couldn't be reached, refused the token, or gave an answer that the server can't read. |

## See also

- [Import Grafana dashboards](import-grafana.md) imports one dashboard and explains the report.
- [Dashboard health](dashboard-health.md) lists the dashboards that still have problems.
- [Public links and TV mode](public-links.md) shares dashboards outside the team.
- [Dashboards as code](dashboards-as-code.md) keeps dashboards in Git.
