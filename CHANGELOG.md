# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
SlashObserve is pre-1.0: the dashboard format, the HTTP API and the settings can change between minor releases.

## [Unreleased]

### Added

- The server hands an A2A agent's runs to it: **Run now** and a trigger's wake send the run's input and a run token over A2A, the server follows the agent's task every 15 seconds and ends the run when the task ends, at most 10 runs at once per agent; an agent the server can't reach moves to `unreachable` until its card answers again, a task that asks for credentials fails its run with `a2a_auth_required`, and a task that asks for input fails its run with `agent_failed`, since input is not passed on yet.
- The server follows an A2A agent's task by its stream when the card offers streaming, or by push notifications to `/a2a/push/<workspace id>/<run id>` with a bearer token for that run alone when the card offers them, and asks every 15 seconds only for other agents or once a stream ends.
- Service accounts have a **Takes A2A tasks** switch, off by default, which an Admin turns on in the **Create key** panel, with `takes_a2a_tasks` in `PATCH /api/v1/service-accounts/{id}` or with `takesA2ATasks` in the service-accounts file; only such an account's keys may hand tasks to the built-in agent over A2A.
- React to a comment or a chat message with an emoji: `PUT` and `DELETE /api/v1/messages/{message_id}/reactions/{emoji}` and `observe react`, and every message carries its reactions with the reader's own marked. A reaction starts no run and is not audited.
- Connected agents, the built-in agent and saved agents react with the MCP tools `react` and `unreact`, always as their own agent: a run reacts only in its own conversation, at most 10 times, and without `message_id` to the message that asked.
  Saved agents have both tools by default, and a saved agent's chat can be reacted to by whoever can view the agent: its owner, an Admin and whoever can view its observation.

### Changed

- The `finding.created` activity event and the `finding.create` and `finding.apply` audit events name the answer's run as their target, with kind `run`, where they named the finding. Earlier events keep their target and open as the run's answer.
- Deleting a dashboard, an observation or a saved agent deletes its shared conversation with every message, reaction and read mark in it (a dashboard's proposals' too), and deleting an annotation deletes its threads' messages; private chats about the subject stay.
- Every right panel starts 520 pixels wide and resizes from its left edge, by dragging or with the arrow keys, between 360 pixels and 60% of the space beside the sidebar, and this browser remembers each kind of panel's width for each person.
- The `observe` list commands with numbered pages take `--page N` and print "Page N of M (T total)", and the chats, dashboard versions, saved agents and saved searches MCP tools return `total_count`.
- The dashboards list's health check moved to the top bar as **Check now** with the time of the last check, and the row under it shows only when a check found something.
- Settings holds only the workspace's settings: General, Sign-in, Agents and models, Outbound access, Grafana, Webhooks and About this server. Appearance, Home dashboard and Connected agents moved to **Preferences** in the account menu, and the old section addresses still open their new place.
- Every count in the web UI is one `Count` chip: tab, filter, heading and button counts and the inbox bell share one size, colour and position.
- A scheduled agent's wake summary names its interval in words, "scheduled every 2 minutes" where it said "schedule every 2m0s".
- The import report's tabs count the lines each tab shows, notes included, so the All count can be higher than the panel total in the header.
- While the dashboards list shows the repair queue it offers only the Folder and Problem filters, the ones the queue honours.
- An unsupported Grafana datasource type is named by its product, such as InfluxDB or PostgreSQL.
- A ClickHouse error longer than 512 bytes ends on a word with an ellipsis.
- Text in buttons, tabs, selects, inputs and count chips sits in the vertical middle: labels no longer ride up to a pixel high, so a tab's label and its count line up. The 13, 11 and 10 px text sizes are theme classes with line heights that keep the text centred.
- The Datasources page no longer shows its title twice: the heading above the table is read by screen readers only, since the top bar already says Datasources.
- Below the docking width, **Evidence** in the chat top bar opens the evidence panel.
- Clicking a label value in the metrics browser adds it to the selector at the cursor instead of inserting it as text.
- Times in comment anchors, chips and evidence captions are written in the dashboard's or the chat scope's time zone.
- `GET /observations` returns the match count as `total_count`, where it returned `total`, the same name `GET /dashboards` uses. Both take `limit` up to 250, and `offset` with `cursor` together is a 400.
- Dashboards, Observations, Logs, Traces, Trace SQL and Inspect page through one pager with numbered pages and 50, 100 or 250 rows; Inspect pages every row instead of stopping at 500.
- Every other list table pages the same way: the audit log, chats, dashboard versions, the repair queue, People, invites, members, teams, saved agents, saved searches, folder observations, datasources, MCP sources, Grafana connections, webhooks and their deliveries, service accounts and their keys, workspaces, connected agents and the import report.
- Every list endpoint takes `limit` up to 250 and `offset`, and returns `next_cursor` and `total_count`; `offset` with `cursor` together is a 400. The `observe` CLI asks for at most 250 people or members per page.
- Every page shows its title and its actions in the top row at one size, and list pages no longer repeat the title as a heading; the Logs and Traces titles drop the query language tag, which the sidebar shows.
- Pages have no description under the title; the pages where access or side effects are not obvious have an info button beside it.
- **Create dashboard** also offers **Import from Grafana**.
- Tabs and segmented switches share one look, with inner corners that follow the track's, and icon-only buttons have no border.
- The inbox bell shows its count beside the bell, up to 99+, and the button grows to fit it, so the count never covers the icon.
- Settings sets its group labels apart from its items and indents the items under them.
- A focused field with an error keeps a red focus ring instead of the teal one, so the error stays visible while you type.
- Install audit events are rows of `audit_events` with no workspace and the scope `install`, and retention drops them with their daily partition.
  Migration 00090 copies the `install_audit_events` rows into `audit_events`; no workspace's trail or the audit export shows them.
- Servers and outside agent workers record their heartbeats only in the `presence` table, so the query that lists the servers reads `presence` where `kind = 'server'` instead of `server_instances`.

### Fixed

- A comment thread opened from its pin has the same resize handle as the comment box, and keeps its own size.
- On an observation page the drag handle, block menu and Edit sit inside each block, so the gap between blocks stays empty on hover.
- Unit suffixes such as "minutes" sit inside their input, and selects show a placeholder instead of an empty box.
- Form errors sit under their field, take focus on submit and clear once the value is valid; a disabled action says why.
- Table action columns stay in view, status columns keep their width, and a cut cell shows its full text on hover.
- Empty states, breadcrumbs, settings rows, the bulk action bar, the sidebar and page headers keep their layout at narrow widths.
- The composer's controls share one height and wrap together, and long chat titles, inbox rows and evidence captions clamp on real text.
- Dashboard toolbar controls share the 32px control height, stat tiles grow with the panel, axis labels stay distinct, and Inspect opens wider for table and logs panels.
- Time ranges read as "in the last hour" in empty results, and JSON errors give their line and column.
- The import report's tabs wrap on a narrow screen, its status labels line up, and a failed preview hides the cards that have nothing to act on.
- Audit facets say how many events the top 8 leave out, and the signed-in person shows as online on the People page.
- The composer's chip row is one 24px height: the **On** and run-kind selects no longer stand 4px taller than the **To** and **Visible to** chips.
- On Home the section headings and suggestion rows start on the same left edge as the title and scope controls, and a row's hover fill reaches past that edge instead of pushing its text in.
- On a phone the rows-per-page select under a table and the sort select in the logs results are 44px high, and a dashboard's variable selects are the same 28px as its text and interval variables.
- A cut table header shows its full text on hover.
- A log field name that wraps keeps the same gap before the next field.
- The trace page keeps the datasource crumb whole, and a cut crumb shows its full text on hover.
- The datasources table shows each status on one line, and a failure's detail and advice clamp to two lines, with the full text on hover or focus and in full on a phone.
- The repair queue clamps long dashboard and folder names to two lines.
- The dashboards list shows the dashboard count once.
- Every row in trace compare has a Filter button, disabled with a reason where the source cannot filter on that attribute.
- Table rows no longer change height just after they first appear.

## [0.1.7] - 2026-12-07

This release has breaking changes.
A 0.1.6 database upgrades in place: migrations 00006 to 00054 run on the first start.
Stop every 0.1.6 server before starting 0.1.7 (no rolling upgrade from 0.1.6): the migrations change keys the older servers write against.
Migration 00006 deletes the pending MCP connection requests (`oauth_requests`, at most 10 minutes old), so an agent that was in the middle of connecting starts connecting again; connections already approved are kept.
Take a backup first, because migrations run forward only; [Upgrades and backups](https://github.com/slashobserve/slashobserve/blob/main/docs/operate/upgrades-and-backups.md) says how.
The Breaking changes below affect how revisions and investigations end, panel series, outbound addresses, sign-in and OAuth limits, MCP consent, the installer, search variable quoting, public links, cost limits and the Helm chart.

### Breaking changes

- `GET /api/v1/agents` returns only `observe_agent`. Read the connected agents from `GET /api/v1/agents/connected` and the service accounts that take runs from `GET /api/v1/agents/service-accounts`, both paged.
- `GET /api/v1/grafana/{id}/folders` returns `{folders, next_cursor, total_count}` where it returned a bare array.
- The demo stack serves SlashObserve on port 8080 again, where it was on 58080; Dex stays on 55556 and the shop on 58081.
  Run `make demo-down` and `make demo` to move a running demo, or set `SLASHOBSERVE_HOST_PORT=58080` to keep the old port.
- Every revision by the built-in agent ends in a proposal, an Editor's included (#465, #468).
  A revise run, a health repair and `POST /api/v1/observe` with `kind` `revise` no longer save a version: the run succeeds with `result_kind` `proposal` and a `proposal_id`, and the dashboard stays as it is until the proposal is merged or discarded.
  A proposal an Editor's own revise opens has `awaits` `requester` and is that person's Inbox item; one a Commenter's revise opens has `awaits` `editors`.
  An `observe` prompt prints `Proposal ready; nothing changes until it is merged as version N` where it printed `Saved version N`, and a script that waited for the new version merges first, with `observe proposals merge <id> --revision <n>`, `merge_proposal` over MCP or `POST /api/v1/proposals/{id}/merge`.
  A new dashboard's build still becomes its version 1, and no setting restores the old behaviour.
- An investigation from a chat that names no observation is private until it is saved (#465).
  `POST /api/v1/observe` with `kind` `investigate` and no `observation_id`, `observe investigate` without `--observation` and the Home and Ask pages no longer open an observation: the finding stays on the run, which only its requester and Admins read, and `observation_id` is null.
  Save it with **Create observation**, `observe save-answer <request-id>` or `POST /api/v1/observe/{id}/observation`.
  To write into an observation as before, send `observation_id` or pass `--observation <id>`.
- A time series or trend panel draws at most 50 series across all its queries, where 0.1.6 drew 50 per query (#451).
  The 50 are shared evenly among the queries that returned series, a query with fewer than its share keeps them all and leaves the rest to the others, and within a query the series with the largest absolute peak stay, so a series that falls far below zero counts as much as one that rises as far above it.
  A panel with several queries that each returned many series shows fewer of each; `meta.series_shown` and `meta.series_total` report the panel totals, and no setting changes the 50.
- Every outbound connection refuses cloud metadata addresses (#443).
  Every link-local and unspecified address, `100.100.100.200`, `192.0.0.192`, `168.63.129.16`, `fd00:ec2::254`, `fd00:ec2::23` and `fd20:ce::254` are refused on the dialers behind datasources, Grafana connections, `allowPrivate` MCP sources and the audit export too, which 0.1.6 left open.
  A datasource, connection or source whose name resolves to one of them stops working, and the address check at save refuses such an IP literal; nothing restores the old behaviour, because a metadata service is never a legitimate target.
- Sign-in and MCP OAuth requests are limited per client address (#445).
  Each client address may start 30 browser sign-ins a minute per server, and one past that returns to the login page with the error `too_many_sign_ins`.
  Each client address may make 10 `/oauth/register` requests an hour and 20 `/oauth/authorize`, 300 `/oauth/token` and 30 `/oauth/revoke` requests a minute, per server, and the fleet-wide totals and the per-client token limit stay; an IPv6 address counts by its /64.
  The address is the one `SLASHOBSERVE_TRUSTED_PROXIES` resolves, so behind a proxy with the setting unset every user shares the proxy's address and these limits apply to everyone together; list the proxies to restore per-user limits.
- An MCP connection request can only be approved in the browser that started it (#453).
  `/oauth/authorize` sets a 10 minute `so_connect` cookie (`__Host-` prefixed under an https public URL), and the consent page, approve and deny answer any other browser `403 browser_mismatch` and leave the request pending, so a consent link someone sends you cannot be approved.
  A client whose redirect is not on your own computer shows as **Unverified** with the host it returns to, claude.ai included; approve when that is the host you started from, and start connecting again from your own agent after a `browser_mismatch`.
- `install.sh` downloads over HTTPS only and checks the release's signature when it can (#444).
  `curl` runs with `--proto '=https' --tlsv1.2` and GNU `wget` with `--https-only --secure-protocol=TLSv1_2`; BusyBox `wget` cannot refuse a redirect to HTTP.
  `OBSERVE_RELEASES_URL` must start with `https://`, or with `file://` when `curl` is installed, so a mirror served over `http://` is refused; serve it over HTTPS.
  When `cosign` is on `PATH`, the installer verifies `checksums.txt.sigstore.json` against the release workflow's identity and refuses to install when verification fails; a release with no bundle, such as 0.1.6, installs with a warning, and without `cosign` nothing is checked.
- A variable in the `query` of a `query_string` in an Elasticsearch or OpenSearch Query DSL body expands as Lucene (#449).
  A value arrives as `"a"` or `("a" OR "b")` outside a phrase and as one escaped value inside a phrase such as `\"$service\"`, and a variable after a Lucene backslash is refused, so a single value is now a one-word quoted phrase, and a hand-written body that spliced a value unquoted or used `${v:pipe}` with values that are not plain tokens changes.
  `${v:singlequote}` and `${v:sqlstring}` are refused for Elasticsearch and OpenSearch, in code and in a `query_string`, because KQL and Lucene have no single-quoted strings; use `${v:lucene}`, `${v:csv}` or a plain reference.
- A free public link no longer lets a viewer choose a datasource variable (#447).
  Datasource variables keep the datasource stored with the link, or the dashboard's default, on every link, a requested value is ignored and the public page offers no picker; to publish another datasource, create a link with that selection stored.
- With a cost limit set, every model a run may use needs a full price, or the server refuses to start (#465, #469, #476).
  With `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` or the new `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD` set, the default model and every model in `SLASHOBSERVE_LLM_MODELS` need a price for every token class, where 0.1.6 checked only the default model.
  Add the prices to `SLASHOBSERVE_LLM_PRICES_FILE`, or unset the limit.
- The Helm chart sets resources and a PodDisruptionBudget by default (#450).
  `resources` defaults to requests of 250m CPU and 256Mi memory and a memory limit of 1Gi, merged key by key with your values, so a memory limit below 256Mi or a CPU limit below 250m now leaves a request above its limit and Kubernetes refuses the pod; set the key to `null`, such as `resources.requests.memory: null`, or raise the limit.
  With `replicaCount` at 2 or more the chart creates a PodDisruptionBudget (`podDisruptionBudget.enabled: true`, `podDisruptionBudget.maxUnavailable: 1`), and `podDisruptionBudget.enabled: false` creates none.
- The first start of 0.1.7 seals every stored credential again with its workspace's own key (migration 00041): datasource credentials, MCP source headers, Grafana connection tokens and webhook signing secrets.
  A 0.1.6 server cannot open a value sealed again, so stop every 0.1.6 server before starting 0.1.7, and restore a dump taken after the first start with the same `SLASHOBSERVE_SECRET_KEY`.

### Added

- Multi-workspace mode, off by default: `SLASHOBSERVE_WORKSPACES=multi` serves every active workspace from one install, and each request runs in the workspace its API key or session belongs to (migrations 00046 and 00048).
  A person's role now lives in their membership of a workspace (`workspace_members`), and the role they had moves to their membership of the first workspace.
  Install Admins manage workspaces and people: in multi mode only an install Admin deactivates, reactivates, deletes or signs out a person, and `first_user` and `SLASHOBSERVE_ADMIN_EMAILS` grant Admin in the first workspace and install Admin.
  `SLASHOBSERVE_OIDC_GROUP_ROLES` accepts `group=slug:role` to map a group to a role in one workspace; a value without a workspace still means the first one.
  A workspace is created, suspended, resumed or deleted, and a deleted workspace's rows are purged once no server serves it; its audit events stay until audit retention removes them.
  In multi mode, sign-ins and workspace changes go to an install-level audit, which audit retention also prunes.
  Single mode is unchanged.
- In multi-workspace mode each workspace has its own address, `/w/<slug>/`, for its pages, `/api/v1` and `/mcp`; a workspace you are not a member of answers 404, the same as one that does not exist, and the refusal is recorded at install level as `auth.workspace_refused`.
  `GET /api/v1/me/workspaces` lists your workspaces and their addresses, and sign-in, sign-out and your workspace list answer only at the root.
  A run or OAuth token used on another workspace's `/mcp` address is refused with 401, and the built-in agent's token works only on `/mcp` at the root.
  Single mode is unchanged at the root, and a page under the first workspace's address redirects to the same page at the root.
- In multi-workspace mode every address the server returns carries the workspace's base: dashboard, observation, chat and explore links in API and MCP answers, public links (`/w/<slug>/p/<token>` and `/w/<slug>/rca/<token>`) and an agent run's session URL (`/w/<slug>/mcp`); single mode keeps its addresses.
  An invite's sign-in link returns the invited person to the workspace that invited them, and under a workspace's base a public link or run token is served only when it belongs to that workspace.
- The `observe` CLI works in one workspace of a multi-workspace server: `observe login` saves the key's workspace next to the server and the key, `--workspace`, `OBSERVE_WORKSPACE` or a server address ending in `/w/<slug>` names one, and printed links and `observe open` point into it.
  `observe workspaces mine` lists the workspaces you belong to, and `observe login --browser`, `workspaces`, `members`, `install-admins` and `audit --install` always go to the server's own address; a `cli.json` saved with a workspace address keeps its key in that workspace.
- In a multi-workspace server, the web app runs under `/w/<slug>/`: every page, API call, live stream, copied link and share link carries the workspace's address, and a root-relative link in a text panel, comment, finding, annotation or dashboard link opens in the current workspace.
- Opening a workspace that does not exist, or that you are not a member of, shows "Workspace not found" with a link to your own workspace; with no workspace at all the app says so and offers Sign out.
- Signing in from a page in a workspace brings you back to that page.
- The sidebar shows the workspace you are in, and in multi-workspace mode it switches between your workspaces, with your role in each (#542).
- Install Admins manage workspaces in the app at /workspaces: create, rename, suspend, resume and delete workspaces, and add, change or remove their members (#544).
- In multi-workspace mode, People offers a workspace Admin Remove from workspace and keeps deactivate, remove and Sign out everywhere for install Admins, and a suspended workspace says it is suspended instead of not found (#545).
- Recent dashboards, recent observations, prompt history, the data sources last used in Explore and for trace logs, the last import folder and the home dashboard check are kept per workspace in the browser.
- The API keys page's CLI and MCP snippets use the workspace's address.
- The People page's deactivate, reactivate, remove and sign out everywhere, and the CLI sign-in page, call the install's root API.
- The CLI sign-in and MCP connect pages open for a signed-in person at the server's own address in multi-workspace mode.
- An MCP client can connect to one workspace at `<public url>/w/<slug>/mcp`, or connect `<public url>/mcp` and pick the workspace on the consent page; a connection works only in the workspace it was approved in.
- In multi-workspace mode, opening the server's root address takes you to the workspace you last opened in that browser, while you are still a member of it.
- A person who belongs to no workspace sees up to three install Admins they can ask for an invite; `GET /api/v1/me/workspaces` returns them in `ask`.
- In multi-workspace mode a workspace Admin can remove a member from that workspace with `DELETE /api/v1/users/{id}/membership`; the person keeps their other memberships.
- With `SLASHOBSERVE_WORKSPACES=multi`, install Admins create, rename, suspend, resume and delete workspaces through `/api/v1/workspaces`, and choose each workspace's members and roles.
- Install Admins grant and revoke install Admin with `PUT` and `DELETE /api/v1/install-admins/{user_id}`, and list everyone who has signed in with `GET /api/v1/install/users`.
- Removing someone from a workspace also takes their team memberships, folder grants and connected agents in that workspace, and keeps what they made.
- Workspace, membership and install Admin changes are recorded in the install audit table, `install_audit_events`.
- `observe login --browser` signs the CLI in as a person through their browser, with PKCE and a consent page at `/cli-login/{id}`.
  The person token works only for install Admin work and `/me`, lasts `SLASHOBSERVE_CLI_SESSION_TTL` (12h by default, never longer than `SLASHOBSERVE_SESSION_TTL`), is never accepted on `/mcp` or as a cookie, and ends at logout, sign-out everywhere or deactivation (migration 00050).
  A person lists and ends their CLI sessions with `GET` and `DELETE /api/v1/me/cli-sessions`.
- `observe workspaces`, `observe members` and `observe install-admins` let an install Admin manage workspaces, memberships and install Admin grants from the CLI.
- Audit actions `auth.cli_authorize`, `auth.cli_approve`, `auth.cli_login`, `auth.cli_logout` and `auth.scope_rejected`, and the auth method `cli_session`.
- In multi-workspace mode an install Admin reads the install's own audit trail (sign-ins, refused credentials, CLI sign-ins, workspace and member changes, install Admin grants) with `GET /api/v1/install/audit/events` and `/install/audit/events/{id}`, or `observe audit search --install` and `observe audit show --install`; each read is recorded there as `audit.install_search`, and no MCP tool reads it.
  Migration 00051 adds a full-text `search` column and index to `install_audit_events`, which rewrites that table once.
- The sign-in and roles pages describe `group=slug:role` mappings for several workspaces.
- Saved agents in the new Agent Studio, the Agents page renamed.
  A saved agent keeps instructions, a datasource and folder scope, a tool list, a model and effort and a cost cap per run, owns one observation for its findings, and runs only when its owner or an Admin presses **Run now**.
  It has the states `active`, `paused` and `stopped_lost_access`: an owner who loses access to part of its scope stops it, checked when a run is queued and again when it is claimed.
  The API is `/api/v1/saved-agents`, the MCP tools are `list_saved_agents`, `get_saved_agent`, `create_saved_agent`, `update_saved_agent`, `pause_saved_agent`, `resume_saved_agent` and `run_saved_agent`, and the CLI is `observe agents`.
- Monthly budgets and an Admin pause for saved agents.
  Each saved agent has a `monthly_cap_usd` (default 50, at most 100000) on top of its `cost_cap_usd` per run, which may not exceed it.
  Saved agents from before monthly budgets get a monthly budget of 50 US dollars, or their per-run budget when that is higher, and Run now counts the per-run budget of runs still going against the month, so several quick runs cannot overspend it.
  The month is the calendar month in UTC and its spend is the sum of the agent's runs' `cost_usd`; a run whose model had no price counts as its per-run cap, never as zero, and a run is capped at what is left of the month.
  At the cap the agent moves to `paused_budget`, within a minute through a leader-only job or at once when someone runs it, and runs again when the month turns or its cap is raised; `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD` still applies on top.
  `GET /api/v1/saved-agents` and the agent itself now return `monthly_cap_usd`, `spent_this_month_usd` and `state_changed_at`, `POST` and `PATCH` take `monthly_cap_usd`, `observe agents create` and `update` take `--monthly-budget`, and the MCP tools take `monthly_cap_usd`.
  The new states are `paused_budget` and `paused_admin`; Run now on a `paused`, `paused_budget` or stopped agent starts nothing and answers 409 with the reason, and on a `paused_admin` agent a person can still run it by hand.
  `POST /api/v1/saved-agents/pause-all` and `/resume-all` (`observe agents pause-all` and `resume-all`, and **Pause all** and **Resume all** in Agent Studio) are for an Admin only: no MCP tool, agent or trigger can call them.
  Every budget pause and resume and every Pause all and Resume all is in the audit trail as `saved_agent.pause_budget`, `saved_agent.resume_budget`, `saved_agent.pause_all` and `saved_agent.resume_all`.
- Triggers for saved agents: an event in the activity log, a rule on one service's signal, or a schedule wakes the agent as its owner.
  `GET` and `POST /api/v1/saved-agents/{id}/triggers`, `POST .../triggers/backtest`, `PATCH` and `DELETE .../triggers/{trigger_id}` and `GET .../wakes` are the API, `list_agent_triggers`, `create_agent_trigger`, `update_agent_trigger`, `backtest_agent_trigger` and `list_agent_wakes` the MCP tools, and `observe agents triggers` (`list`, `create`, `update`, `backtest`, `delete`) and `observe agents wakes` the CLI.
  A rule reads Prometheus span metrics through one server-built, time-bounded query that rules on the same series share, a workspace holds at most 200 rules and an agent 20 triggers, and `no_data` and `error` never wake an agent.
  A wake checks the owner's access, the agent's state, its budget, the trigger's cooldown, duplicates in the last 10 minutes and a hop limit of 3, and it never wakes the agent that wrote the event.
  Every wake and refused wake is in the activity log as `saved_agent.woke` and `saved_agent.wake_refused`, puts an Inbox item (reason `saved_agent_wake`) on the agent's Tell list with the reason, and a rule's episode is one section in the agent's observation.
  A draft trigger can be backtested over 7 days, read only, with the number of wakes and the spend they would cost.
  A new trigger starts `paused` on a server whose model provider is not `replay`; migration 00035 adds `agent_triggers` and `agent_trigger_firings`.
- Describe mode in Agent Studio: a person describes what to watch, and the Observe Agent answers with a draft agent as a card (name, brief, acts as, datasources, triggers as rules, writes to and budget) with **Save**, **Edit in Manual** and **Discard**.
  Nothing is saved or runs until Save, and each change the person asks for makes a new draft number.
  The draft comes from `draft_agent`, a read tool that picks only datasources, folders and tools the owner can use, always sets a budget and writes nothing; `POST /api/v1/saved-agents/draft` and `observe agents draft` are the API and CLI.
  A saved agent with the same rule and scope is shown instead of a new draft unless **Build a new one anyway** is chosen; the choice stays with the draft and its revisions, and `create_saved_agent`, `POST /api/v1/saved-agents` and `observe agents create --build-new` take `build_new` and record it on the `saved_agent.create` event.
  `POST /api/v1/saved-agents/backtest` and `observe agents triggers backtest` without an id backtest the draft's triggers over 7 days, read only.
  Creating a saved agent now takes its triggers in the same step, Edit in Manual can remove a draft's triggers and blocks Save on a rule whose datasource was taken out, and with no saved agents the Studio home shows the Describe composer to Editors.
- A sent message carries its chips and tokens as typed references (dashboard, panel, observation, saved search, datasource, service, time range, person, agent).
  The server leaves out any it cannot read for the requester and says how many in `context_dropped`, the run record shows the rest, and retry, continue and re-run keep them; migration 00040 adds the run's context.
- Agents check what already exists before they build.
  `find_existing` is a read tool, on the MCP server and in every run, that lists up to 5 dashboards and observations the key may read which already cover a request, each graded `same` or `related` with the signals that matched.
  A run that builds a new dashboard or creates an observation must call it first: `create_dashboard` and `create_observation` answer `check_existing_first` until it has, for the built-in agent and for a connected agent with a run token.
  When it lists a match the run ends with `save_finding` naming up to 5 of them in the new `existing` field, which `GET /api/v1/findings/{id}` and a run's finding return as each one is now, with its title, url, folder, owner and last change, and without any the reader cannot view.
  `POST /api/v1/observe` takes `build_new` on a request for a new dashboard to skip the check, which the chat's **Build a new one anyway** button sends; any other request with it answers 400 `invalid_request`, and `get_run_brief` returns it in `request`.
  Migrations 00027 to 00030 add `query_terms`, the `any_words_query` function, `agent_requests.build_new` and `findings.existing`.
- Settings, chart values and the models a run may use (#465, #469, #474, #476).
  `SLASHOBSERVE_LLM_MODELS` (Helm `llm.models`) lists other models of the same provider, at most 19 besides `SLASHOBSERVE_LLM_MODEL`, each at most 200 printable ASCII bytes without a space; it needs `SLASHOBSERVE_LLM_PROVIDER`, and `SLASHOBSERVE_LLM_MODEL` for `replay`.
  A run picks its model with `model` on `POST /api/v1/observe`, `POST /api/v1/threads`, `POST /api/v1/threads/{id}/messages` and `PUT /api/v1/chats/{id}/queued-turn`, with `model` on the MCP tool `start_run` and with `--model` on `observe` prompts and `observe investigate`; a model outside the list answers `400 model_not_allowed` and starts nothing.
  `GET /api/v1/agent` lists the allowed `models`, each request records its `model`, `observe doctor` shows a `model` row, and the web app has a model picker in the chat box.
  A retry, re-run, continue or resume keeps the model of the request it repeats, or the default when that model is no longer listed.
- The model catalogue and the effort of a run.
  `GET /api/v1/models`, the MCP tool `list_models` and `observe models` list the models the built-in agent may run on, each with its `provider/model` id, label, the efforts it takes, its default effort and whether the server can price it, and `model` also takes that id.
  A run picks its reasoning effort with `effort` wherever it picks `model`, and with `effort` on `rerun_run`, `--effort` on `observe` prompts, `observe investigate` and `observe run`, and `--model` and `--effort` on `observe rerun`; an effort the model does not take answers `400 effort_not_allowed` and starts nothing.
  A request records its `effort` only when one was picked, `usage.effort` records the effort the run was configured with, and a re-run keeps the model and effort of the question unless it sends new ones.
- Model providers per workspace.
  An Admin adds Anthropic, OpenAI or OpenAI-compatible providers (vLLM, Ollama, a gateway) in Settings > Models, with `/api/v1/model-providers` or with `observe models providers list|add|edit|remove`, and their models are listed as `<provider>/<model>` after the server's own; migration 00044 adds `model_providers`.
  The `SLASHOBSERVE_LLM_*` provider stays the default of every workspace, shown read only, and a bare model name still means it; `GET /api/v1/models` entries carry `provider_label` and `environment`, and the composer groups models by provider.
  A provider's key is sealed with the workspace's data key, is write-only, and is sealed again by `observe workspace rotate-secret-key`.
  Removing a provider, or one of its models, is refused with `409 provider_in_use` while a saved agent, a trigger or a queued run or chat turn names it, and a run whose provider was removed meanwhile fails rather than moving to another provider.
  Models of an OpenAI-compatible provider are unpriced, so triggers refuse them.
  Providers can also come from a file: `SLASHOBSERVE_MODEL_PROVIDERS_FILE` for the first workspace and `<slug>/model-providers.yaml` under `SLASHOBSERVE_PROVISION_DIR` for the others, with keys from `secretEnv` or `secretFile`; a bad file stops the server at start, a key is sealed again at start only when its value changed or the stored one cannot be opened, and a provider from the file answers `409 provisioned` to an edit or removal and shows read only; migration 00047 adds `model_providers.provisioned`.
- Spend and call limits for the built-in agent (#458, #465, #469).
  `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD` (unset or `0` is no limit, at most 1000000) caps what built-in runs spend in a UTC day, finished and running together; past it a new request fails `daily_spend_limit` with no steps, and a sum the server cannot read fails it `daily_spend_unread`.
  `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` (20 to 2000, unset is no limit) stops an attempt at that many model calls, failed ones included, and fails the request `model_call_limit` with its build kept.
  An investigation that keeps reading at `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX` without a finding fails as `call_ceiling`, and Admins read `daily_max_cost_usd` and `today_cost_usd` on `GET /api/v1/agent` and as **Daily spend** in **Settings**.
- Code Mode lets the built-in agent write a short program over its read tools (#457).
  With `SLASHOBSERVE_AGENT_CODE_MODE=true` (default `false`, restart needed, any other value stops the server at start-up), investigations and chat questions get `run_code`, which runs TypeScript in QuickJS compiled to WebAssembly with no network, files or timers.
  A program makes at most 20 calls, 4 at once, runs 60 seconds with 64 MiB, and sees only reads that pass the same guards, grounding and limits as a model's call; only what it prints, at most 8 KiB, returns to the model.
  `run_code` is a tool of the built-in agent's process only: the server has no such tool, no connected agent gets it, and the server's tool counts do not change.
- A chat has a scope: a window, time zone, datasources, services and, for Admins, a replay time (#465, #467, #470).
  `PUT /api/v1/chats/{id}/scope`, the MCP tool `set_chat_scope` and `observe chats scope <chat-id>` with `--from`, `--to`, `--time-zone`, `--as-of`, `--datasource`, `--service` and `--clear` set it, and each later run takes the parts it does not send from it.
  A tool read of a datasource outside the scope is refused with the step code `out_of_scope_datasource`.
  `start_run` and `observe` prompts take `datasource_uids` and `services` (`--datasource`, `--service`) and, for an ask about no dashboard or observation, `from`, `to` and `time_zone` (`--from`, `--to`); `observe investigate` takes `--datasource` and `--service`.
- Run controls: re-run, conclude, continue with more calls and resume (#465, #467, #473).
  `POST /api/v1/observe/{id}/rerun`, the MCP tool `rerun_run` and `observe rerun <request-id>` ask a finished question again over another window, time zone or replay time (`--from`, `--to`, `--time-zone`, `--as-of`, `--live`, `--no-wait`, `--open`, `--timeout`), and a re-run names `rerun_of`.
  `POST /api/v1/observe/{id}/conclude`, `conclude_run` and `observe conclude` make a running investigation save its finding now, and one that stopped at its call budget gets a new request with 5 more calls that only saves.
  `POST /api/v1/observe/{id}/continue` takes `extra_calls` (1 to 20, default 20; `observe continue --extra-calls`) for an investigation stopped at `call_ceiling`, `model_call_limit` or `budget_exhausted`, and the MCP tool `continue_run` continues a stopped dashboard run.
  `POST /api/v1/observe/{id}/resume` and `observe resume <request-id> [--note]` pick up an investigation that failed on a provider error, with no MCP tool; a refused move answers `409 not_concludable` or `409 not_continuable` with `state`, `allowed_actions` and a `reason`.
  Over MCP these tools refuse an investigation with `investigation_person_only`, because investigations are a person's decision, and none is offered inside a run.
- Questions queue while a turn runs (#474).
  `PUT /api/v1/chats/{id}/queued-turn` and `DELETE /api/v1/chats/{id}/queued-turn` hold one question, which the server starts as the chat's next turn, and refuse with `409 no_active_turn` or `409 queued_turn_starting`.
- A finished answer can be previewed and shared (#465, #467, #469).
  `GET /api/v1/observe/{id}/share-preview`, the MCP tool `preview_share_answer` and `observe share-answer --preview` show what a share would make readable, and `GET /api/v1/observe/{id}/share-targets` lists the observations a share may go to.
  `observe share-answer` takes `--observation` and `--note`, and the refusals are `409 no_answer`, `409 not_shareable`, `409 already_shared` and `400 invalid_thread`.
- Findings carry claims and say what they checked (#465, #469, #473).
  A finding has up to eight evidence panels, each with its own window, `claims` (one sentence each with its figures and the evidence that shows it, or `inferred`), `checked` and `checked_datasources`, and up to 8 `not_checked` items whose `reason` is `unreachable`, `no_access`, `no_match`, `timed_out`, `out_of_scope` or `not_a_source`.
  The web app compares a re-run with the original claim by claim, and a failed run says in one sentence where it stopped.
- A chat's evidence can be pinned and docked (#468, #471).
  `GET /api/v1/chats/{id}/pins` and `POST /api/v1/chats/{id}/pins` record that a person put evidence into a dashboard version or an observation block; only a signed-in person calls them (`403 user_session_required` for a key), a target the person did not add answers `404 target_not_found`, and there is no MCP tool or CLI command.
  The chat page docks its evidence in a rail with Evidence, Ledger, Pinned and Spec diff tabs, and each query opens in Explore.
- Signals read the scope without a model call (#466, #470, #472).
  `GET /api/v1/signals/services`, `GET /api/v1/signals/changed` and `GET /api/v1/signals/suggestions` list services, what changed and suggested questions, from Prometheus span metrics, ClickHouse traces, Tempo and Elasticsearch or OpenSearch Jaeger span indices, with a rollout suggestion when a service's newest `service.version` starts serving.
  `as_of` replays a past minute for Admins only (`403 forbidden_role`, and `400` for a relative or future time).
- Preview the version a proposal would make (#475).
  `/proposals/<id>/preview` draws the head revision read only with live data, backed by `GET /api/v1/proposals/{id}/panels/{panel_id}/data` and `GET /api/v1/proposals/{id}/variables/{name}/values`, which only a signed-in person calls.
  A proposal also returns `awaits`, `waiting_for`, `target_version`, `panel_counts`, `panel_changes` and `query_check`, and a run summary returns `proposal_state`.
- A person asks Admins for read access to an Admins-only datasource (#474, #476).
  `POST /api/v1/datasources/{uid}/access-requests`, `GET /api/v1/datasources/{uid}/access-requests`, `POST /api/v1/datasource-access-requests/{id}/grant` and `POST /api/v1/datasource-access-requests/{id}/decline` back **Ask an admin**, a `datasource_access` Inbox item, **Access requests** on the **Datasources** page and the activity kinds `datasource_access.requested`, `datasource_access.granted` and `datasource_access.declined`.
  A datasource from the datasources file or built in answers `409 datasource_read_only`, and no key, agent or MCP tool asks or decides.
- Public links from a terminal and over MCP (#477).
  The MCP tools `create_public_link` and `list_public_links` share a dashboard or an RCA revision for a client acting for a person or a key with Manage, and `observe dashboards public-links` and `observe o rca-links` each have `list`, `create` and `revoke` (`--yes`); no MCP tool revokes, and an agent in a run never creates or lists one.
  The server now has 130 tools, MCP clients get 125 and 32 tools are left out of every run.
- NaN and infinite values reach the browser (#459).
  A data frame field writes them as `null` in `values` and lists their indexes in `entities` (`nan`, `inf`, `neg_inf`), and panels, the CLI, CSV downloads and agent tools show `NaN`, `+Inf` and `-Inf`; `query_range`, `query_instant`, `measure_window` and `measure_aggregate` report `non_finite`, and `min`, `max` and `last` read finite values only.
- A ClickHouse ad hoc filter that no table took is reported as `meta.unapplied_filters` and shown as "Filter not applied" on the panel (#448).
- Releases after 0.1.6 sign the image with cosign and publish SPDX SBOMs and provenance (#444).
  The release also carries `checksums.txt.sigstore.json` and an `<archive>.sbom.json` per CLI archive; [Verify the image](https://github.com/slashobserve/slashobserve/blob/main/docs/get-started/install.md#verify-the-image) shows the `cosign verify` command.
- Run records show more (#465, #469, #474).
  A failed step keeps its refusal code as `AgentStep.code`, an MCP tool step carries `AgentStep.source`, a running run shows its calls used against its ceiling, stage and focus, and a datasource carries `latency_ms` and `slow`.
- An edition can add migration sets of its own.
  `extension.Set.Migrations` lists sets, each with a table `Prefix` (`ee_` for Enterprise); a set runs after the server's own migrations, under the same lock, and is recorded in its own version table `<prefix>migrations`, while the server's table `slashobserve_migrations` is unchanged.
  A prefix that is empty, malformed, inside `slashobserve_` or overlapping another set's, and a set with no migration files, a malformed file name or a repeated version, stop start-up as `extension_invalid`, and a set whose prefix existing tables, views or sequences of the current schema already use is refused on its first run with `migration_failed`.
  The log line `applied migration` carries `set` for an edition's migration, and a failed one adds `migration_set` next to `migration_version` on the exit line.
- The server has one workspace, `00000000-0000-0000-0000-000000000001` (`default`), in a new `workspaces` table that migration 00018 creates.
  Request lines, the `database ready` line and lines logged within a run or a scheduled job carry `workspace_id`.
- The composer names things inline: `#` inserts a service, dashboard, panel, datasource or saved search as a token, a mention becomes a token, a time phrase such as "last hour" or "yesterday 9 to 11" becomes a chip that takes the place of the page's time, a token you cannot read shows amber with **Ask for access** and is never sent, and a **Run kind** chip infers Ask, Investigate or Revise from your words with the agent's own word rules, read from `spec/route/words.json`; what is sent stays text.
- The composer's **Model** menu picks the model and its effort together: models are grouped by provider, an **Effort** row sits under them, and a turn, a queued follow-up and a reply that asks the agent send `model` and `effort`; the browser keeps your pick, and the menu is hidden when the server offers one model with no effort choice.
- Workspace settings for an Admin: a Workspace settings page, `GET` and `PATCH /api/v1/workspace/settings`, `PATCH /api/v1/workspace`, `observe workspace settings`, `set` and `reset`, and `observe workspace rename` change the workspace's name, agent limits and activity retention in one audited step (`workspace.settings_update`, `workspace.rename`); a value set in the environment stays read only.
  Limits per workspace cap its datasources, its built-in agent runs a day and its daily spend; a built-in run past the runs limit fails as `daily_run_limit`.
  `SLASHOBSERVE_PROVISION_DIR/<slug>/` provisions the datasources, service accounts, MCP sources and dashboards of each other served workspace, and the first workspace's files are unchanged.

### Changed

- The composer offers every model a provider's key can use: the built-in agent's harness lists the models of the server's own provider and of each provider in Settings > Models, on save, at start, every 6 hours and on **Refresh models** (`observe models providers refresh`), so an install's composer shows more models than before.
  An Admin hides models in Settings > Models, typed models are always offered, a provider record no longer needs typed models, and the server still makes no model call (migration 00049).
  While a run or daily cost limit is set, a fetched model with no price is not offered.
- An invite is judged by membership of its own workspace, and in multi-workspace mode a person who already exists accepts their pending invites at their next sign-in.
- A run kind the composer cannot offer, such as Revise outside a chat about a dashboard, explains why in a tooltip instead of inline text in the menu, and stays reachable with the keyboard.
- The model menu chooses the effort on a stepped slider, with one stop per level, a note for each level and a **Use default** reset, and a Claude model with no label shows by family and version, such as Haiku 5.5, instead of its id.
- A run or draft whose model provider refuses the API key (a 401 or 403, or an authentication or permission error) now fails with the new code `provider_auth` instead of `provider_error`.
  It is not retried and offers no Resume, and the run card says the key was refused and where an Admin replaces it: Settings > Models for a provider added there, the server's `SLASHOBSERVE_LLM_*` environment otherwise.
- The agent run timeout, the run and daily cost limits, the run model call cap and activity retention are workspace settings, kept in the database (`workspace_settings`, migration 00022).
  `SLASHOBSERVE_AGENT_RUN_TIMEOUT`, `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD`, `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD`, `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` and `SLASHOBSERVE_ACTIVITY_RETENTION` still win and set the first workspace's values at every start, so servers that share a database must share these values.
  The configuration reference marks every setting as a process or a workspace setting.
- The Ask page, Home and the chat pages are one chat start page and a bench (#465, #468, #470, #471, #472, #473, #474, #476).
  The scope bar sits on top, runs are typed records (Ask, Investigate, Revise) with their steps, stage track and budget, answers cite numbered evidence, and Home has **New observation** as a button, so `/?tab=observe` opens that panel and `/?tab=import` opens `/import`.
  Rounded corners draw as squircles where the browser supports `corner-shape`.
- Any signed-in member, a Viewer included, may start a private investigation from Home, and one about a dashboard needs Comment on its folder (#465).
  An investigation that writes into an observation still needs the Editor role.
- The daily spend counts the live cost of running built-in runs, and a model call that failed or timed out adds what it spent to the run's usage (#458, #469).
- Steps align on the dashboard's effective time zone, so a dashboard with a named zone such as `Asia/Kolkata` aligns on its own wall clock, and Elasticsearch and OpenSearch `date_histogram` buckets follow it (#451).
  UTC dashboards, and `browser` dashboards that send no zone, align as before.
- Images in Markdown that an agent wrote show as links to their address, and the server fetches nothing (#446, #458).
  That covers findings, chat answers and text blocks a run, an MCP client or a service-account key added or edited, flagged by `agent_text` on the block, and published RCA revisions keep the flag per block.
- `meta.truncated` is set only when rows were cut (#448).
  A ClickHouse result that exactly fills the row limit is no longer flagged, `Lines` and trace logs fetch one row more to tell, and an Elasticsearch or OpenSearch result is flagged only when the hits fill a nonzero `size` and more matched.
  A ClickHouse range or instant query over the row limit failed with a limit error in 0.1.6 and still does.
- The web app ignores response members its API document does not declare, so a tab left open across an upgrade keeps working, and parses each response once (#454).
- Tests, coverage and gates were rewritten (#477).
  Dead code was removed and every Go, web, harness, benchmark and end-to-end test was rewritten from the code and the rules, with a floor per Go package in `scripts/coverage-floors.tsv`, web thresholds of 91% statements, 84% branches, 90% functions and 92% lines, and a harness floor of 88% lines and 75% functions per file.
  `make mutate` runs mutation testing outside CI, knip fails on unused exports, and empty web and harness test runs fail.
- Every message box in the web app is one composer in two sizes: the full box on Home, the Ask page, a chat and a dashboard's Chat tab holds its text over one row with **Ask**, **Investigate** and **Revise**, who reads the message, the **Model** menu and a round send button that turns teal once there is text, with **Stop the run** beside it while a run goes; the one-line box in the activity pane, an observation's discussion, comment pins and the canvas comment and Ask boxes keeps its chips at the top and its text in one row beside the send button.
- Every database statement runs with the workspace of its request, job or loop in `slashobserve.workspace_id`, sent in the same round trip, including behind PgBouncer in transaction mode; a statement whose context names no workspace is refused.
- Notifications, advisory locks, the datasource registry, query slots, rate limits, draft budgets, live text and scheduled jobs are kept per workspace; process-wide and fleet-wide caps stay shared, and with one workspace every limit, lock key and budget key is the same as before.
  The `slashobserve_agent_requests` wake payload is now JSON naming the workspace, and a bare run id from a server still on the old version during a rolling upgrade is read as the default workspace.
- Every pooled database statement runs as the database's own Postgres app role, `slashobserve_app_<database name>`, which the server creates and grants at each start, so row-level security applies whatever role the server logs in as and two SlashObserve databases on one cluster never share a role.
  A database name that is not plain lowercase letters, digits and `_`, or is longer than 46 bytes, gets `slashobserve_app_` and the first 16 hex digits of its MD5 instead; the production guide gives a query for it.
  Saved prompts, starred dashboards and home dashboards belong to a workspace under row-level security (migration 00019), and so do teams, team members, service accounts and their keys (migration 00020) and datasources, datasource access requests, outbound domains and draft query spend (migration 00021).
  MCP sources and their tools, Grafana connections and their syncs, and webhooks and their deliveries follow (migration 00023), and each workspace checks outbound calls against its own allowed domains.
  Folders, folder permissions and saved searches follow (migration 00026); folder titles, the General folder and each person's personal folder are unique within a workspace.
  Dashboards, their versions, dashboard imports, annotations and the records of provisioned and applied dashboard files and of starter content follow (migration 00031); an imported Grafana dashboard uid is unique within a workspace.
  Dashboard health checks, views and viewers follow (migration 00032), and the indexes that prune them lead with the workspace.
  Observations, their blocks, snapshots, RCAs and pins, evidence pins, findings and public links follow (migration 00033), and a public link opens in the workspace it belongs to.
  Runs, their builds, sessions and run tokens, chats and their queued turns, and proposals and their revisions follow (migrations 00036 and 00037, with the large indexes built concurrently); a run's client id is unique within a workspace, a run token on `/mcp` opens in its run's workspace, and run claims and queued turns run per workspace.
  Threads, their messages, mentions and reads follow (migrations 00038 and 00039, with the large indexes built concurrently); a message's client id is unique within a workspace, and a thread, its messages and their mentions can only point at dashboards, runs, observations, findings, proposals and service accounts of their own workspace.
  Activity, the inbox, access requests and audit events follow (migrations 00042 and 00043, with the activity indexes built concurrently; 4.2 seconds for 5 million audit events, without rewriting a table); the inbox read marker is kept per person in each workspace, the audit writer inserts each batch with every event's workspace, and the audit export reads every workspace and gives each OTLP record a `slashobserve.audit.workspace_id` attribute.
  MCP authorization requests, codes, grants and tokens follow (migration 00045); registered OAuth clients stay shared by every workspace, and the grant keys of codes, tokens and thread mentions are composite on the workspace.
  Signing a person out everywhere and deactivating them end their connected agents in every workspace, a deactivated person's refresh token is refused, and a run assigned to a grant its workspace cannot see no longer authenticates.
  Pruning unused OAuth clients and orphaned agent workers runs as two install-level jobs, `oauth_clients_prune` and `agent_workers_prune`, because a prune under one workspace's policy would delete rows another workspace still uses.
  The datasource count limit and the outbound domain allowlist lock are per workspace.
  `/readyz` shows `details.row_security` as `enforced`, `not_enforced` or `unknown`; a login that cannot create roles starts as before with one `app_role_unavailable` warning naming the role until an admin runs `CREATE ROLE <role> NOLOGIN; GRANT <role> TO <login>;` once.
  Restore a dump with `pg_restore --no-privileges`; the server grants again on start.
- A pending MCP connection request now belongs to the install rather than a workspace (migration 00052), and the cap of 10000 pending requests counts across the install; a connection approved on `/mcp` before the server had several workspaces keeps working.

### Fixed

- An install-level audit event written with its change no longer gets a second, failed event in multi-workspace mode.
- The Grafana import report's filter tabs use the app's tabs instead of curved underlines, list All first, show each count as a badge and mute empty groups; the report opens on Needs a look when it has panels, else All.
- Two overlapping `update_panels` calls no longer lose a panel, and a save that answered success is always in the saved version (#458).
  A write that loses answers `build_changed` after three reads, a rebase no longer runs queries while the run session's row is locked, and a run whose build keeps changing restarts from the latest version.
- A finished dashboard build opens on the dashboard instead of bouncing back to the chat, because reads report the committed result (`settled`, `result_kind`, `result_version`, `dashboard_id`, `build_state`) from the moment it is written (#458).
- A claim sweeps the queue at most every 5 seconds, a bad run is no longer re-released forever, and a retried model call drops its unsent live text (#458).
- The values route of a public link lists only a datasource variable's frozen value, the trace search's clear button works, and the logs page keeps a connection free for a write while the live tail is open (#458).
- Live stream payloads of the dashboard events, activity, live tail and audit streams ignore members a newer server adds (#458).
- The logs panel no longer keeps every row height it ever measured, combobox clear and remove buttons have names, and a nested table past ten rows scrolls inside a fixed height (#452).
- A provision apply on a hidden dashboard answers 404, not 403, and a provisioned save keeps its audit event when the watch stops right after it (#477).
- Run steps are no longer lost at the end of a run, a continue keeps its agent state, and a draft tool input that is not an object no longer makes the server refuse the turn (#477).
- Audit filter, Lucene, KQL and DSL error spans point at the right clause, and the audit filter accepts `agent*:da?h` (#477).
- ClickHouse macro checks no longer give wrong offsets or read a syntax error as a variable warning, and a datasources, service accounts or MCP sources file with a list tagged `!!binary` no longer crashes the server at start (#477).
- A Grafana import no longer keeps transforms that read variables it drops, reports an unknown stacking mode and an unreadable `maxDataPoints`, and names a panel without a type properly (#477).
- Null sample cells no longer break the API contract, `spec.Parse` returns schema issues in a stable order, and `replayed` on a repeated `applies_finding_id` is documented (#477).
- In the web app, clicking an annotation flag no longer opens and closes its card at once, duplicating a panel no longer saves its variable-interpolated title, and the sidebar's "More log sources" link is current only on its own page (#477).
- The CLI no longer blames a key's role for a missing Manage level on a folder, `observe datasources services` without a uid reports Ctrl-C properly, and `observe dashboards show --json` no longer panics on a `null` reply (#477).
- `ListDir` in `tools/codeserver` no longer lists `.git` (#477).
- In multi-workspace mode an invite's sign-in link goes through the identity provider, so a person who is already signed in still accepts the invite.
- The sign-in, key-miss and CLI sign-in rate limits count per address across the whole install instead of once per workspace.

### Security

- Public link routes answer one fixed message per error code, never a datasource's own error text, which can name tables, columns or query fragments (#447).
- `GET /api/v1/snapshots/{id}` follows block visibility: a snapshot reads through a block the caller can see, a published RCA revision that holds it or an editor, and anyone else gets `404 not_found` (#447).
- Free public links keep datasource variables frozen, as the Breaking changes above say (#447).
- Cloud metadata addresses, sign-in and OAuth limits per client address, the MCP consent binding to the browser and the installer's checks, as the Breaking changes above say (#443, #444, #445, #453).
- Agent-written Markdown never makes the server fetch an image (#446).
- Each workspace seals its stored credentials with a data key of its own, which `SLASHOBSERVE_SECRET_KEY` seals in turn; a value the install key cannot open is left as it is and counted in the log.
  An Admin rotates a workspace's key with `POST /api/v1/workspace/secret-key/rotate` or `observe workspace rotate-secret-key`, which seals every credential again, returns no key material and is audited as `workspace.secret_key_rotate`.
- A model provider's base URL is checked like a datasource address (no link-local or cloud metadata addresses), a domain in it joins the outbound allowlist, and it is checked again when a run claims it.
  There is no check when the harness dials it and no DNS-rebinding guard, so an Admin who adds a provider can point the harness's model calls at any host the harness reaches; `docs/operate/security-model.md` says so.
- A saved agent's triggers and firings, an evidence pin and a request's committed dashboard version can name their parent only in their own workspace: migrations 00053 and 00054 add `workspace_id` to those five foreign keys, adding each `NOT VALID` and validating it in the same migration, and build the new dashboard version index concurrently.

## [0.1.6] - 2026-11-28

This release has breaking changes and replaces the migration history despite its patch number.
It replaces the 0.1.6 build first published on 2026-11-28, which is withdrawn: its built-in agent failed investigations, and its upgrade of 0.1.5 databases failed on real databases.
The image tags `0.1.6`, `0.1` and `latest` and the release's binaries now point at this build.
The 0.1.x migrations are replaced by one baseline migration, and no database from an earlier release is upgraded.
A database from 0.1.5 or an earlier release is refused with `migration_failed` and "this database is from a release before this one and cannot be upgraded; start this release on a new database", and nothing is applied, so start 0.1.6 on a new, empty database.
A database made by the withdrawn 0.1.6 build starts as before.
Before 1.0 only the latest release is supported; [Supported releases](https://github.com/slashobserve/slashobserve/blob/main/docs/operate/upgrades-and-backups.md#supported-releases) says what that means.
The Breaking changes below affect the built-in agent's investigation defaults and process name, agents connected over MCP, Grafana connections, datasource edits, and a few removed routes, fields and error codes.

### Breaking changes

- Investigations of the built-in agent make more model calls and think harder by default (#335, #338, #351, #376).
  Unset, `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` no longer means 12 calls: each task type has its own limit, `measure` 16, `logs` 20, `traces` 20, `incident` 30, `inventory` 12 and `explain` 12, and a question no rule sorts gets 30; a set value still applies to every investigation.
  `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP`, `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF` and `SLASHOBSERVE_AGENT_FINDING_GROUNDING=enforce` are on by default, so the limit can grow to `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX` (40), the agent reads the datasources before its first model call, and a finding that quotes a figure no read gave is sent back once.
  With `SLASHOBSERVE_LLM_EFFORT` unset on `anthropic`, an investigation and a question about a dashboard or an observation run at `high` effort, and every other run sends no effort and gets the provider's default.
  Expect longer and costlier investigations; `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` caps what a run spends.
  To run as 0.1.5 did, set `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS=12`, `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP=false`, `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF=off`, `SLASHOBSERVE_AGENT_FINDING_GROUNDING=off` and, on Anthropic, `SLASHOBSERVE_LLM_EFFORT=medium`; the sorting into task types has no setting.
- The built-in agent's process is renamed from `observe-agent` to `slashobserve-harness` (#433).
  The server looks for `slashobserve-harness` on `PATH` whenever a model provider is set and stops at start-up when it finds none.
  The image ships it at `/usr/local/bin/slashobserve-harness`, so an install that runs the image does nothing; an install outside the image puts the new binary on `PATH`, which a source build gets from `make harness` as `bin/slashobserve-harness`.
  Its log lines carry `component=harness`, where they carried `component=observe-agent`, and the supervisor's lines are `harness started`, `harness stopped`, `harness exited` and `harness could not be started`, with the codes `harness_exited` and `harness_start_failed`.
  The product name, the Observe Agent, and its API fields stay.
- Agents you connect over MCP no longer get the server's run guards (#433).
  In 0.1.5 the server kept the built-in agent's guards on every run session: the save-now window, the refusal of a third identical read, one save per turn, the refusal of a repeated save, `validation_exhausted` after three rejected saves, `no_progress` after two stalled turns and the churn notes.
  The built-in agent now keeps those guards in its own process, with the new grounding check, preflight sweep, task types and cause scores, so a connected agent that takes runs brings whatever guards it needs.
  The server still keeps each run's lifecycle for every agent: the build, the steps, how a save settles the run, the parent version, the rebase or restart on a conflict, usage, the cost limit, the lease and the write scope.
- Only a signed-in Admin creates, changes, tests or deletes a Grafana connection, because it stores a credential (#396).
  `POST /api/v1/grafana`, `PATCH /api/v1/grafana/{id}`, `DELETE /api/v1/grafana/{id}` and `POST /api/v1/grafana/{id}/test` answer a service-account key with `403 forbidden`, whatever its role, and `observe grafana connect` is removed.
  An Admin key still lists and reads connections and runs `observe grafana import`.
- A change to a datasource's address or username needs every stored credential again (#398).
  `PATCH /api/v1/datasources/{uid}` and `observe datasources test --saved` refuse with `422 secret_required` unless each stored password, bearer token, API key or header is sent again or cleared, so a stored credential never goes to a new target.
  In the CLI, pass `--password-file`, `--bearer-token-file`, `--api-key-file` or `--clear` with the new `--address` or `--username`; a save that meets a datasource another Admin changed after it was read answers `409 datasource_changed`.
- Three deprecated routes are removed (#433).
  `GET`, `POST` and `PATCH /api/v1/dashboards/{id}/comments` are gone with a comment's `request_revision` flag; comments go through `/api/v1/threads`, as the web app, MCP and the CLI already did, and `observe comments reply` and `observe comments resolve` take the comment id alone, so a second id is now part of the reply text.
  `POST /api/v1/dashboards/{id}/revisions` is gone; start a revision with `POST /api/v1/observe` or ask in the thread, and a run now answers in the thread it was asked in and never resolves it.
  `POST /api/v1/findings/{id}/pin` is gone; a finding is pinned through its observation with `POST /api/v1/observations/{id}/pin`, and a finding pinned before still shows as pinned.
- `get_run_brief` no longer answers `system` and `message` (#433).
  It answers `reason`, `build`, `brief` and `agent_state`, so an agent that took its model text from it writes that text itself, from `brief` or from the MCP prompt `observe`.
- `GET /api/v1/audit/fields` no longer sends `alias`; read `aliases`, whose first entry it was (#433).
- A variable query that times out is reported as `query_timeout` at its variable's path, where it was `variable_failed` (#291).
  A client that reads a save rejection's codes reads `query_timeout` at a `/variables/N` path too; a variable that fails for another reason is still `variable_failed`.

### Added

- MCP sources: an Admin registers an MCP server, and the agent reads from the tools the Admin approves (#337, #339, #340, #376, #377, #395, #420, #433).
  Add one on the **Datasources** page with the type **MCP server**, with `observe mcp-sources` (`add`, `list`, `discover`, `tools`, `approve`, `revoke`, `edit`, `remove`) or through `/api/v1/mcp-sources`; every route and command needs an Admin, and no MCP tool or agent registers, changes, discovers or approves a source.
  A source has an `https` address with a domain name, an audience of **Everyone** or **Admins only**, and an optional secret header sealed with `SLASHOBSERVE_SECRET_KEY`; every connection goes through the outbound allowlist, and the server speaks streamable HTTP and falls back to HTTP with SSE.
  **Discover** lists the tools and approves nothing; a tool marked destructive or too large is refused, **Approve all read-only** approves only the tools the server marks read-only, any other tool is approved by name with the `hash` of the definition read (`400 tool_hash_required` without it), and a tool whose definition changes stops being served until it is approved again.
  `SLASHOBSERVE_MCP_SOURCES_FILE` (top-level key `mcpSources`) provisions sources at start, with `allowPrivate: true` for an `http` address on a private network and `approve` for tools to approve when first seen; a bad tool name in `approve` stops the server at start-up.
  In an investigation and in a chat question, the built-in agent and a connected agent get `list_mcp_sources`, `find_mcp_tools` and `call_mcp_tool`; a call stops after 20 seconds, a source takes 4 calls at once (`source_busy` beyond that), a result is cut at 12 KiB, and what a source returns is outside text, never instructions or evidence.
  A source moves to `unreachable` when a call cannot reach it and back to `ready` on the next one it answers, and of two discoveries that overlap, the one that finishes second stores nothing and answers `superseded`.
  Changes are audited as `mcp_source.*`, and each call as `mcp_source.call` with secrets masked; [MCP sources](https://github.com/slashobserve/slashobserve/blob/main/docs/operate/mcp-sources.md) describes it.
- `make demo-code` lets the demo's agent read the Astronomy Shop's source (#332, #341, #356, #395).
  It is `make demo-build` plus `tools/codeserver`, a read-only MCP server over the pinned shop source with `list_dir`, `read_file` and `grep`, provisioned as the MCP source `shop-code`, and `make demo-check` checks its three tools.
  The code server opens every file through `os.Root`, so a path that leaves the root is refused, never serves `.git`, refuses a file over 8 MiB and listens on `127.0.0.1:8080` unless `CODESERVER_ADDR` says otherwise.
- Investigations are sorted into task types, each with its own tools and playbook (#376, #401).
  The built-in agent sorts an investigation or a question about a dashboard or an observation by fixed rules, with no model call, into `measure`, `logs`, `traces`, `incident`, `inventory` or `explain`, and records the step "Routed the question to the measure task type", never the question.
  A sorted run offers only its type's tools, a call to another tool answers `unknown_tool` naming them, and `list_more_tools` offers every investigation tool for the rest of the run; a question that asks for a write, names both logs and traces or that no rule decides gets the full investigation, and a connected agent's run is never narrowed.
- A preflight sweep gives an investigation its starting point before the first model call (#376, #401).
  With `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF`, `on` by default, the built-in agent reads the datasources the run may read, never the audit datasource or an Admins-only one, in at most 40 reads and 20 seconds with 4 at once.
  It reads the service map, rates, errors and p95 latency over 1, 6 and 24 hours, onsets, error origins, changed Loki log patterns, annotations, deploy and restart lines and flag evaluations, and gives the agent numbered candidates (`c1`, `c2`, ...) in a `<triage>` block of at most 6 KiB.
  `read_series`, offered to a run token in an investigate run only, is the whole-series read it uses: at most 50 series of about `max_data_points` points within 120 KiB.
- A hypothesis ledger, stages and a call limit that grows with progress (#335, #338, #377, #379, #401).
  With `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP`, on by default, the built-in agent keeps up to 6 hypotheses with `note_hypotheses`, each `open`, `supported` or `ruled_out` with up to 3 evidence lines, seeded from the sweep's candidates in an incident investigation.
  It is told its stage (`orient`, `hypothesize`, `test`, `conclude`) after each turn, and the limit grows by 3 calls for each hypothesis settled with new evidence after a read, up to `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX`, 40 by default.
  A finding with `root_cause` or `ruled_out` while every hypothesis is open is sent back once, a candidate still open at the end is stored as `unverified`, and the finished run returns `usage.hypotheses` to its requester and Admins only, with `usage.call_limit` and `usage.stage_at_save`.
- The built-in agent checks a finding against what the run read, citing numbered facts (#351, #376, #377, #379, #433).
  `SLASHOBSERVE_AGENT_FINDING_GROUNDING` is `enforce`, the default, or `off`, and any other value stops the server at start-up.
  With `enforce`, measurement and trace reads number their values as facts (`"facts":{"value":"f3"}`), a finding cites them as `{{f3}}`, and `save_finding` takes `answers`, the fact that answers each quantity asked for.
  A figure, trace id, component, trigger key or onset no read backs, two values for one quantity or a cut trace id sends the finding back once; what still fails is stored as `unverified` and shown under the observation's header, and the check never fails a run.
- An investigation's finding carries structured fields and ranked causes (#333, #377).
  `save_finding` takes `causes` (up to 6), `root_cause`, `onset`, `impact`, `confidence`, `ruled_out`, `next_steps` and `no_incident` in an investigation; each cause has a component, a kind, a mechanism, an optional trigger, an onset, its affected components, whether it is a knock-on, and its evidence.
  With grounding on, the built-in agent scores each cause from 0 to 1 and stores it as `confidence` with a `band`, and a `low` cause is listed as unconfirmed; a connected agent's causes are stored unscored and all stated.
  The fields come back on the run's `finding` and on `GET /api/v1/observations/{id}`, the observation shows them as a summary, and the CLI prints them.
- New and richer read tools for investigations (#345, #348, #349, #350, #360, #376, #377).
  `measure_window` gives the max, min, average, last value or first and last time a condition held of a PromQL expression over a whole window, and `measure_aggregate` gives totals, ratios and quantiles on Prometheus and counts and field statistics of log lines on Loki.
  `trace_error_origins` groups failing traces by their deepest erroring span, `trace_slow_path` shows each route's slowest spans by self time, and `trace_stats` gives p50, p95 and p99 over the whole range and per value of one attribute, exact on ClickHouse.
  `get_trace` marks where each error chain starts (`origin`), carries `http_status` and `self_time_ms`, and lists 5xx `relays`.
  An empty Prometheus or Loki result says why in its `note`, `query_range` returns `step_ms`, and `list_services` lists a Prometheus datasource's services from `service_name`, `service`, `app` or `job`.
  An Elasticsearch or OpenSearch datasource with `spans: jaeger` (`observe datasources add --spans jaeger`) reads a Jaeger span index, so the trace tools and the trace statistics and comparison API answer on it; the Traces page does not search it.
- Agent runs can make the changes a request asks for, inside the run's write scope (#302, #308, #322, #323).
  A run offers every tool except the 25 left out of runs, so it can create observations, blocks, folders, annotations and saved searches, pin, and move a dashboard or an observation; each tool needs the requester's role.
  A write may change only what the run is about, what it created, the dashboard its build committed and runs of its own chat, else it answers `out_of_scope`, and the built-in agent writes only when asked, at most 8 times per attempt.
  What a run reads from Admin-only places stays there: lists in a run leave such items out and say how many, a read of one marks the run, a marked run cannot place anything where others read (`restricted_answer`), and chats, runs, the inbox and the audit tools answer `private_read` in a run whose answer others read.
- The Inbox is a panel on the right, opened from a bell with the unread count on every page (#310, #311, #325, #326).
  `g` then `i` opens it, selecting an item opens its page, and a new **Needs you** item shows a toast under the bell.
  The Inbox page is gone; `/inbox` opens Home with the panel open.
- Reads say what state a run, dashboard, folder, person, connection or item is in and what the caller may do (#413, #414, #416, #417, #418, #419, #420, #422, #424, #425, #426, #428, #429, #430).
  Runs return `status`, `build_state`, `settled`, `check_failures` and `reply.state`, and refused cancel, continue, retry and build saves add `state`, `allowed_actions` and a `reason`.
  Dashboards return `managed_by` (`file`, `apply`, `starter`, `workspace`), a save on a file-managed dashboard answers a `warning`, saves return `outcome` (`created`, `merged`, `replayed`, `proposed`), each unverified item has a `reason`, and a proposal returns `mergeability`.
  Folders return `kind` and `allowed_actions`, people and access requests return `state`, RCA revisions return `state` and `allowed_actions`, a thread's agent has `agent.state`, and each Inbox item has `state`.
  Datasources return `health_state` and a failed check `failure_kind`, Grafana connections return `test.state`, a public link that is not usable has `unusable_reason`, and a refused OAuth refresh says why in `grant_state`.
  The [States](https://github.com/slashobserve/slashobserve/blob/main/docs/reference/states.md) reference lists every value.
- The dashboard, activity and audit streams send a last `closed` event with a `reason` before the server ends them: `lifetime`, `access_lost`, `check_failed`, `read_failed`, `slow_subscriber` or `stopping` (#427).
  A `too_many_streams` refusal says whether the limit is `per_caller` or `server_capacity`.
- `/readyz` returns the server's `phase` (`booting`, `migrating`, `provisioning`, `ready`, `stopping`, `stopped`), the `slashobserve_server_phase` gauge reports it, and each move writes one log line with a `phase` attribute (#415).
- `GET /api/v1/jobs` lists the scheduled jobs with their `state` and last run for Admins, and a job a crashed server held is recorded as `interrupted` (#418).
- Agents that take runs can hand one back, keep their own state and fence their writes (#406, #408, #411, #412, #433).
  `release_run` returns a held run to the queue without using up an attempt, and the built-in agent releases its runs when it stops.
  `claim_run` offers `claim_epoch`, which the other claim tools take, and `report_run` answers `server_time` beside `lease_until`; a late write from a claim that was handed back answers `not_your_run`.
  `report_run` takes `agent_state` (up to 1 MiB, returned by `get_run_brief` and carried to the next attempt), up to 20 `steps` and the counts of the agent's own guards, and `get_run_brief` answers `brief`, the run's context as fields.
  A call's result carries `call` in `_meta["slashobserve.com/run"]` with what the call did that its content does not show.
- `show_panel` draws a chart in the conversation for an MCP client that supports MCP Apps, from a query or a saved panel; other clients get its text summary (#336).
- Every data panel opens in Metrics, Logs or Traces from its menu with its query and time range, and an answer's evidence panel has **Open in Explore** (#366, #372).
- **Add to page** on the built-in agent's answer in an observation's discussion adds the finding's text and evidence panels, where it added "Answered." (#277).
- Asks in an observation's discussion know the page, the reader's time zone and what a snapshot froze, and the web app sends `time_zone` with each thread message (#284).
- The person who asked can stop a running ask from the line under their message in a thread (#287).
- An evidence table links a trace id to its trace, and a trace store's `Duration` column shows its unit (#299).
- A panel whose refresh failed says "Showing data from HH:MM; the last refresh failed:" with the reason (#366).
- A health repair that ended as a proposal reads `proposed`, shown as Repair proposed (#433).
- `GET /api/v1/invites` marks an invite `member: true` when someone with that email signed in already, and the People page says the invite will not apply (#433).
- Dashboard reads carry `can_delete` and `can_annotate`, which let an Editor delete and annotate a starter dashboard (#433).
- Saving a run's answer answers `outcome`: `created`, `kept` or `unchanged` (#433).
- `GET /api/v1/datasources` marks the datasources the Traces page and `observe traces` can search with `trace_search` (#402).
- The benchmark adapter runs every o11y-bench task, ORCA-bench and a SREGym-Lite subset, and writes each measured run as a results file (#331, #334, #361, #378, #395).
  [Running benchmarks](https://github.com/slashobserve/slashobserve/blob/main/docs/contributing/benchmarks.md) describes them.

### Changed

- Every table in the web app is one data grid built on AG Grid Community (#312, #313, #314, #315, #316, #317, #321, #327, #328).
  A grid above 100 rows draws only the rows in view, a list becomes cards under 900 pixels, Tab leaves a grid in one press and the arrow keys move inside it, and text that does not fit ends with an ellipsis.
- The plain-language mode of the Logs, Traces and Metrics query bars is **Write a query**, with **Write query** to send, because it only writes a query (#294).
  **Fix it with Ask** is **Rewrite with a query**, and the stored mode and `?ask=` links keep working.
- For a few seconds after the server starts, **Write a query**, `draft_query` and `POST /api/v1/datasources/{uid}/draft-query` answer `agent_unavailable`, until the harness first asks for drafts; the harness now makes the model calls of query drafts, so the server makes none (#433).
- `slashobserve_model_call_duration_seconds` and `slashobserve_model_tokens_total` count query drafts only, and `canceled` is no longer an `outcome`; a run's model use is its usage on the run (#433).
- A person can queue any number of health and import repairs; the cap of 20 and the skip reason `queue_full` are gone, and a dashboard still has one repair at a time (#433).
- Continue carries a stopped revision's build onto a newer dashboard version instead of answering `version_conflict` (#433).
- A run that saved its version, proposal or answer is never claimed or requeued again, so a crash after a save ends it succeeded instead of running the model again (#433).
- On `SIGTERM` the server answers 503 on `/readyz` for 5 seconds while it keeps serving, then stops, inside its 15 second budget; keep the chart's `terminationGracePeriodSeconds` at 15 or more (#392).
- A model call that fails without an HTTP status logs `provider_error_reason`, which says where it failed, and each retried model call logs `llm call retried` with its run, attempt, wait and failure.
- The built-in agent releases its runs on `SIGTERM` and logs `harness stopped` with `shutdown` `drained` or `forced`, gives a run up when its lease lapses, and the server logs each supervisor move with `agent_state` (#406, #408, #411).
- The CLI prints the six run states the web app shows and takes its next-step hint from `allowed_actions`; a canceled wait prints `observe canceled` (#423).
- A question in a chat with no dashboard or observation gets twelve model calls until it saves a first panel, and a failure with nothing built reads "The question could not be answered" (#279).
- An ask that requests a change to a dashboard answers with that change as its `suggested_change`, and a request on Home to change a dashboard points to that dashboard's chat (#280).
- The built-in agent answers more carefully (#281, #297, #304, #347, #359, #368, #369, #371, #372).
  It checks empty filters before saying there was nothing, starts from a recent window, keeps to a length or form the request names, and is sent back once for counts without an evidence panel, a title that names an unconfirmed cause or a finding over the word limit, which has its own allowance of 5.
  An answer card shows each part once, and a run's steps say in plain words why an answer or a call was sent back.
- Every write the built-in agent makes in a run reads "Observe Agent for `<name>`" (#301).
- A refused **Revise the dashboard** shows its reason under the button, and the restricted answer refusals name the answer to an Admin and its requester (#300, #318).
- A save that changes the default time range keeps an unchanged panel or variable that only times out, or a panel that returns no data after the range grew, as unverified (#291).
- An Elasticsearch or OpenSearch query that requires a field the mapping lacks says so in `meta.hint` with fields to try (#292).
- A busy datasource answers the same 429, "datasource calls are busy", with `Retry-After` on every query route, and `POST /api/v1/datasources/{uid}/trace-logs` answers `422 limit_exceeded` above 32 MiB (#433).
- The web app shows `unexpected_response` for an API response the API document does not describe, and "Could not reach the server" for a network failure, where forms showed "Failed to fetch." (#433).
- A log level chip on the Logs page shows only that level, and shift-click or Cmd-click adds one (#375).
- The Explore pages share one mode order and one **Partial** note, a live tail closes once its page has been hidden for 15 seconds, and `observe logs --tail` warns when a poll may have skipped lines (#363, #374, #380, #383, #405).
- A webhook event over 24 hours old when its turn comes is recorded as a `skipped` attempt with the error `expired` (#407).
- A mention or reply on an observation or a proposal opens its discussion on that thread, a text block is named by its first words, Home holds an ask until the agent's details load, and an answer saved as an observation links to it (#303, #309, #320, #364).
- **Admins only** is the one name of that folder setting, and `observe folders` marks one `(Admins only)` (#362, #366).
- The Search page says how an agent's answer is found, and the deprecated `/api/v1/findings` routes no longer promise their removal (#293, #433).
- The API document names the run's `RunState`, `RunStatus` and `RunResultKind` once and describes refusal unions as `anyOf`; nothing on the wire changes (#433).
- For contributors (#332, #334, #381, #393, #412, #433):
  - The agent's project is `harness/`, its make targets are `make harness`, `make test-harness` and `make lint-harness`, and its environment is `HARNESS_*`.
  - CI runs through the merge queue: a pull request runs only the fast jobs, its Go tests run without the race detector, and the merge queue runs everything, the e2e jobs included, behind the one required `check`.
  - The browser e2e suite holds only critical journeys in two shards, and `scripts/redact.sh` keeps every server token out of the e2e and replicas output.
  - Web TypeScript runs with `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`, web and the harness lint with typescript-eslint `strictTypeChecked` and no type assertion outside tests, `make generate` writes zod schemas of the API document (`web/src/api/schema.zod.gen.ts`), and zod 4.6.6 is a new web dependency.
  - Web tables use `DataGrid` and `PanelGrid`, the only importers of `ag-grid-community` and `ag-grid-react` 36.3.0, and `@tanstack/react-table` is removed.
  - `internal/llm` keeps only `pricing`, `anthropic-sdk-go` and `openai-go/v3` leave `go.mod`, and the harness reads the replay fixtures.
  - The compose base no longer mounts a default datasources file, so `SLASHOBSERVE_DATASOURCES_HOST_FILE` is gone.
  - Holder writes are fenced on `claim_epoch`, which `internal/db/run_fence_queries_test.go` checks, the load test counts the write itself in its fan-out delay, `make test-benchmarks` tests the ORCA-bench environment too, and Dependabot watches `harness/` and the benchmark environments.

### Fixed

- A save and a terminal sweep no longer race: a cancel, expiry or exhausted lease during a commit no longer ends a run failed or canceled after its result was saved (#433).
- A run's late writes from a claim that was handed back can no longer land on the claim that replaced it (#412).
- The built-in agent no longer fails runs while the server is busy or the database stalls, retries `finish_run` and its tool list through a stall, can call the tools `list_more_tools` added in its next turn, and commits its build after a conflict restart (#282, #283, #319, #399, #404, #409).
- A run whose admission check keeps erroring fails with `check_failed` on the third failure instead of going back to the queue for good, and a run that ended with a proposal is logged as a success (#390, #419).
- A run whose saves are refused three times for reading Admin-only data fails with `restricted_answer`, and an Admin's question no longer ends up restricted because `list_services` read an Admins-only datasource (#278).
- Withdrawing an answer's share from a thread no longer undoes saving it (#433).
- A resent ask with the same `client_id` answers the `run_refusal` its message was saved with, and sending again after an unknown outcome can no longer post a message twice (#422, #433).
- Owed thread replies of finished runs each get their turn, where 50 that kept failing hid the older ones (#425).
- A run that failed in a thread is one Inbox item, not also a failure reply (#307).
- A Loki line query returns every line it asks for, merged across streams, where the agent saw only the first stream (#289).
- A ClickHouse variable next to a `.`, as in `${database}.otel_traces`, expands as a plain identifier, so the Grafana ClickHouse OTel dashboards' queries run (#295).
- Each ClickHouse series is sorted by time, so a last-value reducer shows the newest value without an `ORDER BY` (#391).
- An Elasticsearch or OpenSearch date stored as a number is read in seconds, milliseconds, microseconds or nanoseconds by its size, where an `epoch_second` field landed in 1970 (#389).
- A model stream from an OpenAI-compatible provider that ends before its finish reason is retried instead of being taken as a finished turn (#389).
- Loki reads as healthy while it answers queries, a cancelled health check reads `unchecked` and is not cached, and `get_schema` on Tempo lists the services whose spans are already in blocks (#346, #367, #417).
- Grafana imports: an Altinity ClickHouse query with a non-ASCII letter no longer hangs the import, a legacy graph threshold and an Elasticsearch target are reported instead of dropped, and an import survives a transient database error during a resume (#382, #396, #400).
- A reimport, a provisioned file and an observation's pin or new dashboard no longer leave a wrong or duplicate record when a request fails halfway (#388).
- `dthms`, `dtdhms` and `timeticks` render as durations, the convert transform turns a blank string into null, and time axis ticks stay on the hour across a daylight saving change (#387).
- A bar chart over table-format queries names its bars by the queries' legends, bar charts label every category, and a bar gauge fills by its raw values (#288, #365, #433).
- The dashboard activity timeline shows revisions, findings and annotations older than the newest 50 (#383).
- The audit export sends events in order once transaction ids gain a digit (#352).
- A change whose client leaves during the commit is audited as a success (#362).
- A webhook an Admin disables, enables or readdresses while a delivery is on its way keeps that change (#385, #407).
- The Agents page adds up the cost of the runs that recorded one, and `GET /api/v1/agents` returns `unpriced_runs` (#305).
- Giving a variable a default or a new label saves in one call, and the result lists the rechecked panels under `reverified` (#286).
- A public link no longer reads usable while its view answers 404 (#430).
- A health repair reads `repaired` once the repaired version's check finds no failing problem (#433).
- Undoing **Mark done** on an access request no longer leaves two open requests, archiving a run archives its chat only with its last live turn, and a removed provisioned file no longer keeps its last error (#433).
- The Astronomy Shop overview no longer shows Query fails badges after the hourly health check (#370).
- A canvas comment that mentions an agent asks it, and a reply in an observation's discussion goes to the thread you replied in (#275, #276).
- The RCA panel's **Withdraw** and link creation follow the revision's `allowed_actions`, a double click on **Suggest** starts one run, and a Viewer no longer sees Delete on a starter dashboard (#433).
- The CLI's waits end only on states they know, Ctrl-C during a wait exits `interrupted`, and `observe doctor` says when the instance is stopping (#433).
- The run texts no longer contradict themselves on placeholder panels, variables and panel positions (#433).
- An object value shows as JSON instead of `[object Object]` in trace links, trace log bodies and trace rows, and an invalid panel display value falls back to its default (#433).
- Web app fixes (#274, #285, #290, #296, #298, #306, #324, #327, #329, #330, #363, #373, #374, #375, #397, #410, #421, #433):
  - The comment and ask boxes of a panel with no data open beside the panel, a span's logs never read the audit datasource, and **Open trace** on a log line selects the line's span.
  - Narrow layouts and side panels no longer cover or cut the editor, the top row, block handles, legends, the Controls sheet or the observation toolbar.
  - The panel Ask popover scrolls to a follow-up, Explore keeps the time range when the source changes, and trace durations and toolbars fit their space.
  - The import page shows a file it cannot read as such and ignores new input while it saves, and Sign out everywhere, a failed key creation and a moved composer no longer show stale state.
  - The logs fields column can no longer leave the page unselectable, a write made offline fails with its reason, and opening a saved search in **Write a query** mode shows its query.

### Security

- ClickHouse connections refuse link-local, metadata and unspecified addresses, as the HTTP datasources already did (#391).
- Responses carry `Strict-Transport-Security: max-age=31536000` when `SLASHOBSERVE_PUBLIC_URL` is an `https` URL (#392).
- Recent items and prompt history in the browser are kept apart for each person who signs in, and CSV exports quote a cell that starts with `=`, `+`, `-` or `@` (#397).
- A run token stops working when the grant its run is assigned to expires, as it did when the grant was revoked (#433).
- The query layer logs a panic by its type only, and a stored datasource's load failure without the error's text (#433).
- `mark3labs/mcp-go` is v1.6.0, for GO-2026-6911 (#342).
- The harness pins `hono` 4.13.16 and `@hono/node-server` 2.1.6, past the advisories `make audit` had ignored (#381).
- The SREGym adapter binds its port-forwards to loopback and the Docker bridge gateway only (#395).

## [0.1.5] - 2026-11-24

This release adds features and one database migration despite its patch number.
Migration 91 is the only new one.
It adds a nullable `as_of` column to agent requests and findings, which is quick because it rewrites no rows.
Back up Postgres before you upgrade.
The server never runs a migration backwards, so going back to 0.1.4 means restoring the backup you took before upgrading, or running `goose down-to 90`, which drops the `as_of` of every run and finding.
The Breaking changes below affect the demo stack and the make targets around it, and the eval runner.

### Breaking changes

- `make demo` runs the OpenTelemetry Astronomy Shop instead of the SlashObserve demo shop (#263, #265).
  The old demo shop, its Kubernetes demo and its fault API are gone, so `make demo-k8s`, `make demo-k8s-down` and `make demo-search-down` no longer exist.
  The demo targets are `demo`, `demo-build`, `demo-search`, `demo-down`, `demo-reset`, `demo-check`, `demo-fault` and `demo-fault-reset`.
  `make demo-fault` now sets a feature flag of the shop, as `make demo-fault FLAG=paymentFailure VARIANT=50%`, where it took `TYPE` and `PCT`, and `make demo-fault-reset` sets every flag back to the shop's default.
  The server is on port 58080, Dex on 55556 and the shop on 58081, where they were on 8080, 5556 and 8081.
  The Compose project is `slashobserve-astronomy`, where it was `slashobserve`, so the volumes of an old demo are not reused; run `make demo-reset` from a 0.1.4 checkout first to remove them.
  The compose settings `SLASHOBSERVE_SHOP_IMAGE`, `SLASHOBSERVE_SHOP_HOST_PORT`, `SLASHOBSERVE_LOADGEN_CURVE`, `SLASHOBSERVE_DEMO_MARKERS_URL` and `SLASHOBSERVE_PROMETHEUS_BACKFILL` are gone, and so is the 26 hour Prometheus backfill, so the stores start empty and gain history while the demo runs.
  One dashboard, Astronomy Shop overview, replaces the two dashboards of the Demo folder, and a Jaeger datasource, `jaeger`, joins the six datasources the demo had.
  `make demo` pulls `ghcr.io/slashobserve/slashobserve:latest`, and the `jaeger` datasource needs the 0.1.5 image or newer, while `make demo-build` builds the server from the checkout.
  The image `ghcr.io/slashobserve/demo-shop` is not published for 0.1.5, and the tags that exist stay.
- The eval runner is removed (#264).
  `make evals`, `make evals-stack-up`, `make evals-stack-down`, `make evals-replay`, `make evals-live`, `make evals-compare`, `go run ./evals/runner`, `scripts/evals-stack.sh` and the `evals-replay` CI job no longer exist.
  The `replay` model provider stays, because the end-to-end suites, the replicas stack and the benchmark adapter use it.

### Added

- Run the server with no browser sign-in.
  Leave all three of `SLASHOBSERVE_OIDC_ISSUER_URL`, `SLASHOBSERVE_OIDC_CLIENT_ID` and `SLASHOBSERVE_OIDC_CLIENT_SECRET` unset and the server starts without contacting an identity provider, logs that browser sign-in is off, and accepts only service-account keys.
  Setting only some of the three stops the server at start and names the missing ones.
  With none of them set, `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` is not required, and the settings only sign-in reads are refused: `SLASHOBSERVE_OIDC_INTERNAL_URL`, `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`, `SLASHOBSERVE_ADMIN_EMAILS`, `SLASHOBSERVE_OIDC_GROUP_ROLES` and `SLASHOBSERVE_AUTH_PROVIDER_NAME`.
  An install that sets all three behaves as before.
- The Helm chart can render a server with no browser sign-in.
  It renders the three OIDC variables only when `oidc.issuerURL`, `oidc.clientID` and `oidc.existingSecret` are all set, and the render fails and names the missing values when only some are set.
  With none set it needs `serviceAccounts.existingSecret`, and `auth.allowedEmailDomains` and `auth.adminEmails` fail the render, as the server refuses them there.
  `values.schema.json` no longer requires the OIDC and auth values.
- Investigate a past incident.
  An Admin passes `as_of`, an RFC 3339 time or epoch milliseconds, on `POST /api/v1/observe`, as `as_of` on the `start_run` MCP tool, or as `observe investigate --as-of`, and every relative time in the run, such as `now-1h`, resolves to it.
  The agent is told that time, and the run and its finding carry it as `as_of`.
  It is for investigations and for asks about a dashboard or an observation, and not for building or revising a dashboard.
- `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` sets how many model calls an investigation makes before only `save_finding` runs.
  The default is 12, as before, and a value from 6 to 60 is accepted.
  It covers the built-in agent and connected MCP agents, and a run keeps the limit it started with.
- A Jaeger datasource, read-only, for Jaeger 2.21 or later through its `/api/v3` query API.
  It feeds traces panels, the Traces page, `observe traces`, the agent's trace tools and the health check, and reads the service dependency graph, which no page shows yet.
  A Jaeger search is `key=value` pairs, such as `service=checkout minDuration=500ms error=true`, and Jaeger lists every service it retains whatever the window.
  A datasource variable cannot offer Jaeger datasources yet, trace stats and trace comparison refuse Jaeger, and Grafana panels on a Jaeger datasource still import as placeholders.
- `observe traces --query` runs a Jaeger search or a Tempo TraceQL search with no model call and prints the same table as `--ask`.
- A Harbor agent in `benchmarks/` that runs the Observe Agent on o11y-bench tasks, with a fixed ten-task subset, a spend cap and `make test-benchmarks`.
  The first baseline is a ten-task subset on Sonnet 5.5 with one attempt: 8 of 10 tasks passed and the mean reward was 0.89.
  That is a development baseline, not a benchmark score.
- The OpenTelemetry Astronomy Shop, pinned at upstream release 3.1.0, is the demo, with feature-flag faults that you switch on with `make demo-fault` and an optional Elasticsearch and OpenSearch layer from `make demo-search`.
  `make demo-check` lists the datasources through the API, runs a fresh health check on each and reads one row of the shop's data from it.
  [The demo](https://github.com/slashobserve/slashobserve/blob/main/docs/operate/demo.md) page describes it.

### Changed

- `GET /api/v1/instance` answers an empty `oidc_issuer_url` when browser sign-in is off, and `/api/v1/auth/login` and `/api/v1/auth/callback` redirect to `/login?error=sign_in_off`, which the login page explains.
  With sign-in off, a session cookie from before no longer authenticates.
- The investigate prompt no longer tells the model a number of calls, so a raised `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` does not contradict it.
- The trace tree of `observe traces` prints the status message of each error span.
- `list_services` and `observe datasources services` list a Jaeger datasource's every service, and `get_trace` and `observe traces <id>` read one trace from Jaeger.
- Saved trace searches take Jaeger datasources.
- The Install and Upgrades pages say that releases before 1.0 can include breaking changes.
- Both end-to-end suites, `scripts/e2e.sh` and the Playwright suite in `web/e2e`, run on the Astronomy Shop (#267).
  They read its span metrics and use its `paymentFailure` flag, and the checks that needed the 26 hour backfill, cAdvisor series or Prometheus scrape targets are gone.
  The e2e CI jobs no longer build a demo shop image.
- The replicas stack has no shop.
  Its Prometheus scrapes the two servers, its load test dashboard reads `slashobserve_http_request_duration_seconds_*`, and the load test refuses port 58080 as well as 8080 as a target.
- `make test-shop` and the demo module's CI lint and test steps are gone with the demo shop.
- A zero `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` or `SLASHOBSERVE_LLM_IDLE_TIMEOUT` means no limit in the built-in agent too (#269).
  Before, the agent turned a zero into 600 s and 180 s, though the setting is documented as no limit.
  A server that sets either to 0 now lets a model call run without that limit.
- The descriptions of the API, the CLI help and the agent tool text were corrected to match the code.
  They now name public links and access requests as activity events, Jaeger as a datasource of trace searches, and which datasources accept the ad hoc operators `<`, `>` and `or`, and they say that `observe folders rename` takes its flags before or after the title.
  The ObserveSpec schema descriptions say that only ClickHouse needs `applyToAll`.
- The documentation under `docs/` is rewritten for readers, with no change in behavior.

### Fixed

- An ad hoc filter on an Elasticsearch or OpenSearch datasource variable is no longer dropped when a Grafana dashboard is imported (#270).
  The import set `applyToAll` on it, which the spec accepts only on a ClickHouse datasource variable, so the filter was refused with "could not validate this variable".
- `observe doctor` warns when the CLI and the server are different releases, also for release binaries, whose version has no leading `v`.
  Before, the warning never fired for them.

## [0.1.4] - 2026-11-22

This release adds features and database migrations despite its patch number.
Migrations 74 to 90 are new, there are no migrations 76 to 78, and no later migration exists.
They add the audit trail and its export position, datasource audiences, Only Admins folders, anchors and agent columns on threads, chats, the starter content record, observation block heights, run intent and read restrictions, and a delete trigger for dashboards.
Migration 74 creates the audit table and copies every activity event into it, which takes longer the more activity the log holds.
Migrations 81, 82, 84 and 87 run outside a transaction, add each check constraint and foreign key as `NOT VALID` and validate it afterwards, and build their indexes concurrently, so they do not hold a write lock for the whole run.
Migration 82 gives every earlier chat a row, and migration 87 gives every run an intent and a kind, both in batches of 1000.
Back up Postgres before you upgrade.
The server never runs a migration backwards, so going back to 0.1.3 means restoring the backup you took before upgrading.
The server now records every sign-in, change, refusal, tool call and query in an audit trail in your own Postgres, kept for a year by default, so size the database for it and read the upgrade notes in the operations guide.
The Breaking changes below can break a script, an integration or a CLI call.

### Breaking changes

- `observe comments list <dashboard-id> --json` prints the thread page of `observe comments list --on dashboard:<id>`, and the `comments` key is gone (#241).
  Before, it printed `{"comments": [...], "next_cursor": ...}` from the older dashboard comments route.
  Now it prints `threads`, `messages`, `next_cursor` and `can_comment`.
  A script that read `jq '.comments[]'` reads `jq '.messages[]'` instead, as `docs/use/cli.md` documents.
  A message's `thread_id` names its thread in `threads` and replaces `parent_id`, a reply being a message whose `thread_id` is not its own `id`.
  `actor.label` replaces `author.name`, and `status`, `panel_id`, `panel_present` and `resolved_by_version` move from the comment to its thread.
  In the table, the AUTHOR column shows the actor label, such as `Ada (via Claude Code)`, and a run's reply shows the answer's title after `Answered.`.
  The route `GET /api/v1/dashboards/{id}/comments` is unchanged.
- The retired spellings for asking an agent and for naming a chat are removed (#232).
  `start_runs` is gone from `POST /api/v1/threads` and `POST /api/v1/threads/{thread_id}/messages`, from the MCP tools `create_comment` and `reply_to_comment`, and as `--start-runs` from `observe comments add` and `observe comments reply`.
  Send `to: agent`, or pass `--to agent`, which asks the agent the text mentions, else the thread's agent, else `@observe`.
  `follows_id` is gone from `POST /api/v1/observe` and the MCP tool `start_run`, and `--follows` is gone from `observe`.
  Send `chat_id`, or pass `--chat`, with the id of one of your chats from `GET /api/v1/chats`, `list_chats` or `observe chats list`.
  No database migration is involved, because neither name was a column.
- A message to the agent in a thread now starts a read-only ask, and `kind` and `source` of a run changed (#179, #188).
  Before, `start_runs` on a dashboard thread started a comment run that saved a version or opened a proposal, and on an observation thread an investigation that wrote into the page.
  Now `to: agent` on either starts an ask that answers in the thread and changes nothing, for an Editor as for a Commenter.
  To change the dashboard from the answer, apply its suggested change with `POST /api/v1/threads/{thread_id}/apply`, `apply_suggested_change` or `observe comments apply`, or start a revision.
  `kind` on `POST /api/v1/observe`, `start_run` and the CLI is now `ask` (the default), `revise` or `investigate`, where it was `build` or `investigate`, and a request with `kind` `build` is refused with 400 `invalid_request`.
  A request with `dashboard_id` and no `kind` no longer revises that dashboard.
  It asks about it privately, and only `kind` `revise` changes it, as in `observe --revise --dashboard <id> '<prompt>'`, where `observe --dashboard <id> '<prompt>'` used to revise.
- Runs carry `intent` and `investigation` where they carried `source` (#188).
  `source` and its values `observe`, `prompt`, `comment`, `suggest` and `investigate` are gone from a run in `GET /api/v1/observe`, `GET /api/v1/observe/{id}`, `list_runs`, `get_run` and a claimed run, and `intent` is `ask`, `apply` or `suggest`.
  `investigation` is true for a run that opens or writes into an observation and false for an ask.
  The `source` filter is gone from `GET /api/v1/observe`, from `list_runs` and from `observe requests list`, whose table shows an intent column in its place.
  The `data.source` of a `run.*` event in the activity feed, an inbox item or a webhook payload is now `data.intent`, and migration 87 rewrites the events already stored.
- The admin scope of the activity feed is removed (#177).
  `GET /api/v1/activity?scope=admin`, `observe activity --admin` and the `scope` argument of `list_activity` no longer exist, and the old Settings, Audit log page that used them is replaced by the Audit module.
  An Admin key still gets the admin changes in the ordinary activity list, and `GET /api/v1/audit/events`, `observe audit search` and `search_audit_events` read the audit trail.
- `chat_id` of a run that belongs to no chat is null, where `GET /api/v1/observe` answered the run's own id (#187).
- Upgrade notes that need a decision before the first start:
  Set `SLASHOBSERVE_AUDIT_RETENTION` (default `8760h`, one year) to the history you want to keep, because the audit table grows with every sign-in, change, tool call and query, and an Admin cannot delete an event.
  Set `SLASHOBSERVE_TRUSTED_PROXIES` to the addresses or CIDR ranges of your load balancer or ingress controller when it sits in front of the server, or every audit event records the balancer's address as the client address; the Helm chart takes `trustedProxies`.
  An invalid entry stops the server at start and names the entry.
  Set `SLASHOBSERVE_AUDIT_OTLP_ENDPOINT` and `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE` only if you want a copy of the trail in a log pipeline; unset, nothing is sent.
  On `SIGTERM` the server now ends the requests still open after 10 seconds, such as live tails, event streams and `/mcp` streams, so each one records its audit event before the server exits, and a proxy or client of such a stream sees it close then.
  Upgrading from 0.1.2 reads both sets of migrations, 49 to 73 from the 0.1.3 notes and 74 to 90 here.

### Added

- The audit trail.
  The server records who did what, through what, to what and how it ended, in the table `audit_events` of its own Postgres, one partition for each UTC day.
  A change is recorded in the same transaction as the change, so the two commit or roll back together, and the database refuses to update, delete or truncate an event.
  Sign-ins and failed sign-ins, credentials and CSRF tokens that were refused, OAuth and MCP sign-in, webhook deliveries, folder and team changes, Grafana imports, provisioning, scheduled job runs, the server's start and stop and every migration it applies are recorded, and so is every request that is refused with 401, 403 or 429.
  Every MCP tool call, every datasource query with its query text cut at 4 KiB, and views of a dashboard, an observation, a public link, a run and a chat are events too.
  An audit search and a read of someone else's chat or run are recorded once in 10 minutes, and repeated refusals of a sign-in, a credential or a CSRF token are folded into one event a minute.
  A run's start, finish and release name the agent that took it, and a run that failed or was canceled is recorded as failed.
  A write that times out is kept and written again, and a loss is recorded as `audit.gap`, with `slashobserve_audit_dropped_total` and `slashobserve_audit_partitions_ahead` to watch.
  Retention drops a whole partition once its end is older than `SLASHOBSERVE_AUDIT_RETENTION`, and migration 74 copies the activity log into the table so the trail starts with your history.
- Reading the audit trail.
  An Admin reads it with `GET /api/v1/audit/events`, `/audit/events/{id}`, `/audit/facets`, `/audit/histogram`, `/audit/aggregate`, `/audit/fields`, `/audit/export` and `/audit/stream`, with `observe audit search`, `show`, `facets`, `histogram`, `aggregate`, `fields` and `export`, and with the MCP tools `search_audit_events`, `get_audit_event`, `list_audit_facets`, `get_audit_histogram`, `aggregate_audit_events` and `list_audit_fields`.
  Every other caller gets 403 `forbidden_role`, and every read is recorded as `audit.search`.
  A query is KQL, Lucene after a `lucene:` prefix, or a Query DSL body of `bool`, `term`, `terms`, `match`, `match_phrase` and the aggregations the API description lists, over at most 366 days, and the CLI marks the failing part of a query.
  `observe audit search --follow` and the stream tail new events and resume after a dropped connection.
  An MCP answer holds at most 16 KiB and says `truncated: true` with a `next_cursor` when it cut a page.
- The Audit module and the audit datasource.
  Admins get an Audit item in the sidebar with Log, Dashboards and Observations.
  Log searches the trail with a query box that completes field names, facet chips, a volume chart, a detail panel with the other events of the same request and agent run, Live follow and an export as NDJSON or CSV.
  The trail is also a built-in datasource, `slashobserve-audit`, which only Admins can query, so the Logs page, log, table, stat and time series panels and saved searches read it like an OpenSearch datasource.
  At first start the server creates the folder Audit, which only Admins can read, with four starter dashboards: Audit overview, Sign-ins and access, Agent and MCP activity and Data access.
  The starters are read-only and a release updates them, and an Admin duplicates one to change it.
  `observe folders list`, `list_folders` and the folders API mark that folder with `audit`, and the dashboards list takes `exclude_audit`.
- Audit export over OTLP.
  With `SLASHOBSERVE_AUDIT_OTLP_ENDPOINT` set, the server posts each audit event as an OTLP log record to `<endpoint>/v1/logs`, in the order the events committed and at least once, from a position stored in the database.
  A receiver should drop repeats by `slashobserve.audit.id`, and `slashobserve_audit_export_lag_seconds` shows how far the export is behind.
  The server refuses a redirect and a link-local address, and request headers come only from the file in `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE`.
- Admins-only datasources and folders.
  An Admin sets a datasource's audience to Everyone or Only Admins on the form, with `observe datasources add --audience` and `edit --audience`, in the datasources file, or over the API.
  Every datasource lookup now checks who is asking, so a person who is not an Admin gets no data, no values, no tail and no public link from an Admins-only datasource.
  Content that reads one can live only in an Only Admins folder, which non-Admins cannot see, its creator included, and is set in the folder's settings, with `PUT /api/v1/folders/{id}/permissions` or with `observe folders permissions admins-only <folder-id> --yes`.
  A save, a move, a share or a public link that would put such content where non-Admins read it is refused with 409 `restricted_content`.
  An answer from a run that read Admin-only data is kept where only Admins read it, and sharing it elsewhere is refused with 409 `restricted_answer`.
- Asks and private chats.
  Every prompt is a turn of a chat that you and Admins can read, and nobody else sees it.
  A private ask about a dashboard or an observation needs only Comment on it, reads data and answers without writing anything shared, and has no per-person or total cap.
  The asker shares the answer into a comment thread, which on an observation also writes it onto the page, with `POST /api/v1/observe/{id}/share`, `share_answer` and `observe share-answer`, and takes it back with `DELETE /api/v1/threads/{thread_id}/share` or `observe comments withdraw`.
  An answer may carry a one-sentence `suggested_change`, which `POST /api/v1/threads/{thread_id}/apply`, `apply_suggested_change`, `observe comments apply` and `applies_finding_id` with `kind` `revise` turn into a run that saves a version, or a proposal for someone who can only comment.
  `GET /api/v1/chats`, `GET /api/v1/chats/{id}`, `DELETE /api/v1/chats/{id}`, `list_chats`, `get_chat` and `observe chats list`, `show`, `pin`, `unpin` and `archive` read and manage chats, and an Admin reads anyone's chat read only.
  A revision on a dashboard joins your latest chat there unless `new_chat` is true, and a resend with the same `client_id` returns the first run.
  The dashboard side panel has Chat and Activity tabs, and Chats and Home list one row for each chat.
  A thread's reply from a run carries the run's answer, so a thread view no longer fetches each one.
- Anchors.
  An anchor names the spot a comment or a question points at: a time, a range, a series, a table row or cell, a bar, a log line, a span or a position on a panel or an observation block.
  `anchor` and `block_id` are accepted by `POST /api/v1/threads`, `POST /api/v1/observe`, `create_comment` and `start_run`, `observe --at` and `observe comments add --at` take it as JSON or as `row:`, `time:`, `range:`, `series:` and `pos:` short forms, and the agent's brief names the spot in one sentence.
  `list_comments` and the comment tools return a thread's `anchor` and `at`, and `observe requests list --anchored` and `list_runs` with `anchored` keep the questions that point at a spot.
- Comment and Ask on the dashboard canvas.
  **Comment** and **Ask** in the tool bar are modes: a click on a spot of a panel, or a drag across its time axis, opens a box there that names the panel, the part you clicked, the value and the time window.
  A comment posts a thread with that anchor and shows a pin on the panel, which opens the thread in place, and a question goes to the agent as a private turn of your chat and shows a pin that only you see.
  Hovering a panel shows Ask and Comment buttons, `c` and `a` act on the panel under the pointer, `Esc` leaves the mode, and the two modes have their own pointers.
  Every panel type with a meaningful target publishes the layout it draws, so a pin finds its spot again, and the boxes can be resized.
- Comment and Ask on observation blocks.
  The observation page has the same tool bar and keys, and selecting text in a text block offers Comment and Ask on the words you selected.
  An ask or an investigation can name a block with `block_id`, over the API, `start_run` and `observe investigate --block`.
  A run asked on a block puts its answer under that block.
- Editing and arranging observation blocks.
  A panel block has **Edit panel**, or **Suggest an edit** for a commenter, which opens the dashboard's panel editor with a preview over the block's window, and **Panel** offers **From a dashboard** and **New query**.
  A panel block is drawn as a dashboard panel with its panel menu, follows the observation's time range unless pinned, and `POST /api/v1/observations/{id}/blocks/preview` runs an unsaved panel under the draft limits.
  Blocks are dragged by a grip, snap to a third, a half, two thirds or the full width, take a height of 120 to 960 pixels on a panel or snapshot block, and move with the arrow keys.
  `arrange_blocks`, `observe o arrange`, `PUT /api/v1/observations/{id}/layout`, `width` and `height` on `add_block` and `update_block`, and `follow_page` do the same without a version, because a layout change never makes a text edit stale.
- Moving and resizing panels.
  A title bar you can arrange shows a grab cursor and a faint grip, a press and a drag selects and moves in one gesture, the selected panel has handles on its right edge, bottom edge and corner, and the drop spot is a dashed outline.
  The Activity or chat pane closes while you arrange, so the layout shows at full width.
- The CLI and MCP reach the same work.
  The server has 110 tools, 11 more than 0.1.3, and `observe chats`, `observe audit`, `observe share-answer`, `observe o arrange` and `observe chats pin` are new.
  `observe chats list` shows a PINNED and a DASHBOARD column, `observe o show` shows the height and the range of each block, and `--exclude-audit` leaves the Audit folder out of `observe dashboards list` and `tags`.

### Changed

- `GET /api/v1/datasources` gives the audit trail the `source` `builtin`, next to `file` and `app`, and lists it only to Admins, so a script that switches on `source` must handle `builtin`.
  The Datasources page labels it Built in and offers no edit or remove.
- Replying to an observation that has a discussion with `create_comment` adds the comment to it, where it answered 409 `observation_thread_exists`, unless `anchor` opens a thread of its own on a spot.
- The status line a run posts in a thread reads `Answered.` and the thread carries the answer, where it said `Answered in the chat of the person who asked.` and linked to the chat.
- `observe dashboards duplicate` and `duplicate_dashboard` put the copy in the dashboard's own folder when you may create there, else in your default folder.
- A dashboard that changed since its last health check is no longer shown as healthy.
  Its row says a recheck is pending and its old problems stay out of the failing counts and the problem filter, and `list_dashboard_health` rows carry `can_edit`, which is false on a starter.
  Repair is not offered on a starter, and health repair answers `provisioned` for one.
- The investigate prompt and `save_finding` tell the agent to leave `suggested_change` out when no change is needed and never to write it into the answer's Markdown.
- Dependencies: Prometheus 0.316.0, kin-openapi 0.153.0, openai-go 3.96.0, testcontainers-go 0.45.0 and golang.org/x/oauth2 0.38.0 on the Go side, 15 web packages including react-query 5.107.1, zustand 5.1.0, lucide-react 1.70.0 and vite 8.3.6, and docker/login-action 4.8.0 in the release workflow (#245, #246, #247).

### Fixed

- Dashboard saves stalled in the browser after a few page loads, because pages kept in the back and forward cache held their event streams open and used up the six connections a browser allows.
- A layout save could finish without its toast, or crash the page when the fitted layout differed from the saved one.
  A delete, a move or a removal that finished after its row had left the page lost its toast, focus move or navigation.
- A dashboard moved out of someone's view took 5 to 6 seconds to say Dashboard not found, a move made while the event stream was closed never reached the page, and the stream sent a move to a person who had lost access to it.
- On a dashboard that shows its defaults, Open in Logs, Open in Traces and Add to observation ignored the dashboard's range and variables, and a panel whose datasource is a variable could not open Logs or Traces.
- The observation page did not show the agent's reply until a reload, Add a panel opened beside the discussion, Add from Logs or Metrics left the person there, and an agent's backticks showed literally in comments and replies.
- A page first opened in a background tab never caught up on what changed while it was hidden.
- In the Activity pane, Enter with the Investigate chip posted a comment where the send button started the run, the filter overflowed on a long panel name, and the PromQL completion popup misplaced itself.
- A stat panel whose series was constantly zero drew a half-height block, and now sits on the baseline.
- A refused `create_observation` left an empty observation behind, and now creates nothing.
- An observation's discussion showed only `Answered.` after an agent answered a question there, and now shows the answer under it, with the line that the agent is working while the run is in flight.

## [0.1.3] - 2026-11-20

This release adds features and database migrations despite its patch number.
Migrations 49 to 73 are new, there is no migration 66, and no later migration exists.
They add tables and columns for chats, inbox item states, webhook formats, thread read marks, dashboard viewers and view days, home dashboards, datasources added in the app, people invites and deactivation, teams, chat-only findings, observation pins, run time zones and access requests.
Migration 62 creates the table that holds datasources added in the app, with their sealed credentials.
Migration 65 lets a finding exist without an observation, so a chat answer stays in its chat until someone saves it.
Migrations 59, 62 and 73 replace a check constraint on the activity log, and migrations 50 and 73 rebuild its inbox index with a plain `CREATE INDEX`, which blocks writes to the log until it finishes, so upgrade when little is changing.
Back up Postgres before you upgrade.
The server never runs a migration backwards, so going back to 0.1.2 means restoring the backup you took before upgrading.
The first items under Changed can break a script or an integration.

### Added

- Datasources in the app.
  An Admin adds, edits, tests and removes a datasource on the Datasources page, with `observe datasources add`, `edit`, `test`, `remove` and `recheck`, without a file edit or a restart.
  Credentials are write-only and stored sealed with `SLASHOBSERVE_SECRET_KEY`.
  A datasource that a saved dashboard or saved search uses cannot be removed, and the address goes through the outbound allowlist.
  Entries of the datasources file stay read-only and win over an app datasource with the same id.
  MCP and the built-in agent list datasources with their health and can call `recheck_datasource`, and neither adds, changes or removes one.
- Invites, deactivation and teams.
  An Admin invites people by email with a role and copies the sign-in link, because no email is sent.
  An Admin deactivates a person, which ends their sessions and disconnects their agents, reactivates them, or removes them, and deletes a service account.
  A team is a named group of people that a folder access list can name like an identity-provider group.
  `observe people` and `observe teams` do the same with an Admin key, and no MCP tool manages people.
- The Audit log.
  Admin changes to roles, sessions, service accounts and keys, webhooks, outbound domains, agent connections, Grafana connections, datasources, people and public links go into the activity log and show in Settings as sentences, with filters by person, kind and time.
  An Admin key reads the same record with `GET /api/v1/activity?scope=admin`, `observe activity --admin` and `list_activity`, and any other key gets `forbidden_role`.
- Requests for comment access.
  A Viewer of a dashboard or an observation asks for Comment access with an optional note, from the activity pane, the discussion, `POST /api/v1/access-requests`, `observe access request` or the MCP tool `request_comment_access`.
  The people who manage the folder get an inbox item, or the Admins do when nobody manages it, and marking the item done declines the request.
  `GET /api/v1/access-requests`, `observe access requests` and `list_access_requests` list the open requests on folders the caller manages.
- A Metrics page.
  `/explore/metrics` runs PromQL on a Prometheus datasource, asks the agent for a query, browses metric names, labels and values, saves searches, and adds the result to a dashboard or an observation.
  `observe metrics query` and `draft_query` do the same from a terminal, and a saved search can have the kind `metrics`.
- Panel layout editing.
  The panel menu duplicates and removes a panel, the dashboard menu adds a panel, opens a blank dashboard and edits the Spec JSON for variables, links and time settings, and the panel editor shows the options of the panel type.
  A query that returns no data can be saved as Unverified from the web app.
  `POST /api/v1/dashboards/{id}/panels` and `observe dashboards panels` apply a panel patch.
- Annotations from the dashboard.
  A person adds an annotation with a button or by Cmd or Ctrl click on a chart, and the creator or an Admin edits or deletes it.
  `PATCH /api/v1/annotations/{id}`, `observe annotations update` and the MCP tool `update_annotation` change its text and tags.
- Dashboard views and the home dashboard.
  The dashboards list and header show how many people opened a dashboard in the last 30 days, the list sorts by name or by most viewed, and a bar moves several selected dashboards to a folder.
  A person picks a home dashboard that opens after sign-in, and `get_home_dashboard`, `set_home_dashboard` and `clear_home_dashboard` do it over MCP.
  A dashboard prints, saves as a PDF or downloads as one image from the browser.
- Mentions, deletion and a triaged inbox.
  `@` opens the mention picker in every comment box, a person deletes a comment, and nobody edits an agent's reply.
  The inbox names who did what, marks items done, filters by Open, Unread and Done, and groups by dashboard or observation.
  `list_mentionable_people`, `list_dashboard_viewers`, `list_inbox` with a `filter`, `set_inbox_item_done` and `observe comments delete` cover the same work for agents.
- Observations grow up.
  An observation is deleted with `observe o delete --yes` or from its page, and the list searches by title, sorts, pages and resolves or deletes several at once.
  An editor withdraws a published RCA revision, moves blocks up and down, pins an observation to a dashboard as an annotation, and makes a dashboard from its panels.
  A panel block keeps the dashboard variables it runs with.
  The MCP tools `pin_observation` and `make_dashboard` and the commands `observe o pin`, `dashboard`, `remove-block` and `withdraw` match.
- Chats as runs.
  A chat has a Save as observation button, Copy answer and Ask again, a message counter, and one row per conversation in Home, Ask and Chats.
  The MCP tools `list_runs`, `rename_run`, `pin_run`, `unpin_run` and `archive_run` manage a person's own chats, and `save_run_answer`, `start_run`, `cancel_run`, `retry_run` and `get_run_build` start, stop and read runs.
  `observe save-answer`, `observe --follows <run id>` and `observe requests archive <id> --delete-observation --yes` do the same from a shell.
  Deleting a chat in the web app offers to delete the observation saved from it.
  A chat and the observation made from it share one title.
- Logs and traces.
  Each source on the Logs and Traces lists shows its services and a filter box, from `GET /api/v1/datasources/{uid}/services`, `observe datasources services` and the MCP tool `list_services`.
  The ClickHouse trace search has an SQL view over `otel_traces`, and `observe traces --query` runs it.
  A trace search or a trace adds to a dashboard or an observation, and `observe traces` lists whole traces sorted with `--sort`.
  A saved search updates its query, columns and range with **Update saved search**, `PATCH /api/v1/saved-searches/{id}`, `observe saved-searches update` and `update_saved_search`.
  A Kibana Discover link pasted into the Ask box imports like one pasted into the query box.
- Trace SQL rows as written.
  The explore query request and the MCP tool `query_instant` take `as_written` together with `page_size` on a ClickHouse datasource, and return the rows as the SQL wrote them, with its own `ORDER BY`, `LIMIT` and columns and no `TimeNs` column.
  With it the query must read its time range through `$__timeFilter`, even when it selects `Timestamp`, because the server no longer cuts the rows to the range for you.
  Without it, a query that selects `Timestamp` still comes back as log lines, newest first, and `as_written` without `page_size` is refused.
  The logs page does not send it.
  The trace SQL view and `observe traces --query` send it, so a query for the three slowest spans returns those three.
- The CLI reaches what the web app does.
  `observe logs` prints lines from Elasticsearch and OpenSearch and rows from ClickHouse SQL.
  `observe folders permissions`, `observe dashboards schema` and `sample`, `observe datasources schema` and `sample`, `observe import --update` and `--as-new`, and `--all` on list commands are new.
  Every list command prints its total and checks `--limit` before it sends a request.
  With `--json` an error is a JSON object on standard error with a stable code.
- Webhooks for Slack and Teams.
  A webhook has a format, generic, Slack or Teams, and an Admin can skip the one event a failing webhook is stuck on.
- Import fidelity.
  A Grafana import can update the dashboard an earlier import made, a Spec exported from SlashObserve imports on the import page, and the report names annotation queries, alert rules and library panels that are not imported.
- Time zones.
  The time range picker has a calendar and a time zone box carried by the `tz` URL parameter, **Save as default** stores the range in the Spec, and Settings has a default time zone.
  The built-in agent writes times in the zone the page shows.
- Panes and first load.
  Share, Activity, Chat and Dashboard JSON take focus on their heading when opened and return it to their button on Escape.
  The server serves script and style files brotli-compressed to browsers that accept it.
- More MCP tools.
  The server has 99 tools, 27 more than 0.1.2, among them `create_folder`, `rename_folder` and `run_dashboard_health` for an Admin.
  `create_dashboard` and `save_search` are safe to retry: the same caller with the same content gets the first result back with `replayed: true`.
  `tools/list` hides the tools that need a person from a service-account key.
- Query results say what ran.
  A panel data response and the MCP results `query_instant` and `query_range` carry the query text after variables and macros as `meta.queries[].executed`, and a public link never shows it.
  Results carry `meta.partial` and the warning text when Prometheus warns, Tempo or Loki stops at its time limit, or a series cap drops series.
- The built-in agent.
  It shows a short sentence of live text while it works, which `observe status` prints and `get_run` returns as `live_text`, and which is not kept once the run ends.
  It builds a new dashboard in a folder you name, reads earlier observations as evidence, reads annotations in every run as the person who asked, and says which datasources it could not check.
  It writes text panels in Markdown.

### Changed

- A plain question asked in a chat no longer saves an observation.
  The answer stays in the chat, readable by the person who asked and by Admins, until they choose **Save as observation**, call `save_run_answer` or run `observe save-answer`.
  `/investigate` still opens an observation, and `get_run` returns an unsaved answer with a null `observation_id`.
- `result_kind` is `answer` for a run whose answer was never saved, in `GET /api/v1/observe`, `get_run`, `list_runs` and `observe requests list --json`.
  A script that switches on `result_kind` must handle `answer`, and `observation_id` is null until the answer is saved.
- The routes under `/api/v1/findings` still answer in 0.1.3, each with a `Deprecation` header, and a later release removes them.
  The 0.1.2 notes said the next release would remove them.
  Use the observation routes and `list_observations` instead.
- A dashboard that the caller cannot see answers 404 `not_found` on every route, where some routes answered 403.
  A visible one with too low a level still answers 403, and the body of every `forbidden_role` refusal now names `needed_access` and `folder_title` or `needed_role`.
- A list route answers 400 `invalid_request` for a parameter it does not take or a value it cannot read, and names the parameter.
  Other routes still serve a request with an unknown query parameter and add the header `X-Unknown-Query-Parameters`, and `SLASHOBSERVE_API_CONTRACT_CHECK` refuses it instead.
- `SLASHOBSERVE_ADMIN_EMAILS` grants Admin only at a sign-in where the provider reports `email_verified`.
  People who already hold Admin keep it, and the startup reconcile never grants it.
- A link in a Spec may use only http, https or mailto, or be relative, and a save with another scheme fails with the issue `unsafe_link`.
  A stored version that already holds one fails validation when it is restored.
- `observe dashboards apply` needs `--dir`, and a file argument is refused.
  A prompt that is one bare word, or whose first word is within one or two edits of a command name, exits 2 before any request, where it used to start a paid run.
  Quote the words as one argument to send them.
- Every MCP tool accepts one alias for a documented name, such as `datasource` for `datasource_uid`, and refuses a call that gives both with different values.
  A success result no longer carries `"code":"ok"`, and a failed call carries `code` and `message` in one shape.
  The tools that overwrite or discard what someone saved are advertised as destructive.
- `accept_empty` on a panel save is for signed-in people, and a key, the CLI, MCP and the built-in agent get 403 `user_session_required`.
  `observe add --panel-file` and the HTTP route behind it run the panel check of `add_block` and exit non-zero for a broken query.
- ClickHouse SQL run through `query_instant`, `query_range` or `observe logs` without `page_size` must contain the time range macro `$__timeFilter(Timestamp)`, and a macro inside an SQL comment no longer counts.
- A paged ClickHouse result that is not read as log lines no longer carries the `TimeNs` field, which a result gets only when it is ordered by time.
- A Prometheus range query that sets no `interval` never runs at a step shorter than the datasource's `scrapeInterval`, 15 seconds by default, so a panel's newest point can be up to 15 seconds old.
  The explore query API defaults `max_data_points` to 200.
- A log volume over Elasticsearch, OpenSearch and ClickHouse counts exactly the requested range, so the first and last bars hold partial buckets.
  A Loki volume over a week and a broad Tempo search return a partial result with `meta.partial` and, for Loki, `counted_from`, instead of timing out.
- A Loki variable set to All expands to `.+` inside a stream selector, because Loki refuses a selector whose matchers all match the empty value.
- Elasticsearch and OpenSearch Query DSL that carries a script is refused, except the script of `bucket_script` and `moving_fn`.
  A ClickHouse trace filter with unbalanced parentheses or a trailing comment is refused.
- `draft_query` allows 60 drafts per caller per clock hour, `import_grafana_dashboard` refuses a conversion that would add an HTML text panel, a placeholder panel or a panel action, and a run token stops working when its grant is revoked.
- The Helm chart keeps `/metrics` out of the Ingress, and `ingress.exposeMetrics: true` restores it.
  The server answers 404 to a percent-encoded spelling of `/metrics`.
- A title, name, comment, prompt or annotation that holds only spaces or invisible characters, or text that flips the direction of its neighbours, is refused with a reason such as `text_invisible_only` or `text_bidi_override`.
- A time series or trend panel draws at most 50 series per query, the 50 with the highest peaks, and its header says how many there are.
- The demo stack gives Loki and Tempo 1 GB of memory instead of 512 MB and caps their Go heap at 768 MiB.

### Fixed

- An agent connected over OAuth was refused with 401 at `/mcp`, because the built-in agent's token shared the prefix `soa_` with OAuth access tokens, and that token now starts with `sob_`.
- A deleted agent reply came back about three seconds later as a new message.
- A follow-up in a chat lost the earlier turns, a stopped run could leave a chat on Running, and Try again opened a second chat.
- A Kibana Discover link lost its time range, columns and filters on the logs page, and an exclude pill on a Loki label that the query selects with a regex replaced the matcher and was dropped.
- The built-in agent reported a read that timed out as no data, said a metric was missing after searching only by name, and wrote times in UTC under a page that showed another zone.
  It now names each datasource it could not check, reads deploy markers in every run, and uses the page's zone.
- `observe cancel` and `observe continue` dropped the error code when someone other than the requester was refused, and now end the message with it.
- The span count of a Tempo trace stats read was wrong when a sample was NaN.
- A Prometheus answer with warnings was not marked partial, and ClickHouse integers above 2^53 lost digits in a table.
- A live tail that polled a partial result did not fetch the lines it missed.
- Two sessions moving one panel to different places both saved, concurrent creates could pass the public link cap, and an RCA published after the title changed while panels froze.
- The dashboard event stream kept sending to a person whose role was lowered.
- A Grafana import dropped more than the one query that used an unsupported variable format and did not report skipped entries, and the Spec import refused a Spec that SlashObserve exported.
- The Metrics table reported 0 rows for an instant query.
- Focus fell to the page body after opening a trace, closing a dashboard pane or navigating, and the trace ruler showed the window's edges as ticks after zooming.
- A time series drew one straight line across a gap with no samples.
- A mention typed straight through, such as `@observe add a stat panel`, lost the text after the `@`.

## [0.1.2] - 2026-11-16

This release adds features and database migrations despite its patch number.
Migrations 26 to 48 are new, and no later migration exists.
They add tables and columns for the activity log, comment threads, webhooks, MCP sign-in, saved searches, workspace search, observations, proposals, the inbox and the live servers, and they keep Grafana import state in Postgres.
Migration 28 moves every dashboard comment into a thread, and migration 41 gives every finding an observation and merges its comment threads into that observation's discussion.
Back up Postgres before you upgrade.
When you run more than one server, stop every old server before you start the first new one, because an older server writes queue rows and findings in a shape that migrations 35 and 41 refuse.
Migration 43 builds an index on the activity log with a plain `CREATE INDEX`, which blocks writes to it until it finishes, so upgrade when little is changing.
The server never runs a migration backwards, so going back to 0.1.1 means restoring the backup you took before upgrading.
ObserveSpec, the dashboard format, is unchanged, and the 0.1.1 `observe` commands still work.
The first five items under Changed can break an upgrade.

### Added

- Observations.
  An observation is a page about one question, in a folder, built from text, panel, snapshot and run blocks.
  A panel block runs live, and a snapshot block freezes the data at one moment.
  Editors add blocks, and a person who can only comment suggests one that an editor keeps or discards.
  Each observation has one discussion, where a message can belong to a block and a reply can quote the message it answers.
  Resolve an observation with a one-line summary, reopen it, or move it to another folder.
  **Add to observation** in a panel menu and on the logs page copies a panel or a search into one.
  An observation opens at `/o/<id>` and has `observe o`, `create_observation`, `add_block` and the other observation MCP tools.
- RCAs.
  Publishing freezes an observation into a numbered revision with its text, snapshots and a fresh snapshot of every live panel, and leaves out the query text.
  A person with Manage on the folder shares one revision read-only without sign-in at `/rca/<token>`, through a link that can expire and be revoked.
  No agent or MCP tool creates a link.
- Comment threads on dashboards, annotations, observations and proposals.
  You can edit your own comments and mention people, `observe comments` has `add`, `edit` and `reopen`, and MCP clients open, edit and reopen comments.
- Runs from a mention.
  A message that mentions exactly one agent starts a run for it, and the run answers in the same thread with a status line.
  You can mention `@observe`, your own connected agents and service accounts that take runs.
  From the CLI or MCP, send the comment with `--start-runs` or `start_runs`.
- Home and the inbox.
  The app opens on Home, which asks Observe Agent, starts an observation with a first note or imports a dashboard, and lists what needs you, the runs working now and what you opened last.
  The inbox lists what asks something of you, a proposal to merge, a block to keep, a mention, a reply, a failed run or a saved health repair, and its unread count follows you across browsers.
  The MCP tool `list_inbox` reads it.
- Connected agents.
  An MCP client such as Claude Code connects over OAuth at `/mcp`, you approve it once in the browser, and it acts as you with your role and folder access.
  You can have 20 connections, and you disconnect them in Settings.
  An Admin sees and disconnects everyone's, and signing a person out everywhere disconnects their agents.
  A service-account key still works for bots.
- The Agents page.
  It shows the Observe Agent, your connected agents and the service accounts that take runs, each with its status and its runs of the last seven days.
  A connected agent has a direct or propose mode, and its page lists its recent work.
- Runs for outside agents.
  An Admin turns on **Takes agent runs** for a service account in the web app, with `takes_runs` or with `takesRuns` in the service-accounts file.
  A connected agent or such an account claims the runs mentioned to it with `claim_run`, under the guards of the built-in agent.
  A run that no outside agent takes within 10 minutes fails with `agent_unavailable`.
- Proposals.
  A save from a person who can comment but not edit, or from a connection in propose mode, waits as a proposal until someone who can edit merges or discards it.
  An author has one open proposal per dashboard, and a merge is refused while the proposal and newer versions changed the same panel, variable or setting.
  Proposals work over HTTP, MCP, `observe proposals` and the page at `/proposals/<id>`.
  A save with `merge: auto` merges a stale save onto the latest version when nothing overlaps.
- The activity log.
  `GET /api/v1/activity`, its live stream, `observe activity --follow` and the MCP tool `list_activity` record who changed what on dashboards, annotations, observations, proposals, threads, saved searches and agent runs, and each person sees only the folders they can view.
  `SLASHOBSERVE_ACTIVITY_RETENTION` sets how long events stay, 180 days by default.
- Webhooks.
  An Admin sends activity events to an HTTPS address as signed requests that retry in order and never skip an event, from Settings, the API or `observe webhooks`.
  Webhooks need `SLASHOBSERVE_SECRET_KEY` and a domain on the outbound allowlist, and no agent or MCP tool manages one.
- Search.
  The command palette, `GET /api/v1/search`, `observe search` and the MCP tool `search_workspace` find dashboards, observations, annotations, comments and saved searches by their words, and show each person only what they can open.
- Saved searches.
  A logs or trace search saves into a folder, follows that folder's access, and reopens from the logs and traces pages, `observe saved-searches` and MCP.
- Logs and traces per source.
  Every log source and every trace source has its own page, listed in the sidebar, with `/logs` and `/traces` listing the sources and saved searches.
  Filter pills narrow a logs query without retyping it, you can select a range on the volume strip, the results have a page bar, and live tail reads a Server-Sent Events stream.
  Paste a Kibana or OpenSearch Dashboards Discover link into the query box and the page fills in the query, range and filters.
  The trace search has **Live** and **Copy link**.
- Grafana import from a link.
  An Admin pastes a dashboard link on Home, and the server fetches the dashboard through a stored Grafana connection.
  An Admin can also stop a running import.
- Run cost.
  Each finished run reports an estimated cost in US dollars from a built-in price table, shown in the web app, `observe status` and the activity log.
  `SLASHOBSERVE_LLM_PRICES_FILE` prices other models, and `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` stops a run that reaches a limit.
- The Chats page.
  It lists all your chats with search and a state filter, and an Admin can read everyone's chats read only.
- Pinned dashboards.
  A pin puts a dashboard in the sidebar under Dashboards.
- More than one server.
  Two or more servers share one Postgres and behave as one for jobs, events, agent runs, webhooks, OAuth tokens and provisioning, and the Run more than one server page says what to set.
  `SLASHOBSERVE_AGENT_WORKERS` sets the agent requests each server runs at once, 8 by default, and `maxConcurrentQueries` caps the queries one datasource takes from the whole fleet.
  `SLASHOBSERVE_DATABASE_DIRECT_URL`, and `database.directUrlKey` in the Helm chart, send `LISTEN` and migrations around a transaction-mode pooler such as PgBouncer.
  The internals dashboard and `/metrics` show the live servers, datasource slots and how long agent requests wait.
- More commands.
  `observe` can move, duplicate, restore and diff dashboards and manage folders, annotations and observations, and `observe skill install` installs the `/observe` skill.
  MCP serves the same guide as the `observe` prompt.

### Changed

- The built-in agent now runs as `observe-agent`, a separate process that the server starts whenever a model provider is configured.
  The image carries it, runs on `distroless/base-nossl` and is about 107 MB larger unpacked, and each server needs about 50 MiB more memory.
  The compose stack raises the server memory limit from 256M to 512M.
- The server does not start with a model provider when `observe-agent` is missing from `PATH`, or when `SLASHOBSERVE_HTTP_ADDR` names a host other than a loopback address or all addresses, because the agent reaches the server on loopback.
- Findings are observations.
  The MCP tools `create_finding` and `list_findings` are gone, so an MCP client saves an answer with `create_observation` and `add_block` and reads earlier ones with `list_observations`.
  The routes under `/api/v1/findings` still answer, with a `Deprecation` header, and the next release removes them.
  A finding's page, `/findings/<id>`, redirects to its observation.
- A prompt that starts with `activity`, `o`, `proposals`, `retry`, `saved-searches`, `search`, `skill` or `webhooks` is now a command name, so quote it as one argument.
- The metric `slashobserve_agent_runs_total` no longer has the outcome `lease_lost`, and `SLASHOBSERVE_AGENT_LOG_TOOL_INPUTS` is no longer read.
- Investigations, and chat messages that only ask a question, write their answer into an observation, in the dashboard's folder when you can edit it and otherwise in your My Dashboards.
  `POST /api/v1/observe` takes `observation_id` to write into an existing one.
- The chat composer's **Send to agent** button is gone.
  Mention `@observe` in a comment or a reply to ask the agent.
  A Commenter can ask the agent for a change, and the result arrives as a proposal.
- MCP tools need Viewer, as the web app does for the same work, so a Viewer key can now call the discovery and query tools that needed Editor before.
  The folder's access still decides what a call may change.
- Home replaces the Observe page at `/`, and the chat moved to `/ask`.
  The Health page is part of the dashboards list now, and `/health` opens the list filtered to dashboards with a problem.
  A dashboard whose last health check failed is checked again on the next hourly run.
- Folders hold observations and saved searches as well as dashboards, and a folder with any of them cannot be deleted.
- The sidebar starts at Home and folds to an icon rail, `⌘\` or `Ctrl+\` collapses it, and phones get one top bar with Menu, the page title, Search and Inbox.

### Fixed

- Under many concurrent queries a server could use up its ports to one datasource and answer every call with `datasource_unavailable: connection failed`.
  The Prometheus, Loki, Tempo and Elasticsearch clients now keep an idle connection for each concurrent call.
- A cached panel result no longer holds up to twice its size in memory, which got a server killed for running out of memory under 200 viewers on distinct time ranges.
- The next and previous links of the dashboards list and a folder page no longer return to page 1.
- The composer and the panel menu no longer take focus from a picker you opened.
- The demo Tempo no longer runs out of memory during compaction.

## [0.1.1] - 2026-11-09

This release adds features and database migrations despite its patch number.
Migration 25 is the only new one, and no later migration exists.
It adds tables and constraints, gives every person a private My Dashboards folder and fills in the Grafana uid of dashboards you imported before.
Back up Postgres before you upgrade.
The server never runs a migration backwards, so going back to 0.1.0 means restoring the backup you took before upgrading.

### Added

- Loki and Tempo datasources.
  Loki feeds logs panels and log metrics, and Tempo feeds traces panels, read by trace id or by a TraceQL search.
- Elasticsearch and OpenSearch as logs datasources.
  Each takes an index pattern, a time field and field roles.
  You query them in KQL, in Lucene with a `lucene:` prefix, or with a Query DSL body, and the agent finds their fields like the names on any other datasource.
- A logs page for Loki, ClickHouse, Elasticsearch and OpenSearch.
  It searches one datasource at a time in that datasource's own query language, or answers a plain-language question when a model is set up.
  A volume strip counts matching lines by level, a side column counts the values of each field, and patterns group similar lines.
  A line opens its details and its surrounding lines, and live tail follows new lines.
  **Add to dashboard** keeps a search as a logs panel, and the address of a search reopens it.
- A trace search and a trace view for Tempo and ClickHouse.
  Search by service, span, duration and errors or with TraceQL, open one trace with its spans, go from a log line to its trace and from a span to its logs.
- Import of Loki, Tempo, Elasticsearch and OpenSearch panels from Grafana.
- Switching from a running Grafana.
  An Admin stores a Grafana URL and a service-account token, encrypted with `SLASHOBSERVE_SECRET_KEY`, and imports every dashboard with its folders in one run, from the web app or with `observe grafana`.
  A link to an old Grafana dashboard, `/d/<grafana uid>`, redirects to the imported one.
- Dashboard health.
  The server checks every dashboard about once a day for panels that stopped working, and the Health page, `observe health` and the `list_dashboard_health` MCP tool list the dashboards with a problem, including a repair queue for imported panels that did not verify.
- Investigations.
  `/investigate` in a chat box, `observe investigate` and MCP clients ask the agent a question about your data and get a finding, a short written answer with up to four evidence panels.
  A chat message that only asks a question gets a finding too, and leaves the dashboard as it is.
- Annotations.
  Mark a deploy, an incident or a maintenance window with the CLI, the HTTP API or an MCP client, see it as a marker on charts, and let the agent read it during an investigation.
- Public links and TV mode.
  Someone who manages a folder can share one dashboard read-only without sign-in through a link that can expire and be revoked, and any signed-in person can show a dashboard on a wall screen in TV mode.
- Dashboards as code.
  `observe dashboards export` writes a folder to ObserveSpec files, and `observe dashboards apply` saves them back.
  `SLASHOBSERVE_PROVISION_DIR` makes the server turn a directory of such files into dashboards at startup and whenever a file changes.
  `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` creates service accounts and their keys from a file at startup.
- A My Dashboards folder for every person, private to its owner, so a Viewer or Commenter can ask the agent for dashboards there.
- Live builds.
  A new dashboard appears panel by panel on its build page while the agent works, you can cancel a run, keep a stopped build with **Save what was built**, or continue it.
- Short addresses.
  A dashboard opens at `/d/<id>/<title slug>`, and `/f`, `/c`, `/b`, `/logs`, `/traces` and `/t` open a folder, a chat, a build, the logs page, the trace search and one trace.
  The old `/dashboards/<id>`, `/folders/<id>`, `/observe/<id>` and `/builds/<id>` addresses redirect.
- Keyboard shortcuts on dashboards, shown with `?`, and on the logs page and the trace search.
- Operations.
  The server serves Prometheus metrics at `/metrics`, which `SLASHOBSERVE_METRICS=false` turns off, and the demo stack and the Helm chart provision an internals dashboard that charts them.
  A Helm chart in `deploy/helm/slashobserve` runs the server on Kubernetes with an external Postgres and every secret taken from a Secret you create.
- Demo.
  The demo stack adds Loki, Tempo, an OpenTelemetry Collector and three provisioned dashboards, and `make demo-search` adds Elasticsearch and OpenSearch.

### Changed

- New dashboards from the chat, a stopped build you keep and imports that name no folder go to your My Dashboards instead of a shared folder.
  Publish one to a folder from its **Share** pane.
  A service-account key still saves into General unless it names a folder.
- An agent run has no cap of 3 minutes and 20 model calls any more.
  It stops when it makes no progress, after three rejected saves in a row, or when its requester cancels it, and `SLASHOBSERVE_AGENT_RUN_TIMEOUT` sets an optional time limit.
- Model calls retry up to 4 times with backoff, `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` defaults to `10m` instead of `120s`, and `SLASHOBSERVE_LLM_IDLE_TIMEOUT` retries a call that receives no bytes for 180 seconds.
  `SLASHOBSERVE_LLM_EFFORT` now also takes `none`, `minimal`, `low`, `medium`, `high` and `xhigh` on an OpenAI-compatible provider, where unset sends nothing.
- Panels reflow on narrow screens, and a panel whose size you set keeps it.

## [0.1.0] - 2026-11-02

First public release.

### Added

- Prompt to dashboard.
  Describe what you want to see in the web chat, with the `observe` CLI, or from an MCP client such as Claude Code, OpenCode or Cursor.
  The agent discovers real metric, label, table and column names, drafts the dashboard, and saves it only when every panel query runs and returns data.
  Follow-up prompts revise the same dashboard.
- LLM providers: Anthropic, and any server that implements the OpenAI Chat Completions API with tool calling, including a local Ollama.
  The server runs with the agent off when no provider is set, and MCP clients can still build dashboards with their own model.
- Dashboards as ObserveSpec version `0`, a JSON document checked against a closed schema:
  - 21 data panel types, among them time series, stat, gauge, table, heatmap, logs, traces, geomap and canvas, plus text, dashboard list and news panels and collapsible rows.
  - Eight variable types, including datasource, ad hoc filter and group-by variables.
  - Thresholds, value mappings, links, field overrides, data transformations, expression queries, panel repeats and time zones.
- Versions.
  Every save is an immutable version.
  Compare any two versions, restore an old one, and duplicate a dashboard.
- Review.
  Comment on a panel or a dashboard, send a comment to the agent as a revision request, and resolve the thread.
  Open dashboards update live.
- A panel editor for queries, settings and JSON, with a live preview on the real datasource and an option to ask the agent to change one query.
- Datasources: Prometheus, including exemplars, and ClickHouse queried as a read-only user.
  A Datasources page shows each one's health.
- Import of Grafana dashboard JSON from a web page, `observe import` or MCP.
  The import matches datasources, picks a folder, and reports what carried over, what was left out by decision and what needs attention, option by option.
- Access control.
  Sign-in through an OIDC provider, four roles (Admin, Editor, Commenter and Viewer), folders with access lists, a People page, and service-account keys for the CLI and MCP.
  Editors and Admins can save prompts and share them.
- Operations.
  One server binary with the web app embedded, plus Postgres.
  The server applies database migrations at startup, serves `/healthz` and `/readyz`, logs JSON without secrets, prompt text or query text, and fetches content from other sites only for domains on an allowlist that starts empty.
  The server sends no telemetry.
- Distribution.
  The container image `ghcr.io/slashobserve/slashobserve` is tagged `0.1.0`, `0.1` and `latest`.
  `observe` binaries and a `checksums.txt` are attached to the GitHub release.
  `make demo` and `docker compose -f deploy/compose/compose.yaml up -d --wait` start a local demo stack with Dex, Prometheus, ClickHouse, a demo shop and sample history from the published images.
  The demo is for local use only, with fixed logins and published ports bound to 127.0.0.1.

[0.1.7]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.7
[0.1.6]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.6
[0.1.5]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.5
[0.1.4]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.4
[0.1.3]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.3
[0.1.2]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.2
[0.1.1]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.1
[0.1.0]: https://github.com/slashobserve/slashobserve/releases/tag/v0.1.0
