---
title: Local models
description: Run the agent on a model served on your own machine or network through an OpenAI-compatible server such as Ollama, and what to expect from a small model.
---

The built-in agent can use a model that you serve yourself, so prompts and query results never leave your network.
This page helps the person who runs the server connect such a model.
Use a local model when your data must stay on your side, or when you want to try the agent without a hosted account.
Ollama, vLLM, the llama.cpp server, and LM Studio all work if they implement the Chat Completions API with tool calling.
The project doesn't vouch for any of them or for any model.

## Before you start

Before you connect a local model, make sure that you have the following:

- A model server that implements the Chat Completions API, with a model that supports tool calling.
- A network path from the host that runs the SlashObserve server to the model server.
- Access to the server's environment, and the right to restart the server.

## Connect a local model

1. Start your model server and load a model that supports tool calling.
   With Ollama, for example, pull the model and keep Ollama running.
2. Set these variables on the SlashObserve server and restart it:

   ```text
   SLASHOBSERVE_LLM_PROVIDER=openai
   SLASHOBSERVE_LLM_BASE_URL=http://localhost:11434/v1
   SLASHOBSERVE_LLM_MODEL=MODEL_NAME
   ```

   Replace `MODEL_NAME` with the name that your model server lists.
   Leave `SLASHOBSERVE_LLM_API_KEY` unset when the server needs no key, as Ollama does.
3. Check that the server can see the model:

   ```sh
   observe doctor
   ```

   The model check passes and shows the provider, the model and the effort.
   Without a model it fails with "no model is configured; prompts cannot run".
4. In the web app, open **Home** and enter a prompt.
   Name the metric, service, or table that you want, so the model has less to find.

The model calls come from the `slashobserve-harness` process that the server starts, so the server's host must be able to reach the model server's address.
The [outbound allowlist](../operate/outbound-access.md) doesn't cover these calls, so the server needs a network path to the model server and nothing else.

## Run it with the demo

In the demo stack, `localhost` is the server container itself, so point the base URL at the host's side of Docker:

```sh
export SLASHOBSERVE_LLM_PROVIDER=openai
export SLASHOBSERVE_LLM_BASE_URL=http://host.docker.internal:11434/v1
export SLASHOBSERVE_LLM_MODEL=MODEL_NAME
make demo
```

Replace `MODEL_NAME` with the name of your model.
`host.docker.internal` reaches the host on Docker Desktop.
On a Linux Docker engine, use the host's address on the Docker bridge, such as `http://172.17.0.1:11434/v1`, and make the model server listen on that address.
Run `make demo` again after you change a variable.

The demo forwards only `SLASHOBSERVE_LLM_PROVIDER`, `SLASHOBSERVE_LLM_MODEL`, `SLASHOBSERVE_LLM_API_KEY`, `SLASHOBSERVE_LLM_BASE_URL`, and `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS` from your shell.
Any other LLM setting, such as `SLASHOBSERVE_LLM_EFFORT` or `SLASHOBSERVE_LLM_IDLE_TIMEOUT`, needs a line in the server's `environment` in `deploy/compose/compose.yaml`.

## Help a small or slow model

Dashboard quality depends heavily on the model, and small models are much weaker at it than large hosted ones.
Expect them to call tools with arguments that fail the checks, to stop before every planned panel is saved, or to answer in text instead of calling a tool.
The server checks every save by running its queries, so a weak model produces fewer panels or a failed request, never a dashboard whose queries don't run.

These changes help:

- Give the model the largest context window that the server allows, because the agent's instructions, tool definitions, and tool results all go into the window.
  With Ollama, set `OLLAMA_CONTEXT_LENGTH` before you start it.
- Raise `SLASHOBSERVE_LLM_IDLE_TIMEOUT` for a model that takes longer than 180 seconds before its first token, or set it to `0` for no limit.
- Keep at least one time limit.
  With both LLM timeouts and `SLASHOBSERVE_AGENT_RUN_TIMEOUT` at `0`, a model call that stalls runs until someone cancels the run.
- Set `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS=true` to see why a server refused a request.
  The setting adds the server's own error message to the log line of a failed call.
- Name the metric, service or table in the prompt.

## Fix a run that fails with no_tool_call

The agent works only through tools: it reads metrics, labels and rows with them and saves every panel with one.
The agent's plain text is only the live text shown while it works, never a saved result.
A model that answers in text instead of calling a tool saves nothing, and the request fails with `no_tool_call` or `no_progress`; [Read a turn](../use/chat.md#read-a-turn) lists the failure codes.
To fix the failure, take these steps:

1. Check that your model server lists the model as tool-capable.
2. Start the server with tool calling turned on, when it has such a switch.
3. Try a model that is better at tool calls.

## Cost of a local model

A local model has no price in the built-in table, so the run cost shows as "Not priced".
The server refuses to start when you set `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` and the model has no price.
To price a local model, see [Price a model that is not in the table](llm-providers.md#price-a-model-that-is-not-in-the-table).

## Reference

[Configuration](../reference/configuration.md#llm) lists every LLM setting, and [LLM providers](llm-providers.md) covers Anthropic and hosted OpenAI-compatible servers.

### Settings for a local server

These variables matter for a local server:

| Variable | Value for a local server |
| --- | --- |
| `SLASHOBSERVE_LLM_PROVIDER` | `openai`, the value for every OpenAI-compatible server, not only OpenAI's own. |
| `SLASHOBSERVE_LLM_BASE_URL` | The server's API root. |
| `SLASHOBSERVE_LLM_MODEL` | Required, because there is no safe default. |
| `SLASHOBSERVE_LLM_API_KEY` | Unset for a server that needs no key. |
| `SLASHOBSERVE_LLM_EFFORT` | Unset, unless the server accepts a reasoning effort. |
| `SLASHOBSERVE_LLM_IDLE_TIMEOUT` | `180s` by default, `0` for none. |
| `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` | `10m` by default, `0` for none. |
| `SLASHOBSERVE_LLM_MAX_TOKENS` | `16000` by default. |
| `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS` | `false` by default. |

Details of these settings:

- The base URL is the part before `/chat/completions`, such as `http://localhost:11434/v1` for Ollama.
  It must be an absolute `http` or `https` URL, and it can have a path.
  It must not have a query, a fragment, or user info, and the server refuses to start with a URL that does.
- The provider name isn't case sensitive.
  Leave the base URL unset to call OpenAI itself.
- `SLASHOBSERVE_LLM_IDLE_TIMEOUT` retries a call that receives nothing from the server for that long.
  The agent tries a call that fails with a rate limit, a timeout, a server error, or a dropped connection up to 4 times with backoff.
- `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` bounds each call with its retries.
- `SLASHOBSERVE_LLM_MAX_TOKENS` is the output cap of a call, `1024` to `64000`.
  After the first call of a run, calls are capped at half of it, but not below `8192`.
  A call that stops at that lower cap runs again with the full cap.

### How the agent calls the server

The agent makes each call in this way:

- The agent calls the Chat Completions endpoint with streaming on and asks the server to include usage in the stream.
- The agent sends the output cap as `max_completion_tokens`, not `max_tokens`.
- The agent sends the tool definitions with every call and reads tool calls from the stream.
- The host that runs `slashobserve-harness` must be able to reach the model server.
  The server gives that process the model settings, including the key, when it claims a run.

### Effort

The agent sends `SLASHOBSERVE_LLM_EFFORT` as the reasoning effort only when you set it.
The value must be one of `none`, `minimal`, `low`, `medium`, `high`, or `xhigh`, in any case, or the server refuses to start.
When you leave it unset, the agent sends nothing and the server uses its own default, which is what most local servers expect.
The first call of a run that has saved nothing yet runs one step higher: `low` becomes `medium`, and `medium` becomes `high`.
A server that doesn't accept the parameter answers every call with a provider error, so unset the variable if that happens.

## See also

- [LLM providers](llm-providers.md) for Anthropic and hosted OpenAI-compatible servers.
- [Configuration](../reference/configuration.md#llm) for every LLM setting.
- [How the agent builds a dashboard](../concepts/agent.md) for the limits and guards that shape a run.
- [The demo](../operate/demo.md) for the stack `make demo` starts.
