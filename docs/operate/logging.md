---
title: Logging
description: Set the log level and format, find the cause of a failed request, run, or startup in the logs, and see what the server never logs.
---

This page helps an operator set the server's log level and format, follow a failure from a log line to its cause, and know what a log line never holds.
The server writes JSON logs to standard error by default.

The server doesn't log secrets, prompt text, query text, or tool results.
It never logs the database URL, the OIDC client secret, or the LLM key.

## Before you start

Make sure you have:

- Access to the server's environment, or on Kubernetes to the chart values, and a way to restart the server.
- Where the server's standard error goes, such as `kubectl logs` or your log pipeline.

## Set the log level and format

Set `SLASHOBSERVE_LOG_LEVEL` to `debug`, `info`, `warn`, or `error`; the default is `info`.
Set `SLASHOBSERVE_LOG_FORMAT` to `json` or `text`; the default is `json`.
On Kubernetes, the chart values `logLevel` and `logFormat` set them.
For example, to log at the debug level in text format:

```sh
SLASHOBSERVE_LOG_LEVEL=debug SLASHOBSERVE_LOG_FORMAT=text slashobserve-server
```

The built-in agent runs in a child process, `slashobserve-harness`, and logs at the same level.
The server copies the child's log lines into its own log with `component=harness`.
When the child stops, it logs `harness stopped` with `shutdown` set to `drained`, or to `forced` when it didn't finish within 5 seconds of `SIGTERM`.
The server's `harness exited` line then has `exit_code` 0 or 124.
The `harness stopped` line also has `released`, the runs that the child handed back with `release_run`, and `not_released`, the runs that it still held when it logged the line.
A `not_released` above 0 isn't a fault to fix: the server requeues those runs when the child exits.

## Find out why a request failed

Every line about a failure carries a short fixed `error_code` and the IDs that locate it.
The server logs no error message from a driver or library, because the message can echo a query, a connection detail, or a credential.

1. Find the line for the failure and read its `error_code`, such as `tool_failed`, `session_lookup_failed`, or `readiness_check_failed`.
2. Read the IDs on the line, such as `agent_request_id`, `dashboard_id`, `principal_id`, or a datasource `uid`.
3. For an agent request, look it up with `observe status ID` or `GET /api/v1/observe/{id}`.
   Replace `ID` with the ID of the request.
4. For an HTTP request, take the `request_id` and match it to the response's `X-Request-Id` header and to the audit event that the request records.
   One ID joins all three.

An error line has these other fields:

- `error_type` is the Go type of the innermost error.
- `sqlstate` is set when the cause is a Postgres error.
- `errno` is the operating system's text, such as `connection refused`, when the cause is a system error.

## Find out why the server did not start

A fatal error at startup logs `server exiting` with an `error_code`.
The line keeps a message that the server wrote itself from your settings, for example `SLASHOBSERVE_SESSION_TTL: must be between 5m and 720h`, and the listen address errors from the operating system.
The line never echoes a setting that is a URL.

The server logs a failure to reach Postgres, apply migrations, build a datasource, or set up sign-in by code and error type, so the log never shows the connection string, the user, or the database name.
The line adds only what the server knows from your settings or from the operating system.
The following table lists the codes:

| `error_code` | What the line adds |
| --- | --- |
| `database_unavailable` | `db_host` and `db_port` from `SLASHOBSERVE_DATABASE_URL`, `errno` for a network failure such as `connection refused`, and `sqlstate` for a Postgres error. |
| `invalid_database_url` | Nothing. The server couldn't parse the setting. |
| `migration_failed` | `migration_version` and `sqlstate`. |
| `datasources_failed` | `datasource_uid`, and for a validation failure that the server wrote itself, such as a limit or URL scheme problem, a `detail` message. |

For anything else, test the connection yourself:

```sh
psql "$SLASHOBSERVE_DATABASE_URL"
```

## Find out why an agent run failed

The server logs one line when an agent request ends:

- `agent request succeeded` at `INFO`, with `agent_request_id`, `dashboard_id` when the request has a dashboard, `version` when it saved one, and `attempt`.
- `agent request failed` at `WARN`, with the same IDs and `error_code`, the failure code that the request shows, such as `rate_limited`, `run_timeout`, `budget_exhausted`, or `lease_expired`.

The agent logs `run started` (`run_id`, `attempt`, `kind`, `mode`) and `run finished` at `INFO`.
`run finished` carries `model_calls`, `retries`, `compactions`, `renewals`, and `model_ms`.
The agent logs `run failed` at `WARN` with the same counters and its `failure_code`.
No line holds a tool input or result.

A failed call to the model provider logs one `llm call finished` line at `WARN`.
A call that succeeded logs nothing.
The line carries these fields:

- `run_id`: the ID of the agent request.
- `provider`.
- `status`: the provider's last HTTP status, or 0 when the last attempt got no answer.
- `failure_code`: one of `call_timeout`, `rate_limited`, `provider_auth`, or `provider_error`.
- `idle_timeout`: set when the call stalled.
- When the provider sent them, `provider_error_type`, `provider_error_code`, `provider_error_param`, `request_id`, and `retry_after`.
- When `status` is 0, `provider_error_reason`, which says where the call failed, and `provider_error_detail` when there is one.

The following table lists the values of `provider_error_reason`:

| `provider_error_reason` | The call | `provider_error_detail` |
| --- | --- | --- |
| `request_failed` | failed before or while reading the provider's answer, as on a network error | the error's class, such as `TypeError` |
| `stream_error` | was answered, and the provider sent an error in the stream | the provider's error type, such as `overloaded_error` |
| `stream_aborted` | was answered, and the stream ended early with no error | none |
| `no_finish` | was answered, and the stream ended without a finish reason | none |
| `unknown_finish` | ended with a finish reason that the agent doesn't know | the provider's finish reason |

The agent never retries `provider_auth`, which is a 401 or 403 or an authentication or permission error from the provider, and its log line never carries the API key.
Before giving up, the agent retries a `rate_limited` call, a stalled call, a `provider_error` with `status` 0, and the statuses 408, 500, 502, 503, 504, and 529, up to 4 attempts in all.
Each retry logs one `llm call retried` line at `WARN`, with `run_id` (or `draft_id` for a query draft), `attempt`, `wait_ms`, `provider`, `status`, `failure_code`, and, when set, `provider_error_reason`.

The server logs these values only when they are plain tokens.
The line never holds the prompt, the model's reply, a tool input or result, or the provider's error message, unless you turn the message on.

## Provider error messages

Set `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS=true` to add the provider's own error message to a failed `llm call finished` line as `provider_error_message`.
Use the setting for debugging only.
A provider can echo parts of the prompt in its message, and the server logs one `WARN` at startup while the setting is on.

The server never logs the message of a call that the provider refused for its API key (`failure_code` `provider_auth`), because providers echo a masked part of the key in it.
The server removes the API key from the message, replaces newlines and other control characters with spaces, and cuts the message to 1024 bytes.
The server never adds the message to the error stored on an agent request or returned by the API.

## Reference

### Log levels

The following table lists the log levels:

| Level | Meaning |
| --- | --- |
| `DEBUG` | Detail for each step, such as the health checks, scrapes of `/metrics`, and the agent's `run brief loaded`. |
| `INFO` | Normal lifecycle: startup, `harness started`, an agent request that saved, a run that started, finished, or ended by the server. |
| `WARN` | Degraded or recoverable: a failed model call, an agent request or run that failed, a datasource that turned unhealthy. |
| `ERROR` | A failure that you must act on: the database, a migration, a run result that the server couldn't record, or `run loop crashed` in the agent. |

### Request lines

A request log line records the method, the path, the status, the response size in `bytes`, and the duration.
The line also carries the `route` template.
For `/api/v1`, `/mcp`, and the OAuth routes, the line carries the `request_id` and, once the caller is signed in, the `principal` (`user:ID` or `service_account:ID`).
Every request line carries `workspace_id`, the ID of the workspace that served the request.
The first workspace is `00000000-0000-0000-0000-000000000001`, which the `database ready` line at startup also names.
Other lines carry `workspace_id` when the server writes them within a request, a run, or a scheduled job.

The path never includes the query string, and the server replaces the token of a public link with `:token`.

### Other lines

Other lines follow these rules:

- The server logs a panic by its Go type (`panic_type`), never its value.
- A datasource that turns unhealthy logs `datasource unhealthy` once, with its `uid` and `type`.
  It doesn't log again until the datasource has recovered.
- A datasource added in the app that the server can't load logs `stored datasource cannot be used` (it then shows as Unavailable) or `stored datasource not loaded` (it isn't registered at all), with its `uid`, `type`, and an `error_code`.
  The server writes the line once per saved version of the datasource, so it repeats only after someone saves the datasource again.

  | `error_code` | Cause |
  | --- | --- |
  | `datasource_no_secret_key` | The datasource has credentials and `SLASHOBSERVE_SECRET_KEY` isn't set. |
  | `datasource_credentials_unreadable` | The server's secret key can't read the sealed credentials. |
  | `datasource_definition_not_json` | The stored definition isn't valid JSON. |
  | `datasource_definition_invalid` | The stored definition no longer validates. |
  | `datasource_definition_not_opened` | The stored definition validates but the server can't open the datasource from it. |
  | `datasource_not_loadable` | The stored definition can't be used for another reason. |
  | `datasource_server_owned` | A datasource from the datasources file or built into the server has the same uid, so the server doesn't load the app one. |
  | `datasource_not_loaded` | Any other cause. |
- A refused sign-in also logs the domain of the email address.
  A failed code exchange logs the provider's `oauth_error` code, such as `invalid_grant`, when it is a plain code.
- The server logs a line of the harness child that isn't JSON as `harness output` with the text in `line`.
  The server cuts a line longer than 4096 bytes and marks it `truncated=true`.

## See also

- [Metrics](metrics.md) has the series to alert on beside the logs.
- [Audit trail](audit.md) records who did what, which a log line does not.
- [Configuration](../reference/configuration.md#server-and-logging) lists the logging settings.
