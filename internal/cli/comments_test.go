package cli

import (
	"strings"
	"testing"
)

func TestComments(t *testing.T) {
	t.Parallel()
	thread := func(kind string, fields string) string {
		return `{"id":"` + id2 + `","target":{"kind":"` + kind + `","id":"` + id1 + `"}` + fields + `}`
	}
	message := func(fields string) string {
		return `{"id":"` + id3 + `","thread_id":"` + id2 + `","body":"hi"` + fields + `}`
	}
	envelope := func(fields string) string {
		return `{"thread":` + thread("dashboard", "") + `,"message":` + message(fields) + `}`
	}
	run := `,"run":{"id":"` + id4 + `","status":"queued","assigned_kind":"builtin"}`
	refusal := `,"run_refusal":{"code":"agent_unavailable","message":"no agent"}`
	long := strings.Repeat("c", 85)
	runCases(t, []cliCase{
		{
			name: "list prints the comments of a dashboard",
			args: []string{"comments", "list", id1, "--panel", "p1", "--status", "all", "--limit", "500"},
			calls: []call{{req: "GET threads?limit=500&panel_id=p1&status=all&target=dashboard%3A" + id1, reply: `{"threads":[` + thread("dashboard", `,"panel_id":"p1","panel_present":false,"status":"open"`) + `,` + strings.Replace(thread("dashboard", `,"panel_id":null,"status":"resolved"`), id2, id4, 1) + `],"messages":[` +
				message(`,"actor":{"label":"Ada"},"created_at":"`+at1+`","body":"`+long+`\nmore"`) + `,` +
				`{"id":"` + id1 + `","thread_id":"` + id2 + `","body":"Answer:","created_at":"` + at1 + `","answer":{"finding":{"title":"disk"}}},` +
				`{"id":"` + id4 + `","thread_id":"` + id4 + `","body":"","created_at":"` + at1 + `","answer":null}],"next_cursor":null}`}},
			out: tab("ID\tTHREAD\tPANEL\tSTATUS\tAUTHOR\tCREATED\tCOMMENT",
				id3+"\t"+id2+"\tp1 (removed)\topen\tAda\t2026-01-02T03:04Z\t"+strings.Repeat("c", 80)+"...",
				id1+"\t"+id2+"\tp1 (removed)\topen\tx\t2026-01-02T03:04Z\tAnswer: disk",
				id4+"\t-\tdashboard\tresolved\tx\t2026-01-02T03:04Z\t"),
		},
		{
			name:  "list takes a target as its argument",
			args:  []string{"comments", "list", "observation:" + id1, "--cursor", "c"},
			calls: []call{{req: "GET threads?cursor=c&limit=50&status=open&target=observation%3A" + id1, reply: `{"threads":[],"messages":[],"next_cursor":"n"}`}},
			out:   "ID  THREAD  PANEL  STATUS  AUTHOR  CREATED  COMMENT\n",
			err:   "Showing 0, and more exist. More: --cursor n, or --all for every page.\n",
		},
		{name: "list --on --json prints the body", args: []string{"comments", "list", "--on", "proposal:" + id1, "--json"}, calls: []call{{req: "GET threads?limit=50&status=open&target=proposal%3A" + id1, reply: `{"threads":[],"messages":[],"next_cursor":null}`}}, out: "{reply:0}\n"},
		{name: "list needs a target", args: []string{"comments", "list"}, code: 2, err: "comments list takes a dashboard id or --on <kind>:<id>, one of them\n"},
		{name: "list refuses both targets", args: []string{"comments", "list", id1, "--on", "dashboard:" + id1}, code: 2, err: "comments list takes a dashboard id or --on <kind>:<id>, one of them\n"},
		{name: "list refuses an unknown status", args: []string{"comments", "list", id1, "--status", "x"}, code: 2, err: "--status must be open, resolved or all\n"},
		{name: "list refuses an unknown kind", args: []string{"comments", "list", "--on", "folder:" + id1}, code: 2, err: "--on \"folder:" + id1 + "\" is not <kind>:<id> with kind dashboard, annotation, observation or proposal\n"},
		{name: "list refuses a bad dashboard id", args: []string{"comments", "list", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "list refuses a bad limit", args: []string{"comments", "list", id1, "--limit", "0"}, code: 2, err: "--limit must be 1 to 500\n"},
		{name: "list needs a key", bare: true, args: []string{"--server", "{server}", "comments", "list", id1}, code: 1, err: msgSignIn + "\n"},
		{name: "list reports an unreadable reply", args: []string{"comments", "list", id1}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{
			name:  "add starts a thread anchored to a panel, version and spot that asks an agent",
			args:  []string{"comments", "add", "--on", "dashboard:" + id1, "--panel", "p1", "--version", "3", "--at", "pos:0.4,0.3", "--to", "agent", "why", "--json?"},
			calls: []call{{req: "POST threads", body: `{"target":"dashboard:` + id1 + `","body":"why --json?","panel_id":"p1","version":3,"anchor":{"kind":"position","pos":{"x":0.4,"y":0.3}},"to":"agent"}`, status: 201, reply: envelope(run)}},
			out:   "Started thread " + id2 + " on dashboard:" + id1 + "\nStarted run " + id4 + ", taken by builtin\n",
		},
		{
			name:  "add on an observation block reports a refused run",
			args:  []string{"comments", "add", "--on", "observation:" + id1, "--block", id3, "look"},
			calls: []call{{req: "POST threads", body: `{"target":"observation:` + id1 + `","body":"look","block_id":"` + id3 + `","to":"everyone"}`, reply: envelope(refusal)}},
			out:   "Started thread " + id2 + " on dashboard:" + id1 + "\n",
			err:   "No run started (agent_unavailable): no agent\n",
		},
		{name: "add needs a target", args: []string{"comments", "add", "x"}, code: 2, err: "--on <kind>:<id> is required\n"},
		{name: "add needs text", args: []string{"comments", "add", "--on", "dashboard:" + id1, " "}, code: 2, err: "add needs text\n"},
		{name: "add refuses a bad block", args: []string{"comments", "add", "--on", "dashboard:" + id1, "--block", "b", "x"}, code: 2, err: "\"b\" is not a valid id\n"},
		{name: "add refuses version 0", args: []string{"comments", "add", "--on", "dashboard:" + id1, "--version", "0", "x"}, code: 2, err: "--version must be 1 or higher\n"},
		{name: "add refuses an unknown recipient", args: []string{"comments", "add", "--on", "dashboard:" + id1, "--to", "bob", "x"}, code: 2, err: "--to must be agent or everyone, not \"bob\"\n"},
		{name: "add needs a key", bare: true, args: []string{"--server", "{server}", "comments", "add", "--on", "dashboard:" + id1, "x"}, code: 1, err: msgSignIn + "\n"},
		{name: "add reports a failing write", args: []string{"comments", "add", "--on", "dashboard:" + id1, "x"}, calls: []call{{req: "POST threads", body: `{"target":"dashboard:` + id1 + `","body":"x","to":"everyone"}`, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{
			name:  "reply answers a comment and asks an agent",
			args:  []string{"comments", "reply", "--to", "agent", "--block", id4, "--reply-to", id3, id2, "and", "-q"},
			calls: []call{{req: "POST threads/" + id2 + "/messages", body: `{"body":"and -q","to":"agent","block_id":"` + id4 + `","reply_to_id":"` + id3 + `"}`, status: 201, reply: envelope(run)}},
			out:   "Replied to thread " + id2 + " as " + id3 + "\nStarted run " + id4 + ", taken by builtin\n",
		},
		{name: "reply --json prints the body", args: []string{"--json", "comments", "reply", id2, "ok"}, calls: []call{{req: "POST threads/" + id2 + "/messages", body: `{"body":"ok","to":"everyone"}`, reply: envelope("")}}, out: "{reply:0}\n"},
		{name: "reply needs an id", args: []string{"comments", "reply"}, code: 2, err: "observe comments reply takes a comment id and the reply text\n"},
		{name: "reply needs text", args: []string{"comments", "reply", id2}, code: 2, err: "reply needs text\n"},
		{name: "reply refuses a bad recipient", args: []string{"comments", "reply", "--to", "x", id2, "a"}, code: 2, err: "--to must be agent or everyone, not \"x\"\n"},
		{name: "reply refuses a bad reply-to", args: []string{"comments", "reply", "--reply-to", "r", id2, "a"}, code: 2, err: "\"r\" is not a valid id\n"},
		{name: "reply refuses a bad id", args: []string{"comments", "reply", "x", "a"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "reply needs a key", bare: true, args: []string{"--server", "{server}", "comments", "reply", id2, "a"}, code: 1, err: msgSignIn + "\n"},
		{name: "reply reports a failing write", args: []string{"comments", "reply", id2, "a"}, calls: []call{{req: "POST threads/" + id2 + "/messages", body: `{"body":"a","to":"everyone"}`, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "reply reports an unreadable reply", args: []string{"comments", "reply", id2, "a"}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "edit replaces the text", args: []string{"comments", "edit", id3, "new", "text"}, calls: []call{{req: "PATCH messages/" + id3, body: `{"body":"new text"}`, reply: envelope("")}}, out: "Edited comment " + id3 + "\n"},
		{name: "edit needs an id", args: []string{"comments", "edit"}, code: 2, err: "observe comments edit takes a comment id and the new text\n"},
		{name: "edit needs text", args: []string{"comments", "edit", id3}, code: 2, err: "edit needs text\n"},
		{name: "edit refuses a bad id", args: []string{"comments", "edit", "x", "a"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "edit needs a key", bare: true, args: []string{"--server", "{server}", "comments", "edit", id3, "a"}, code: 1, err: msgSignIn + "\n"},
		{name: "edit reports a failing write", args: []string{"comments", "edit", id3, "a"}, calls: []call{{req: "PATCH messages/" + id3, body: `{"body":"a"}`, status: 403, reply: `{"error":"not yours","code":"forbidden"}`}}, code: 1, err: "not yours (forbidden)\n"},
		{name: "delete deletes a comment", args: []string{"comments", "delete", id3}, calls: []call{{req: "DELETE messages/" + id3, status: 204}}, out: "Deleted comment " + id3 + "\n"},
		{name: "delete refuses a bad id", args: []string{"comments", "delete", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "withdraw withdraws a shared answer", args: []string{"comments", "withdraw", id2}, calls: []call{{req: "DELETE threads/" + id2 + "/share", status: 204}}, out: "Withdrew the answer shared in thread " + id2 + "\n"},
		{name: "withdraw refuses a bad id", args: []string{"comments", "withdraw", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{
			name:  "apply asks for the suggested change",
			args:  []string{"comments", "apply", id2, id4},
			calls: []call{{req: "POST threads/" + id2 + "/apply", body: `{"finding_id":"` + id4 + `"}`, status: 201, reply: `{"thread":` + thread("dashboard", "") + `,"message":` + message(run) + `,"replayed":false}`}},
			out:   "Asked to revise the dashboard in thread " + id2 + "\nStarted run " + id4 + ", taken by builtin\n",
		},
		{
			name:  "apply again names the first run",
			args:  []string{"comments", "apply", id2, id4},
			calls: []call{{req: "POST threads/" + id2 + "/apply", body: `{"finding_id":"` + id4 + `"}`, reply: `{"thread":` + thread("dashboard", "") + `,"message":` + message(run) + `,"replayed":true}`}},
			out:   "Already applied by run " + id4 + "\n",
		},
		{name: "apply refuses a bad finding id", args: []string{"comments", "apply", id2, "f"}, code: 2, err: "\"f\" is not a valid id\n"},
		{name: "apply refuses a bad thread id", args: []string{"comments", "apply", "t", id4}, code: 2, err: "\"t\" is not a valid id\n"},
		{name: "apply reports an unreadable reply", args: []string{"comments", "apply", id2, id4}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{
			name:  "people lists who can be mentioned",
			args:  []string{"comments", "people", "--on", "dashboard:" + id1, "--search", "a", "--limit", "5"},
			calls: []call{{req: "GET threads/mentionable?limit=5&q=a&target=dashboard%3A" + id1, reply: `{"people":[{"id":"` + id3 + `","name":"Ada","email":"ada@example.com"}],"more":true}`}},
			out:   tab("NAME\tEMAIL\tMENTION", "Ada\tada@example.com\t@[Ada](user:"+id3+")"),
			err:   "more people match: narrow the list with --search or raise --limit\n",
		},
		{name: "people needs a target", args: []string{"comments", "people"}, code: 2, err: "--on <kind>:<id> is required\n"},
		{name: "people reports a failing read", args: []string{"comments", "people", "--on", "dashboard:" + id1}, calls: []call{{req: "GET threads/mentionable?limit=20&q=&target=dashboard%3A" + id1, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "resolve resolves a thread", args: []string{"comments", "resolve", id2}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{}`, reply: `{"thread":` + thread("dashboard", `,"resolved_by_version":null`) + `}`}}, out: "Resolved thread " + id2 + "\n"},
		{name: "resolve records the version", args: []string{"comments", "resolve", id2, "--version", "4"}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{"version":4}`, reply: `{"thread":` + thread("dashboard", `,"resolved_by_version":4`) + `}`}}, out: "Resolved thread " + id2 + " by version 4\n"},
		{name: "resolve --json prints the body", args: []string{"--json", "comments", "resolve", id2, "--version", "4"}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{"version":4}`, reply: `{"thread":` + thread("dashboard", `,"resolved_by_version":4`) + `}`}}, out: "{reply:0}\n"},
		{name: "resolve reports a version already recorded", args: []string{"comments", "resolve", id2, "--version", "4"}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{"version":4}`, reply: `{"thread":` + thread("dashboard", `,"resolved_by_version":3`) + `}`}}, code: 1, err: "thread " + id2 + " is already resolved by version 3; --version was not applied\n"},
		{name: "resolve reports a thread resolved without a version", args: []string{"comments", "resolve", id2, "--version", "4"}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{"version":4}`, reply: `{"thread":` + thread("dashboard", `,"resolved_by_version":null`) + `}`}}, code: 1, err: "thread " + id2 + " is already resolved; --version was not applied\n"},
		{name: "resolve refuses version 0", args: []string{"comments", "resolve", id2, "--version", "0"}, code: 2, err: "--version must be 1 or higher\n"},
		{name: "resolve refuses a bad id", args: []string{"comments", "resolve", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "resolve needs a key", bare: true, args: []string{"--server", "{server}", "comments", "resolve", id2}, code: 1, err: msgSignIn + "\n"},
		{name: "resolve reports a failing write", args: []string{"comments", "resolve", id2}, calls: []call{{req: "POST threads/" + id2 + "/resolve", body: `{}`, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "resolve reports an unreadable reply", args: []string{"comments", "resolve", id2}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "reopen reopens a thread", args: []string{"comments", "reopen", id2}, calls: []call{{req: "POST threads/" + id2 + "/reopen", reply: `{"thread":` + thread("annotation", "") + `}`}}, out: "Reopened thread " + id2 + "\n"},
		{name: "reopen refuses a bad id", args: []string{"comments", "reopen", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "reopen needs a key", bare: true, args: []string{"--server", "{server}", "comments", "reopen", id2}, code: 1, err: msgSignIn + "\n"},
		{name: "reopen reports a failing write", args: []string{"comments", "reopen", id2}, calls: []call{{req: "POST threads/" + id2 + "/reopen", status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
	})
}

func TestProposals(t *testing.T) {
	t.Parallel()
	proposal := func(fields string) string {
		return `{"id":"` + id1 + `","dashboard_id":"` + id2 + `","title":"Faster","state":"open","revision":2,"base_version":3,"latest_version":5,"summary":"tune","author":{"name":"Ada"}` + fields + `}`
	}
	runCases(t, []cliCase{
		{
			name:  "list prints the proposals of a dashboard",
			args:  []string{"proposals", "list", id2, "--state", "all"},
			calls: []call{{req: "GET dashboards/" + id2 + "/proposals?limit=50&state=all", reply: `{"proposals":[` + proposal(`,"behind":true`) + `,` + strings.Replace(proposal(`,"behind":false,"state":"merged"`), `"state":"open",`, "", 1) + `],"next_cursor":null}`}},
			out:   tab("ID\tSTATE\tREVISION\tBEHIND\tTITLE", id1+"\topen\t2\tbehind main\tFaster", id1+"\tmerged\t2\t-\tFaster"),
		},
		{name: "list refuses an unknown state", args: []string{"proposals", "list", id2, "--state", "x"}, code: 2, err: "--state must be one of open, merged, discarded, all\n"},
		{name: "list refuses a bad limit", args: []string{"proposals", "list", id2, "--limit", "101"}, code: 2, err: "--limit must be 1 to 100\n"},
		{name: "list refuses a bad id", args: []string{"proposals", "list", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "list needs a key", bare: true, args: []string{"--server", "{server}", "proposals", "list", id2}, code: 1, err: msgSignIn + "\n"},
		{name: "list reports a failing read", args: []string{"proposals", "list", id2}, calls: []call{{req: "GET dashboards/" + id2 + "/proposals?limit=50", status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{
			name: "show prints an open proposal with its changes and conflicts",
			args: []string{"proposals", "show", id1},
			calls: []call{{req: "GET proposals/" + id1, reply: strings.TrimSuffix(proposal(`,"behind":true,"target_version":6,"panel_counts":{"added":1,"changed":1,"removed":0,"moved":0},"waiting_for":{"kind":"requester","person":{"name":"Bo"}},"origin_client":"Claude","allowed_actions":["merge","discard"]`), "}") +
				`,"changes":[{"kind":"panel","id":"p1","change":"changed"},{"kind":"panel","id":"p2","change":"added"},{"kind":"variable","id":"env","change":"removed"}],"panel_changes":[{"id":"p1","title":"CPU","fields":["targets","title"],"comments":2},{"id":"p2","title":"","fields":[],"comments":0}],"conflicts":[{"kind":"panel","id":"p1","message":"both changed"}]}`}},
			out: tab("Title\tFaster", "ID\t"+id1, "Dashboard\t"+id2, "State\topen", "Revision\t2", "Based on\tversion 3 (latest 5, behind main)", "Merges as\tversion 6", "Panels\t1 added, 1 changed, 0 removed, 0 moved", "Author\tAda", "Waiting for\tBo, who asked for it", "Via\tClaude", "Summary\ttune") +
				"\nChanges\n  changed panel p1 \"CPU\" (targets, title), 2 comments stay on older versions\n  added panel p2\n  removed variable env\n\nConflicts\n  panel p1: both changed\n\nAllowed actions: merge, discard\n",
		},
		{
			name:  "show prints a closed proposal",
			args:  []string{"proposals", "show", id1},
			calls: []call{{req: "GET proposals/" + id1, reply: strings.Replace(proposal(`,"merged_version":4,"close_reason":"done","waiting_for":{"kind":"editors","person":{"name":"Cy"}}`), `"state":"open"`, `"state":"discarded"`, 1)}},
			out:   tab("Title\tFaster", "ID\t"+id1, "Dashboard\t"+id2, "State\tdiscarded", "Revision\t2", "Based on\tversion 3", "Panels\t0 added, 0 changed, 0 removed, 0 moved", "Author\tAda", "Waiting for\tCy, who can edit the dashboard", "Summary\ttune", "Merged as\tversion 4", "Discarded because\tdone") + "\nAllowed actions: -\n",
		},
		{
			name:  "show names any editor when nobody is named",
			args:  []string{"proposals", "show", id1},
			calls: []call{{req: "GET proposals/" + id1, reply: proposal(`,"waiting_for":{"kind":"editors","person":null}`)}},
			out:   tab("Title\tFaster", "ID\t"+id1, "Dashboard\t"+id2, "State\topen", "Revision\t2", "Based on\tversion 3", "Panels\t0 added, 0 changed, 0 removed, 0 moved", "Author\tAda", "Waiting for\tan editor of the dashboard", "Summary\ttune") + "\nAllowed actions: -\n",
		},
		{name: "show --json prints the body", args: []string{"proposals", "show", id1, "--json"}, calls: []call{{req: "GET proposals/" + id1, reply: proposal("")}}, out: "{reply:0}\n"},
		{name: "show refuses a bad id", args: []string{"proposals", "show", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "show reports an unreadable reply", args: []string{"proposals", "show", id1}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "merge merges as a new version", args: []string{"proposals", "merge", id1, "--revision", "2"}, calls: []call{{req: "POST proposals/" + id1 + "/merge", body: `{"revision":2}`, reply: proposal(`,"merged_version":6,"warning":"managed by file"`)}}, out: "Merged as version 6\n", err: "managed by file\n"},
		{
			name:  "merge keeps the dashboard's side of a conflict",
			args:  []string{"proposals", "merge", id1, "--revision", "2", "--take", "panel:p=1=ours", "--take", "variable:env=theirs"},
			calls: []call{{req: "POST proposals/" + id1 + "/merge", body: `{"revision":2,"choices":[{"kind":"panel","id":"p=1","take":"ours"},{"kind":"variable","id":"env","take":"theirs"}]}`, reply: proposal(`,"merged_version":null`)}},
			out:   "Merged without a new version\nThe proposed change to panel \"p=1\" was dropped; the dashboard keeps its own\n",
		},
		{name: "merge of a change already in the dashboard says so", args: []string{"proposals", "merge", id1, "--revision", "2"}, calls: []call{{req: "POST proposals/" + id1 + "/merge", body: `{"revision":2}`, reply: proposal(`,"merged_version":null`)}}, out: "Already in the dashboard\n"},
		{name: "merge needs a revision", args: []string{"proposals", "merge", id1}, code: 2, err: "--revision <n> is required, the revision from observe proposals show\n"},
		{name: "merge refuses a take without a kind", args: []string{"proposals", "merge", id1, "--revision", "1", "--take", "p1=ours"}, code: 2, err: "--take \"p1=ours\" is not <kind>:<id>=ours|theirs with kind panel, variable, setting\n"},
		{name: "merge refuses a take without a side", args: []string{"proposals", "merge", id1, "--revision", "1", "--take", "panel:p1"}, code: 2, err: "--take \"panel:p1\" is not <kind>:<id>=ours|theirs with kind panel, variable, setting\n"},
		{name: "merge refuses an unknown side", args: []string{"proposals", "merge", id1, "--revision", "1", "--take", "panel:p1=mine"}, code: 2, err: "--take \"panel:p1=mine\" is not <kind>:<id>=ours|theirs with kind panel, variable, setting\n"},
		{name: "merge refuses a bad id", args: []string{"proposals", "merge", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "merge reports a changed proposal", args: []string{"proposals", "merge", id1, "--revision", "1"}, calls: []call{{req: "POST proposals/" + id1 + "/merge", body: `{"revision":1}`, status: 409, reply: `{"error":"changed","code":"proposal_changed"}`}}, code: 1, err: "changed (proposal_changed)\n"},
		{name: "merge reports an unreadable reply", args: []string{"proposals", "merge", id1, "--revision", "1"}, calls: []call{{req: "*", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "discard closes it with a reason", args: []string{"proposals", "discard", id1, "--reason", "stale"}, calls: []call{{req: "POST proposals/" + id1 + "/discard", body: `{"reason":"stale"}`, reply: proposal("")}}, out: "Discarded\n"},
		{name: "discard closes it", args: []string{"proposals", "discard", id1}, calls: []call{{req: "POST proposals/" + id1 + "/discard", body: `{}`, reply: proposal("")}}, out: "Discarded\n"},
		{name: "discard refuses a bad id", args: []string{"proposals", "discard", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
	})
}
