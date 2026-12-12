---
title: Models and providers
description: Add model providers to a workspace beside the server's own, pick their models for a run, and know how provider keys and base URLs are protected.
---

The built-in agent runs on a model provider.
The server's own provider comes from the `SLASHOBSERVE_LLM_*` environment variables, and it stays the default of every workspace.
An Admin can add more providers to a workspace, such as a second Anthropic account, OpenAI, or a server of your own like vLLM, Ollama, or a gateway.

This page helps an Admin add model providers to a workspace, pick their models for a run, and understand how the server protects a provider's key and address.
[LLM providers](../connect/llm-providers.md) covers turning the agent on in the first place.

## Before you start

Make sure you have:

- The Admin role in the workspace.
- The built-in agent turned on, with `SLASHOBSERVE_LLM_PROVIDER` set.
  Without it, adding a provider returns `409 no_environment_provider`.
- The provider's kind (`anthropic`, `openai`, or `openai_compatible`), its API key, and, for `openai_compatible`, its base URL.

## The server's own provider

The provider that `SLASHOBSERVE_LLM_PROVIDER` names appears in **Settings**, **Agents and models**, on the **Model providers** card with the note "Set by the server's environment".
The card is read only: you can't change it in the app or the API, and the server doesn't store it.
A server that has only these variables works as it always did, and every workspace runs on it.

A provider that you add in the app only adds models next to the server's own.
With `SLASHOBSERVE_LLM_PROVIDER` unset, the agent is off, so adding a provider returns `409 no_environment_provider`.

## Add a provider

1. Sign in as an Admin and open **Settings**, then **Agents and models**.
2. On the **Model providers** card, select **Add a provider**.
3. In the form that opens, fill in these fields:
   - **Kind**: one of `anthropic`, `openai`, or `openai_compatible`.
     Use `openai_compatible` for any server that speaks the OpenAI Chat Completions API with tool calling.
   - **Name**: the label that people see in the model picker, at most 60 characters and unique in the workspace.
   - **Base URL**: the address where the server calls the provider.
     The field is required for `openai_compatible`.
     For the other two kinds, the field is optional, and without it the server uses the provider's own address.
     Write the address the way `SLASHOBSERVE_LLM_BASE_URL` is written: without `/v1` for `anthropic`, and with `/v1` for the OpenAI kinds.
   - **API key**: the provider's key.
     The `anthropic` and `openai` kinds need a key, and `openai_compatible` can go without one.
   - **Models**: optional model names to offer whatever the provider lists, up to 50.
     The server fetches the provider's own list after the save, so most providers need none; see [Fetched model lists](#fetched-model-lists).
   - **Default effort**: the effort that a run uses when it names none.
     The field is optional, and the value must be one that the kind takes: `low`, `medium`, `high`, `xhigh`, or `max` for `anthropic`, and `none`, `minimal`, `low`, `medium`, `high`, or `xhigh` for the OpenAI kinds.
     Left empty, an `anthropic` provider runs at medium, and at high for an investigation or a question about a dashboard or an observation.
     The other kinds send no effort.
4. Select **Add provider**.

A workspace holds at most 20 providers.
To keep them in version control instead, [provision them from a file](provisioning.md#provision-model-providers).
A provisioned provider is read only in the app, the API, and the CLI.
The server doesn't check that a model name you enter exists at the provider, so a wrong name fails the first run that uses it.

The CLI does the same, and every command needs an Admin key.
In these examples, replace `OPENAI_KEY` with your provider's key and `PROVIDER_ID` with the `ID` that `observe models providers list` prints:

```sh
printf '%s' "$OPENAI_KEY" | observe models providers add \
  --kind openai --label OpenAI --model gpt-5 --key-file -
observe models providers add \
  --kind openai_compatible --label vLLM \
  --base-url http://vllm.internal:8000/v1 --model llama-3.3-70b
observe models providers list
observe models providers refresh
observe models providers edit PROVIDER_ID --model llama-3.3-70b --model qwen3-32b
observe models providers remove PROVIDER_ID
```

The API has these routes:

- `GET /api/v1/model-providers`
- `POST /api/v1/model-providers`
- `POST /api/v1/model-providers/refresh`
- `PATCH /api/v1/model-providers/{id}`
- `PUT /api/v1/model-providers/{id}/hidden-models`
- `DELETE /api/v1/model-providers/{id}`

The server audits each change as `model_provider.create`, `model_provider.update`, or `model_provider.delete`, and hiding models is a `model_provider.update`.
A refresh changes no setting, so the server doesn't audit it.
No MCP tool manages providers, because stored credentials belong to an Admin and never reach an agent.

## Fetched model lists

A provider's key can use more models than anyone enters by hand.
The built-in agent asks each provider for its models with `GET /v1/models`, which lists models and never generates, and the server keeps the answer.
The server makes no model call itself: the request goes to the agent harness over its local channel, and the harness holds the key only for that request.

The fetched lists follow these rules:

- The model picker offers every fetched model, with the name that the provider gives it.
  Anthropic sends a display name, and OpenAI and the OpenAI-compatible servers send IDs only, so the ID is the name.
  From an OpenAI or OpenAI-compatible list, the harness leaves out IDs that are clearly not chat models: embedding, tts, whisper, dall-e, gpt-image, moderation, transcribe, babbage, and davinci.
- Models that you enter for a provider are always offered and come first.
  For the server's own provider, these are the models in `SLASHOBSERVE_LLM_MODELS`.
  `SLASHOBSERVE_LLM_MODEL` stays the default.
- The server fetches the lists in these cases:
  - When you add a provider or change its address or key.
  - Once when the server starts with the agent up.
  - Every 6 hours.
  - When an Admin selects **Refresh models** in **Settings**, **Agents and models**, runs `observe models providers refresh`, or calls `POST /api/v1/model-providers/refresh`.
- A refresh returns `503 agent_unavailable` while the built-in agent isn't running.
- A fetch that fails keeps the last list and shows the reason on the provider, such as that the provider refused the key or couldn't be reached.
  A fetch that succeeds but lists no models counts as a failure too, and keeps the last list.
  Saving a provider never fails because the server couldn't fetch its list.
- Changing a provider's address or key drops its fetched list, because the old list belongs to the old account, and the server fetches a new one.
  Until that fetch succeeds, the provider offers only the models you entered and shows the reason.
  The hidden models are kept.
- A refresh keeps any model that a saved agent, a trigger, or a queued run or chat turn names, even when the provider no longer lists it.
- When a pass ends because the built-in agent isn't running or a fetch timed out, the server tries again after a minute, up to 10 times.
- The address checks of the provider apply to the list call.
  The server doesn't call an address that is link-local, a cloud metadata address, or off the [outbound allowlist](outbound-access.md), and the provider shows that reason.
- **Settings**, **Agents and models** shows each provider's fetched models with the time of the last fetch, or the reason the last fetch failed.
- An Admin can hide a fetched model by clearing its checkbox there, and the model stays hidden through later fetches.
  The server refuses with `409 provider_in_use` to hide a model that a saved agent, a trigger, or a queued run or chat turn names.
  A model that you entered stays offered even when hidden, so remove it from the list that you entered instead.
- While a run cost limit or a daily cost limit is set, in the environment or in the workspace settings, the server doesn't offer a fetched model that has no price in the [price table](../connect/llm-providers.md#price-a-model-that-is-not-in-the-table), and refuses it.
  This holds for the server's provider and for added providers.
  Without a limit, the model stays usable.
  A server whose price table must cover every listed model, because a cost limit is set, only has to price the models that you enter: the server doesn't check fetched ones at start, and leaves them out of the catalog.

## Pick a model

`observe models` and `GET /api/v1/models` list the server's own models first, then each added provider's, in the order that you added the providers.
A model of an added provider has the ID `PROVIDER_UID/MODEL`, for example `prov-k3m2x7qa/gpt-5`, and each entry names its provider by label.
`observe models providers list` prints each provider's `ID`, which `edit` and `remove` take, and its `UID`, which starts the model IDs.

The server's own models have the ID `KIND/MODEL`, for example `anthropic/claude-sonnet-5-5`.
A bare model ID with no prefix also means the server's own provider, so a saved agent, a trigger, or a stored run that names `claude-sonnet-5-5` keeps running on it.
The model picker in the chat box groups the models by provider.

A model that isn't listed fails with `model_not_allowed`, and an effort that the model's kind doesn't take fails with `effort_not_allowed`.
Each error names what is allowed.
A run that names no effort on an added provider uses the provider's default effort, and otherwise what the kind uses by default.

## Check prices and cost limits

The server prices a model of an `anthropic` or `openai` provider by its name from the [price table](../connect/llm-providers.md#price-a-model-that-is-not-in-the-table).
A model of an `openai_compatible` provider is always unpriced, because the same name can mean a different model on every server, so the server never consults the table for it.
A model with no price stays usable by people, and `observe models` shows it as not priced.
A trigger or a saved-agent run that needs a cost limit refuses an unpriced model, as it does for an unpriced model of the server's own provider.

## What protects the key and the address

A key is write-only.
The server seals the key with the workspace's data key, as [How stored secrets are sealed](security-model.md#how-stored-secrets-are-sealed) describes, and never returns, logs, or audits it.
The API says only whether a key is set, and `observe workspace rotate-secret-key` seals provider keys again with the rest.
The server hands the key to the agent harness with each claimed run, over its local channel, and the harness keeps the key only for that run.

The server holds a base URL to the rules of a datasource address:

- The URL must use `http` or `https`, with no login, query, or fragment.
- The URL can't be a link-local, cloud metadata, unspecified, or multicast address.
- A domain name in the URL joins the [outbound allowlist](outbound-access.md) when you save the provider, shown as "Added for a connection or datasource", and leaves the list when nothing uses it any more.
- When configuration locks the allowlist, the domain must already be on the list, and the server refuses an IP address or a name without a dot.
- When the allowlist isn't locked, the server accepts an IP address or `localhost`, for a server on your network.

The server checks the address when you save the provider and again each time a run claims it.
Nothing checks the address at the moment the harness opens the connection, and nothing guards against a domain that resolves to a different address than it did a moment before, which is what DNS rebinding does.
So an Admin who can add a provider can point the server's model calls at any host that resolves from the server, including an internal one.
Keep provider management to Admins you trust with that reach, and keep the network of the server and its harness closed to what a model call has no business reaching.
The [security model](security-model.md#outbound-requests-and-the-browser) lists this with the other limits.

## Remove a provider and its models

Removing a provider deletes it and its stored key.
The server refuses with `409 provider_in_use` to remove a provider, or to take one model out of its list, while a saved agent, a trigger, or a queued run or chat turn names it.
Change those to another model first.
Finished runs keep showing the model they ran on.

A run that claims a provider that was removed meanwhile, or whose key can't be read, fails as a provider error with a plain reason, and doesn't retry.

## Replay a provider in tests

With `SLASHOBSERVE_LLM_PROVIDER=replay`, the server records a run on an added provider's model with that provider's model and effort, and replays the same script.
Tests can then exercise the picker and the catalog without calling a real provider.

## See also

- [LLM providers](../connect/llm-providers.md) turns the agent on and prices a model that isn't in the table.
- [Outbound access](outbound-access.md) controls the domains that a provider's base URL can use.
- [Security model](security-model.md#how-stored-secrets-are-sealed) describes how the server seals a provider key.
- [Configuration](../reference/configuration.md#llm) lists the `SLASHOBSERVE_LLM_*` settings.
