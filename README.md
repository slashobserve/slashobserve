# SlashObserve

SlashObserve is an open-source observability workspace where a team and its agents work questions together and keep what they learn.
It runs on the stores you already have: Prometheus, ClickHouse, Loki, Tempo, Jaeger, Elasticsearch and OpenSearch.
Type `/observe checkout health by pod, last 6h` and the built-in agent builds a dashboard whose queries the server has run, which you then refine in plain language.
Ask why something changed and it investigates, then saves a finding checked against what it read.
Agents you already use, such as Claude Code, connect over MCP and act as the person who connected them.

Website and docs: https://slashobserve.com.

## Quick start

You need Docker with Compose v2.24.4 or newer, `git`, `curl`, `jq` and `openssl`.

    git clone https://github.com/slashobserve/slashobserve && cd slashobserve
    export SLASHOBSERVE_LLM_PROVIDER=anthropic SLASHOBSERVE_LLM_API_KEY=<your Anthropic API key>
    make demo

`make demo` runs the published SlashObserve image beside the OpenTelemetry Astronomy Shop, so nothing compiles on your machine.
The first run pulls about 12 GB of images and needs about 4 GiB of memory.

1. Open http://localhost:58080 and sign in as `admin@example.com` with the password `password`.
2. On Home, in the **Ask Observe Agent** tab, type a prompt such as `checkout health by service, last hour`.
3. Break something to investigate: `make demo-fault FLAG=paymentFailure VARIANT=50%` switches on one of the shop's faults, and `make demo-fault-reset` sets every flag back to the shop's default.
4. Stop the stack with `make demo-down`, or remove its data too with `make demo-reset`.

The shop itself is at http://localhost:58081.
`make demo-code` also lets the agent read the shop's source code, and `make demo-build` builds the server from your checkout.
Without an LLM provider the demo still starts, and prompts answer `503 agent_unavailable`.
[The demo](docs/operate/demo.md) page covers the rest.

The demo is for your machine only.
It has fixed logins (`admin@example.com`, `editor@example.com`, `commenter@example.com` and `viewer@example.com`, all with the password `password`), a fixed Postgres password and a fixed OIDC client secret, and every port it publishes binds to 127.0.0.1.
Do not expose it to a network or run it on a cloud VM.
For a real deployment, follow [Run your own deployment](docs/get-started/install.md).

## What you can do

### Build dashboards by describing them

- Ask for a dashboard in the web app, with the `observe` CLI or from an MCP client.
  Before it saves, the server runs every panel query itself and refuses a panel whose query fails or returns nothing.
- Follow-up prompts revise the same dashboard, and every change is a saved version you can compare and restore.
- Someone who can only comment, or an agent in propose mode, saves a proposal, which an Editor reviews and merges with a choice per conflict.
- Edit queries, settings and JSON yourself in the panel editor.
- Use 21 data panel types, among them time series, stat, table, heatmap, logs, traces, geomap and canvas, plus text, dashboard list, news and rows, with variables that include ad hoc filters and group-by.
- Import Grafana dashboards from JSON or from a running Grafana, with a report of what carried over and what did not.

### Investigate

- Ask why something happened, and the built-in agent works it as an investigation:
  - it sorts the question into a task type with its own tools;
  - it sweeps your datasources before its first model call;
  - it keeps a ledger of hypotheses as it reads.
- Its finding states ranked causes with their confidence.
  Every figure, trace id and onset in it is checked against what the run read: a finding that does not match is sent back once, and what still does not match is marked unverified.
- An Admin can investigate a past incident as of a given time.
- A finding goes into an observation, a page of text, live panels and frozen snapshots, which you can publish as an unchanging root cause analysis and share read-only.
- An Admin can register other MCP servers as MCP sources, such as a code server, and approve the read tools the agent may call during an investigation.

### Work as a team

- Comment on dashboards, observations, annotations and proposals.
  Mention `@observe`, one of your connected agents or a service account to hand it the work, and the answer comes back in the thread.
- The Inbox gathers what needs you: proposals to review, requested blocks, mentions, replies and failed runs.
- One activity log records who changed what, and an Admin can send it to signed webhooks.
- One search covers dashboards, observations, annotations, comments and saved searches, from the command palette, the CLI and MCP.
- Explore logs, traces and metrics, and save searches the team can reuse.
- Sign in through your OIDC provider, with four roles and folders that have access lists.
- Share a dashboard read-only with a public link.

### Bring your own agent

- MCP clients such as Claude Code, OpenCode and Cursor connect over OAuth and act as the person who approved them, or over a service-account key for bots.
  They use the same tools and the same server checks, and their changes are recorded under that person's name.
- An outside agent can take the runs assigned to it with `claim_run`.
  It brings its own guards, and the server keeps each run's build, write scope, cost limit and lease.
- The `/observe` guide for outside agents is an MCP prompt and an agent skill that `observe skill install` installs.
- `show_panel` draws a chart inside an MCP client that supports MCP Apps.
- The Agents page shows the built-in agent, your connected agents and the service accounts that take runs, with the estimated cost of their runs, and a server setting can cap what one run spends.

The [known limitations](docs/get-started/known-limitations.md) list what is missing, starting with alerting.

## How it differs

From Grafana.
You describe a dashboard instead of assembling it panel by panel, and the result is one JSON document that the server validates against a schema before it saves it.
SlashObserve is not a Grafana fork or plugin.
It reads seven datasource types and imports Grafana dashboards.
Grafana supports many more datasources and has alerting, which SlashObserve does not.

From chat-with-your-metrics tools.
The answer is a saved dashboard or observation, not a chat reply: it has an address, comment threads and folder access, and a dashboard keeps refreshing from your datasources after the conversation ends.
The agent can only save a dashboard definition or a finding, and the server checks either before it keeps it.
You can also bring your own agent, which uses the same tools and checks.

## LLM providers

The agent needs a model provider; without one the server runs with the agent off.
`anthropic` is the default, and `openai` works with OpenAI and with any server that implements the Chat Completions API with tool calling, including a local Ollama.
The agent sends what its tools return, such as metric names, label values and sampled rows, to the provider, so pick one that fits your data.
See [LLM providers](docs/connect/llm-providers.md) for the settings and [Local models](docs/connect/local-models.md) for what to expect from a small model.

## Privacy

SlashObserve sends no telemetry and checks for no updates.
The server calls only the datasources, identity provider, LLM provider and MCP sources you configure, plus the domains on an outbound allowlist that starts empty.
The web app loads nothing from other sites.
See the [security model](docs/operate/security-model.md).

## CLI

The `observe` command is a thin client of the public API.
Install it with the script below, download it from the [releases page](https://github.com/slashobserve/slashobserve/releases), or build it with `make cli`.

    curl -fsSL https://raw.githubusercontent.com/slashobserve/slashobserve/main/install.sh | sh

An Admin creates a service-account key on the **API keys** page, which the Agents page links to.
Then:

    observe login --server http://localhost:58080
    observe "checkout p99 latency, last 6h"
    observe investigate why did checkout errors rise after 10:00

Run `observe skill install` to give your coding agents the `/observe` guide.
See [CLI](docs/use/cli.md) and [MCP](docs/use/mcp.md).

## Stability

SlashObserve is pre-1.0.
Between releases, the ObserveSpec format (version `0`), the HTTP API under `/api/v1`, the settings and the database schema can change in ways that need action from you.
[CHANGELOG.md](CHANGELOG.md) lists each release's changes and what to do.
Back up Postgres before every upgrade; see [Upgrades and backups](docs/operate/upgrades-and-backups.md).

## Contributing

Bug reports, feature requests and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md).
Report a security problem privately, as [SECURITY.md](SECURITY.md) describes.
This project follows a [code of conduct](CODE_OF_CONDUCT.md).

## License

Apache-2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE).
