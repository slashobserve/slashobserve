---
title: Add datasources in the app
description: An Admin adds, tests, edits and removes datasources on the Datasources page, with the CLI or over HTTP, and decides who can query them, without editing a file or restarting the server.
---

A datasource is a connection to a system that holds your data, such as Prometheus or Loki.
This page helps an Admin add, test, edit, and remove datasources in the web app, with the CLI, or over HTTP, with no file to edit and no restart.
The datasource answers queries as soon as you save it, and other servers in a fleet pick it up within 10 seconds.

## Before you start

Before you add a datasource in the app, make sure that you have the following:

- The Admin role.
- The system's address, reachable from the SlashObserve server and allowed by the outbound allowlist; see [Addresses](#addresses).
- `SLASHOBSERVE_SECRET_KEY` set on the server, if the system needs a password, a token or an API key; see [Credentials](#credentials).

## Add a datasource

1. Sign in as an Admin and select **Datasources** in the sidebar.
2. In the page header, select **Add source**.
3. Fill in the form with these values:
   - **Type**, one of Prometheus, Loki, Tempo, Jaeger, "ClickHouse, read only", Elasticsearch, or OpenSearch.
     The list also offers **MCP server**, which registers an MCP source instead; see [MCP sources](../operate/mcp-sources.md).
   - **Id**, which dashboards use to refer to the datasource and which you can't change later.
     The id starts with a letter or digit and has at most 40 letters, digits, `_`, and `-`.
   - **Name**, shown in lists, at most 100 characters.
     The name defaults to the id.
   - **Address**, as [Addresses](#addresses) describes.
   - Any **Credentials** the system needs.
4. Select **Test connection**.
   A working address shows "Connected. Save to keep these settings."
5. Select **Add datasource**.
   The new row appears with its status.
6. Run a first query with the link on the row: **Explore metrics**, **Explore logs**, or **Search traces**, whichever fits the type.

The CLI does the same.
The CLI reads a credential from a file or from standard input, never from an argument.
In the following commands, the shell variable `TOKEN` holds your bearer token:

```sh
printf '%s' "$TOKEN" | observe datasources add prom --type prometheus \
  --address https://prometheus.example.com --bearer-token-file -
observe datasources recheck prom
observe metrics query 'up' --datasource prom --instant
```

Over HTTP, an Admin session or key posts the definition and its credentials.
In the following command, `OBSERVE_TOKEN` holds an Admin key and `OBSERVE_SERVER` holds the address of your server:

```sh
curl -fsS -X POST -H "Authorization: Bearer $OBSERVE_TOKEN" \
  -H "Content-Type: application/json" "$OBSERVE_SERVER/api/v1/datasources" \
  -d '{"uid":"prom","type":"prometheus","address":"https://prometheus.example.com","secrets":{"bearer_token":"..."}}'
```

The server answers `201` with the saved definition, `"source": "app"` and `secrets_set`, the names of the credentials that are set.

## Read the Datasources page

The **Datasources** page is in the sidebar for Admins only.
Each row shows these columns:

- The name and id.
- The type.
- Where the datasource comes from: "From file", "Added in the app", or "Built in".
- An **Admins only** badge when only Admins can query the datasource.
- The datasource's status.
- How many dashboards use the datasource.
- When the server last checked the datasource.

The page shows 50 datasources at a time, and the pager under the table sets 50, 100 or 250 and carries the page in the address as `page` and `page_size`.
The page refreshes every 30 seconds.
**Recheck** on a row runs a fresh health check at once.
A row also links to the page that reads it: **Explore logs**, **Search traces**, or **Explore metrics**.

**Edit** and **Remove** appear only on datasources added in the app.
A datasource from the file and the built-in audit trail show only **Recheck** and the links.

The app reloads its datasource list every 15 seconds while any datasource is unhealthy.
The sidebar and the Logs, Traces and Metrics source lists read that list, so a source that was still starting when the page loaded shows as available when it answers.

## Edit a datasource

1. On the **Datasources** page, select **Edit** on the row.
2. Change the settings and select **Test connection**.
3. Select **Save changes**.

The id and the type are fixed once you save a datasource.
The server refuses a change to either with `422 invalid_datasource`, so add a new datasource instead.
Everything else can change, including the name.
Changing the address or the username never sends a stored credential to the new target.
Enter every credential again, or clear it, before you save or test, or the server refuses the change with `422 secret_required`.
If someone else changed the datasource while you edited, the server refuses the save with `409 datasource_changed`; reload and try again.

The form shows the common settings first.
Under **Show advanced settings**, the form shows these settings:

- The query timeout.
- The limits on series, points, rows, and concurrent queries.
- The Grafana datasource ids.
- For Elasticsearch and OpenSearch, the query language and the index fields that hold the message, level, service, trace id, and span id.

These are the same settings as in the [datasources file](../reference/datasources-file.md).

From the CLI, run these commands:

```sh
observe datasources get prom
observe datasources edit prom --address https://prom2.example.com --bearer-token-file - --clear header:X-Org
```

`edit` changes only the settings that you pass, and a new address or username needs every stored credential again (`--password-file`, `--bearer-token-file`, `--api-key-file`, or `--clear`).
Over HTTP, `PATCH /api/v1/datasources/{uid}` takes the same fields, and a field you leave out keeps its value.

## Test a connection before saving

**Test connection** runs a health check against the values in the form, before you save anything.
When you edit, the test takes a credential that you leave empty from the saved datasource, so the test reflects what saving would do.
The exception is a changed address or username: then you must enter every credential again or clear it.
A failed test shows the same fixed message and cause as the **Datasources** page, and the same line that says what to do about it.
The check times out after 10 seconds.

A test never changes the outbound allowlist.
You can test a domain that isn't listed only while the allowlist is unlocked, and the server adds the domain when you save.

From the CLI, `observe datasources test prom --saved --address https://prom2.example.com` starts from the saved datasource and changes only what the flags name, and with a new address it needs the credentials again, like `edit`.
Without `--saved`, the command tests a draft that you describe in full.
Over HTTP, the route is `POST /api/v1/datasources/test`, with `?base=<uid>` to start from a saved datasource.
The server answers `{"healthy": true}`, or `healthy: false` with a `message`, a `detail`, and the [`failure_kind`](../concepts/datasources-and-variables.md#check-that-a-datasource-is-healthy) of the failure.
The audit trail records a test with the type, the host, and the result.

## Remove a datasource

1. On the **Datasources** page, select **Remove** on the row and confirm.
2. If a dashboard or saved search still uses the datasource, the server refuses the removal.
   Change those to another datasource first, then remove the datasource.

From the CLI, run `observe datasources remove prom`.
Over HTTP, send `DELETE /api/v1/datasources/{uid}`.

The refusal is `409 datasource_in_use`.
The answer lists the users and counts the dashboards in folders that you can't see as `hidden`.
Removing a datasource deletes its stored credentials for good, so add the datasource again with its credentials to restore it.

## Make a datasource Admins only

By default, everyone from Viewer up can query a datasource added in the app.
To limit the datasource to Admins, follow these steps:

1. Edit the datasource and select **Admins only** under **Who can use it**.
2. Move any dashboard, observation, or saved search that reads the datasource into a folder that only Admins can read.
   The server refuses the save until you do.
3. Select **Save changes**.

From the CLI, use `--audience admins` on `observe datasources add` or `edit`.
Over HTTP, send `"audience": "admins"` on `POST /api/v1/datasources` or `PATCH /api/v1/datasources/{uid}`.
`"audience": "everyone"` opens the datasource again, and a change that leaves the audience out keeps the current audience.

[Who can query it](#who-can-query-it) has the full rules, including what the server refuses and why.

## Fix a datasource that shows Unavailable

A stored datasource that can't load still appears, as Unavailable with the reason.
Dashboards that use the datasource fail with a clear message.
These are the causes:

- The secret key is missing or changed, or the server can't read the sealed credentials.
  Set `SLASHOBSERVE_SECRET_KEY` back to the key that sealed the credentials, or edit the datasource and enter the credentials again.
- A stored row no longer validates.
  Edit the datasource.
- The address's domain is no longer allowed.
  The status is "The address is not allowed by the outbound allowlist".
  Allow the domain again or change the address.

After the fix, select **Recheck**.

## Reference

### Where a datasource comes from

Entries in the [datasources file](../reference/datasources-file.md) show as "From file".
The server reads them once at startup, and they are read-only in the app.
Datasources added in the app show as "Added in the app".
When a file entry and an app datasource share a uid, the file entry wins, and the server refuses the app datasource at save time with `409 uid_taken`.

Every server also has one built-in datasource, the audit trail.
It shows as "Built in" with the **Admins only** badge, with the uid `slashobserve-audit` and `source` `builtin` on `GET /api/v1/datasources`.
Only Admins see the datasource, and nobody can edit or remove it.
`PATCH`, `DELETE`, and `GET /api/v1/datasources/slashobserve-audit/config` answer `409 datasource_read_only`.
A file entry with that uid stops the server at startup, and the server doesn't load an app datasource with that uid.
[Audit queries](../reference/audit-queries.md#the-audit-datasource) describes what it answers.

### Who can query it

A datasource added in the app is open to everyone from Viewer up by default.
With the `admins` audience, only Admins and Admin keys can list, query, or health-check the datasource.
Every other role, key, and public link gets the same answer for it as for a datasource that doesn't exist.

`GET /api/v1/datasources/{uid}/config`, which only Admins can call, returns the audience with the rest of the definition.
The **Datasources** page shows an **Admins only** badge on a datasource with the `admins` audience.
Above the table, **Access requests** lists the open [requests for read access](../teams/roles.md#ask-for-read-access-to-a-datasource) to those datasources, newest first.
Each request shows the person, the reason, and when they asked, with **Grant** and **Decline**.
The list shows only while a request is open.
For an Admin, each row of the MCP tool `list_datasources` also carries `audience`.
Other callers never see an `admins` datasource, so their rows leave it out.

#### Where its content must live

A dashboard, proposal, observation, or saved search that reads an Admins-only datasource lives only in a [folder that only Admins can read](../teams/folders.md).
The rule covers these items:

- A panel or query that names the datasource.
- A datasource variable whose default or fixed options name it.
- A snapshot or RCA panel that read it when it was frozen, the datasource a variable picked included.

The server refuses saving, importing, applying, or proposing such content anywhere else, with `409 restricted_content`.
The answer names the datasource and says to use a folder that only Admins can read.
The server refuses moving the content out to another kind of folder in the same way.
Every version of a dashboard and every revision of its proposals count for a move, because the history stays readable.

The same answer reaches the web app, the agent, MCP tools, the CLI, files that you apply with `observe dashboards apply`, the provisioning directory, and the Grafana import.

Content in any other folder reads as everyone reads it, Admins included.
A panel, variable, snapshot, or RCA there never queries an Admins-only datasource, and a datasource variable with no default picks among the datasources that everyone can query.
Only content in a folder that only Admins can read, the explore query, panel drafts, and agent builds read with the Admin's own role.

#### Making a datasource Admins only

The server refuses changing the audience from `everyone` to `admins`, with `409 restricted_content`, while such content sits in a folder that other people can read.
The answer has these fields:

- `items` lists up to 20 of them outside people's My Dashboards, with their kind, id, title, and folder, so an Admin can move them first.
- `unlisted` and the message say how many more the list leaves out.
- `hidden` counts the ones in people's My Dashboards, which only their owners can move or remove and an Admin can't see.

`observe datasources edit` prints the same list.

When it starts, each server checks every app datasource that is already `admins`, for content left outside such folders from before this rule.
The server logs one warning per datasource, `admins only datasource read outside admins only folders`, and starts anyway.
The warning has the datasource uid (`datasource_uid`) and the number of items in shared folders (`shared_items`) and in people's My Dashboards (`personal_items`), never their titles.

### Credentials

The server stores a password, bearer token, API key, or request header value encrypted with `SLASHOBSERVE_SECRET_KEY` and never shows it again.
The edit form shows only whether each credential is set, and a field that you leave empty keeps what the server stored.
**Clear** on a credential removes it, and **Keep** undoes the clear before you save.
Every header value counts as a credential, so the app has no plain custom headers.

Without `SLASHOBSERVE_SECRET_KEY`, the server refuses to save credentials with `409 secret_key_missing`.
A datasource with no credentials still saves.

Over HTTP, `secrets` sets credentials and `clear_secrets` removes them.
`clear_secrets` takes `password`, `bearer_token`, `api_key`, or `header:<name>`.
The CLI takes `--clear` with the same names.
The server refuses other names with `422 invalid_datasource`.

The following limits apply to credentials, and the server refuses a value over a limit or with a control character with `422 invalid_datasource`:

| Limit | Value |
| --- | --- |
| Request headers per datasource | 20 |
| One credential or header value | 4096 bytes |
| All credentials together | 60000 bytes |

### Addresses

The address must pass the outbound allowlist, like a Grafana connection's address.
The address must be an `http` or `https` URL with a host and no user info, or `host:port` for ClickHouse.
The server refuses a link-local, cloud metadata, unspecified, or multicast IP address.
The server never connects to a link-local, cloud metadata, or unspecified address, even when a name resolves to one.
The cloud metadata addresses are every link-local address (which covers `169.254.169.254`), `100.100.100.200` (Alibaba Cloud), `192.0.0.192` (Oracle Cloud), `168.63.129.16` (Azure WireServer), `fd00:ec2::254` and `fd00:ec2::23` (AWS), and `fd20:ce::254` (Google Cloud).

#### Details of the allowlist rules

- When you save, the server adds a domain to the outbound allowlist, if `SLASHOBSERVE_OUTBOUND_DOMAINS` doesn't lock the list.
  When the variable locks the list, the server refuses a domain that isn't on the list with `403 outbound_domain_not_allowed`.
- You can't list a bare IP address or a single-label host.
  The server accepts one only while the allowlist is unlocked.
- Removing a datasource, or changing its address, takes its old domain off the allowlist when nothing else uses the domain and the list is unlocked.
- The allowlist holds at most 100 domains, and the server refuses one more with `422 too_many_domains`.
- The server checks the allowlist again every 10 seconds and when it starts.
  A datasource whose domain was removed shows Unavailable until you allow the domain again or change the address.
  The same happens when `SLASHOBSERVE_OUTBOUND_DOMAINS` now locks the list and the address is an IP address or a single-label host.
- The server holds at most 100 datasources added in the app, and the server refuses the 101st with `422 too_many_datasources`.
- An install can set a lower [limit](../operate/workspace-settings.md#limits-on-a-workspace) for a workspace, and an Admin who adds a datasource past the limit gets `422 datasource_limit` with the limit in the message.

### CLI

`observe datasources` has the following commands for datasources added in the app.
They need an Admin key, except `recheck`, which needs a Viewer key.

| Command | What it does |
| --- | --- |
| `list` | Lists every datasource with its health. |
| `get <uid>` | Prints the saved definition. |
| `add <uid> --type <type> --address <address>` | Adds a datasource. |
| `edit <uid>` | Changes the settings that you pass. |
| `test <uid> [--saved]` | Checks a draft and saves nothing. |
| `recheck <uid>` | Runs a fresh health check. Viewer or higher. |
| `remove <uid>` | Removes the datasource. |

`test` and `recheck` exit with 1 when the datasource is unhealthy.

#### Details of the flags

- `--name`, `--audience` (`everyone` or `admins`) and `--address` apply to every type.
- `--username` is the basic-auth user, or the ClickHouse user.
- `--password-file`, `--bearer-token-file`, and `--api-key-file` read a credential from a file, or from standard input with `-`.
  `--header NAME=FILE` sends header `NAME` with the value read from `FILE`.
  Only one flag can read standard input.
- `--clear` takes `password`, `bearer_token`, `api_key`, or `header:<name>`, and repeats for several.
- `--database` and `--tls` apply to ClickHouse.
- `--tenant-id` is the Loki tenant, and `--scrape-interval` is the Prometheus scrape interval.
- `--index`, `--time-field`, `--query-language` (`kql` or `lucene`), `--spans` (`jaeger` for an index of Jaeger spans), and the `--field-message`, `--field-level`, `--field-service`, `--field-trace-id`, and `--field-span-id` settings apply to Elasticsearch and OpenSearch.
- `--timeout`, `--max-series`, `--max-points`, `--max-rows`, and `--max-concurrent-queries` set the query limits.
- `--grafana-uid` names a Grafana datasource uid this one stands for on import, and repeats for several.

`observe datasources add --help` lists them all.

An agent over MCP can list datasources and recheck them, but can't add, change, or remove one.
These routes are for Admins over HTTP and the CLI only.

### Audit log

These events go to the [Audit log](../use/activity.md), with the name, the address's host and port, and what changed:

- `datasource.created`, `datasource.updated`, and `datasource.deleted`.
- `datasource.audience_changed`, written on its own for a change of the audience, with the audience before and after.
  In the audit trail, the event is `datasource.audience_change`.

The audit log never records a credential or the address path, only that credentials were replaced.
The audit log doesn't record datasources from the datasources file.

## See also

- [Datasources file](../reference/datasources-file.md) to keep datasources in version control instead.
- [Prometheus](prometheus.md), [Loki](loki.md), [Tempo](tempo.md), [Jaeger](jaeger.md), [ClickHouse](clickhouse.md), [Elasticsearch](elasticsearch.md), and [OpenSearch](opensearch.md) for what each type reads.
- [Roles](../teams/roles.md#ask-for-read-access-to-a-datasource) for how a person asks for access to an Admins only datasource.
- [Outbound access](../operate/outbound-access.md) for the allowlist the address must pass.
