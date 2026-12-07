---
title: Quick start
description: Run the demo stack with Docker Compose, sign in, open the provisioned dashboard and send your first prompt to the agent.
---

This quickstart starts the SlashObserve demo on your own machine: the OpenTelemetry Astronomy Shop with its telemetry stores and a SlashObserve server that reads them.
You sign in, see a dashboard that already holds live data, and ask the agent for a new one.
The demo is for trying SlashObserve, not for production; for a real deployment, see [Run your own deployment](install.md).

## Overview

This quickstart guides you through:

- [Part 1: Start the demo](#part-1-start-the-demo)
- [Part 2: Sign in and open the dashboard](#part-2-sign-in-and-open-the-dashboard)
- [Part 3: Send a prompt](#part-3-send-a-prompt)

This quickstart is for someone who wants to see SlashObserve work before installing it.
It assumes that you can run commands in a terminal and know what Docker Compose is.
[What is SlashObserve](what-is-slashobserve.md) explains what the product does.

## Before you start

You need the following:

- Docker with Compose v2.24.4 or newer.
- `git`, `curl`, `jq` and `openssl`.
- About 4 GiB of free memory and 12 GB of disk for the images.
- An Anthropic API key, so the agent can answer prompts.
  Without a key, the demo still starts, and you can look around; see [Run without a model](#run-without-a-model).

You don't need Go or Bun, because the stack pulls the published SlashObserve image instead of building it.
The demo runs about 30 containers; [The demo](../operate/demo.md) has the measurements.

## Part 1: Start the demo

1. Get the repository, which holds the Compose files and the configs they mount:

   ```sh
   git clone https://github.com/slashobserve/slashobserve && cd slashobserve
   ```

2. Give the server your Anthropic key.
   The demo reads the key from your shell:

   ```sh
   export SLASHOBSERVE_LLM_PROVIDER=anthropic
   export SLASHOBSERVE_LLM_API_KEY=ANTHROPIC_API_KEY
   ```

   Replace `ANTHROPIC_API_KEY` with your Anthropic API key.

3. Start the stack:

   ```sh
   make demo
   ```

   The first run fetches the pinned release of the shop and pulls about 12 GB of images.
   The stack is healthy about a minute after that, and the command then prints the addresses:

   ```text
   The Astronomy Shop is running at http://localhost:58081
   Its Jaeger UI is at http://localhost:58081/jaeger/ui and its feature flags at http://localhost:58081/feature/
   SlashObserve is running at http://localhost:8080
   Sign in as admin@example.com / password (Dex, development only)
   The service-account key is in /path/to/slashobserve/deploy/astronomy/.state/keys/astronomy.key
   ```

   The command exits with an error when the stack isn't healthy after 15 minutes.

## Part 2: Sign in and open the dashboard

1. Open http://localhost:8080.
2. Sign in as `admin@example.com` with the password `password`.
3. Wait a few minutes after the start, then open **Astronomy Shop overview** in the **Demo** folder.
   The shop's load generator sends traffic from the first minute, and the dashboard shows traffic, errors and latency by service, orders and payments, the shop's database, its logs and traces.

Until the dashboard appears, the stores are still filling; [The demo](../operate/demo.md#the-dashboard) says why.
The stores start empty, so history builds up while the demo runs.
A prompt that compares today with yesterday needs a day of running.

The demo's Dex has three more people, `editor@example.com`, `commenter@example.com` and `viewer@example.com`, with the same password.
They all start as Editors, and an Admin sets their roles on the People page.
A person appears on that page only after their first sign-in, so sign in once as each of them, then sign back in as the Admin to change their roles.
To give a role before the first sign-in, [invite](../teams/people.md#invite-people) the email with that role.

## Part 3: Send a prompt

1. After you sign in, the app opens [Home](../use/home.md).
   In the box at the bottom of the page, enter a prompt such as `checkout health by service, last hour`.
2. Press **Enter**.

The page switches to a conversation where you watch the agent build the dashboard.
[Your first dashboard](first-dashboard.md) walks through what you see and how to change the result.

Once a dashboard exists, you can also ask the agent about it from the dashboard itself.
Use the **Chat** tab, a comment thread, or **Ask** on a spot of a panel; see [Ask and comment on a dashboard](../use/ask-and-comment.md).

## Run without a model

Leave the Anthropic settings unset and run `make demo`.
The stack starts, but the server answers a prompt with `503 agent_unavailable`.
The box on **Home** then says that no model is connected and offers **Import from Grafana**, so you can look around before you add a key.

To add a key later, export the settings and run `make demo` again, because the server reads them only when its container starts.

## Run with a local model

The agent also runs on a model that you serve on your own machine through any OpenAI-compatible server, such as Ollama.
Before you run `make demo`, set these variables:

```sh
export SLASHOBSERVE_LLM_PROVIDER=openai
export SLASHOBSERVE_LLM_BASE_URL=MODEL_SERVER_URL
export SLASHOBSERVE_LLM_MODEL=MODEL_NAME
```

Replace the placeholders:

- `MODEL_SERVER_URL`: the address of your model server.
- `MODEL_NAME`: the name of the model.

[Local models](../connect/local-models.md) gives the address that the demo's server container uses to reach the model server, explains why the model needs tool calling, and describes what to expect from a small model.

## Inject a fault

To see the dashboards react to a failure, switch on one of the shop's feature flags, and reset the flags afterward:

```sh
make demo-fault FLAG=paymentFailure VARIANT=50%
make demo-fault-reset
```

Run `make demo-fault` with no flag to list every flag and its variants.
[The demo](../operate/demo.md#faults) explains what each flag does to the shop.
[Investigate a fault in the demo](tutorial-investigate-a-fault.md) shows how to find the cause with the agent.

## Use the demo from the CLI or the API

The first start creates a service-account key with the Editor role for scripts, the CLI and MCP clients.
`scripts/astronomy.sh key` prints the path of the file that holds the key.
To list the demo's dashboards with the CLI, run these commands:

```sh
export OBSERVE_SERVER=http://localhost:8080
export OBSERVE_TOKEN=$(cat "$(scripts/astronomy.sh key)")
observe dashboards list
```

The list includes the dashboard **Astronomy Shop overview** in the **Demo** folder.
[CLI](../use/cli.md#install) shows how to install `observe`.

## Add Elasticsearch and OpenSearch

To see the shop's logs in Elasticsearch and OpenSearch too, run `make demo-search` instead of `make demo`.
The command builds the server image from your checkout, as `make demo-build` does.
It also adds Elasticsearch 8 and OpenSearch 2, which receive the shop collector's logs, and the `es` and `os` datasources then answer.
Without the two stores, those datasources report that they aren't answering, and nothing else depends on them.

Each store is capped at 1 GiB of memory and the two images take about 3.5 GB on disk, so use this command only when you want to look at the two stores.
`make demo-build` removes the two stores again, and `make demo-down` and `make demo-reset` remove them with the rest of the stack.

## Build the server from your checkout

`make demo-build` starts the same stack with the server image built from your working tree, for people who change the code.
The image is stamped with `git describe`, so **Settings** shows that version instead of `dev`.

## Stop or reset the demo

To stop the demo or reset it, run one of these commands:

```sh
make demo-down
make demo-reset
```

`make demo-down` stops the stack and keeps its data.
`make demo-reset` also drops the volumes and the flag state, so the next start begins empty.

## Next steps

Now that you have the demo running, try these to learn more:

- [Your first dashboard](first-dashboard.md) walks through the agent's build, a change and the time range.
- [Investigate a fault in the demo](tutorial-investigate-a-fault.md) switches on a fault and finds its cause.
- [The demo](../operate/demo.md) lists the shop's addresses, its faults and what the stack runs.
- [Troubleshooting](../operate/troubleshooting.md#clickhouse-stays-unhealthy-after-an-upgrade) explains what to do when ClickHouse stays unhealthy after an upgrade.
- [Known limitations](known-limitations.md) lists what to check before you adopt SlashObserve.
- [Run your own deployment](install.md) installs it against your own Postgres and identity provider.

## Reference

### What make demo runs

`make demo` pulls the published SlashObserve image and starts it with the OpenTelemetry Astronomy Shop, Postgres, Dex, Prometheus, ClickHouse, Loki, Tempo and Jaeger.
The command then waits until they are healthy.
[The demo](../operate/demo.md) lists the shop's addresses, the stores it feeds, and the datasources the server reads.
The demo publishes these addresses:

| Address | What it is |
| --- | --- |
| http://localhost:8080 | The SlashObserve server. |
| http://localhost:58081 | The shop. |
| http://localhost:58081/jaeger/ui | The shop's Jaeger UI. |
| http://localhost:58081/feature/ | The shop's feature flag UI. |

Dex listens on port 55556.
Set `SLASHOBSERVE_HOST_PORT`, `ASTRONOMY_SHOP_HOST_PORT` or `SLASHOBSERVE_DEX_HOST_PORT` to move a port.

### Model provider settings

The stack passes these settings from your shell to the server container:

- `SLASHOBSERVE_LLM_PROVIDER`
- `SLASHOBSERVE_LLM_MODEL`
- `SLASHOBSERVE_LLM_API_KEY`
- `SLASHOBSERVE_LLM_BASE_URL`
- `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS`

The stack doesn't forward the other LLM settings.
You can also put these settings in `deploy/astronomy/.env`, which Git ignores.
Run `make demo` again after you change them.

### Limits of the demo

The demo's Postgres password, Dex logins and OIDC client secret are fixed development values that anyone can read in this repository.
Every port that the demo publishes binds to 127.0.0.1, so keep it that way.

**Warning:** Don't expose the demo on a cloud VM or any shared network.

### Commands

These `make` targets manage the demo:

| Command | What it does |
| --- | --- |
| `make demo` | Pulls the published image and starts the stack. |
| `make demo-build` | Starts the stack with the server built from your checkout. |
| `make demo-search` | Builds from your checkout and adds Elasticsearch and OpenSearch. |
| `make demo-code` | Builds from your checkout and adds a read-only code server over the shop's source as the MCP source `shop-code`. |
| `make demo-check` | Checks each datasource's health and reads one row of the shop's data from each. |
| `make demo-fault` | Lists the shop's flags, or sets one with `FLAG` and `VARIANT`. |
| `make demo-fault-reset` | Sets every flag back to its upstream variant. |
| `make demo-down` | Stops the stack and keeps its data. |
| `make demo-reset` | Stops the stack and drops its volumes and flag state. |
