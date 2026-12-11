---
title: LLM providers
description: Turn the built-in agent on with an Anthropic key or an OpenAI-compatible server, see what a run costs, and know what happens with no provider.
---

The built-in agent turns a prompt into a saved dashboard or an investigation by calling tools against your datasources.
It needs a language model, which you connect by setting `SLASHOBSERVE_LLM_PROVIDER`.
You choose Anthropic or any server that speaks the OpenAI Chat Completions API.
This page helps the person who runs the server connect a provider, choose its models, and read what a run costs.

## Before you start

Before you connect a provider, make sure that you have the following:

- An API key for Anthropic, or the address and a model name of an OpenAI-compatible server that supports tool calling.
- Access to the server's environment, and the right to restart the server.

## Turn the agent on

1. Create an API key with your provider.
2. Set these variables on the server and restart it:

   ```text
   SLASHOBSERVE_LLM_PROVIDER=anthropic
   SLASHOBSERVE_LLM_API_KEY=ANTHROPIC_API_KEY
   ```

   Replace `ANTHROPIC_API_KEY` with your Anthropic API key.
   The default model is `claude-sonnet-5-5`.
   For an OpenAI-compatible server, see [Use an OpenAI-compatible server](#use-an-openai-compatible-server).
3. Check that the model is configured:

   ```sh
   observe doctor
   ```

   The model check passes and shows the provider, the model, and the effort, instead of failing with "no model is configured; prompts cannot run".
4. In the web app, open **Home**.
   Without a model, the page says "No model is connected to this server."
   With a model, `GET /api/v1/agent` answers `available: true`.

The agent sends what its tools return to the provider: datasource and metric names, label values, sampled rows and query results.
Choose a provider whose data handling fits what your datasources contain.

## Use another Anthropic model

Set `SLASHOBSERVE_LLM_MODEL`, for example `claude-opus-5-5` for harder prompts or `claude-haiku-5-5` for lower cost.
The server doesn't check the model name.
`SLASHOBSERVE_LLM_EFFORT` sets the effort level: `low`, `medium`, `high`, `xhigh`, or `max`.
When you leave it unset, an investigation and a question about a dashboard or an observation run at `high`, and every other run sends no effort, so the provider's default applies.
To read the key from a file, such as a Docker or Kubernetes secret, use `SLASHOBSERVE_LLM_API_KEY_FILE` instead.
Set only one of the two.

People pick the model and effort of one run from the models that the provider lists for your key and the models that you enter in `SLASHOBSERVE_LLM_MODELS`.
They pick in one of these ways:

- The model and effort menu in the chat box.
- `model` and `effort` on a request.
- `--model` and `--effort` in the CLI.
- `observe models` and the `list_models` tool, which show what is allowed.

Every listed model gets every effort that its provider allows, and a model that rejects an effort fails its run.
The built-in agent fetches the provider's list with `GET /v1/models` when the server starts, every 6 hours, and when an Admin refreshes the list.
A server therefore shows every model that its key can use without any variable, and an Admin can hide the models that shouldn't be offered.
[Models and providers](../operate/models-and-providers.md#fetched-model-lists) has the rules.
A server with only the `SLASHOBSERVE_LLM_*` variables above runs every request that picks no model on `SLASHOBSERVE_LLM_MODEL` with `SLASHOBSERVE_LLM_EFFORT`.
[Configuration](../reference/configuration.md#details-of-slashobserve_llm_models) has the rules.
To offer the models of a second provider, or of a server of your own, without changing the environment, an Admin can add the provider in **Settings**, **Agents and models**; see [Models and providers](../operate/models-and-providers.md).

To send `anthropic` calls through a gateway, set `SLASHOBSERVE_LLM_BASE_URL` to the root of the gateway without `/v1`, because the agent adds that path itself.

## Use an OpenAI-compatible server

`openai` talks to any server that implements the Chat Completions API with tool calling.
The model is required, because there is no safe default.
Set these variables:

```text
SLASHOBSERVE_LLM_PROVIDER=openai
SLASHOBSERVE_LLM_MODEL=MODEL_NAME
SLASHOBSERVE_LLM_API_KEY=API_KEY
```

Replace `MODEL_NAME` with the name of the model and `API_KEY` with the key for the server.

Leave `SLASHOBSERVE_LLM_BASE_URL` unset to use OpenAI.
To use another server, set it as the server expects, so include `/v1`.
For a local Ollama, which needs no key, set these variables:

```text
SLASHOBSERVE_LLM_PROVIDER=openai
SLASHOBSERVE_LLM_MODEL=llama3.1
SLASHOBSERVE_LLM_BASE_URL=http://localhost:11434/v1
```

The model must support tool calling.
Inside a container, `localhost` is the container itself.
Use an address that the container can reach, such as `http://host.docker.internal:11434/v1` on Docker Desktop.
The project doesn't vouch for any particular local model, and dashboard quality depends heavily on the model.
[Local models](local-models.md) covers running the agent on a model you serve yourself.

`SLASHOBSERVE_LLM_EFFORT` sets the reasoning effort that the agent sends with each call: `none`, `minimal`, `low`, `medium`, `high`, or `xhigh`.
When you leave it unset, the agent sends nothing and the server uses its own default.
A reasoning model spends output tokens on reasoning before it answers, so a lower effort such as `low` can shorten each call on some gateways.
A gateway that doesn't accept the parameter answers every call with a provider error, so unset the variable if that happens.

## Run the agent with no provider

With `SLASHOBSERVE_LLM_PROVIDER` unset, the server starts normally and everything except the built-in agent works.
You can still create and edit dashboards through the API.
An agent of your own connects over [MCP](../use/mcp.md) and takes runs with its own model, so it needs no provider here.
These behaviors change without a provider:

- The endpoints that start the built-in agent answer `503 agent_unavailable`.
  They are `POST /api/v1/observe` for a request the built-in agent would take, suggestions, health repairs and query drafts.
- A message that mentions `@observer` is saved, and its `run_refusal` is `agent_unavailable`.
  Turning the agent on later doesn't replay the message.
- The box on Home and the Ask page says no model is connected.
- `GET /api/v1/agent` answers `available: false`, and `observe doctor` reports that no model is configured.

## Turn the built-in agent off

Set `SLASHOBSERVE_BUILTIN_AGENT=off` on every server and restart them to remove the built-in agent from the install.
The default is `on`, and any other value stops the server at start-up with `invalid_config`.
In the Helm chart, set `builtinAgent: false`.
An agent of your own that connects over [MCP](../use/mcp.md) keeps working.
These behaviors change when the agent is off:

- The server reads no `SLASHOBSERVE_LLM_*` variable, so a provider that is set or misconfigured doesn't stop start-up, and no agent process starts.
- `POST /api/v1/observe` and the other endpoints that start the built-in agent answer as they do with no provider.
- The model list, the model providers and the query and agent drafts answer `404 agent_off`.
  They are `GET /api/v1/models`, every route under `/api/v1/model-providers`, `POST /api/v1/datasources/{uid}/draft-query` and `POST /api/v1/saved-agents/draft`.
- The MCP tools `draft_query`, `draft_agent`, `claim_draft`, `finish_draft`, `claim_model_list`, `finish_model_list` and `list_models` leave `tools/list`, and the server instructions and tool descriptions stop pointing at them.
- `SLASHOBSERVE_MODEL_PROVIDERS_FILE` stops start-up with `invalid_config`, because the providers it lists need the agent.
  A workspace folder's `model-providers.yaml` is skipped with one warning, so a provision directory that other installs share still starts.
- The `saved_agent_triggers` job isn't registered, so no saved agent wakes on a trigger, and neither is the `a2a_push` job.

`agent_off` differs from `503 agent_unavailable`: the first means the install or the workspace switched the agent off, and the second means it is on but has no model.

An Admin can also turn the built-in agent off for one workspace with the `builtin_agent` [workspace setting](../operate/workspace-settings.md), while the install keeps it on.
In that workspace the routes, the `/me` flags, the MCP tools and the web app behave as listed above, and other workspaces keep the agent.

## Allow the agent's network calls

The model calls come from `slashobserve-harness`, the process that the server starts whenever a provider is configured, not from the server itself.
The process calls `api.anthropic.com` for `anthropic` and `api.openai.com` for `openai`, over HTTPS, unless `SLASHOBSERVE_LLM_BASE_URL` names another server.
The [outbound allowlist](../operate/outbound-access.md) doesn't cover the server's own provider, so a firewall that restricts egress must allow the host.
A provider that an Admin added does go through the allowlist; see [Models and providers](../operate/models-and-providers.md#what-protects-the-key-and-the-address).

The process also makes the model calls of query drafts.
The server hands the process the provider settings, including the key, when it claims a run or a query draft, so the process needs no settings of its own.
The server gives the process only `PATH`, `HOME`, and `TZ` from its own environment.
A proxy variable such as `HTTPS_PROXY` set on the server doesn't reach the process, and neither do the provider's own variables such as `ANTHROPIC_API_KEY` or `OPENAI_BASE_URL`.
Set every value through `SLASHOBSERVE_LLM_*`.

The process tries a call that fails with a rate limit, a timeout, a server error, or a dropped connection up to 4 times with backoff, inside the request timeout.

## Run cost

Every finished request reports `usage.cost_usd`, an estimate in US dollars of what the attempt that finished it cost.
The estimate comes from the token counts of the attempt's model calls and the server's price table, so it isn't an invoice.
A request that is retried after a lost lease reports the attempt that finished, not the sum of its attempts.
A model call that fails or times out still counts: the built-in agent adds the tokens that the provider reported before the failure, and when the provider reported none after the response started, an estimate of the input from the size of the request.
A call that the provider refused before answering counts nothing, and neither does a call that you cut short by canceling the run.

The cost shows in these places:

- The web app.
- `observe status`.
- The request's `usage`.
- The `run.succeeded`, `run.failed`, and `run.canceled` events of the [activity log](../use/activity.md).

The Agent Studio adds up the recorded costs of each agent's runs over the last 7 days, and shows "Not priced" when a finished run has no cost.

### Price a model that is not in the table

`SLASHOBSERVE_LLM_PRICES_FILE` replaces the whole table with a file of the same shape, so you can price an OpenAI-compatible model.
The server doesn't merge the file with the built-in table, so list every model that you use.
Each entry gives `input`, `output`, `cache_read`, and `cache_write` rates, and an optional `match` list of name prefixes:

```yaml
models:
  llama3.1:
    { input: 0.2, output: 0.6, cache_read: 0, cache_write: 0, match: [llama3.1] }
```

The server refuses to start when the file is unreadable, malformed, empty, has a negative rate, has an unknown field, lists a prefix twice, or holds more than one YAML document.
It also refuses to start when `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` is set and the model has no price for every token class.

### The built-in price table

The table lists these models, in US dollars per million tokens:

| Model | Input | Output | Cache read | Cache write |
| --- | --- | --- | --- | --- |
| `claude-opus-5-5` | 4.00 | 20.00 | 0.20 | 5.00 |
| `claude-sonnet-5-5` | 2.00 | 10.00 | 0.20 | 2.50 |
| `claude-haiku-5-5` | 0.10 | 0.50 | 0.01 | 0.125 |

The server prices a model by its exact name, and otherwise by the longest listed prefix, so it prices a dated id such as `claude-haiku-5-5-20261001` too.
A token class that the model used and that has no rate leaves the cost empty, never zero, and a model that isn't in the table has no cost.
The table holds one rate per token class and has no long-prompt pricing tier, so the cost of a model that has such a tier is underestimated above its threshold.
The table also holds a `replay` model, priced at zero, for the replay provider that tests use.

## Reference

The server reads these LLM variables:

| Variable | Default | Notes |
| --- | --- | --- |
| `SLASHOBSERVE_LLM_PROVIDER` | unset | `anthropic`, `openai` or `replay`. Unset turns the agent off. |
| `SLASHOBSERVE_LLM_MODEL` | `claude-sonnet-5-5` for `anthropic` | Required for `openai`. |
| `SLASHOBSERVE_LLM_MODELS` | unset | Other models of the same provider that the server always offers for a run, besides the ones that the provider lists; see [Configuration](../reference/configuration.md#details-of-slashobserve_llm_models). |
| `SLASHOBSERVE_LLM_API_KEY` | none | Required for `anthropic`. |
| `SLASHOBSERVE_LLM_API_KEY_FILE` | none | A file holding the key. Not with `SLASHOBSERVE_LLM_API_KEY`. |
| `SLASHOBSERVE_LLM_BASE_URL` | the provider's own | Without `/v1` for `anthropic`, with it for `openai`. |
| `SLASHOBSERVE_LLM_EFFORT` | `high` for investigations on `anthropic`, and the provider's default for other runs | Values depend on the provider. |
| `SLASHOBSERVE_LLM_PRICES_FILE` | the built-in table | Replaces the price table. |

The provider is lower-cased, so `Anthropic` works.
A key file must be readable and not empty, and the server trims the key.
`SLASHOBSERVE_LLM_MAX_TOKENS`, `SLASHOBSERVE_LLM_REQUEST_TIMEOUT`, `SLASHOBSERVE_LLM_IDLE_TIMEOUT` and the other agent settings are in [Configuration](../reference/configuration.md).

## See also

- [Local models](local-models.md) to run the agent on a model you serve yourself.
- [Models and providers](../operate/models-and-providers.md) for the models an Admin adds in Settings.
- [Configuration](../reference/configuration.md#llm) for every LLM setting.
- [How the agent builds a dashboard](../concepts/agent.md) for what a run does with the model.
