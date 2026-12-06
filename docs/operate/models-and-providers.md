---
title: Models and providers
description: Add model providers to a workspace beside the server's own, pick their models for a run, and know how provider keys and base URLs are protected.
---

The built-in agent runs on a model provider.
The server's own provider comes from the `SLASHOBSERVE_LLM_*` environment variables, and it stays the default of every workspace.
An Admin can add more providers to a workspace, such as a second Anthropic account, OpenAI, or a server of your own like vLLM, Ollama or a gateway.

This page covers adding providers, how their models are named and what protects the key and the address.
[LLM providers](../connect/llm-providers.md) covers turning the agent on in the first place.

## The server's own provider

The provider that `SLASHOBSERVE_LLM_PROVIDER` names is shown in **Settings**, **Models** as "Set by the server's environment".
It is read only: the page and the API cannot change it, and the server does not store it.
A server with only these variables behaves as it always did, and every workspace runs on it.

A provider added here only adds models next to the server's own.
With `SLASHOBSERVE_LLM_PROVIDER` unset the agent is off, so adding a provider answers `409 no_environment_provider`.

## Add a provider

1. Sign in as an Admin and open **Settings**, then **Models**.
2. Choose **Add provider** and fill in the form that opens:
   - **Kind**, one of `anthropic`, `openai` or `openai_compatible`.
     Use `openai_compatible` for any server that speaks the OpenAI Chat Completions API with tool calling.
   - **Name**, the label people see in the model picker, at most 60 characters and unique in the workspace.
   - **Base URL**, the address the provider is called at.
     It is required for `openai_compatible` and optional for the other two, which use the provider's own address without it.
     Write it the way `SLASHOBSERVE_LLM_BASE_URL` is written: without `/v1` for `anthropic`, with it for the OpenAI kinds.
   - **API key**, the provider's key.
     `anthropic` and `openai` need one, and `openai_compatible` may go without.
   - **Models**, the model names the provider serves, from 1 to 50.
   - **Default effort**, the effort a run uses when it names none.
     It is optional and must be one the kind takes: `low`, `medium`, `high`, `xhigh` or `max` for `anthropic`, and `none`, `minimal`, `low`, `medium`, `high` or `xhigh` for the OpenAI kinds.
     Left empty, an `anthropic` provider runs at medium, and at high for an investigation or a question about a dashboard or an observation, and the other kinds send no effort.
3. Choose **Add provider**.

At most 20 providers fit in a workspace.
To keep them in version control instead, [provision them from a file](provisioning.md#provision-model-providers); such a provider is read only in the app, the API and the CLI.
The server does not check that a model name exists at the provider, so a wrong name fails the first run that uses it.

The CLI does the same, and every verb needs an Admin key:

```sh
printf '%s' "$OPENAI_KEY" | observe models providers add \
  --kind openai --label OpenAI --model gpt-5 --key-file -
observe models providers add \
  --kind openai_compatible --label vLLM \
  --base-url http://vllm.internal:8000/v1 --model llama-3.3-70b
observe models providers list
observe models providers edit <provider ID> --model llama-3.3-70b --model qwen3-32b
observe models providers remove <provider ID>
```

The API is `GET /api/v1/model-providers`, `POST /api/v1/model-providers`, `PATCH /api/v1/model-providers/{id}` and `DELETE /api/v1/model-providers/{id}`.
Each change is audited as `model_provider.create`, `model_provider.update` or `model_provider.delete`.
No MCP tool manages providers, because stored credentials are an Admin's to manage and never reach an agent.

## Pick a model of a provider

`observe models` and `GET /api/v1/models` list the server's own models first, then each added provider's, in the order the providers were added.
A model of an added provider has the id `<provider UID>/<model>`, for example `prov-k3m2x7qa/gpt-5`, and each entry names its provider by label.
`observe models providers list` prints each provider's `ID`, which `edit` and `remove` take, and its `UID`, which starts the model ids.

A model id without a provider UID means the server's own provider, so a saved agent, a trigger or a stored run that names `claude-sonnet-5-5` keeps running on it.
The model picker in the chat box groups the models by provider.

A model that is not listed fails with `model_not_allowed`, and an effort the model's kind does not take with `effort_not_allowed`, each naming what is allowed.
A run that names no effort on an added provider uses the provider's default effort, and otherwise what the kind uses by default.

## Prices and cost limits

A model of an `anthropic` or `openai` provider is priced by its name from the server's [price table](../connect/llm-providers.md#price-a-model-that-is-not-in-the-table).
A model of an `openai_compatible` provider is always unpriced, because the same name can mean a different model on every server, so the table is never consulted for it.
A model with no price stays usable by people, and `observe models` shows it as not priced.
A trigger and a saved-agent run that need a cost limit refuse it, as they refuse an unpriced model of the server's own provider.

## What protects the key and the address

A key is write-only.
The server seals it with the workspace's data key, as [How stored secrets are sealed](security-model.md#how-stored-secrets-are-sealed) describes, and never returns, logs or audits it.
The API says only whether a key is set, and `observe workspace rotate-secret-key` seals provider keys again with the rest.
The server hands the key to the agent harness with each claimed run, over its local channel, and the harness keeps it only for that run.

A base URL is held to the rules of a datasource address.
It must be `http` or `https`, with no login, query or fragment, and it cannot be a link-local, cloud metadata, unspecified or multicast address.
A domain name in it joins the [outbound allowlist](outbound-access.md) when you save the provider, shown as "Added for a connection or datasource", and leaves it when nothing uses it any more.
When configuration locks the allowlist, the domain must already be on it, and an IP address or a name without a dot is refused.
An address that is an IP address or `localhost`, for a server on your network, is accepted when the allowlist is not locked.

The address is checked when you save the provider and again each time a run claims it.
Nothing checks it at the moment the harness opens the connection, and nothing guards against a domain that resolves to another address than it did a moment before, which is what DNS rebinding does.
So an Admin who can add a provider can point the server's model calls at any host that resolves from the server, including an internal one.
Keep provider management to Admins you trust with that reach, and keep the network of the server and its harness closed to what a model call has no business reaching.
The [security model](security-model.md#outbound-requests-and-the-browser) lists this with the other limits.

## Remove a provider and its models

Removing a provider deletes it and its stored key.
Removing it, or taking one model out of its list, is refused with `409 provider_in_use` while a saved agent, a trigger or a queued run or chat turn names it.
Change those to another model first.
Finished runs keep showing the model they ran on.

A run that claims a provider that was removed meanwhile, or whose key cannot be read, fails as a provider error with a plain reason, and does not retry.

## Replay in tests

With `SLASHOBSERVE_LLM_PROVIDER=replay`, a run on an added provider's model is recorded with that provider's model and effort and replays the same script, so tests exercise the picker and the catalogue without calling a real provider.
