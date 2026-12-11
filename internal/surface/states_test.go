package surface

import (
	"flag"
	"os"
	"testing"

	"github.com/slashobserve/slashobserve/internal/accessrequests"
	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/grafanaconn"
	"github.com/slashobserve/slashobserve/internal/harness"
	"github.com/slashobserve/slashobserve/internal/health"
	"github.com/slashobserve/slashobserve/internal/inboundmcp"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/mcpauth"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/presence"
	"github.com/slashobserve/slashobserve/internal/proposals"
	"github.com/slashobserve/slashobserve/internal/public"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/internal/server"
	"github.com/slashobserve/slashobserve/internal/studio"
	"github.com/slashobserve/slashobserve/internal/users"
	"github.com/slashobserve/slashobserve/internal/webhooks"
	"github.com/slashobserve/slashobserve/internal/workspaces"
)

var update = flag.Bool("update", false, "rewrite docs/reference/states.md")

const statesPath = "../../docs/reference/states.md"

type checked interface {
	Check() error
}

func stateDocs(t *testing.T) []lifecycle.Doc {
	t.Helper()
	machine := func(m checked, d lifecycle.Doc) lifecycle.Doc {
		if err := m.Check(); err != nil {
			t.Errorf("%s: %v", d.Title, err)
		}
		return d
	}
	return []lifecycle.Doc{
		machine(revisions.RunMachine, revisions.RunMachine.Doc("Run",
			"A run is one agent request, started by `POST /observe`, a comment, a prompt, an investigation or a suggestion.")),
		machine(conversations.ThreadMachine, conversations.ThreadMachine.Doc("Comment thread",
			"A comment thread is a conversation on a dashboard, an observation, an annotation or a proposal, returned by `GET /threads` and by every route that opens, replies to, resolves or reopens one.")),
		machine(conversations.AgentMachine, conversations.AgentMachine.Doc("Thread's agent",
			"A thread's agent is the one a plain reply asks, returned as `agent` with its `state` by `GET /threads`.\n"+
				"No route takes these moves by name today, so the thread's `allowed_actions` do not list them: a message that mentions an agent or is sent to the agent makes `set_agent`, and a message sent to everyone makes `turn_agent_off`.\n"+
				"Each move is recorded as the audit action `thread.agent_set`, not as an activity event.")),
		machine(observations.Machine, observations.Machine.Doc("Observation",
			"An observation is a page of blocks in a folder, started by POST /observations or by an investigation.")),
		machine(observations.BlockMachine, observations.BlockMachine.Doc("Observation block",
			"A block is one item on an observation's page: Markdown, a live panel, a frozen snapshot or an agent run.")),
		machine(observations.RCAMachine, observations.RCAMachine.Doc("RCA revision",
			"An RCA revision is one published copy of an observation, returned by `GET /observations/{id}/rcas`; its state is computed on read from the newer revisions and the live public links, never stored.")),
		machine(studio.Machine, studio.Machine.Doc("Saved agent",
			"A saved agent is a named set of instructions, scope, tools, model and budget that its owner runs by hand or that its triggers wake, returned by `GET /api/v1/saved-agents/{id}` as `state`.")),
		machine(proposals.ProposalMachine, proposals.ProposalMachine.Doc("Proposal",
			"A proposal is a change to a dashboard that someone who can edit merges or discards, returned by `GET /api/v1/proposals/{id}`.")),
		revisions.BuildStates.Doc("Build",
			"A build is what the agent assembles for a run before it becomes a version; every run read returns its `build_state`, and `build.state` while the run holds one."),
		revisions.QueuedTurnStates.Doc("Queued chat turn",
			"`GET /chats/{id}` returns the `queued_turn.state` of the one question a chat's owner queued with `PUT /chats/{id}/queued-turn` while a turn was queued or running."),
		revisions.ReplyStates.Doc("Thread reply",
			"A run asked in a comment thread owes that thread one reply when it ends; `GET /observe/{id}` returns its `reply.state`."),
		folders.ManagedByStates.Doc("Dashboard managed by",
			"`GET /dashboards/{id}` and each item of `GET /dashboards` return `managed_by`: what writes the dashboard's content."),
		proposals.MergeabilityStates.Doc("Proposal mergeability",
			"`GET /proposals/{id}` returns the `mergeability` of an open proposal, which says what a merge would meet on the dashboard's latest version, and null once the proposal is merged or discarded."),
		health.ItemStates.Doc("Dashboard health",
			"`GET /health` returns the `state` of each dashboard that has a problem."),
		health.RepairOutcomes.Doc("Health repair",
			"`GET /health` returns the `outcome` of a dashboard's latest repair beside the repair run's own `state`."),
		webhooks.States.Doc("Webhook",
			"`GET /webhooks` returns the `state` of each webhook."),
		auth.KeyStates.Doc("Service-account key",
			"`GET /service-accounts/{id}/keys` returns the `state` of each key."),
		mcpauth.GrantStates.Doc("Connected agent",
			"`GET /me/grants` and `GET /grants` return the `state` of each connected agent."),
		dashboards.SaveOutcomes.Doc("Dashboard save",
			"`POST /dashboards/{id}/versions` and `POST /dashboards/{id}/panels` return the `outcome` of the save, and so do the `update_dashboard` and `update_panels` tools."),
		public.LinkStates.Doc("Public link",
			"`GET /dashboards/{id}/public-links` returns the `state` of each link."),
		folders.Confinements.Doc("Content confined to Admins-only folders",
			"`GET /observations/{id}` returns `confined` with a `reason` while an answer or a run keeps the observation in folders only Admins can read, and leaves it out otherwise; a `restricted_answer` refusal carries the same `reason`."),
		folders.Kinds.Doc("Folder",
			"`GET /folders` and `GET /folders/{id}` return the `kind` of each folder, and its `allowed_actions` say what the caller may do with it."),
		activity.InboxItemStates.Doc("Inbox item",
			"`GET /inbox` returns the `state` of each item for the person reading it."),
		machine(grafanaconn.SyncMachine, grafanaconn.SyncMachine.Doc("Grafana import",
			"A Grafana import is one run of `POST /grafana/{id}/imports`, answered by `GET /grafana/{id}/imports/{sync_id}`; its moves write server log lines with these names, not activity events, because a Grafana connection is Admin only.")),
		grafanaconn.TestStates.Doc("Grafana connection test",
			"`GET /grafana` returns the `test.state` of each connection."),
		machine(inboundmcp.ToolMachine, inboundmcp.ToolMachine.Doc("MCP source tool",
			"An MCP source tool is one tool of an MCP server an Admin registered, returned by `GET /api/v1/mcp-sources/{uid}/tools`; discovery moves it between `offered`, `changed`, `gone` and `refused`, and an Admin approves or revokes it.")),
		inboundmcp.SourceStates.Doc("MCP source",
			"`GET /api/v1/mcp-sources` returns the `state` of each MCP source."),
		machine(harness.SupervisorMachine, harness.SupervisorMachine.Doc("Built-in agent supervisor",
			"The server starts the built-in agent as the `slashobserve-harness` process and restarts it when it exits; each move writes a server log line with the state under the key `agent_state`, not an activity event.")),
		dashboards.VerificationStates.Doc("Panel and variable verification",
			"`GET /dashboards/{id}` returns the panels and variables of a version that are not verified in `unverified`, each with the `reason` the save kept it."),
		presence.States.Doc("Agent presence",
			"Whether an outside agent is taking runs: derived from when it last asked for work and the runs it holds."),
		machine(users.PersonMachine, users.PersonMachine.Doc("Person",
			"A person is someone who signs in, returned by `GET /users` with `state` and `allowed_actions`; an invited email is listed by `GET /invites` until its first sign-in.")),
		scheduler.States.Doc("Scheduled job",
			"`GET /jobs` returns the `state` of each scheduled job to an Admin."),
		accessrequests.States.Doc("Access request",
			"`GET /access-requests` returns the `state` of each request for Comment access; the list of requests you can grant holds only open ones, and `scope=mine` returns your own in every state."),
		datasource.HealthStates.Doc("Datasource health",
			"`GET /datasources` and `POST /datasources/{uid}/recheck` return the `health_state` of each datasource, from the last check the answering server ran."),
		machine(server.PhaseMachine, server.PhaseMachine.Doc("Server process",
			"A server process moves through these phases from start to exit: `GET /readyz` returns the current one as `phase`, the `slashobserve_server_phase` series is 1 for it, and each move writes one server log line with the name in the Event column and the new phase as its `phase` attribute, not an activity event.")),
		machine(workspaces.Machine, workspaces.Machine.Doc("Workspace",
			"A workspace an install Admin creates moves through these states: a server serves only active ones, a suspended workspace keeps its data, and a deleted one is purged once every server has stopped serving it.")),
	}
}

func TestStatesReferenceIsCurrent(t *testing.T) {
	want := lifecycle.Render(stateDocs(t)...)
	if *update {
		if err := os.WriteFile(statesPath, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(statesPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s is out of date with the state machines; run make generate", statesPath)
	}
}
