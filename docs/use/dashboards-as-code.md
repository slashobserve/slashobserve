---
title: Dashboards as code
description: Export a folder's dashboards to ObserveSpec files, keep them in Git, and apply them back from your machine or a CI job.
---

A dashboard is an [ObserveSpec](../concepts/observespec.md) JSON document, so a folder of dashboards fits in a Git repository as a folder of files.
The `observe dashboards export` command writes a folder's dashboards to files, and the `observe dashboards apply` command saves the files back as dashboards.
Both commands are part of the [CLI](cli.md), and both act with the folder access of the person or key that runs them.
Use this page to keep your team's dashboards in Git and apply them from a laptop or a CI job.

## Before you start

Make sure you have the following:

- The [CLI](cli.md), installed and [signed in](cli.md#sign-in).
- To export, the Viewer role or higher.
- To apply, the Editor role and edit access to the folder.
- For a CI job, a service-account key with the Editor role.
  [Apply from GitHub Actions](#apply-from-github-actions) shows how to use it.

## Export a folder to files

1. Sign in to the CLI, as [Sign in](cli.md#sign-in) describes.
2. Run the export command with the folder's id or title.
   The title match ignores case.

   ```sh
   observe dashboards export FOLDER --dir dashboards
   ```

   Replace `FOLDER` with the folder's id or title.
   The `--dir` flag names the directory to write into, and it defaults to the current directory.
   The command prints one row per file, with the file, the dashboard id, and the title:

   ```text
   FILE                       DASHBOARD                             TITLE
   Payments/api-latency.json  3f2a...                               API latency
   Payments/checkout.json     9c41...                               Checkout
   ```

3. Commit the `dashboards` directory to Git.

Export writes the latest version of every dashboard in the folder that you can see.
Each file holds the Spec as indented JSON with a final newline, so a change shows as a small diff.
If you run export again, it overwrites the files in place and leaves a file alone when its dashboard was deleted.
To print the rows as a JSON array, add `--json`.
If more than one folder has the title, pass the folder id.

Export always writes into a folder directory, including for General.
[The directory layout](#the-directory-layout) shows the structure.

## Apply a directory

1. Run apply with the directory:

   ```sh
   observe dashboards apply --dir dashboards
   ```

2. Check the outcome of each file in the table.
   Each file has one row, and the outcome is `created`, `updated`, `unchanged`, or `failed`.

   ```text
   FILE                       OUTCOME    DASHBOARD  VERSION  MESSAGE
   Payments/checkout.json     updated    9c41...    4
   Payments/api-latency.json  unchanged  3f2a...    2
   ```

Apply sends each `.json` file to the server, one at a time.
Each save gets the summary `Applied from PATH` in the dashboard's history, where `PATH` is the file's path.
A file whose Spec matches the latest version saves nothing and shows `unchanged`, so applying the same directory twice adds no versions.
Apply never deletes a dashboard: if you remove a file, its dashboard stays in place.

If you export a folder and apply it back, apply adopts each dashboard instead of copying it.
[How apply finds the dashboard](#how-apply-finds-the-dashboard) has the rules.

If someone edits a dashboard in the web app after an apply, the next apply of its file overwrites the edit, but only once the file has changed.
The old version stays in the dashboard's history.
The dashboard's `managed_by` field is `apply`, the web app shows a note where an edit starts, and a save to the dashboard answers with a `warning` that says the same.
When an apply replaces a version that no apply saved, the new version's `dashboard.version_created` event has `replaced_version`, and `observe activity` prints it.
Every save runs the same checks as a save in the web app, so a file whose queries fail or return no data fails, and the error names the panels.

When any file fails, apply still sends the other files and then exits with code 1 and the message `N of TOTAL files failed`.
[Why a file fails](#why-a-file-fails) lists the codes.

## Write a file by hand

Two commands help you write a file without a server.
The `observe dashboards sample` command prints a complete example Spec.
The `observe dashboards schema` command prints the JSON Schema that every file must satisfy, so an editor or a CI step can validate a file before you apply it.
Both commands are part of the CLI, so their output matches the Spec that your version of `observe` writes.

To start a file from the example, run the following command:

```sh
observe dashboards sample > dashboards/checkout.json
```

## Apply from GitHub Actions

1. Create a service-account key with the Editor role.
   A key with the Viewer or Commenter role can't save.
2. Save the key as a repository secret named `OBSERVE_TOKEN`.
3. Add a workflow that applies the `dashboards` directory on every push to `main`:

   ```yaml
   name: Apply dashboards
   on:
     push:
       branches: [main]
       paths: ["dashboards/**"]
   jobs:
     apply:
       runs-on: ubuntu-latest
       steps:
         - uses: actions/checkout@v7
         - name: Install observe
           run: curl -fsSL https://raw.githubusercontent.com/slashobserve/slashobserve/main/install.sh | OBSERVE_INSTALL_DIR="$HOME/.local/bin" sh
         - name: Apply
           env:
             OBSERVE_SERVER: https://observe.example.com
             OBSERVE_TOKEN: ${{ secrets.OBSERVE_TOKEN }}
           run: observe dashboards apply --dir dashboards
   ```

   Replace `https://observe.example.com` with the address that you open in the browser.

To pin a release, set `OBSERVE_VERSION` in the install step.
The job fails when any file fails, and its log shows the table with the message for each failed file.

A key can save only where its role and folder access allow an edit.
A key matches no folder entry, so a restricted folder is out of reach unless the key's account is an Admin or created the folder.
For details, see [Service-account keys](../operate/service-account-keys.md).

## Reference

### The directory layout

The following example shows a directory that apply and export read and write:

```text
dashboards/
  checkout.json
  Payments/
    api-latency.json
    checkout.json
  Team %2F Ops/
    on-call.json
```

The layout follows these rules:

- A file directly in the directory belongs to General.
- A file in a subdirectory belongs to the folder that the directory names.
- The directory name is the folder title with `%` written as `%25`, `/` as `%2F`, `\` as `%5C`, and a leading `.` as `%2E`.
  `Team / Ops` becomes `Team %2F Ops`, so any title survives a round trip.
- Export refuses to write a file outside `--dir`, so a folder titled `..` can't reach a parent directory.
- Apply skips files and directories whose names start with `.`.
- A path with more than one directory level, such as `Ops/nested/deep.json`, is sent, and the server refuses it as an invalid path, so its row shows `failed`.
- The server's [provisioning directory](../operate/provisioning.md) uses the same layout.

### File names on export

A dashboard that was applied from a file keeps that file name on export.
Any other dashboard is named after its title in lowercase words joined by `-`, such as `api-latency.json`, or `dashboard.json` for a title with no letters or digits.
When two dashboards in the folder would get the same name, the one with the lower id keeps it, and the others get `-2`, `-3`, and so on.

### How apply finds the dashboard

The server finds the dashboard for each file in this order:

1. The dashboard last applied from the same path.
2. Otherwise, the one dashboard in the file's folder whose title matches the Spec's `title`, ignoring case.
   Apply adopts it and remembers the path from then on.
3. Otherwise, a new dashboard, in a new folder if the folder doesn't exist yet.

### Why a file fails

The following table lists the codes that a failed file shows.

| Code | Meaning |
| --- | --- |
| `invalid_json` | The file isn't JSON. The CLI refuses it before sending. |
| `file_unreadable` | The CLI can't read the file. |
| `invalid_spec` | The Spec fails its checks, and the error names the failing panels. |
| `ambiguous` | The folder holds more than one dashboard with the title. |
| `provisioned` | The dashboard comes from the server's provisioning directory. |
| `version_conflict` | The dashboard got a newer version during the apply. Apply again. |
| `folder_exists` | The folder exists, but you can't see it. |
| `restricted_content` | The Spec reads a datasource that only Admins can query, and the folder is open to others. |
| `forbidden_role` | You can't edit the folder or the dashboard. |
| `not_found` | The dashboard or its folder no longer exists. |
| `invalid_request` | The path is outside the layout. |

The following notes explain how to respond to some codes:

- For `ambiguous`, rename one of the dashboards, or apply the file under the path that it was applied from.
- For `provisioned`, change the provisioning file instead.
- `folder_exists` is the same answer as creating a folder with that name, so apply never says what the folder holds.
  Apply also never files the dashboard anywhere else.
- A folder that you can see but can't edit answers `forbidden_role`.
- A dashboard that you can no longer see answers `not_found`, the same as one that was deleted.

### Exit codes and output

The following table lists the result of each situation.

| Situation | Result |
| --- | --- |
| Every file succeeded | Exit code 0. |
| Any file failed | The CLI still sends the other files, then exits with code 1 and the message `N of TOTAL files failed`. |
| `--dir` is missing, or the directory can't be read | Exit code 2, before the CLI sends anything. |
| The directory has no `.json` file | A warning and exit code 0. |

With `--json`, apply prints the results as a JSON array of objects with `path`, `outcome`, `dashboard_id`, `version`, `code`, and `message`.

### API

The `POST /api/v1/provision/apply` endpoint saves one file and needs the Editor role.
The CLI calls it once per file.
The following example saves one file:

```sh
curl -X POST "$SERVER/api/v1/provision/apply" -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"path\":\"Payments/checkout.json\",\"spec\":$(cat dashboards/Payments/checkout.json)}"
```

Set `SERVER` to the address of your server, and set `OBSERVE_TOKEN` to a service-account key with the Editor role.

The request body has two fields:

- `path` is the file's path relative to the directory, with `/` between parts.
  It is a file name, or one folder directory and a file name.
  It ends in `.json`, is at most 512 bytes, and has no empty or dot-leading part.
- `spec` is the file's ObserveSpec.

The answer is `200` with the `path`, the `outcome`, the `dashboard_id`, and the `version`.
For a refused file, the answer carries an error code.
The following table lists the statuses and codes:

| Status | Codes |
| --- | --- |
| `409` | `ambiguous`, `provisioned`, `version_conflict`, `folder_exists`, `restricted_content` |
| `422` | `invalid_spec`, with the failing panels |
| `404` | `not_found` |
| `403` | `forbidden_role` |
| `400` | `invalid_request`, for a path outside the layout or a missing `spec` |
| `413` | The request body exceeds the size limit. |

The `GET /api/v1/provision/applied?folder_id=FOLDER_ID` endpoint lists the paths that were applied to the dashboards now in a folder.
Replace `FOLDER_ID` with the folder's id.
Export uses the endpoint to keep the file names, and it needs the Viewer role.

## See also

- [ObserveSpec](../concepts/observespec.md) describes the document that each file holds.
- [Import Grafana dashboards](import-grafana.md) brings a Grafana dashboard in as a Spec.
- [CLI](cli.md#keep-dashboards-as-files) lists the dashboard commands.
- [Provisioning](../operate/provisioning.md) loads dashboards when the server starts.
