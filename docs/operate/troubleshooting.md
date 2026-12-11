---
title: Troubleshooting
description: Symptoms you can meet when you install, sign in, connect datasources, run the agent, and operate SlashObserve, each with its cause, its solution, and a link to the full answer.
---

This page collects the common problems across SlashObserve, grouped by area.
Each entry gives the symptom, its cause, and a short solution, then links to the page that has the full answer.
If your problem isn't here, [Get help](../get-started/get-help.md) says how to report it.

## Check the setup first

### Something fails and you don't know where

**Symptom:** A prompt, a command, or a dashboard fails and the message doesn't say why.

**Cause:** One of the server, the key, the role, the version, a datasource, or the model isn't as expected.

**Solution:** Run `observe doctor`, which prints one row per check and exits with status 1 when a check fails.
When the `server` or `key` check isn't `ok`, the command skips every later check, so fix that check first.

**More:** [Check that your setup works](../use/cli.md#check-that-your-setup-works).

## Install and start

### The server doesn't start

**Symptom:** The container exits, and the log has `server exiting` with an `error_code`.

**Cause:** The code names the failure:

- `database_unavailable`: Postgres can't be reached.
- `invalid_database_url`: the URL can't be parsed.
- `migration_failed`: a migration didn't apply.
- `datasources_failed`: a datasource couldn't be built.

The server reports an invalid setting, such as `SLASHOBSERVE_SESSION_TTL: must be between 5m and 720h`, in one message with the other invalid settings.

**Solution:** Read the line's added fields, such as `db_host`, `db_port`, `errno`, `sqlstate`, or `datasource_uid`.
To test the connection yourself, run `psql "$SLASHOBSERVE_DATABASE_URL"`.

**More:** [Find out why the server did not start](logging.md#find-out-why-the-server-did-not-start).

### The server refuses a database with migration_failed

**Symptom:** The server exits with `migration_failed` and the message "this database is from a release before this one and cannot be upgraded; start this release on a new database".

**Cause:** The database is from 0.1.5 or an earlier release.
One baseline migration replaced the migration history of those releases, and nothing converts the database.

**Solution:** Start the server on a new, empty database.

**More:** [Databases from older releases](upgrades-and-backups.md#databases-from-older-releases).

### Saving a credential returns 409 secret_key_missing

**Symptom:** Saving the credentials of a datasource added in the app, an MCP source header, a Grafana connection token, a webhook signing secret, a model provider key, or an A2A agent credential returns `409 secret_key_missing`.

**Cause:** `SLASHOBSERVE_SECRET_KEY` isn't set, so the server can't encrypt what it stores.

**Solution:** Set the key, for example the output of `openssl rand -hex 32`, and keep it with your backups, because a restore can't read those values without it.

**More:** [Secret key](../get-started/install.md#secret-key).

### ClickHouse stays unhealthy after an upgrade

**Symptom:** In the demo, ClickHouse stays unhealthy after you upgrade.

**Cause:** An old demo volume predates the `slashobserve_ro` user or holds a different password for it.

**Solution:** Run `make demo-reset` to recreate the volumes.

**More:** [Quick start](../get-started/quick-start.md#stop-or-reset-the-demo).

### A demo datasource doesn't answer

**Symptom:** A datasource of the demo reports that it isn't answering.

**Cause:** The `es` and `os` datasources answer only on a stack that you started with `make demo-search`.

**Solution:** Run `make demo-check`, which waits up to three minutes for each read and prints `FAIL` with the reason for a datasource that doesn't answer.
To get `es` and `os`, run `make demo-search`.

**More:** [Check that every datasource answers](demo.md#check-that-every-datasource-answers).

## Sign-in

### Sign-in fails

**Symptom:** The sign-in page shows "The identity provider is unavailable. Try again shortly." and the log has `oidc discovery failed` with `error_code` `oidc_unavailable`.

**Cause:** The server fetches `ISSUER/.well-known/openid-configuration` on the first sign-in attempt, and that call failed or timed out after 10 seconds.
The issuer setting might also differ from the issuer that the provider reports.

**Solution:** Check that the provider is up and reachable from the server.
Set `SLASHOBSERVE_OIDC_ISSUER_URL` to the issuer exactly as the provider reports it in its discovery document, because the server compares the two values exactly.

**More:** [Check why sign-in fails](../connect/oidc.md#check-why-sign-in-fails).

## The agent and models

### Prompts return 503 agent_unavailable

**Symptom:** A prompt returns `503 agent_unavailable`, and the chat shows "No model is connected to this server."

**Cause:** No model provider is configured, so the built-in agent is off.

**Solution:** Set `SLASHOBSERVE_LLM_PROVIDER` and the provider's key, restart the server, and run `observe doctor` to see the model check pass.
In the demo, export the settings and run `make demo` again.

**More:** [LLM providers](../connect/llm-providers.md#turn-the-agent-on).

### A run fails with no_tool_call

**Symptom:** With a local model, a request fails with `no_tool_call` or `no_progress`.

**Cause:** The agent works only through tools, and the model answered in text instead of calling a tool.

**Solution:** Check that your model server lists the model as tool-capable.
If the model server has a switch for tool calling, turn it on, or try a model that is better at tool calls.

**More:** [Fix a run that fails with no_tool_call](../connect/local-models.md#fix-a-run-that-fails-with-no_tool_call).

### A run fails with a provider code

**Symptom:** A turn reads "The dashboard could not be built" or names a failure code such as `provider_auth`, `rate_limited`, `run_timeout`, or `budget_exhausted`.

**Cause:** The code says where the run stopped.
For example, `provider_auth` means that the model provider refused the server's API key, and `rate_limited` means that the provider is limiting requests.

**Solution:** For `provider_auth`, an Admin replaces the key in **Settings**, **Agents and models**, or in the server's `SLASHOBSERVE_LLM_*` environment, and then you try again.
For `rate_limited`, wait a minute and try again.
For `budget_exhausted` and `model_call_limit`, save what the run built or continue it, or ask an Admin about the limit.

**More:** [When a run fails](../use/chat.md#when-a-run-fails) lists every code with what to do.

### An investigation ends without a finding

**Symptom:** An investigation fails with `no_finding`, and the turn offers **Try again**.

**Cause:** The agent ended the run without saving a finding, even after one reminder to save it.

**Solution:** Ask a narrower question that names the service and the time range, or retry with `observe retry` or `POST /api/v1/observe/{id}/retry`, which starts a fresh run.

**More:** [When there is no finding](../use/investigate.md#when-there-is-no-finding) and [When an investigation fails](../concepts/investigate.md#when-an-investigation-fails).

### An investigation stops at its limit or on a provider error

**Symptom:** An investigation fails with `call_ceiling`, `model_call_limit`, `budget_exhausted`, `rate_limited`, `provider_error`, or `call_timeout`.

**Cause:** The run reached its call or cost limit, or the model provider failed it.

**Solution:** After a limit, the requester can continue with more calls (`observe continue REQUEST_ID`) or conclude with what the run has (`observe conclude REQUEST_ID`).
Replace `REQUEST_ID` with the ID of the request.
After a provider failure other than `provider_auth`, the requester can resume where the run stopped.

**More:** [Continue with more calls](../concepts/investigate.md#continue-with-more-calls) and [Resume](../concepts/investigate.md#resume).

### You need the log lines of a failed run

**Symptom:** A request or an agent run failed, and you want the cause from the server's log.

**Cause:** The server logs a fixed `error_code` and the IDs that locate a failure, and never a message from a driver or library.

**Solution:** Find the line, read its `error_code` and IDs, and then look up an agent request with `observe status ID`.
Replace `ID` with the ID of the request.
For an HTTP request, match the `request_id` to the response's `X-Request-Id` header and to the audit event.
For a failed model call, read the `llm call finished` line, and set `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS=true` only while you debug.

**More:** [Find out why a request failed](logging.md#find-out-why-a-request-failed) and [Find out why an agent run failed](logging.md#find-out-why-an-agent-run-failed).

## Datasources

### A datasource added in the app shows Unavailable

**Symptom:** A datasource added in the app appears as Unavailable with a reason, and dashboards that use it fail.

**Cause:** The secret key is missing or changed, a stored row no longer validates, or the address's domain is no longer on the outbound allowlist.

**Solution:** Set `SLASHOBSERVE_SECRET_KEY` back to the key that sealed the credentials, or edit the datasource and enter the credentials again.
For a row that no longer validates, edit the datasource.
For the allowlist, allow the domain again or change the address.
Then select **Recheck**.

**More:** [Fix a datasource that shows Unavailable](../connect/datasources-in-the-app.md#fix-a-datasource-that-shows-unavailable).

### A ClickHouse datasource is unhealthy

**Symptom:** A ClickHouse datasource shows as unhealthy, or its message says "The ClickHouse user holds a grant that reaches outside systems; revoke it".

**Cause:** The user isn't `readonly = 2`, or it holds a grant that reaches outside systems, such as `CREATE TEMPORARY TABLE` or a grant on `FILE`, `URL`, `REMOTE`, `S3`, or `MYSQL`.

**Solution:** Use `readonly = 2` rather than `1`, because the server sets per-query limits and refuses a user with `readonly = 1`.
Revoke the grant, whether it was given directly, through a role, or through `SOURCES` or `ALL`.

**More:** [Fix an unhealthy ClickHouse datasource](../connect/clickhouse.md#fix-an-unhealthy-clickhouse-datasource).

### A metrics query fails on a limit

**Symptom:** A query fails with a message that names a limit that it hit, or with `query_timeout`, or the table stops at the server's row limit.

**Cause:** The server caps every query by time, series, and points, and a datasource can set lower caps.

**Solution:** Add label matchers, aggregate with `sum by (label)`, or narrow the time range.

**More:** [Fix a query that hits a limit](../use/metrics.md#fix-a-query-that-hits-a-limit).

### An audit query is refused

**Symptom:** An audit search returns 422 `query_invalid`.

**Cause:** The server can't read the query, and the response carries `start` and `end`, the byte offsets of the problem.

**Solution:** Fix the span that the offsets point to.
The server searches a word that it takes for a misspelled operator, such as `andd`, as text and lists it in `warnings`, so correct the word when you meant it as an operator.

**More:** [Fix a query that is refused](../reference/audit-queries.md#fix-a-query-that-is-refused).

## Dashboards and observations

### A provisioned file doesn't become a dashboard

**Symptom:** The log has `provisioning a file failed` with a file `path` and an `error_code`, or the API lists the file under `errors`.

**Cause:** The server can't read the file, the file doesn't parse, or the file has a query that fails.
A file whose dashboard exists keeps its last saved version and shows the message as `last_error`.

**Solution:** Read the message, fix the file, and wait.
The server tries a failing file again every 30 seconds and clears the error when you fix the file, and one failing file never stops the others.

**More:** [Fix a file that fails](provisioning.md#fix-a-file-that-fails) and its [error codes](provisioning.md#error-codes).

### dashboards apply refuses a file

**Symptom:** `observe dashboards apply` fails with a code such as `invalid_spec`, `ambiguous`, `provisioned`, or `version_conflict`.

**Cause:** Each code names a cause: the Spec fails its checks, the folder holds more than one dashboard with the title, the dashboard comes from the provisioning directory, or someone saved a newer version during the apply.

**Solution:** Fix the Spec, rename one of the dashboards, change the provisioning file instead, or apply again.

**More:** [Why a file fails](../use/dashboards-as-code.md#why-a-file-fails).

### Edit is missing on a panel

**Symptom:** **Edit** is missing from the panel menu, or the editor is read-only.

**Cause:** You don't have Edit on the dashboard's folder, you are on a pinned older version, or the panel is a row or a placeholder.

**Solution:** Ask for Edit on the folder, select **Open latest version**, or edit a data panel instead.

**More:** [When Edit is missing](../use/edit-panel.md#when-edit-is-missing).

### A panel save is refused

**Symptom:** Saving a panel lists "This panel was rejected:" with each query and its problem, or says "The panel could not be checked right now."

**Cause:** A query is invalid or returns no data, or the check itself failed because a datasource didn't answer.

**Solution:** Fix the query, or select **Try again** when a datasource didn't answer.
Your draft stays in place after any refusal.

**More:** [A refused save](../use/edit-panel.md#a-refused-save).

### The server refuses text you wrote

**Symptom:** A write returns its usual error code and a `reason`, and the `error` message names the field, such as `title must be at most 200 characters; shorten it`.

**Cause:** The text breaks a rule on length, characters, or content.

**Solution:** Read the `error` message, find the `reason` in the reason table to see what to remove or shorten, and send the text again.

**More:** [Fix text the server refused](../reference/text-rules.md#fix-text-the-server-refused).

### Publishing an observation is refused

**Symptom:** Publishing returns `panel_failed`, `observation_changed`, `rca_limit`, `rca_unchanged`, `snapshot_too_large`, or `personal_folder`.

**Cause:** Each code names a cause, such as a panel that couldn't be frozen, a page that changed while the server froze it, an observation that already has 50 revisions, or an observation that sits in My Dashboards.

**Solution:** Publish again for a changed page, fix or remove the block that the response names, or move the observation to a shared folder.

**More:** [When a publish is refused](../use/observations.md#when-a-publish-is-refused).

## Webhooks

### A webhook stopped sending

**Symptom:** A webhook sends nothing, and its `disabled_reason` is `manual`, `gone`, `failing`, `owner`, or `secret_unreadable`.

**Cause:** An Admin disabled the webhook, the receiver answered `410 Gone`, 50 attempts in a row failed, its owner was deleted or stopped being an Admin, or `SLASHOBSERVE_SECRET_KEY` changed.

**Solution:** Fix the cause, and then enable the webhook with `PATCH` and `enabled: true`.
After a key change, rotate the secret first.
The webhook continues from the event that it stopped at, and `GET /api/v1/activity` with `since` shows what you might have missed.

**More:** [Fix a disabled webhook](../use/webhooks.md#fix-a-disabled-webhook).

### One event holds back all the others

**Symptom:** A retrying webhook shows a growing `waiting_events` count.

**Cause:** The receiver keeps refusing one event, and a webhook delivers in order.

**Solution:** Skip the oldest event with **Skip stuck event**, `observe webhooks skip WEBHOOK_ID`, or `POST /api/v1/webhooks/{id}/skip`.
Replace `WEBHOOK_ID` with the ID of the webhook.
The call returns `409 nothing_to_skip` when the webhook isn't retrying or is disabled, and `409 webhook_busy` while a server is delivering for it, so retry after a few seconds.

**More:** [Skip a stuck event](../use/webhooks.md#skip-a-stuck-event).
