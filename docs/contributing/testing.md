---
title: Testing
description: How to run the unit, component, API and browser suites, the two-server checks and load test, coverage and the docs lint, and what CI runs for each change.
---

This page helps contributors run SlashObserve's unit tests, component tests, API suite, browser suite, and docs check on their own machine.
It also says what CI runs for a pull request.
Start with [Check your change before you push](#check-your-change-before-you-push).
The end-to-end suites and the load test need Docker and take longer.

## Before you start

Install the following tools:

- Go 1.27.4, Bun 1.4.2, and Docker.
  Docker runs the database-backed tests through testcontainers, the end-to-end stacks, and the load test.
- `uv`, to run the benchmark adapter's tests.

## Check your change before you push

To check a change, run these commands from the root of the repository:

1. Run `make harness` once, so a server built from source can find `slashobserve-harness`.
   When a model provider is configured, the server starts `slashobserve-harness` and fails to start if the binary isn't on the path.
2. Run `make test`.
   The command runs every unit suite in [Run the unit tests](#run-the-unit-tests).
3. Run `make lint`.
   The command runs the Go, web, and agent linters, the docs lint, and the Helm chart checks.
4. Run `make ci` for what the CI `check` job stands for: `make lint`, `make test`, a `go mod tidy -diff` check, and `make build`.

While you work, you can run one part of the unit tests on its own.
The browser and API suites aren't part of `make ci`; see [Run the API suite](#run-the-api-suite) and [Run the browser suite](#run-the-browser-suite).

## Run the unit tests

`make test` runs the following suites, one after the other:

- `go test -race ./...`, with a 20 minute timeout
- the web Vitest suite
- `bun test` for `slashobserve-harness`
- the Python unit tests of the benchmark adapter, which need `uv`; see [Running benchmarks](benchmarks.md)
- the tests of the shell scripts under `scripts/`

To run one part, use `make test-go`, `make test-web`, `make test-harness`, `make test-benchmarks`, or `make test-scripts`.
To narrow the Go packages, run `make test-go GO_TEST_PKGS=./internal/db/...`.
From the repository root, you can also run `go test -race ./...`, and from `web/`, you can run `bun run test`.

Go tests sit next to the code as `*_test.go` files.
Web tests for pure helpers sit next to the code as `*.test.ts` files.
Tests that need a database or a datasource start the real store through testcontainers, so Docker must be running.

## Write a component test

Web components are tested with Vitest, Testing Library, and happy-dom, in `*.test.tsx` files next to the component.
The tests run in the same `bun run test` as the unit tests.
To write a component test, follow these steps:

1. Render the component with `renderWithProviders` from `web/src/test/render.tsx`.
   The function wraps the component in a fresh TanStack Query client with retries off and returns a `user` from `user-event` for clicks and typing.
2. Optional: To seed the cache, pass `queryClient`.
3. Optional: If the component reads or writes the URL, pass `route`, which holds a route `path` and a starting `url`.
   The component then renders inside a memory router.
4. Stub only what the test can't run, such as `fetch` with `vi.stubGlobal`.
5. Find elements by role and accessible name, the way a person using a screen reader would.

`web/src/test/setup.ts` adds the Testing Library matchers, unmounts each test's components, and stubs the browser APIs that happy-dom lacks.

## Run the API suite

The API suite checks the server with real requests, against a full stack.
To run the suite, follow these steps:

1. Run `make e2e`.
   The command resets the isolated `slashobserve-e2e` compose stack, builds the server image from your checkout, boots the stack, and runs the checks in `scripts/e2e.sh`.
2. Read the output.
   Each check prints a `PASS` line, and the first failure prints a `FAIL` line and stops the run.
3. Optional: To run the browser suite next, leave the stack running.
   To stop the stack and remove its volumes, run `scripts/e2e.sh down`.
   To read its container logs, run `scripts/e2e.sh logs`.

The stack is the OpenTelemetry Astronomy Shop of `deploy/astronomy` plus the server and Dex.
The server answers on http://localhost:18080, and the shop on http://localhost:18081.
The shop's images are the ones `make demo` pulls, so the first run downloads them.
The stack has its own compose project, ports and state, so it runs beside your `make demo` stack and never touches it.

The stack runs the replay model provider, so it never calls a live model.
Replay answers each prompt from a fixture in `e2e/fixtures/llm/`.
`e2e/CLAUDE.md` describes the fixture format.

## Run the browser suite

The browser suite runs the Playwright specs in `web/e2e` against the e2e stack.
The suite holds only the journeys that a unit test can't see break, each walked through the real stack.
To run the suite, follow these steps:

1. Run `make e2e-browser`.
   The command reuses the running, healthy e2e stack, or boots one, installs Chromium, and runs the specs.
2. After a code change, run `make e2e` again first, because reuse doesn't rebuild the server image.

The browser suite needs no API suite first and no more history than the boot waits for.
`make e2e-up` does only the boot, which is what a job wants while it installs the browsers.
`make e2e-all` runs the API suite and then the browser suite.
Run the two suites one after the other, and never at the same time against one stack.

Specs import `test` and `expect` from `web/e2e/fixtures.ts`, which fails a test whose page logs a console error.
The `setup` project signs in through Dex once and saves `web/e2e/.auth/user.json`.

## Run part of the browser suite

To run one part, set `PW_SHARD` to `N/TOTAL`, where `N` is the part and `TOTAL` is the number of parts.
For example, `PW_SHARD=2/2 make e2e-browser` runs the second of two parts.
To list what a shard holds without a stack, run `PW_SHARD=2/2 bunx playwright test --list` from `web/`.
Every shard runs the sign-in setup first.

## Start the stack early

`make e2e-warm` starts every service except the server and returns.
The shop and Prometheus then collect data while the server image builds.
The next `make e2e`, `make e2e-up`, or `make e2e-browser` within 30 minutes adopts that stack, starts the server, and waits for health as usual.
With no warm stack, the commands reset and boot as before.
The warm step needs the shop's images, never the server image.

## Read a CI failure

CI runs the browser suite as two shards, each on its own stack, with two workers and one retry.
CI reports a test that passes only on the retry as flaky, and the test doesn't fail the run.
Playwright records a trace on the retry, a screenshot on a failure, and a video that it keeps on a failure.
Locally, the suite runs with one worker, no retries, and the list reporter.

When a shard fails, CI uploads its HTML report, test results, and compose logs as the `playwright-shard-N` artifact.
When the API suite fails, CI uploads its compose logs as `e2e-logs`.
CI keeps both artifacts for 7 days.

## Test two servers

`make replicas-up` builds this checkout and boots the isolated `slashobserve-replicas` compose stack.
The stack has two servers behind HAProxy and PgBouncer in transaction mode, with `SLASHOBSERVE_DATABASE_DIRECT_URL` pointing straight at Postgres.
It runs the replay model provider and a Prometheus that scrapes both servers, which is the data source of the load test's dashboard.
HAProxy answers on http://localhost:48080 and spreads requests over both servers.
Server 1 alone answers on http://localhost:48081 and server 2 alone on http://localhost:48082, so a check can write on one server and read on the other.

The stack's project name, ports, and volumes differ from the demo and the e2e stack, so it runs beside them and never stops, resets, or reads them.
`make replicas-down` removes only its containers and volumes.
Nothing here runs in CI.

`scripts/replicas.sh` also has these commands:

- `stop`, `kill`, and `start` for one server.
- `workers` to recreate the servers with another `SLASHOBSERVE_AGENT_WORKERS`.
- `status`, `logs`, and `keys`.

The script creates the service accounts that the load test signs in with under `/tmp/slashobserve-replicas`, and it never prints their keys.

### Run the two-server checklist

Run `make replicas-check`.
The command recreates the stack, runs `scripts/replicas.sh check`, prints one `PASS`, `FAIL`, or `KNOWN` line per item, and takes about 15 minutes.

The checklist covers the following checks:

- Migrations, provisioning, and scheduled jobs run once across both servers.
- The fleet count and the divided limits are right.
- Events, agent runs, webhook leases, logins, and OAuth tokens cross servers.
- The status of a Grafana import is the same on both servers.
- A server that you stop gracefully, kill, and restart leaves no request lost.

A `KNOWN` line is a gap that [Scaling](../operate/scaling.md) documents, and whoever fixes the gap sees the line change.
To rerun one item on a running stack, run `scripts/replicas.sh check C5`.
This doesn't work for C1 to C3, which need a fresh boot.
Before a release that changes the scheduler, the agent queue, events, OAuth, webhooks, the fleet, or provisioning, run the checklist and paste its output into the pull request.

## Run the load test

Run `make loadtest`.
The command recreates the replicas stack and measures it with `go run ./loadtest`, which uses only the Go standard library.
The series takes about 50 minutes and runs these passes:

1. All four scenarios on one server, with 8 agent workers.
2. All four scenarios on two servers, with 8 agent workers.
3. The agent builds alone on two servers with 2 agent workers.
4. The agent builds alone on two servers with 16 agent workers.

To run one pass on the stack as it is, with the running servers as replicas, use `scripts/replicas.sh load [--only viewers|streams|mcp|agent] LABEL`.
Replace `LABEL` with a name for the pass, which becomes part of the report's folder name.
The tool refuses to run against anything but this stack: a loopback target on port 8080 is the demo or a local server, and the tool rejects it.
To target another host, pass `--remote HOST` with that exact host name.
The tool never prints a key and deletes or resets nothing.

### Read the load test report

Each pass writes `loadtest/reports/<time>-<label>/`, which is git-ignored.

The report folder holds these files:

- `report.md` has one table per scenario and then a table of gates.
  Under the tables, it lists the peak CPU and memory of every container, the Postgres connections by state, and the PgBouncer pool.
- `slow-queries.txt` has the ten slowest statements.
- `report.json` holds every number.

The run fails when a gate fails.
The 300 ms server time for panel data and the 5 second queue wait at 8 workers are measurements next to the targets of [Scaling](../operate/scaling.md), not gates.

## Measure coverage

Run `COVER=1 make test`.
The command writes the Go profile to `coverage.out` and prints its `total:` line, and it writes the web summary to `web/coverage/coverage-summary.json` and prints it.
To read the Go profile per function, run `go tool cover -func=coverage.out`.
The web numbers leave out generated web files (`*.gen.ts`).

Coverage has floors, and CI fails a change that drops below one:

- Every Go package with tests has a floor in `scripts/coverage-floors.tsv`.
  `make test-go COVER=1` checks the packages that it ran with `scripts/coverage-floor.sh`, which leaves out generated `*.gen.go` files.
  A package at 100% keeps a floor of 100.
- The web suite fails below the totals in `coverage.thresholds` in `web/vitest.config.ts`.
- The harness fails when one of its source files drops below the line and function share in `harness/bunfig.toml`.

Raise a floor when coverage goes up, and never lower one to let a change through.
A new package needs a floor line.

## Check the tests with mutation

Run `make mutate MUTATE_PKGS="./pkg/spec ./internal/kql"` to change the code of each package in small ways, one mutant at a time, and run the package's tests against each mutant.
The command prints how many mutants the tests killed and the test efficacy, which is the share of covered mutants that the tests killed.
A mutant that lives points to an assertion that the tests are missing, unless the change doesn't alter what the code does.
The command runs in a temporary copy of the files that git tracks or doesn't ignore, uncommitted changes included, because gremlins copies the module once for each of its four workers and `node_modules` alone would fill the disk.
The command is slow, about 20 minutes for `pkg/spec`, and CI doesn't run it.

## Check the docs

Run `scripts/docs-lint.sh`.
The script checks every page under `docs/`, and `make lint` runs it.
It prints one `path:line: rule` line for each problem and fails when it finds any.
To lint another folder, such as a copy of a page that you're drafting, set `DOCS_DIR`.

## Reference

### Commands

The following table lists the `make` commands for testing.

| Command | What it does |
| --- | --- |
| `make test` | Every unit suite. |
| `make test-go` | `go test -race`, with `GO_TEST_PKGS` to narrow the packages. |
| `make test-web` | The web Vitest suite. |
| `make test-harness` | `bun test` for `slashobserve-harness`. |
| `make test-benchmarks` | The benchmark adapter's tests; needs `uv`. |
| `make test-scripts` | The tests of the shell scripts. |
| `make lint` | Go, web and agent linters, the docs lint and the Helm chart checks. |
| `make ci` | `lint`, `test`, a tidy check and `build`. |
| `make e2e` | Reset and boot the e2e stack, then run the API suite. |
| `make e2e-warm` | Start the e2e stack without the server. |
| `make e2e-up` | Reuse or boot the e2e stack and stop. |
| `make e2e-browser` | Reuse or boot the e2e stack and run Playwright. |
| `make e2e-all` | The API suite, then the browser suite. |
| `make replicas-up` | Boot the two-server stack. |
| `make replicas-down` | Remove the two-server stack. |
| `make replicas-check` | Recreate the stack and run the checklist. |
| `make loadtest` | Recreate the stack and run the load test series. |
| `make audit` | `govulncheck` and `bun audit` for the web and agent lockfiles. |
| `make mutate` | Mutation testing with gremlins for the packages in `MUTATE_PKGS`. |

`make lint` has four parts, which also run alone as `make lint-go`, `make lint-web`, `make lint-harness`, and `make lint-deploy`:

- `lint-go` verifies the golangci-lint config, checks formatting, runs golangci-lint, and runs `sqlc diff`.
- `lint-web` runs the web typecheck, the Spec drift and fixture parity check (`spec:check`), the API type drift check (`api:check`), ESLint, knip for unused files, exports, and dependencies, and the Prettier check.
- `lint-harness` runs the `harness/` typecheck, ESLint, and the Prettier check.
- `lint-deploy` runs `scripts/docs-lint.sh` and `scripts/helm-check.sh`, which lints and renders the Helm chart and fails when a render holds a Secret.

`make audit` runs `govulncheck`, then `bun audit --prod` and `bun audit --audit-level=high` for the web and `harness/` lockfiles.
The web check skips the advisories listed in `WEB_AUDIT_IGNORE`, and the `harness/` checks skip those in `HARNESS_AUDIT_IGNORE`.
Both variables are in the `Makefile`.

### E2E stack settings

The following table lists the variables that set the e2e stack.

| Variable | Default | What it sets |
| --- | --- | --- |
| `SLASHOBSERVE_E2E_PROJECT` | `slashobserve-e2e` | The compose project. |
| `SLASHOBSERVE_E2E_PORT` | `18080` | The server's host port. |
| `SLASHOBSERVE_E2E_DEX_PORT` | `15556` | Dex's host port. |
| `SLASHOBSERVE_E2E_PROMETHEUS_PORT` | `19090` | Prometheus's host port. |
| `SLASHOBSERVE_E2E_SHOP_PORT` | `18081` | The shop's host port, which also serves its Jaeger UI and flag UI. |
| `SLASHOBSERVE_IMAGE` | `slashobserve-e2e:local` | A prebuilt server image to run instead of building the checkout. |
| `SLASHOBSERVE_E2E_BASE_URL` | `http://localhost:18080` | The address that Playwright tests, when you run `bun run e2e` directly. |
| `PW_SHARD` | none | The Playwright shard to run, as `N/total`. |

Details of the e2e stack:

- The stack runs through `scripts/astronomy.sh compose` with the extra layer `deploy/astronomy/compose.e2e.yaml`.
- Every `make e2e` resets the stack with `down --volumes`.
- The shop's flag file and key live in `deploy/astronomy/.state/<project>`, apart from the demo's, so parallel stacks never share a flag file or a key.
- With `SLASHOBSERVE_IMAGE` set, `deploy/astronomy/compose.prebuilt.yaml` replaces the build layer, and compose pulls the image when the image is missing.
- All ports bind to 127.0.0.1.

### Waits and locks

The following table lists how long the e2e script waits for each condition.

| What | How long |
| --- | --- |
| Compose waiting for every service to be healthy | 15 minutes |
| The server answering `/readyz` after that | 60 seconds |
| Prometheus holding the shop's span metrics | 5 minutes |
| ClickHouse holding log and trace rows | 3 minutes |
| `make e2e-up` or `make e2e-browser` finding data on a running stack | 30 seconds, then it reboots |
| A warm stack that can be adopted | 30 minutes old at most |
| `run`, `up` and `browser` waiting for a live `warm` | 10 minutes |

Details of the lock:

- `scripts/e2e.sh` holds an exclusive lock on `/tmp/PROJECT-run.lock` for a whole run, so a second run against the same project fails with `another e2e run is active`.
- The warm marker is `/tmp/PROJECT-warm`, and `scripts/e2e.sh down` removes it.
- A run adopts a warm stack once, and only when Prometheus is running and no server container exists.

In these paths, `PROJECT` is the compose project name, which is `slashobserve-e2e` by default.

### Replicas stack ports

The following table lists the variables that set the replicas stack's ports.

| Variable | Default | What it serves |
| --- | --- | --- |
| `SLASHOBSERVE_REPLICAS_PORT` | `48080` | HAProxy, round-robin over both servers. |
| `SLASHOBSERVE_REPLICAS_ONE_PORT` | `48081` | Server 1 alone. |
| `SLASHOBSERVE_REPLICAS_TWO_PORT` | `48082` | Server 2 alone. |
| `SLASHOBSERVE_REPLICAS_DEX_PORT` | `45556` | Dex. |
| `SLASHOBSERVE_REPLICAS_PROMETHEUS_PORT` | `49090` | Prometheus. |

All ports bind to 127.0.0.1.
Loki and Tempo ports are reserved, but the stack doesn't start them.

### Load test scenarios

The load test runs the following scenarios.

| Scenario | What it does |
| --- | --- |
| `viewers` | 200 viewers reload one dashboard of 12 panels every 10 seconds, first on one shared time range and then on a different range each. |
| `streams` | 500 open activity streams while one editor writes annotations. |
| `mcp` | 10 MCP clients that call tools. |
| `agent` | 20 and then 50 agent builds started at once on the replay model. |

Details of the agent scenario:

- Each build takes about 6 seconds of model time, so the builds measure the queue and the database, not a model.
- The server admits 20 new-dashboard requests at once and 3 per caller, so the 50 builds run 20 at once and the rest as slots free up.
- The report counts how often the server told a submission to retry.
- Each viewer key is limited to 8 panel requests at once, as the server limits each caller.

### Load test gates

A gate fails the run when any of the following happens:

- any 5xx response or dropped connection
- any 4xx other than 429 on more than 0.1% of requests
- a stream that was refused or dropped
- a stream event that was lost or duplicated
- an agent build that fails or runs more than once
- a JSON-RPC or tool error in the MCP scenario, or an MCP call shed while each server's share of the calls fits its cap
- a container that restarted or was killed for memory

### What CI runs

The following table lists the CI jobs and what each one runs.

| Job | Runs when | What it runs |
| --- | --- | --- |
| `changes` | Always. | `scripts/ci-changes.sh`, which decides which of the other jobs run. |
| `go-lint` | A file outside `web/` and `harness/` changed. | `make lint-go lint-deploy tidy-check`: golangci-lint, `sqlc diff`, the docs lint, the Helm chart checks and the tidy check. |
| `go-test` | A file outside `web/` and `harness/` changed. | `make test-go COVER=1` in eight shards: `grafana`, `db`, `datasource`, `agent` and `rest-1` to `rest-4`, split by `scripts/go-test-shard.sh`, which deals the packages outside the four named shards to the four rest shards by their measured test seconds. A pull request runs without the race detector; the merge queue, `main` and manual runs keep it. Each shard saves its own Go build cache and checks the coverage floors of its packages. |
| `web-lint` | A file other than Go or prose changed. | `make -j4 --output-sync=target COVER=1 lint-web lint-harness test-harness test-scripts test-benchmarks`, so the harness tests check its coverage floor. |
| `web-test` | A file other than Go or prose changed. | `make test-web COVER=1`: the web Vitest suite in one run, which fails below its coverage thresholds. |
| `build` | Non-prose files changed. | `make build`, then `make generate`, which must leave every file unchanged. |
| `image` | `Dockerfile` or `.dockerignore` changed. | A build of the `Dockerfile` from its own stages. |
| `e2e-api` | In the merge queue for `main` and on a push to `main`, when non-test, non-prose files changed. | `make e2e`, with a 30 minute limit. |
| `e2e-browser` | In the merge queue for `main` and on a push to `main`, when non-test, non-prose files changed. | `make e2e-browser` in two shards, each on its own stack, with a 30 minute limit; a test that passes on its retry is reported as flaky and does not fail the shard. |
| `audit` | A change to `go.mod`, `go.sum`, `tools/`, or a `package.json` or lockfile of `web/` or `harness/`, and every push to `main` and every day. | `make audit`. |
| `check` | Always. | Passes when every job that ran has passed, the end-to-end jobs included; `audit` is separate. It is the one required check. |

Details of how CI picks jobs:

- A pull request runs only the fast jobs its changed files need, never the end-to-end ones, and a skipped job counts as passed.
- `main` merges through GitHub's merge queue, which runs every job, the end-to-end ones included, on the change as it will land, so `main` stays green while a pull request waits only for the fast jobs.
- A push to `main` starts every job, the end-to-end ones included, so a change merged without the queue is still checked end to end after it lands.
- A manual run starts every job but the end-to-end ones; to run them before merging, run `make e2e-all` locally.
- The daily run starts only `audit`.
- A web-only change skips the Go jobs, except when it changes a file that Go tests read: `web/src/panels/*/manifest.ts`, `web/src/mcp-panel/fixtures/show-panel-result.json`, `web/src/spec/defaults.gen.ts`, `harness/src/protocol.ts`, or `harness/test/fixtures/prompts/guide-prometheus.md`.
- A Go-only change skips the web jobs.
- A change to documentation skips every job but the Go ones, whose lint runs the docs check.
- A change to unit tests skips the two end-to-end jobs.
- A change under `.github/`, or to `Makefile`, `scripts/ci-changes.sh`, or `scripts/go-test-shard.sh`, runs every job.

Details of how the end-to-end jobs start:

- Each job compiles the server and the agent on the runner and builds the server image `slashobserve-e2e:ci` from those binaries.
- Each job runs `make e2e-warm` in the background first, so the shop starts while the image builds.
- Each browser shard starts the stack with `make e2e-up` while Chromium installs, then runs `make e2e-browser` with `PW_SHARD=N/2`.

### Docs lint rules

`scripts/docs-lint.sh` passes a page when all of the following are true:

- its front matter has a `title` and a `description`
- no line starts with a level 1 `# ` heading
- it has no em dash or en dash, anywhere in the file
- every relative link to a `.md` file or an image points at a file that exists, and every image has alt text
- each prose line holds one sentence
- no paragraph runs longer than 8 prose lines without a blank line
- a page with more than 60 non-blank lines has at least one `## ` heading

A prose line is any line outside front matter and code blocks that is not a heading, a list item or a table row.
It holds more than one sentence when a period followed by a space and a capital letter appears outside inline code, parentheses and double quotes.
The lint checks relative links to files only, and it doesn't check `#anchor` fragments.

## See also

- [Open-core rules](open-core.md) lists the checks that `make lint` runs to keep the repository free of fork code.
- [Running benchmarks](benchmarks.md) runs the benchmark adapter that `make test-benchmarks` tests.
- [Run more than one server](../operate/scaling.md) documents the limits that the two-server checklist and the load test check.
