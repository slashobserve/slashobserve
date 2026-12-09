---
title: Provisioning
description: Keep dashboards as ObserveSpec files in a directory, for example a git checkout, and let the server turn each file into a dashboard at startup and whenever the file changes.
---

This page helps an operator keep dashboards as ObserveSpec files in a directory, for example a git checkout, and have the server turn each file into a dashboard at startup and whenever the file changes.
You can then review changes to dashboards like code, without anyone selecting **Save**.

## Before you start

Make sure you have:

- A directory that the server can read, holding one [ObserveSpec](../concepts/observespec.md) JSON file for each dashboard.
- Access to the server's environment, to set `SLASHOBSERVE_PROVISION_DIR` and restart.
- The Admin role or an Admin service-account key, to read the provisioning status.

## Provision a directory

1. Put the ObserveSpec files in the directory.
   A file directly in the directory goes to General, and a file in a subdirectory goes to a folder, as in this example:

   ```text
   /provision
     overview.json            -> General
     shop/checkout.json       -> folder "shop"
     shop/payments/api.json   -> folder "shop"
   ```

2. Set `SLASHOBSERVE_PROVISION_DIR` to the directory and start the server.
   When the setting is unset, provisioning is off.
3. As an Admin, read the status.
   Replace `OBSERVE_TOKEN` with an Admin service-account key:

   ```sh
   curl -fsS -H "Authorization: Bearer $OBSERVE_TOKEN" http://localhost:8080/api/v1/provision
   ```

   The response lists each file that became a dashboard under `dashboards`, and each file that didn't under `errors`; [the API](#api) shows the body.
4. Change a file, or run `git pull` in the directory.
   The server checks the directory every 30 seconds, comparing each file's path, size, and modification time, so the dashboard changes within half a minute.
   To read the directory at once, run `POST /api/v1/provision/run`.

The server reads the directory once at startup and then keeps checking it.
With several servers, one provisions at a time under a Postgres lock, and the others then find each file already saved.
Behind a transaction-mode pooler, the lock needs `SLASHOBSERVE_DATABASE_DIRECT_URL`; see [Behind a connection pooler](production.md#behind-a-connection-pooler).

## Provision each workspace from its own folder

A workspace has a slug, and `SLASHOBSERVE_PROVISION_DIR/SLUG/` holds the files of that workspace.
In this example, the workspace `acme` has its own folder:

```text
/provision
  overview.json              -> General of the first workspace
  acme/
    datasources.yaml         -> datasources of the workspace "acme"
    service-accounts.yaml    -> service accounts of "acme"
    mcp-sources.yaml         -> MCP sources of "acme"
    model-providers.yaml     -> model providers of "acme"
    orders.json              -> General of "acme"
    shop/checkout.json       -> folder "shop" of "acme"
```

The workspace folders follow these rules:

- The first workspace reads only the top-level files: the dashboards directly in `SLASHOBSERVE_PROVISION_DIR`, and the files that `SLASHOBSERVE_DATASOURCES_FILE`, `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE`, `SLASHOBSERVE_MCP_SOURCES_FILE`, and `SLASHOBSERVE_MODEL_PROVIDERS_FILE` name.
  A server with one workspace behaves exactly as before.
- Every other workspace that the server serves reads only its own folder.
  The files have the same formats as the files of the four settings, and a missing file or folder provisions nothing.
  If a file doesn't parse, the server stops at start with a message that names its path.
- The first workspace doesn't read a folder named for the slug of a workspace that the server serves.
  A folder named for a slug that no workspace has is an ordinary folder of the first workspace.
- A datasource, service account, MCP source, model provider, or dashboard goes into its own workspace only, and a uid or name can repeat in two workspaces.
  Datasources from the top-level file belong to the server and stay visible to every workspace, as they are today.
  A datasource from a workspace folder is visible and queryable in that workspace only, and shows as provisioned, so the app doesn't change or remove it.
- The status and run endpoints under `/api/v1/provision` answer for the workspace of the request, and `dir` is its folder.
- A workspace's dashboards at the top of its folder go to its General folder, which the workspace must already have.

## Provision model providers

To keep a workspace's [model providers](models-and-providers.md) in version control, set `SLASHOBSERVE_MODEL_PROVIDERS_FILE` to a YAML file, or put `model-providers.yaml` in the workspace's folder.
This example has one provider:

```yaml
modelProviders:
  - uid: vllm
    kind: openai_compatible
    label: Local vLLM
    baseUrl: http://vllm.internal.example.com:8000/v1
    models: [llama-3.3-70b, qwen3-32b]
    defaultEffort: high
    secretEnv: SLASHOBSERVE_VLLM_KEY
```

The file follows these rules:

- `uid`, `kind`, and `label` are required.
  `models` is optional because the server [fetches](models-and-providers.md#fetched-model-lists) the provider's own list.
  The other fields follow the rules of a provider that you add in the app, for the kind.
  `uid` is yours: it is 1 to 40 characters, starts with a letter or digit, and holds only letters, digits, dashes, or underscores (`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`), and it is how the file tells an entry from the one before it.
  The server derives the stored provider UID, the `prov-` ID that starts a model ID, from it, so the same `uid` gives the same model IDs on every restart and in every workspace.
- The file never holds a key.
  Name an environment variable with `secretEnv`, whose name starts with `SLASHOBSERVE_`, or a file with `secretFile`.
  If an entry has an unknown field, such as `apiKey`, the server stops at start.
  The `anthropic` and `openai` kinds need a key, and `openai_compatible` can go without one.
- The server seals the key with the workspace's data key, exactly as it does for a key that you enter in the app, and never returns, logs, or audits it.
- A provider from the file shows `provisioned: true` in the API and "Set by the model providers file" in **Settings**, **Agents and models**.
  The app, the API, and the CLI refuse to change or remove the provider, and return `409 provisioned`.
  Edit the file instead.
- Removing an entry deletes its provider and key at the next start, even while a saved agent names it.
  A run or agent that names a removed provider fails with the plain reason of any removed provider.
- The server fetches the list of a provider from the file like any other, and an Admin can hide its fetched models in **Settings**, **Agents and models**; the file doesn't hold the hidden models.
- Dropping a model from an entry's `models` applies the same way, even while a saved agent, a queued run, or a queued chat turn names it.
  The server logs one warning at start for each dropped model that saved agents still name, with the provider uid, the model, and how many agents and triggers name it.
- When a key changes in the file's environment variable or key file, the server seals the new value at the next start.
  Nothing reloads a running server.
- A bad entry stops the server at start, with a message that names the file and the entry.
  These cases also stop the server at start:
  - A `baseUrl` that the app would refuse: a host off a locked [outbound allowlist](outbound-access.md), or an address with no domain name on one.
  - A label or uid that a provider added in the app already holds.
  - A key without `SLASHOBSERVE_SECRET_KEY`.
  - A file with entries on a server with no `SLASHOBSERVE_LLM_PROVIDER`.
- The file doesn't touch the [outbound allowlist](outbound-access.md).
  Allow the provider's domain yourself, or a run that claims the provider fails with `is not on the outbound allowlist`.

## Choose the folder of a dashboard

Each file whose name ends in `.json` is one dashboard.
A subdirectory names a folder, which the server creates when no folder has that title.
Only the first subdirectory counts: `team/payments/api.json` goes to the `team` folder, because folders are flat.

A directory name can't hold `/`, so you write a folder title with escapes:

- Write `%` as `%25`.
- Write `/` as `%2F`.
- Write `\` as `%5C`.
- Write a leading `.` as `%2E`.

Nothing else changes, so the directory `Team %2F Payments` is the folder `Team / Payments`.

A subdirectory named General or My Dashboards, or one whose name isn't a valid folder title, puts its files in General.
The server skips files and directories whose names start with `.`, so it never reads `.git`, and it ignores files with other extensions.

A file can be a symbolic link, relative as in a Kubernetes ConfigMap mount or absolute, only when it points to a file inside the provisioning directory.
The server doesn't read a link that leaves the directory, and the link shows as a failed file.
The server skips a file that isn't a regular file.

## Change a dashboard

To change a dashboard, edit its file.
For every file, the server hashes its content and compares the hash with the content that it last saved for that path:

- A new path becomes a new dashboard at version 1.
- An unchanged file saves nothing, so a restart or a repeated run adds no version.
- A changed file adds exactly one version on top of the dashboard's latest version, with the summary `Provisioned from PATH`, where `PATH` is the file's path.

The file's content replaces an edit that someone made in the app since then, and the edit stays in the version history.
The `Provisioning` account authors the versions, and their origin is `api`.
Dashboards provisioned from files are ordinary dashboards: people can edit, move, and comment on them, and a change to the file adds a version again.

### Edits made in the app

A dashboard read tells an editor where the dashboard comes from, so a later replacement doesn't come as a surprise:

- `GET /api/v1/dashboards/{id}`, each item of `GET /api/v1/dashboards`, `get_dashboard`, `list_dashboards`, and `observe dashboards show` return `managed_by`:
  - `file` for a dashboard bound to a provisioning file.
  - `apply` for a dashboard that `observe dashboards apply` wrote.
  - `starter` for a [starter dashboard](#starter-dashboards).
  - `workspace` for every other dashboard.
- The web app shows a note on a `file` or `apply` dashboard, where an edit starts: in the panel editor and above the prompt.
- A save to a `file` dashboard works, and its response carries a `warning` that a change to the file replaces the edit.
  A save to an `apply` dashboard carries a `warning` that applying its file again after the file changes replaces the edit.
  A restore, a proposal merge, and an update from a Grafana file write the dashboard too, so their responses carry the same `warning`.
  Over MCP, these are `update_dashboard`, `update_panels`, `restore_dashboard_version`, `merge_proposal`, `import_grafana_dashboard` with its `update_dashboard` argument, and the save at the end of an agent build.
  The CLI prints the warning on stderr after `observe dashboards panels`, `observe dashboards restore`, `observe proposals merge`, and `observe import --update`.
- When the file changes and its content replaces a version that `Provisioning` didn't save, the `dashboard.version_created` event of the new version has `replaced_version`, the number of the version that it replaced.
  An apply that replaces a version that no apply saved records the same field.
  `observe activity` prints the event as `saved version 5 of "Checkout" from its file, replacing version 4`.
  To get the edit back, restore that version from the dashboard's history, and then move the edit into the file.

The warning and the note don't say that a replacement is coming, because the server doesn't know whether the file will change.
A dashboard stays at `managed_by: file` after you remove its file from the directory and after you turn off provisioning, and its warning then describes a file that no longer writes it.

A save checks the file the way every save is checked: the Spec must be valid and every panel and variable query must run.
Unlike a Grafana import, the server never saves a provisioned file with failing queries.

The server knows a file by its path relative to the directory.
So renaming or moving a file is a new file: it becomes a new dashboard, and the dashboard of the old path stays.

## Remove a dashboard

To remove a dashboard, delete it in the app.
Provisioning never deletes a dashboard.
If you remove a file from the directory, its dashboard stays, and the server logs `a provisioned file is gone; its dashboard stays` once.
That dashboard still reads `managed_by: file`.

If you delete a provisioned dashboard while its file is still in the directory, the dashboard comes back as a new dashboard the next time the server reads the file.
That happens at startup, after a file in the directory changes, or on a manual run.

## Fix a file that fails

A file that can't be read, doesn't parse, or has failing queries doesn't stop the others.
The server logs `provisioning a file failed` at WARN with the file's `path` and an `error_code`, once until the message changes, and keeps the message for the API:

- The API lists a file that never became a dashboard under `errors`.
- A file whose dashboard exists but whose new content failed keeps its dashboard at the last saved version, and the message is the entry's `last_error`.

While a file is failing, the server tries it again every 30 seconds, so a dashboard whose datasource wasn't up at startup appears once its queries answer.
A fixed file clears its error on the next run, and the server clears the error of a file that you removed from the directory too.

[Error codes](#error-codes) lists what each message means.

## Choose between provisioning and apply

Provisioning reads a directory on the server's own disk, saves as the `Provisioning` account, and needs no key.
[`observe dashboards apply`](../use/dashboards-as-code.md) sends files from anywhere, such as a CI job, saves as the key's account with the summary `Applied from PATH`, and follows the same directory layout.

The two keep separate records, so one dashboard belongs to at most one of them.
Apply refuses a dashboard that came from the provisioning directory with 409 `provisioned`, because a change to the server's file would replace what apply saved.
Change that file instead.

The following table compares the two:

| | Provisioning | Apply |
| --- | --- | --- |
| Where the files are | `SLASHOBSERVE_PROVISION_DIR` on the server | Anywhere the CLI runs |
| Who saves | The `Provisioning` account | The key or person running it, with their folder access |
| When | At startup and within 30 seconds of a change | When the command runs |
| A renamed file | Becomes a new dashboard | Adopts the dashboard with the same title in the folder |
| A removed file | Its dashboard stays | Its dashboard stays |

## Provision on the demo and on Kubernetes

The [demo](demo.md) mounts `deploy/compose/dashboards/Demo` read-only at `/provision/Demo` and sets `SLASHOBSERVE_PROVISION_DIR=/provision`.
If you put a Spec file there, it appears in the Demo folder within 30 seconds.
The directory holds `astronomy-overview.json`, the Astronomy Shop overview.
The demo doesn't load the internals dashboard, because its Prometheus doesn't scrape the server; [Observe SlashObserve](observe-slashobserve.md) describes `SlashObserve/internals.json`.

The Helm chart mounts one ConfigMap per folder into its provisioning directory; see [Run on Kubernetes](kubernetes.md#provision-dashboards).

## Reference

### API

Both endpoints are for Admins only.

`GET /api/v1/provision` returns the status:

```json
{
  "dir": "/provision",
  "dashboards": [
    {
      "path": "shop/checkout.json",
      "dashboard_id": "0a1b2c3d-0000-4000-8000-000000000001",
      "folder": "shop",
      "updated_at": "2026-11-06T09:30:00Z",
      "last_error": null
    }
  ],
  "errors": [
    {
      "path": "broken.json",
      "message": "the file cannot be read",
      "seen_at": "2026-11-06T09:30:00Z"
    }
  ]
}
```

`dir` is null when provisioning is off; the lists stay readable.

`POST /api/v1/provision/run` reads the directory now and returns the same body.
It returns 409 `provisioning_off` when `SLASHOBSERVE_PROVISION_DIR` is unset, and 500 `provision_dir_unreadable` when the server can't read the directory.

### Error codes

The following table lists the codes:

| `error_code` | Message in the status | Meaning |
| --- | --- | --- |
| `file_unreadable` | The file cannot be read. | The server can't open the file. |
| `invalid_spec` | The spec is invalid, followed by each path and problem. | The file doesn't parse as a valid Spec, or a query fails. |
| `version_conflict` | The dashboard got a newer version while the file was saved; the next run saves it again. | Someone saved the dashboard while the server was saving the file. |
| `forbidden` | The provisioning account cannot save into this folder or dashboard. | The folder or dashboard is out of the account's reach. |
| `restricted_content` | This dashboard reads the datasource, named by its uid in quotes, which only Admins can query; save it in a folder only Admins can read. | The file's folder isn't one that only Admins can read; see [Who can query a datasource](../reference/datasources-file.md#who-can-query-a-datasource). |
| `internal` | The save failed; the server log has the cause. | Any other failure, including a link that leaves the directory. |

The server cuts a message at 2048 bytes.

### Starter dashboards

The starter dashboards in the Audit folder are the exception to the rules above.
The server provisions them itself, so they are read-only and the server refuses a change with 409 `provisioned`.
[Audit trail](audit.md) says what they show.

The starters follow these rules:

- At every start, the server adds one version to each starter whose shipped content differs from what the server stores, with the summary `Updated to this release`.
  The server leaves an unchanged starter alone, and several servers that start together add the version once.
- The server records each such change as `provision.apply`, and the threads, pins, and view counts of the starter stay.
- The server keeps a starter that someone edited before this behavior existed as a separate dashboard named `TITLE (your copy)`, and the starter takes the shipped content.
  The server saves the copy and the new version together, so a failed update leaves no copy and the next start tries again.
- A starter that you delete comes back at the next start, while the Audit folder exists.
  An Admin who wants a changed starter duplicates it, and the copy is ordinary.
- A starter doesn't list a panel that returned no data as unverified, because the audit starters can be empty on a fresh install.
  Its copy lists the panel like any dashboard.

## See also

- [Observe SlashObserve](observe-slashobserve.md) is a provisioned dashboard that you can add.
- [Run on Kubernetes](kubernetes.md#provision-dashboards) provisions dashboards with the chart.
- [ObserveSpec](../concepts/observespec.md) describes the file format.
- [Configuration](../reference/configuration.md#dashboard-provisioning) lists the provisioning settings.
