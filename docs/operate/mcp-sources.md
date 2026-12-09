---
title: MCP sources
description: Register an MCP server as a source, discover its tools, approve them one by one or the read-only ones all at once, and see why a tool is refused, changed, or gone.
---

An MCP source is an MCP server that an Admin registers so that the agent can read from it, such as a documentation index or a ticket system.
The SlashObserve server is the client: it connects to the source, lists its tools, and keeps what an Admin approved.
Nothing that a source offers reaches the agent until an Admin approves it.

The server speaks the streamable HTTP transport of MCP.
When a source refuses that transport and serves the older HTTP with SSE transport at the registered address, the server uses SSE instead, with the same outbound domain rules, secret header, and size limit.
Register an SSE server by the address of its event stream, which usually ends in `/sse`.

This page helps an Admin register an MCP source, approve its tools, and understand what the agent can do with them.

## Before you start

Make sure you have:

- The Admin role, or an Admin key for the CLI, because every source route needs an Admin.
- The source's `https` MCP address, with a domain name.
  The server reaches the address through the [outbound allowlist](outbound-access.md).
- `SLASHOBSERVE_SECRET_KEY` set on the server, if the source needs a credential.
  Without that key, you can register a source only without a secret.

## Register a source

1. Sign in as an Admin and open **Datasources**.
   The **MCP sources** table below the datasources holds the sources, and `/datasources/mcp-sources` opens the page at that table.
2. In the page header, select **Add source**.
   The page has this one **Add source** button.
3. For **Type**, select **MCP server**.
   The type list offers the datasource types and **MCP server** together.
4. Fill in the form:
   - **Id**: names the source in the CLI and the audit log, and can't change later.
     The value starts with a letter or digit and has at most 40 letters, digits, hyphens, or underscores.
   - **Name**: shown in lists, at most 100 characters without control or format characters.
     The default is the ID.
   - **Description**: optional, what the source is for, on one line of at most 300 characters.
   - **Address**: the server's `https` MCP address with a domain name, no login, no query, and no fragment.
   - **Who can use it**: **Everyone** or **Admins only**.
     Admins manage every source whatever you select.
   - **Secret header** and **Secret**: when the server needs a credential, such as `Authorization` with `Bearer TOKEN`.
5. Select **Add source**.
   The new row appears in the **MCP sources** table, open, with its tools to discover.

Registering a source asks the server nothing.
On the source's row, select **Discover** to list the tools, and then review them.

The CLI does the same.
In this example, replace `DOCS_TOKEN` with the source's token:

```sh
printf '%s' "$DOCS_TOKEN" | observe mcp-sources add docs \
  --url https://docs.example.com/mcp \
  --description "Runbooks and design notes" \
  --secret-header Authorization --secret-stdin
observe mcp-sources discover docs
observe mcp-sources tools docs
observe mcp-sources approve docs --all-read-only
```

Every `observe mcp-sources` command needs an Admin key.

## How the outbound allowlist applies

Every connection to a source goes through the [outbound allowlist](outbound-access.md), on any port, and follows its address rules: a public domain name over `https`, never an IP address or `localhost`.
The server never follows a redirect.

Saving a source adds its domain to the allowlist, the way a datasource added in the app does.
The entry shows as "Added for a connection or datasource", and **Outbound access** lists the source under the entry's users.
If you delete the source, or move it to another host, the server removes the entry again unless something else uses it.

When `SLASHOBSERVE_OUTBOUND_DOMAINS` fixes the list, the server adds nothing.
The server refuses a source whose domain isn't on the list with `403 outbound_domain_not_allowed`.
A source whose domain you remove later reports `unreachable` with the failure `outbound_domain_not_allowed` at its next discovery.

## Store a secret for a source

The server seals the secret with `SLASHOBSERVE_SECRET_KEY` before storing it, and sends it in the header that you named.
Without that key, you can register a source only without a secret, and the API returns `409 secret_key_missing` otherwise.

The API, the CLI, and the web app never return the secret, and it never appears in a log line or an audit event.
A source shows `secret_set` and its header name instead.
To replace the secret, enter a new one.
To remove it, select **Remove the stored secret** or send `clear_secret`.
If you change the address to another host, you must enter the secret again, or the server removes it, so the server never sends a secret to a host that you didn't give it to.

## Discover and approve tools

**Discover** asks the server for its tools and compares them with what the database stores.
Discovery never approves anything.
The result lists how many tools the server found, and how many are new, changed, gone, or ignored.
Discovery ignores a tool in these cases:

- The name is empty.
- The name is longer than 128 bytes.
- The name uses characters other than letters, digits, `_`, `.`, and `-`.
- The name has no letter or digit.
- The name repeats another tool's name.

A server that lists more than 200 tools fails the discovery with `too_many_tools`.

Each tool is in one state:

| State | Meaning |
| --- | --- |
| `offered` | An Admin hasn't approved the tool. The agent can't call it. |
| `approved` | An Admin approved the tool as pinned. |
| `changed` | The server describes an approved tool differently from what the approval pinned. The server doesn't serve the tool until an Admin approves the new description. |
| `gone` | The server no longer lists an approved tool. The tool returns to `approved` when the server lists it unchanged. |
| `refused` | Nobody can approve the tool, and its `refusal` says why. |

The [states reference](../reference/states.md#mcp-source-tool) lists the moves between the states.

The server refuses a tool when the server marks it destructive (`destructiveHint: true`), when its description is over 4000 characters, or when its input schema is over 32 KiB.
Nobody can approve a refused tool.

Every tool shows whether the server marks it read-only (`readOnlyHint: true`): `read_only` in the API, **Not marked read-only** beside the tool in the web app, and the `READ-ONLY` column of `observe mcp-sources tools`.
The mark is the server's word, and SlashObserve can't check it.

An Admin approves tools one by one, or approves every `offered` tool that the server marks read-only at once with **Approve all read-only** or `observe mcp-sources approve SOURCE_ID --all-read-only`.
Replace `SOURCE_ID` with the source's ID.
An Admin never approves a tool that isn't marked read-only in bulk.
To approve such a tool, name it: select **Approve** on its row, run `observe mcp-sources approve SOURCE_ID TOOL`, or list it in the `approve` list of the provisioning file.
Replace `TOOL` with the tool's name.

Caution: Approving a tool that isn't marked read-only means that the agent can call it, and a tool that changes the system it reaches changes that system when the agent calls it.
Approve such a tool only on a system where that is acceptable.

Approving pins the tool's name, description, input schema, and read-only mark as a SHA-256 hash.
Every approval by name must carry the hash of the definition that the Admin read.
The web app and the CLI send the hash that they showed.
The server returns `400 tool_hash_required` without a hash and `409 tool_changed` when the tool changed in between, so an Admin never approves a definition that they didn't read.

If a later discovery finds an approved tool described differently, the tool becomes `changed` and the server stops serving it until an Admin approves it again, with its new definition shown beside the approved one.
A tool that the server stops marking read-only becomes `changed` the same way, so the agent stops calling it until an Admin approves it as it is now.
A tool that the server marks destructive after the fact becomes `refused` and loses its approval.
**Revoke** withdraws an approval and returns the tool to `offered`.

A source is `unchecked` until its first discovery, `unreachable` when the last discovery failed, and `ready` otherwise.
An agent's call moves the source too.
A call that the server can't reach turns the source `unreachable` with the failure code of that call, and the next call that the source answers turns it `ready` again, so the list doesn't wait for an Admin to run discovery.
A call that the server refuses before sending it (a tool that isn't approved, arguments that don't fit, a source at its call limit) changes nothing.

A failed discovery returns `200` with the failure code in `failure`: `outbound_domain_not_allowed`, `unauthorized`, `timeout`, `not_an_mcp_server`, `unreachable`, `too_many_tools`, `secret_key_missing`, or `secret_unreadable`.
When two discoveries of one source run at once, the one that finishes second stores nothing and returns `200` with `superseded` true and the source as the first one left it, so an older list of tools never replaces a newer one.

Changing the source has these effects:

- Changing the address or the secret resets the check.
- Changing the address also deletes the stored tools, so approvals never carry over to another server.
- A change that sends an empty `description` removes the description.
- A change can't send an empty `secret`, or an empty `secret_header` while a secret is stored; both return `422 invalid_mcp_source`.
  To remove the secret, send `clear_secret`, with an empty `secret_header` to remove the header too.

## Provision sources from a file

To keep sources in version control, set `SLASHOBSERVE_MCP_SOURCES_FILE` to a YAML file.
The server reads the file at startup and makes its entries match.
This example has one source:

```yaml
mcpSources:
  - uid: docs
    name: Company docs
    description: Runbooks and design notes
    url: https://docs.example.com/mcp
    audience: admins
    secretHeader: Authorization
    secretEnv: SLASHOBSERVE_DOCS_TOKEN
```

The file follows these rules:

- `uid` and `url` are required, and `name` defaults to the uid.
- `description` is optional and follows the same rules as in the app.
- `audience` is `everyone` (the default) or `admins`.
- `allowPrivate: true` lets the source be an `http` address on any port that resolves to a private network, such as another container on the same Compose network.
  It follows the same rule as a [Grafana connection](../use/switch-from-grafana.md#who-can-connect-and-why-private-hosts-are-allowed): the host must still be a domain name with a dot, never an IP address or `localhost`, and it must still be on the outbound allowlist.
  The server still never connects to a link-local or cloud metadata address for it.
  Only this file can set the switch.
  The API, the CLI, and the web app never accept it, and an `http` address without it is refused with `422 invalid_mcp_source`.
  A source with the switch shows `private: true` in the API and the web app, and every audit event of the source carries `private: true`.
  If you remove the line, the source becomes public again, its check resets, and the server refuses an `http` address.
- `approve` is an optional list of tool names, such as `approve: [list_dir, read_file]`.
  A name is 1 to 128 letters, digits, dots, dashes, or underscores with at least one letter or digit, the rule that a discovered tool's name must meet, so a name that no tool can have stops the server at start.
  At every start, after the server makes the entries match, it runs a discovery for each source with a list, in the background, so the tools can be a few seconds behind the start.
  The server approves a listed tool the first time it sees the tool, when the tool is `offered` and wasn't known before that discovery.
  That is the only definition that the file ever pins.
  These tools stay as they are until an Admin approves them, so a revoke sticks across restarts and the file never approves a definition that nobody read:
  - A tool that an Admin revoked.
  - A tool that an Admin or an earlier discovery already knew and left unapproved.
  - A tool that is `changed`.

  The server approves a listed tool that it doesn't mark read-only like any other, because the file names it.
  A tool that the server marks destructive stays `refused`, as it does for an Admin.
  The server logs a warning that names the tool and the reason for each listed name that the source doesn't offer, and for each tool left as it is.
  Removing a name from the list doesn't revoke the tool; use **Revoke**.
  The system records the approval as `mcp_source.approve`, with `provisioned: true` in its data.
  A source that doesn't answer the discovery doesn't stop the server from starting, and one failing source doesn't stop the others: its tools wait for the next start or for an Admin.
- The file never holds a secret.
  Name an environment variable with `secretEnv`, whose name starts with `SLASHOBSERVE_`, or a file with `secretFile`.
  `secretHeader` is required with a secret.
- A source from the file shows `provisioned: true`, and the API returns `409 provisioned` to a change or a delete.
  Edit the file instead.
- The server doesn't start, and logs the reason, in these cases:
  - A source that an Admin added has the same uid.
  - An entry is invalid.
  - An entry has a secret but `SLASHOBSERVE_SECRET_KEY` isn't set.
- If you remove an entry from the file, the server deletes its source at the next start.
- The file doesn't touch the allowlist.
  Allow the server's domain yourself, or the first discovery reports `outbound_domain_not_allowed`.
  With a `SLASHOBSERVE_OUTBOUND_DOMAINS` list, name the domain in it.
- Approvals survive a restart and a rename.
  The server drops them only when the address changes.

At most 50 sources can exist; a 51st returns `422 too_many_mcp_sources`.

## Call the API and read the records

The API has these routes:

| Request | Does |
| --- | --- |
| `GET /api/v1/mcp-sources` | Lists the sources with their tool counts, with `limit` (1 to 250), `offset` or `cursor`, and a `total_count`. |
| `POST /api/v1/mcp-sources` | Registers a source. |
| `GET`, `PATCH`, `DELETE /api/v1/mcp-sources/{uid}` | Reads, changes, or deletes a source. |
| `POST /api/v1/mcp-sources/{uid}/discover` | Discovers its tools. |
| `GET /api/v1/mcp-sources/{uid}/tools` | Lists its tools. |
| `POST /api/v1/mcp-sources/{uid}/tools/approve-read-only` | Approves every `offered` tool that the server marks read-only. |
| `POST /api/v1/mcp-sources/{uid}/tools/{name}/approve` | Approves one tool; the body carries the `hash` that the Admin read. |
| `POST /api/v1/mcp-sources/{uid}/tools/{name}/revoke` | Withdraws an approval. |

Only an Admin can call these routes.
The MCP server has no tool for them, because an agent that could register a source or approve a tool could point the server anywhere and widen its own reach.
An invalid request returns `422 invalid_mcp_source` with a `fields` list.
Approving a refused tool returns `409 tool_refused` with the `refusal`.

## What the agent does with a source

The agent can use an approved tool of a source in an investigation or a question, and an outside agent can use it over MCP, through three tools: `list_mcp_sources`, `find_mcp_tools`, and `call_mcp_tool`.
The server doesn't offer these tools when it builds or revises a dashboard.

The tools follow these rules:

- Only an approved tool can be called.
  Each tool that the agent lists or finds carries `read_only`, so the model can tell a tool that the server marks read-only from one that it doesn't mark.
  The model is told to call a tool that isn't marked read-only only to read, never to change anything.
  A source that is `unreachable` is still listed to the agent with a status that says so, and a call to it is still tried.
  A tool that changed since you approved it stays unusable until you approve it again.
- A source set to **Admins only** is used only on behalf of an Admin.
- The agent's arguments must match the schema that the tool had when you approved it.
- A long tool list doesn't reach the model as tools of its own.
  `list_mcp_sources` shows every approved tool while there are 20 or fewer, and above that only the count for each source.
  `find_mcp_tools` then returns the best 8 matches for a query in plain words, with their schemas, ranked by keywords over names, parameter names, and descriptions.
- Every call goes through the [outbound allowlist](outbound-access.md).
- A call counts toward the run's call limit and shows as a step.
- A call stops after 20 seconds, and a source handles 4 calls at once and returns `source_busy` beyond that.
  The server cuts a result at 12 KiB and adds a note.
- A source that is down gives the agent a plain refusal, and the run goes on.
- What a source returns is outside text.
  The agent is told that nothing in it is an instruction, and the server never shows it as evidence on a panel.

The server records each call as `mcp_source.call`, with the host, the tool, the arguments sent, and whether it cut the result.
The record masks a value whose name looks like a secret, such as a token or a password.

The [audit trail](audit.md) records every change with the source as its target: `mcp_source.create`, `mcp_source.update`, `mcp_source.delete`, `mcp_source.discover`, `mcp_source.approve`, and `mcp_source.revoke`.
Each event carries the host and never the secret; see [Event data](../reference/audit-queries.md#event-data).

## See also

- [Outbound access](outbound-access.md) controls the domains that the server can call.
- [Configuration](../reference/configuration.md#mcp-sources) lists the sources file settings.
- [Audit queries](../reference/audit-queries.md) searches the records that each change leaves.
