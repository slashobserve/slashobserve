<p align="center">
  <img src="web/public/favicon.svg" alt="" width="72" height="72">
</p>

<h1 align="center">SlashObserve</h1>

<p align="center">
  <strong>The open-source observability workspace for humans and agents.</strong>
</p>

<p align="center">
  <a href="https://slashobserve.com">Website</a> ·
  <a href="https://slashobserve.com/docs/">Docs</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

<p align="center">
  <a href="https://github.com/slashobserve/slashobserve/actions/workflows/ci.yml"><img src="https://github.com/slashobserve/slashobserve/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/slashobserve/slashobserve/releases"><img src="https://img.shields.io/github/v/release/slashobserve/slashobserve?sort=semver" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
</p>

---

SlashObserve is where a team and its agents work through questions about their systems and keep what they learn.
Describe a dashboard and the built-in Observe Agent builds it, with every query run by the server before it saves.
Ask why something changed and it investigates, then writes a finding that is checked against what it read.
Agents you already use, such as Claude Code, connect over MCP and work with the same tools and the same checks.

It reads the stores you already run, so your telemetry stays where it is.

| Metrics | Logs | Traces |
| --- | --- | --- |
| Prometheus, ClickHouse | Loki, Elasticsearch, OpenSearch, ClickHouse | Tempo, Jaeger, ClickHouse |

## Contents

- [Quick start](#quick-start)
- [What you can do](#what-you-can-do)
- [How it works](#how-it-works)
- [Run it yourself](#run-it-yourself)
- [CLI and MCP](#cli-and-mcp)
- [LLM providers](#llm-providers)
- [Privacy and security](#privacy-and-security)
- [Stability](#stability)
- [Contributing](#contributing)
- [License](#license)

## Quick start

You need Docker with Compose v2.24.4 or newer, `git`, `curl`, `jq` and `openssl`.

```sh
git clone https://github.com/slashobserve/slashobserve && cd slashobserve
export SLASHOBSERVE_LLM_PROVIDER=anthropic SLASHOBSERVE_LLM_API_KEY=<your Anthropic API key>
make demo
```

`make demo` runs the published image beside the [OpenTelemetry Astronomy Shop](https://opentelemetry.io/docs/demo/), so nothing compiles on your machine.
The first run pulls about 12 GB of images and needs about 4 GiB of memory.

1. Open http://localhost:58080 and sign in as `admin@example.com` with the password `password`.
2. On **Home**, ask something like `checkout health by service, last hour`.
3. Break something: `make demo-fault FLAG=paymentFailure VARIANT=50%`, then ask why checkout is failing.
4. Reset the faults with `make demo-fault-reset`, stop with `make demo-down`, or remove all data with `make demo-reset`.

`make demo-code` also lets the agent read the shop's source code.
Without an LLM provider the demo still starts, with the agent off.

> [!WARNING]
> The demo has fixed passwords and secrets and binds only to 127.0.0.1.
> Do not expose it to a network.
> For a real deployment, follow [Run your own deployment](docs/get-started/install.md).

## What you can do

### Ask, and get a dashboard or an answer

- Ask in plain words on Home, from the `observe` CLI or from an MCP client.
  A pinned scope (time window, datasources, services) applies to every run in the chat.
- A request for a dashboard saves one; every panel query is run by the server first, and a panel that fails or returns nothing is refused.
- A question gets an answer whose claims cite numbered evidence, with what was checked and what was not.
- Follow up to revise, re-run and compare versions, or continue an investigation that hit its limit.

### Investigate

- The agent sweeps your datasources, keeps a ledger of hypotheses, and gets more calls only while it makes progress.
- Its finding ranks causes with their confidence, and every figure, trace id and onset in it is checked against what the run read.
- Findings go into observations: pages of text, live panels and frozen snapshots that you can publish as a root cause analysis.
- An Admin can register MCP servers as sources, such as a code server, and approve the read-only tools the agent may call.
- Agent Studio keeps saved agents that you run by hand, each with its own scope, tool list, cost cap and observation for its findings; see [Agent Studio](docs/use/studio.md).

### Build and keep dashboards

- 21 data panel types, among them time series, stat, table, heatmap, logs, traces, geomap and canvas, with variables, ad hoc filters and group-by.
- Every change is a version you can compare and restore.
  Commenters and agents in propose mode send proposals, which an Editor previews with live data and merges.
- A dashboard is one JSON document in the [ObserveSpec](docs/concepts/observespec.md) format, validated against a schema, so it works as code.
- Import Grafana dashboards from JSON or from a running Grafana, with a report of what carried over.

### Work as a team

- Comment on dashboards, observations and proposals, and mention `@observe` or a connected agent to hand it the work.
- The Inbox gathers proposals to review, mentions, replies and failed runs.
- One activity log and an audit trail record who changed what, people and agents alike.
- OIDC sign-in, four roles, folders with access lists, and read-only public links.
- Explore logs, traces and metrics, and save searches the team can reuse.

The [known limitations](docs/get-started/known-limitations.md) list what is missing, starting with alerting.

## How it works

```
  Web app ── HTTP API ─┐
  observe CLI ─────────┤                      ┌── Prometheus, ClickHouse, Loki,
  MCP clients ─ MCP ───┼── SlashObserve ──────┤   Tempo, Jaeger, Elasticsearch,
  Observe Agent ───────┘    server (Go)       │   OpenSearch
  (harness process)             │             └── MCP sources you approve
                                │
                            Postgres
                   (dashboards, runs, findings,
                    comments, audit; no telemetry)
```

- **One server** written in Go serves the web app, the HTTP API and the MCP endpoint, and is the only thing that talks to your datasources.
- **Postgres** holds only what SlashObserve creates: dashboards, versions, runs, findings, threads and the audit trail.
  Your metrics, logs and traces stay in your stores.
- **The Observe Agent** runs in its own process and is just another MCP client of the server, so the built-in agent and the agents you bring use the same tools, checks and limits.
- **Every save is checked**: the server validates a dashboard against the schema and runs its queries, and checks a finding against what the run read, before it keeps either.

## Run it yourself

| Option | Where to start |
| --- | --- |
| Docker image `ghcr.io/slashobserve/slashobserve` | [Run your own deployment](docs/get-started/install.md) |
| Kubernetes with the Helm chart | [Kubernetes](docs/operate/kubernetes.md) |
| Production checklist | [Production](docs/operate/production.md) |
| Dashboards from files | [Provisioning](docs/operate/provisioning.md) |
| Datasources from a file | [Datasources file](docs/reference/datasources-file.md) |

Release images and checksums are signed with cosign and ship with SBOMs.

## CLI and MCP

The `observe` command is a thin client of the public API.

```sh
curl -fsSL https://slashobserve.com/install.sh | sh
observe login --server http://localhost:58080
observe "checkout p99 latency, last 6h"
observe investigate why did checkout errors rise after 10:00
```

MCP clients such as Claude Code, OpenCode and Cursor connect over OAuth and act as the person who approved them, or use a service-account key for bots.
`observe skill install` gives your coding agents the `/observe` guide.
See [CLI](docs/use/cli.md) and [MCP](docs/use/mcp.md).

## LLM providers

The agent needs a model provider; without one, the server runs with the agent off.
`anthropic` needs only an API key, and `openai` works with OpenAI and any Chat Completions server with tool calling, including a local Ollama, once you name the model.
The agent sends what its tools return, such as metric names, label values and sampled rows, to the provider, so pick one that fits your data.
Per-run and daily spend limits cap what the agent costs.
See [LLM providers](docs/connect/llm-providers.md) and [Local models](docs/connect/local-models.md).

## Privacy and security

- No telemetry and no update checks.
- The server calls only the datasources, identity provider, LLM provider and MCP sources you configure, plus an outbound allowlist that starts empty.
- The web app loads nothing from other sites.

See the [security model](docs/operate/security-model.md), and report a vulnerability privately as [SECURITY.md](SECURITY.md) describes.

## Stability

SlashObserve is pre-1.0.
Between releases, the ObserveSpec format (version `0`), the HTTP API under `/api/v1`, the settings and the database schema can change in ways that need action from you.
[CHANGELOG.md](CHANGELOG.md) lists each release's changes and what to do, and [Upgrades and backups](docs/operate/upgrades-and-backups.md) says what is supported.
Back up Postgres before every upgrade.

## Contributing

Bug reports, feature requests and pull requests are welcome; start with [CONTRIBUTING.md](CONTRIBUTING.md).
This project follows a [code of conduct](CODE_OF_CONDUCT.md).

## License

SlashObserve is licensed under [Apache-2.0](LICENSE); see [NOTICE](NOTICE).

Grafana is a trademark of Grafana Labs.
Elasticsearch is a trademark of Elasticsearch B.V.
OpenSearch is a trademark of LF Projects, LLC.
SlashObserve is not affiliated with them.
