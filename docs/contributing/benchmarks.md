---
title: Running benchmarks
description: How contributors run the Observe Agent on o11y-bench and ORCA-bench tasks through the Harbor adapter and on SREGym problems as a registered agent, with the replay model or a real one.
---

This page helps contributors run the Observe Agent against an external benchmark.
Use it to check that the adapter still works end to end, or to compare agent changes on the same tasks.

The `benchmarks/` folder holds a Harbor agent that runs the Observe Agent on the benchmark's tasks.
The first benchmark is o11y-bench.
ORCA-bench asks for a root cause report on recorded telemetry, and it has its own module and environment.
SREGym injects a fault into a live Kubernetes cluster, so it isn't a Harbor benchmark and has its own runner.

For each task, the adapter starts a throwaway server and Postgres and points the server at the task's stores.
The adapter asks the task's question as of the time the task's data ends, and writes the answer in the form the benchmark grades.
It also saves the run's full trajectory, token counts, and cost beside the result, so you can repeat grading without a model.

## Before you start

What you need depends on what you run.
The following table lists the requirements.

| To run | You need |
| --- | --- |
| `make test-benchmarks` | `uv` only. |
| One trial | Docker, a checkout of o11y-bench, `mise`, `uv`, and a server image that supports `as_of` on a run. |
| Grading | `ANTHROPIC_API_KEY`, because the o11y-bench judge is a model call. The replay script skips grading. |

## Run the adapter's tests

`make test-benchmarks` runs the adapter's unit tests, and `make test` and CI include the target.
CI never calls a model from the adapter.

## Run one task

1. From the root of a checkout of main or v0.1.5 or later, build the server image:

   ```sh
   docker build -t slashobserve-server:local .
   ```

2. Run the replay script with the path of your o11y-bench checkout and a task name:

   ```sh
   benchmarks/run-replay.sh O11Y_BENCH_PATH TASK_NAME
   ```

   Replace the following:

   - `O11Y_BENCH_PATH`: the path of your o11y-bench checkout.
   - `TASK_NAME`: a task name, such as `promql-error-rate`, which is also the default.

   The replay model runs the task with no key, so the answer is a fixed text and the run proves the plumbing.
3. Read the path of the trial's `trajectory.json`, which the script prints when it finishes.

To use an image other than `slashobserve-server:local`, set `SLASHOBSERVE_SERVER_IMAGE`.

## Run tasks with a real model

A real run spends tokens, so start with one task and a cost cap.
All 64 o11y-bench tasks run, including the Grafana API and dashboard tasks.

Every adapter starts the server with these settings, so a run on an older image behaves the same as far as that image has the settings:

- `SLASHOBSERVE_AGENT_FINDING_GROUNDING` is `enforce` unless you give `finding_grounding`.
  Only with grounding on does the server score a finding's causes and mark the unconfirmed ones, and an older image's default is `off`.
- The investigation loop is `true` unless you give `investigation_loop`.
- The loop's ceiling is 40 unless you give `investigation_calls_max`.
- The preflight sweep (`SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF`) is `on` unless you give `investigation_brief`.

These values are the defaults of an image with task types.

The adapter sends the call limit and the reasoning effort only when you give them, because the server picks them from the image and the run.
On an image with task types, the server uses one limit per task type and `high` effort for an investigation on Anthropic.
On an older image, the server uses 12 calls and the provider's effort.
The results file and each trial's notes record what the adapter sent, and `server default` for a setting that it didn't send.

For a real model, a subset of tasks, the options, the spend cap, and how the Grafana tasks run, see [`benchmarks/README.md`](https://github.com/slashobserve/slashobserve/blob/main/benchmarks/README.md) in the repository.

## Run ORCA-bench tasks

ORCA-bench runs on Harbor 0.20.0 and a snapshot image of about 50 GB, so it has its own environment in `benchmarks/orca/`, and `make test-benchmarks` tests both.
The adapter runs the Observe Agent beside the task's main container, writes `/app/report.md` from the run's finding, and runs a fixed subset of ten tasks.
The adapter's scores use a different judge than the leaderboard, so you can't compare them with published scores.

By default, each trial gives the agent the task's source code through the repository's read-only code server (`tools/codeserver`), provisioned as an MCP source.
The answer is usually a feature flag defined in that source.
To build the code server's image once, run the following command from the repository root:

```sh
docker build -f tools/codeserver/Dockerfile -t slashobserve-codeserver:local .
```

To run without code, pass `--ak code_context=off`.
The code server needs a server image with MCP sources, which the releases up to v0.1.5 lack.
For that case, pass `--ak server_image=IMAGE` with an image that you built from your checkout, or pass `--ak code_context=off`.
Replace `IMAGE` with the tag of that image.

The trial's spans are an OpenSearch index that the datasources file marks `spans: jaeger`, so the trace tools answer on it.
This setting needs a 0.1.6 server image or later.
An older image refuses the field and doesn't start.
For an older image, pass `--ak span_index=false`, and the server reads the spans as plain documents without the trace tools.

The adapter builds the report from the finding's ranked causes, which a server image sends from 0.1.6 on:

- Each stated cause that follows no other is a root cause with its component, mechanism, trigger key and value, the queries and trace ids behind it, and its onset in UTC.
- A knock-on is written as a consequence of its root cause.
- A cause that the server didn't confirm goes under the report's unexplored branches, never as a root cause.

For an older image, the adapter fills the report from the finding's single root cause or from its text.
The steps, the disk that the snapshot needs, and how to point the judge at a Claude model are in the ORCA-bench section of [`benchmarks/README.md`](https://github.com/slashobserve/slashobserve/blob/main/benchmarks/README.md).

## Run SREGym problems

SREGym runs the adapter as one of its registered agents, on the host beside its kind cluster, without changing the SREGym checkout.
The adapter answers the diagnosis stage only, never mitigates, and runs a fixed subset of ten SREGym-Lite problems.

The adapter needs a 0.1.6 server image or later.
SREGym's kubectl MCP server speaks SSE and marks no tool read-only.
Only from 0.1.6 on does the server speak SSE and approve such a tool when the provisioning file names it.
An older image can't approve the kubectl tool, so the run stops before the investigation, or works from telemetry alone if you pass `--without-kubectl`.

The adapter builds the diagnosis from the finding's ranked causes:

- Each stated cause that follows no other is an origin with its component, mechanism, and changed key and value.
- The origin's knock-ons and affected components are its scope.
- An unconfirmed cause is left out, because an extra suspect costs points.

The playbook tells the agent to stay read-only on the cluster, but the server doesn't enforce it.
That's acceptable only because the benchmark cluster is thrown away after each run.
The diagnosis success rate compares only loosely with SREGym's published diagnosis numbers, and the adapter hasn't run against a cluster yet.
The steps, what SREGym records, and what a first run must confirm are in the SREGym section of [`benchmarks/README.md`](https://github.com/slashobserve/slashobserve/blob/main/benchmarks/README.md).

## Compare against an older image

An image built with task types has newer investigation defaults than an older one, such as v0.1.5.
The [configuration reference](../reference/configuration.md) has the newer values.
The following table shows what the adapter sends when you omit an option.

| Option | Omitted, on an image with task types | Omitted, on an older image |
| --- | --- | --- |
| `investigation_loop` | `true`, sent by the adapter | `true`, sent by the adapter, where the image has the setting |
| `investigation_calls_max` | 40, sent by the adapter | 40, sent by the adapter, where the image has the setting |
| `investigation_brief` | `on`, sent by the adapter | ignored, the image has no sweep |
| `finding_grounding` | `enforce`, sent by the adapter | `enforce`, sent by the adapter, where the image has the setting |
| `investigation_calls` | not sent, so each task type has its own limit, from 12 to 30 | not sent, so 12 |
| `llm_effort` | not sent, so `high` for an investigation on Anthropic | not sent, so `medium` on Anthropic |

v0.1.5 has none of the loop, ceiling, and grounding settings.
To measure an image with task types the way an older image ran, pass `investigation_calls=12`, `investigation_loop=false`, `finding_grounding=off`, and `investigation_brief=off`, and pass `llm_effort=medium` on Anthropic.
Task types still sort each question and narrow its tools, because no setting turns them off.
When the run returns them, each attempt in a results file also records the task type that the server chose, the call limit that the run ended with, and its stage at save.

## Confirm the first real runs

No adapter has run every part against a real trial yet.
The first trial of each benchmark must confirm what the README lists, as the following items show:

- o11y-bench: that the dashboard write-back saves to Grafana and passes its read-back check, that the judge runs, and what one trial costs and how long it takes.
- ORCA-bench: the disk that the snapshot cache needs, that Harbor reports ten trials for the subset, that the trial's Jaeger writes span documents that the server reads, and that the log index keeps the trace and span ids where the server finds them.
- SREGym: that the server container reaches the host's port-forwards, that port-forwarding works through SREGym's proxy, that the stores hold the app's data, that SSE to the kubectl server works, that the server approves the kubectl tool, that a slow kubectl command finishes in time, what one problem costs, that the judge reads the diagnosis as intended, and that the subset's split holds on a running cluster.

The full checklist is under First real runs in [`benchmarks/README.md`](https://github.com/slashobserve/slashobserve/blob/main/benchmarks/README.md).

## Reference

A trial runs these steps:

1. It starts a throwaway Postgres and the server image, with a datasources file that points at the task's stores.
2. It starts a run with the task statement as the prompt and `as_of` set to the time the task's data ends.
3. It polls the run until the run finishes, writes the result into the trial's `agent/` folder, and removes both containers.

## See also

- [`benchmarks/README.md`](https://github.com/slashobserve/slashobserve/blob/main/benchmarks/README.md) covers the trial step by step, the requirements, the `--ak` options, the cost cap, the Grafana tasks, cleanup, and the pinned dependencies.
- [Testing](testing.md) shows how CI runs `make test-benchmarks`.
- [Configuration](../reference/configuration.md) lists the investigation settings the adapter sends.

