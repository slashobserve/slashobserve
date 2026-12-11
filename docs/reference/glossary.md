---
title: Glossary
description: The terms the SlashObserve docs use, in alphabetical order, each with a short definition and a link to the page that covers it.
---

This glossary defines the terms that recur across the SlashObserve docs, in alphabetical order.
Each definition links to the page that covers the term in full.

## Terms

The following table lists the terms:

| Term | Definition |
| --- | --- |
| Activity log | The list of everything that changed in a workspace, in the order it happened, such as dashboard saves, comments and agent runs. See [Activity](../use/activity.md). |
| Admin | The instance role above Editor, which adds the Admin pages, service accounts and keys, webhooks and the audit pages. See [Roles](../teams/roles.md). |
| Annotation | A note pinned to a moment or a range of time, such as a deploy or an incident, that charts draw as a marker. See [Annotations](../use/annotations.md). |
| Answer | What a question or an investigation ends with: a short written conclusion with evidence panels. It belongs to its run, and an observation shows it through the run. It was called a finding before v0.1.8. See [Investigate](../use/investigate.md). |
| Astronomy Shop | The OpenTelemetry project's demo shop, which the SlashObserve demo runs so there is live telemetry to read. See [The demo](../operate/demo.md). |
| Audit trail | The server's record of who did what, through what, to what and how it ended. See [Audit trail](../operate/audit.md). |
| Chat | The conversation on Home or the Ask page that turns a sentence into a saved dashboard or a written answer. See [Chat and follow-ups](../use/chat.md). |
| Commenter | The instance role that can view dashboards, comment and send requests to the agent. See [Roles](../teams/roles.md). |
| Connected agent | An MCP client, such as Claude Code, that you approved to act as you. See [Agents](../use/agents.md). |
| Dashboard health | A check, run about once a day on every dashboard, for panels that stopped working. See [Dashboard health](../use/dashboard-health.md). |
| Datasource | A configured connection to a backend such as Prometheus or Loki, which a dashboard names by `uid`. See [Datasources and variables](../concepts/datasources-and-variables.md). |
| Dex | The development-only identity provider that the demo uses for browser sign-in. See [The demo](../operate/demo.md). |
| Editor | The instance role that can build and change dashboards, create folders, comment and ask the agent. See [Roles](../teams/roles.md). |
| Folder | A group of dashboards, observations and saved searches that decides who can see or change them. See [Folders and access](../teams/folders.md). |
| Harness | `slashobserve-harness`, the built-in agent's process, which the server starts and supervises whenever a model provider is configured. See [What is SlashObserve](../get-started/what-is-slashobserve.md#what-you-run). |
| Home | The page the web app opens on after sign-in, where you ask the agent about a scope. See [Home](../use/home.md). |
| Hypothesis ledger | The list of candidate causes that the built-in agent writes down during an investigation. See [The hypothesis ledger](../concepts/investigate.md#the-hypothesis-ledger). |
| Inbox | The list of what asks something of you now, such as a proposal to merge, a mention or a failed run. See [Inbox](../use/inbox.md). |
| Install Admin | A person who manages the whole install: its workspaces, their members and the people who have signed in. It gives no role inside a workspace. See [Choose install Admins](../operate/workspaces.md#choose-install-admins). |
| Investigation | A question put to the agent instead of a request for a dashboard, which ends by saving an answer. See [Investigate](../concepts/investigate.md). |
| MCP | The Model Context Protocol, through which an agent such as Claude Code works in a workspace as the person who connected it. See [MCP](../use/mcp.md). |
| MCP source | An MCP server that an Admin registers so the agent can read from it, such as a documentation index. See [MCP sources](../operate/mcp-sources.md). |
| Model provider | The service that runs the language model behind the built-in agent, set with the `SLASHOBSERVE_LLM_*` settings or added to a workspace. See [LLM providers](../connect/llm-providers.md). |
| My Dashboards | A person's private folder, which only they see, where a new dashboard starts. See [Folders and access](../teams/folders.md#my-dashboards). |
| Observation | A page about one question, built from text, panel and snapshot blocks that people and agents add together. See [Observations](../use/observations.md). |
| Observer | The built-in agent, which builds dashboards and answers questions by calling tools against your datasources and needs a model on the server. See [How the agent builds a dashboard](../concepts/agent.md). |
| ObserveSpec | The JSON format of a SlashObserve dashboard, where every saved version is one document. See [ObserveSpec](../concepts/observespec.md). |
| OIDC | OpenID Connect, the protocol people use to sign in through your identity provider, since there are no local passwords. See [Sign-in with OIDC](../connect/oidc.md). |
| Outbound allowlist | The list of domains the server can fetch from or call, such as feeds in news panels. See [Outbound access](../operate/outbound-access.md). |
| Panel | One chart, table or other visual on a dashboard, whose data comes from a query on a datasource. See [ObserveSpec](../concepts/observespec.md). |
| Proposal | A change to a dashboard saved for review, which changes nothing until a person who can edit merges it as the next version. See [Proposals](../concepts/proposals.md). |
| Provisioning | The server turning a directory of ObserveSpec files into dashboards at startup and whenever a file changes. See [Provisioning](../operate/provisioning.md). |
| Public link | A revocable link that opens one dashboard read-only for anyone who has it, with no sign-in. See [Public links and TV mode](../use/public-links.md). |
| RCA | A root cause analysis, an observation published as a revision that never changes and that can be shared read-only. See [Observations](../use/observations.md). |
| Role | One of the four instance roles, Admin, Editor, Commenter and Viewer, that says what someone can do across the server. See [Roles](../teams/roles.md). |
| Run | One agent request, started by a prompt, a comment, an investigation or a suggestion, that moves through the states `queued`, `running` and a final one. See [States](states.md#run). |
| Saved agent | A standing set of instructions for Observer, with a scope, a tool list and budgets, that you run when you want. See [Agent Studio](../use/studio.md). |
| Saved prompt | A name and the text of a request to the agent, kept so you can run it again. See [Saved prompts](../teams/saved-prompts.md). |
| Scope | What a chat looks at, shown as pills for the time window, the datasources and the services. See [Set the scope](../use/chat.md#set-the-scope). |
| Secret key | The `SLASHOBSERVE_SECRET_KEY` setting, which encrypts the datasource credentials, MCP source headers, Grafana connection tokens, webhook signing secrets, model provider keys and A2A agent credentials that the server stores. See [Run your own deployment](../get-started/install.md#secret-key). |
| Service account | The identity behind one or more keys that the CLI, MCP clients and scripts sign in with, which has a role. See [Service-account keys](../operate/service-account-keys.md). |
| Team | A named group of people that works like an identity provider group in a folder's access list. See [Teams](../teams/people.md#teams). |
| Variable | A selector that lets a viewer change what a dashboard's queries use. See [Datasources and variables](../concepts/datasources-and-variables.md). |
| Version | One save of a dashboard, numbered from 1 in a single line, that nothing edits after it is written. See [Versions](../concepts/versions.md). |
| Viewer | The instance role that can view dashboards and versions and ask for comment access. See [Roles](../teams/roles.md). |
| Webhook | An address that receives the events of the activity log as signed HTTPS requests. See [Webhooks](../use/webhooks.md). |
| Workspace | The unit that holds its own dashboards, folders, datasources, agents, keys, settings and activity, with its own members and roles. See [Run several workspaces](../operate/workspaces.md). |
