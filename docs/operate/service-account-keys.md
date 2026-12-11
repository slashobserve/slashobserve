---
title: Service-account keys
description: Create and revoke the keys that the CLI, MCP clients and scripts use, declare them in a file, and run a server with no browser sign-in.
---

This page helps an Admin create and revoke the service-account keys that the CLI, MCP clients, and scripts sign in with, declare them in a file, and run a server with no browser sign-in.
A service account is the identity behind one or more keys, and it has a role.

## Before you start

Make sure you have:

- The Admin role, signed in to the web app, because only a signed-in Admin can create service accounts and keys.
- For the file and no-sign-in tasks, access to the server's environment and files.

## Create a key

1. Sign in to the web app as an Admin and go to `PUBLIC_URL/keys`.
   Replace `PUBLIC_URL` with your server's public address.
   The **API keys** link on the **Service accounts** tab of the Agent Studio opens the same page, and the old `/settings/keys` address redirects to it.
2. Select **Create key**.
3. In the panel, enter a **Name** for the key.
   Use the name to tell keys apart, for example where you use the key.
4. In **Service account**, pick the account:
   - **New service account** is the default, so you never change an existing account by accident.
     In **Service account name**, enter a name with lowercase letters, digits, and dashes, up to 63 characters, for example `ci-bot`.
   - Or pick an existing service account.
5. In **Role**, pick a role, which is the role of the account and so of every key that the account has.
   A new account starts as Editor.
6. In **Expires**, pick **In 90 days** (the default), **In 30 days**, **In 1 year**, or **Never**.
7. In the panel, select **Create key** and copy the key.
   The panel shows the key once, with an `export OBSERVE_TOKEN=...` line to paste into your shell.
   If the server created the new service account but not the key, the panel says so and keeps the account picked.
   In that case, select **Issue the key again**, which never creates a second account.

The server stores only a hash of the key, so you can't recover a lost key.
Create a new key and revoke the old one.
Keys start with `sok_`.
The page also shows ready-made client setup snippets for your server's address.
The snippets refer to `OBSERVE_TOKEN` and never contain the key.
On a server with several workspaces, the snippets use the workspace's address, which is `/w/` followed by the workspace's slug, so the CLI and MCP clients act in the workspace where you opened the page.

To use the key, see [CLI](../use/cli.md) and [MCP](../use/mcp.md).

## Add or revoke a key

To add more keys to an account, open the same **Create key** panel and pick the account.
To revoke a key, select **Revoke** in its row on the keys page.
The server refuses a revoked or expired key immediately.

If you pick another role for an existing account in the **Create key** panel, the role of every key of that account changes.
The table shows each key's role, which is its account's role.

## Delete a service account

The keys table and the **Service accounts** list each show 50 rows at a time, and the pager under each sets 50, 100 or 250.
`GET /api/v1/service-accounts` and `GET /api/v1/service-accounts/{id}/keys` take `limit` (1 to 250), `offset` or `cursor`, and answer a `total_count`.
The **Service accounts** list under the keys shows every account, including one with no keys left, with its role and number of working keys.
To remove an account and all its keys, select **Delete** on the account.
Every key stops working at once, and what the account made stays under its name.

You can't delete an account that comes from the service-accounts file.
For such an account, `DELETE /api/v1/service-accounts/{id}` answers 409 `provisioned`, so remove the account from the file instead.
Like creating keys, deleting an account needs an Admin signed in to the web app, and a key can't delete an account.

## Let an account take agent runs

An account takes runs only when an Admin turns on **Takes agent runs** in the **Create key** panel, or sets `takes_runs` with `PATCH /api/v1/service-accounts/{id}`.
The account then lists as `listening` or `working` while it asks for work.
The switch applies to every key of the account, like the role, and the panel saves the switch when you create the key.

A service account that takes runs works inside the run's lifecycle that the server keeps, with guards of its own.
For details, see [MCP](../use/mcp.md#the-run-session-keeps-the-lifecycle).

## Let an account hand tasks over A2A

This server doesn't serve A2A tasks yet, so the switch changes nothing today.
It is stored, shown and audited now, and takes effect once the server's A2A endpoint ships.

Once it does, an account's keys can hand tasks to the built-in agent over A2A only when an Admin turns on **Takes A2A tasks** in the **Create key** panel, or sets `takes_a2a_tasks` with `PATCH /api/v1/service-accounts/{id}`.
The switch is off for every account until an Admin turns it on, and it applies to every key of the account, like the role.
A person who signs an A2A client in through OAuth needs no switch.
[A2A](../use/a2a.md) describes what such a caller can send.

## Declare service accounts in a file

A tool that must start with a key and no person in the loop, such as a deploy pipeline or the demo's load generator, gets its key from a file that the server reads at boot.
To declare a service account in a file, follow these steps:

1. Generate a key and keep it out of version control:

   ```sh
   printf 'sok_%s\n' "$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n')" > deploy-bot.key
   ```

2. Write a YAML file that lists the accounts:

   ```yaml
   serviceAccounts:
     - name: deploy-bot
       role: editor
       description: Posts deploy markers from CI
       keyFile: /run/secrets/deploy-bot.key
   ```

3. Set `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` to the path of the file and start the server.
   On Kubernetes, see [Service accounts from a file](kubernetes.md#service-accounts-from-a-file).

At each start, the server creates every listed account, marked as provisioned, or updates the account's role, description, `takesRuns`, and `takesA2ATasks` to match the file.
The server keeps the key from `keyFile` as the account's one active key named `From file`, stored only as a SHA-256 hash, and never writes the key to a log or an error.

Each entry takes the fields in the following table.

| Field | Rule |
| --- | --- |
| `name` | Required. Same rule as in the web app, and each name appears once. |
| `role` | Required. `viewer`, `editor`, or `admin`. |
| `description` | Optional, up to 256 characters. |
| `takesRuns` | Optional, `false` by default. `true` lets the account claim its assigned runs over MCP with `claim_run`. |
| `takesA2ATasks` | Optional, `false` by default. `true` sets the switch that lets the account's keys hand tasks to the built-in agent over A2A once the server's A2A endpoint ships. |
| `keyFile` | Required. Names a file that holds one key. Each account needs its own key. |

The `keyFile` has these rules:

- The file holds `sok_` followed by 43 base64url characters.
- The server ignores whitespace around the key.

The server refuses to start when the file is invalid.
The server also refuses to start when an account with a listed name already exists but was created in the web app or the API, because the server never takes over such an account.

### Change or rotate a provisioned account

You manage a provisioned account through the file only.
These requests answer 409 `provisioned`:

- Changing the account's role in the web app, or its role, `takes_runs` or `takes_a2a_tasks` with `PATCH /api/v1/service-accounts/{id}`.
- Creating a key for the account, or revoking one of its keys.

The web app lists such a key as "from file" and offers no **Revoke** for it.
The web app also locks the **Takes agent runs** and **Takes A2A tasks** switches.

To rotate the file key, write a new key to its file and restart the server.
The server revokes the old file key, and the new key replaces it.
A key that you revoked before can't come back, so write a fresh one.
If you remove an account from the file, the account and its key stay in place.

## Run with no browser sign-in

A server that only tools use, such as one that a benchmark harness starts in a container, can run with no identity provider.
To run such a server, follow these steps:

1. Leave all three of `SLASHOBSERVE_OIDC_ISSUER_URL`, `SLASHOBSERVE_OIDC_CLIENT_ID`, and `SLASHOBSERVE_OIDC_CLIENT_SECRET` unset.
2. Declare the keys in a [service-accounts file](#declare-service-accounts-in-a-file), with an `admin` account when the tool needs Admin calls.
3. Start the server, for example with these settings, and with keys and datasources in files:

   ```sh
   SLASHOBSERVE_DATABASE_URL=postgres://slashobserve:PASSWORD@postgres:5432/slashobserve
   SLASHOBSERVE_PUBLIC_URL=http://localhost:8080
   SLASHOBSERVE_SERVICE_ACCOUNTS_FILE=/etc/slashobserve/service-accounts.yaml
   SLASHOBSERVE_DATASOURCES_FILE=/etc/slashobserve/datasources.yaml
   SLASHOBSERVE_LLM_PROVIDER=anthropic
   SLASHOBSERVE_LLM_MODEL=MODEL
   SLASHOBSERVE_LLM_API_KEY_FILE=/run/secrets/llm.key
   ```

   Replace the following:

   - `PASSWORD`: the password of the `slashobserve` database user.
   - `MODEL`: the model that the built-in agent uses.

4. Wait for `GET /readyz` to answer 200.
5. Start runs with the key, for example `POST /api/v1/observe` with `kind` `investigate`, and read the finding from the run.
   For details, see [Investigate](../use/investigate.md).

The server starts without contacting any identity provider and logs that browser sign-in is off.
A browser sign-in goes back to the login page with the error `sign_in_off`, and a session cookie from before no longer authenticates.
Every request authenticates with a key from the service-accounts file.

The server refuses to start with only some of the three OIDC settings, so a normal install that misses one fails instead of losing its sign-in.
When the three are unset, the server also refuses to start with any of the settings that only browser sign-in reads:

- `SLASHOBSERVE_OIDC_INTERNAL_URL`
- `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`
- `SLASHOBSERVE_ADMIN_EMAILS`
- `SLASHOBSERVE_OIDC_GROUP_ROLES`
- `SLASHOBSERVE_AUTH_PROVIDER_NAME`

To add browser sign-in later, set all three OIDC settings and the allowed domains, and then restart the server.

## Reference

### Key states

Each key that the API lists has a `state`; see [States](../reference/states.md).
The following table describes each state.

| State | Meaning |
| --- | --- |
| `active` | The key works. |
| `expiring` | The key works and expires within 7 days. |
| `expired` | The key's expiry has passed, and the server refuses it. |
| `revoked` | An Admin revoked the key, and the server refuses it. |

### What a key can do

A key has these properties:

- A key acts with its service account's role.
- A service-account key can't create more keys, whatever its role, and only an Admin sees the API keys page.
- Folder access applies to a key as it does to a person, except that a key matches no folder entry.
  A restricted folder is invisible to the key unless its service account is an Admin or created the folder; see [Folders and access](../teams/folders.md).
- A key has no My Dashboards folder.
- The Audit log records creating, changing, and deleting an account, and creating and revoking a key, never with the key; see [Activity](../use/activity.md#admin-changes).

## See also

- [CLI](../use/cli.md) and [MCP](../use/mcp.md) use the key once you have it.
- [The security model](security-model.md) describes what any key can do.
- [Run on Kubernetes](kubernetes.md#service-accounts-from-a-file) mounts the service-accounts file with the chart.
- [Configuration](../reference/configuration.md#service-accounts) lists the service-accounts settings.

