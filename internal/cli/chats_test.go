package cli

import "testing"

func TestChatsAndRequests(t *testing.T) {
	t.Parallel()
	queued := request(`,"state":"queued"`)
	chat := `{"id":"` + id1 + `","title":"Why\nslow","dashboard_id":"` + id2 + `","dashboard_title":"Checkout","pinned_at":"` + at1 + `","last_turn_at":"` + at1 + `","turns":2,"last_turn":{"id":"` + id1 + `","state":"failed"},"owner":{"name":"Ada"}}`
	runCases(t, []cliCase{
		{
			name:  "chats list prints a row per chat",
			args:  []string{"chats", "list", "--q", "slow", "--pinned=false", "--dashboard", id2, "--observation", id3},
			calls: []call{{req: "GET chats?dashboard_id=" + id2 + "&limit=50&observation_id=" + id3 + "&pinned=false&q=slow", reply: `{"chats":[` + chat + `,{"id":"` + id3 + `","title":"t","dashboard_id":"` + id2 + `","last_turn_at":"` + at1 + `"}],"next_cursor":null,"total_count":2}`}},
			out:   tab("ID\tPINNED\tLAST TURN\tTURNS\tASKED\tDASHBOARD\tTITLE", id1+"\tyes\tFailed\t2\t2026-01-02T03:04Z\tCheckout\tWhy", id3+"\t-\t-\t0\t2026-01-02T03:04Z\t"+id2+"\tt"),
			err:   "Page 1 of 1 (2 total)\n",
		},
		{
			name:  "chats list --scope all adds the owner",
			args:  []string{"chats", "list", "--scope", "all"},
			calls: []call{{req: "GET chats?limit=50&scope=all", reply: `{"chats":[` + chat + `],"next_cursor":"n","total_count":3}`}},
			out:   tab("ID\tOWNER\tPINNED\tLAST TURN\tTURNS\tASKED\tDASHBOARD\tTITLE", id1+"\tAda\tyes\tFailed\t2\t2026-01-02T03:04Z\tCheckout\tWhy"),
			err:   "Showing 1 of 3. More: --cursor n, or --all for every page.\n",
		},
		{name: "chats list refuses an unknown scope", args: []string{"chats", "list", "--scope", "x"}, code: 2, err: "--scope must be one of mine, all\n"},
		{name: "chats list refuses a bad dashboard", args: []string{"chats", "list", "--dashboard", "d"}, code: 2, err: "\"d\" is not a valid id\n"},
		{name: "chats list refuses a bad limit", args: []string{"chats", "list", "--limit", "51"}, code: 2, err: "--limit must be 1 to 50\n"},
		{name: "chats list needs a key", bare: true, args: []string{"--server", "{server}", "chats", "list"}, code: 1, err: msgSignIn + "\n"},
		{
			name: "chats show prints the turns and what they point at",
			args: []string{"chats", "show", id1},
			calls: []call{{req: "GET chats/" + id1, reply: `{"chat":` + chat + `,"turns":[{"id":"` + id1 + `","state":"succeeded","prompt":"a","anchor":{"kind":"position","pos":{"x":0.5,"y":0.5}},"shared_thread_id":"` + id4 + `"},` +
				`{"id":"` + id2 + `","state":"queued","prompt":"b","block_id":"` + id3 + `"}]}`}},
			out: tab("Chat\t"+id1, "Owner\tAda", "Title\tWhy", "Dashboard\t"+id2, "Dashboard title\tCheckout", "Observation\t-", "Pinned\t"+at1) + "\n" + tab("REQUEST\tSTATE\tPROMPT", id1+"\tDone\ta", id2+"\tQueued\tb") +
				"Request " + id1 + " points at " + anchorDescription() + "\nRequest " + id1 + " is shared in thread " + id4 + "\nRequest " + id2 + " is about block " + id3 + "\n",
		},
		{name: "chats show refuses a bad id", args: []string{"chats", "show", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "chats show reports a failing read", args: []string{"chats", "show", id1}, calls: []call{{req: "GET chats/" + id1, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{
			name: "chats messages prints the newest first with each thread's replies",
			args: []string{"chats", "messages", id1, "--limit", "2"},
			calls: []call{{req: "GET chats/" + id1 + "/messages?limit=2", reply: `{"chat_id":"` + id1 + `","messages":[` +
				`{"id":"` + id2 + `","kind":"message","body":"And payments?\nmore","actor":{"label":"Ada"},"created_at":"` + at1 + `","run":{"id":"` + id3 + `","state":"queued"},"thread":null},` +
				`{"id":"` + id1 + `","kind":"message","body":"Why slow","actor":{"label":"Ada"},"created_at":"` + at1 + `","run":null,"thread":{"replies":2,"resolved_at":"` + at1 + `"}}` +
				`],"next_cursor":"n","total_count":3}`}},
			out: tab("MESSAGE\tSENT\tFROM\tRUN\tSTATE\tREPLIES\tBODY", id2+"\t2026-01-02T03:04Z\tAda\t"+id3+"\tQueued\t-\tAnd payments?", id1+"\t2026-01-02T03:04Z\tAda\t-\t-\t2 resolved\tWhy slow"),
			err: "Showing 2 of 3. More: --cursor n, or --all for every page.\n",
		},
		{name: "chats messages refuses a bad id", args: []string{"chats", "messages", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "chats messages refuses a bad limit", args: []string{"chats", "messages", id1, "--limit", "201"}, code: 2, err: "--limit must be 1 to 200\n"},
		{name: "chats messages reports a failing read", args: []string{"chats", "messages", id1}, calls: []call{{req: "GET chats/" + id1 + "/messages?limit=50", status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "chats pin checks the chat and pins it", args: []string{"chats", "pin", id1}, calls: []call{{req: "GET chats/" + id1, reply: `{"chat":` + chat + `,"turns":[]}`}, {req: "PATCH observe/" + id1, body: `{"pinned":true}`, reply: queued}}, out: "Pinned chat " + id1 + "\n"},
		{name: "chats unpin --json prints the body", args: []string{"chats", "unpin", id1, "--json"}, calls: []call{{req: "GET chats/" + id1, reply: `{"chat":` + chat + `,"turns":[]}`}, {req: "PATCH observe/" + id1, body: `{"pinned":false}`, reply: queued}}, out: "{reply:1}\n"},
		{name: "chats pin of an unknown chat says so", args: []string{"chats", "pin", id1}, calls: []call{{req: "GET chats/" + id1, status: 404, reply: notFound}}, code: 1, err: id1 + " is not one of your chats; use an id from observe chats list, the first request of a chat\n"},
		{name: "chats pin passes on other errors", args: []string{"chats", "pin", id1}, calls: []call{{req: "GET chats/" + id1, status: 401, reply: `{"error":"x","code":"unauthorized"}`}}, code: 1, err: msgSignIn + "\n"},
		{name: "chats pin reports a failing patch", args: []string{"chats", "pin", id1}, calls: []call{{req: "GET chats/" + id1, reply: `{"chat":` + chat + `,"turns":[]}`}, {req: "PATCH observe/" + id1, body: `{"pinned":true}`, status: 403, reply: `{"error":"no","code":"chat_read_only"}`}}, code: 1, err: "no (chat_read_only)\n"},
		{name: "chats pin refuses a bad id", args: []string{"chats", "pin", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "chats archive needs --yes", args: []string{"chats", "archive", id1}, code: 2, err: "archiving chat " + id1 + " removes it and every request in it from your lists and cannot be undone; rerun with --yes\n"},
		{name: "chats archive deletes it", args: []string{"chats", "archive", id1, "--yes"}, calls: []call{{req: "DELETE chats/" + id1, status: 204}}, out: "Archived chat " + id1 + "\n"},
		{name: "chats archive --json prints the body", args: []string{"chats", "archive", id1, "--yes", "--json"}, calls: []call{{req: "DELETE chats/" + id1, status: 204}}, out: "\n"},
		{name: "chats archive reports a failure", args: []string{"chats", "archive", id1, "--yes"}, calls: []call{{req: "DELETE chats/" + id1, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "chats archive refuses a bad id", args: []string{"chats", "archive", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{
			name:  "chats scope sets every part",
			args:  []string{"chats", "scope", id1, "--from", "now-6h", "--to", "now", "--time-zone", "UTC", "--as-of", "1700000000000", "--datasource", "prom", "--service", "api"},
			calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{"from":"now-6h","to":"now","time_zone":"UTC","as_of":"1700000000000","datasource_uids":["prom"],"services":["api"]}`, reply: `{"id":"` + id1 + `","scope":{"from":"now-6h","to":"now","time_zone":"UTC","as_of":"` + at1 + `","datasource_uids":["prom"],"services":["api","web"]}}`}},
			out:   "Set the scope of chat " + id1 + "\n" + tab("Window\tnow-6h to now", "Time zone\tUTC", "As of\t"+at1, "Datasources\tprom", "Services\tapi, web"),
		},
		{
			name:  "chats scope --time-zone alone leaves the rest unset",
			args:  []string{"chats", "scope", id1, "--time-zone", "UTC"},
			calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{"time_zone":"UTC"}`, reply: `{"id":"` + id1 + `","scope":{"time_zone":"UTC"}}`}},
			out:   "Set the scope of chat " + id1 + "\n" + tab("Window\t-", "Time zone\tUTC", "As of\t-", "Datasources\t-", "Services\t-"),
		},
		{name: "chats scope --clear unsets it", args: []string{"chats", "scope", id1, "--clear"}, calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{}`, reply: `{"id":"` + id1 + `","scope":null}`}}, out: "Cleared the scope of chat " + id1 + "\n"},
		{name: "chats scope --json prints the body", args: []string{"chats", "scope", id1, "--clear", "--json"}, calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{}`, reply: `{"id":"` + id1 + `","scope":null}`}}, out: "{reply:0}\n"},
		{name: "chats scope --clear takes no other flag", args: []string{"chats", "scope", id1, "--clear", "--service", "a"}, code: 2, err: "--clear takes no other flag: it unsets the whole scope\n"},
		{name: "chats scope needs a flag", args: []string{"chats", "scope", id1}, code: 2, err: "name the scope with --from and --to, --time-zone, --as-of, --datasource or --service, or clear it with --clear\n"},
		{name: "chats scope needs both window ends", args: []string{"chats", "scope", id1, "--from", "now-1h"}, code: 2, err: "--from and --to go together\n"},
		{name: "chats scope refuses a bad id", args: []string{"chats", "scope", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "chats scope of an unknown chat says so", args: []string{"chats", "scope", id1, "--clear"}, calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{}`, status: 404, reply: notFound}}, code: 1, err: id1 + " is not one of your chats; use an id from observe chats list, the first request of a chat\n"},
		{name: "chats scope reports an unreadable reply", args: []string{"chats", "scope", id1, "--clear"}, calls: []call{{req: "PUT chats/" + id1 + "/scope", body: `{}`, reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{
			name:  "requests list prints the requests and a total",
			args:  []string{"requests", "list", "--scope", "mine", "--state", "failed,queued", "--q", "x", "--pinned", "--dashboard", id2, "--observation", id3, "--anchored"},
			calls: []call{{req: "GET observe?anchored=true&dashboard_id=" + id2 + "&limit=50&observation_id=" + id3 + "&pinned=true&q=x&scope=mine&state=failed&state=queued", reply: `{"requests":[{"id":"` + id1 + `","state":"failed","intent":"apply","dashboard_title":"Checkout","title":"T","anchor":{"kind":"position","pos":{"x":0.5,"y":0.5}}}],"next_cursor":"n","summary":{"total":4}}`}},
			out:   tab("ID\tSTATE\tINTENT\tDASHBOARD\tAT\tTITLE", id1+"\tFailed\tapply\tCheckout\t"+anchorDescription()+"\tT"),
			err:   "Showing 1 of 4. More: --cursor n, or --all for every page.\n",
		},
		{name: "requests list without a summary", args: []string{"requests", "list"}, calls: []call{{req: "GET observe?limit=50", reply: `{"requests":[],"next_cursor":null}`, loose: true}}, out: tab("ID\tSTATE\tINTENT\tDASHBOARD\tAT\tTITLE")},
		{name: "requests list refuses an unknown state", args: []string{"requests", "list", "--state", "done"}, code: 2, err: "--state must be one of queued, running, canceling, succeeded, failed, canceled\n"},
		{name: "requests list refuses an unknown scope", args: []string{"requests", "list", "--scope", "x"}, code: 2, err: "--scope must be one of mine, all\n"},
		{name: "requests list refuses a bad dashboard", args: []string{"requests", "list", "--dashboard", "d"}, code: 2, err: "\"d\" is not a valid id\n"},
		{name: "requests list refuses a bad observation", args: []string{"requests", "list", "--observation", "o"}, code: 2, err: "\"o\" is not a valid id\n"},
		{name: "requests list refuses a bad limit", args: []string{"requests", "list", "--limit", "0"}, code: 2, err: "--limit must be 1 to 100\n"},
		{name: "requests list needs a key", bare: true, args: []string{"--server", "{server}", "requests", "list"}, code: 1, err: msgSignIn + "\n"},
		{name: "requests pin pins", args: []string{"requests", "pin", id1}, calls: []call{{req: "PATCH observe/" + id1, body: `{"pinned":true}`, reply: queued}}, out: "Request " + id1 + " pinned\n"},
		{name: "requests unpin --json prints the body", args: []string{"requests", "unpin", id1, "--json"}, calls: []call{{req: "PATCH observe/" + id1, body: `{"pinned":false}`, reply: queued}}, out: "{reply:0}\n"},
		{name: "requests rename renames the observation too", args: []string{"requests", "rename", id1, "New", "title"}, calls: []call{{req: "PATCH observe/" + id1, body: `{"title":"New title"}`, reply: request(`,"observation_rename":"renamed"`)}}, out: "Request " + id1 + " renamed, and the observation made from it\n"},
		{name: "requests rename --clear keeps the observation's title", args: []string{"requests", "rename", id1, "--clear"}, calls: []call{{req: "PATCH observe/" + id1, body: `{"title":null}`, reply: request(`,"observation_rename":"kept"`)}}, out: "Request " + id1 + " renamed; the observation made from it keeps its title because you may not edit it\n"},
		{name: "requests rename needs a title or --clear", args: []string{"requests", "rename", id1}, code: 2, err: "observe requests rename takes a request id and a title, or a request id and --clear\n"},
		{name: "requests rename refuses a bad id", args: []string{"requests", "rename", "x", "t"}, code: 2, err: "\"x\" is not a valid id\n"},
		{name: "requests rename reports a failure", args: []string{"requests", "rename", id1, "t"}, calls: []call{{req: "PATCH observe/" + id1, body: `{"title":"t"}`, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "requests rename reports an unreadable reply", args: []string{"requests", "rename", id1, "t"}, calls: []call{{req: "PATCH observe/" + id1, body: `{"title":"t"}`, reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "requests rename needs a key", bare: true, args: []string{"--server", "{server}", "requests", "rename", id1, "t"}, code: 1, err: msgSignIn + "\n"},
		{name: "requests archive archives", args: []string{"requests", "archive", id1}, calls: []call{{req: "DELETE observe/" + id1, status: 204}}, out: "Archived request " + id1 + "\n"},
		{name: "requests archive --json prints the body", args: []string{"requests", "archive", id1, "--json"}, calls: []call{{req: "DELETE observe/" + id1, status: 204}}, out: "\n"},
		{name: "requests archive --delete-observation needs --yes", args: []string{"requests", "archive", id1, "--delete-observation"}, code: 2, err: "--delete-observation deletes the observation request " + id1 + " saved for everyone, with its blocks, RCA revisions and discussion, and cannot be undone; rerun with --yes\n"},
		{
			name:  "requests archive --delete-observation deletes it first",
			args:  []string{"requests", "archive", id1, "--delete-observation", "--yes"},
			calls: []call{{req: "GET observe/" + id1, reply: request(`,"observation_id":"` + id3 + `"`)}, {req: "DELETE observations/" + id3, status: 204}, {req: "DELETE observe/" + id1, status: 204}},
			out:   "Deleted observation " + id3 + "\nArchived request " + id1 + "\n",
		},
		{name: "requests archive --delete-observation needs a saved observation", args: []string{"requests", "archive", id1, "--delete-observation", "--yes"}, calls: []call{{req: "GET observe/" + id1, reply: queued}}, code: 1, err: "request " + id1 + " saved no observation, so there is none to delete; rerun without --delete-observation\n"},
		{name: "requests archive --delete-observation keeps the request when the delete fails", args: []string{"requests", "archive", id1, "--delete-observation", "--yes"}, calls: []call{{req: "GET observe/" + id1, reply: request(`,"observation_id":"` + id3 + `"`)}, {req: "DELETE observations/" + id3, status: 403, reply: `{"error":"no","code":"forbidden_role"}`}}, code: 1, err: "observation " + id3 + " was not deleted, so request " + id1 + " was not archived: no (forbidden_role)\n"},
		{name: "requests archive --delete-observation reports a failing read", args: []string{"requests", "archive", id1, "--delete-observation", "--yes"}, calls: []call{{req: "GET observe/" + id1, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "requests archive --delete-observation reports an unreadable read", args: []string{"requests", "archive", id1, "--delete-observation", "--yes"}, calls: []call{{req: "GET observe/" + id1, reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "requests archive reports a failure", args: []string{"requests", "archive", id1}, calls: []call{{req: "DELETE observe/" + id1, status: 404, reply: notFound}}, code: 1, err: "not found (not_found)\n"},
		{name: "requests archive refuses a bad id", args: []string{"requests", "archive", "x"}, code: 2, err: "\"x\" is not a valid id\n"},
	})
}

func TestInvestigateAndRun(t *testing.T) {
	t.Parallel()
	queued := request(`,"state":"queued"`)
	runCases(t, []cliCase{
		{
			name:  "investigate sends every part of the question",
			args:  []string{"investigate", "why", "slow", "--dashboard", id2, "--panel", "p1", "--observation", id3, "--block", id4, "--at", "pos:0.5,0.5", "--from", "now-1h", "--to", "now", "--as-of", "1", "--datasource", "prom", "--model", "m", "--no-wait"},
			calls: []call{{req: "POST observe", body: `{"prompt":"why slow","kind":"investigate","dashboard_id":"` + id2 + `","panel_id":"p1","observation_id":"` + id3 + `","block_id":"` + id4 + `","anchor":{"kind":"position","pos":{"x":0.5,"y":0.5}},"from":"now-1h","to":"now","as_of":"1","datasource_uids":["prom"],"model":"m"}`, status: 202, reply: queued}},
			out:   id1 + "\n",
		},
		{name: "investigate in a thread sends its chat and thread", args: []string{"investigate", "q", "--chat", id2, "--thread", id3, "--no-wait"}, calls: []call{{req: "POST observe", body: `{"prompt":"q","kind":"investigate","chat_id":"` + id2 + `","thread_id":"` + id3 + `"}`, status: 202, reply: queued}}, out: id1 + "\n"},
		{name: "investigate --private asks privately", args: []string{"investigate", "q", "--private", "--observation", id3, "--no-wait"}, calls: []call{{req: "POST observe", body: `{"prompt":"q","kind":"ask","observation_id":"` + id3 + `"}`, status: 202, reply: queued}}, out: id1 + "\n"},
		{name: "investigate needs a question", args: []string{"investigate", " "}, code: 2, err: "the question is empty\n"},
		{name: "investigate takes a question", args: []string{"investigate"}, code: 2, err: "observe investigate takes a question\n"},
		{name: "investigate refuses a zero timeout", args: []string{"investigate", "q", "--timeout", "0s"}, code: 2, err: "--timeout must be positive\n"},
		{name: "investigate --panel needs --dashboard", args: []string{"investigate", "q", "--panel", "p"}, code: 2, err: "--panel needs --dashboard\n"},
		{name: "investigate --block needs --observation", args: []string{"investigate", "q", "--block", id1}, code: 2, err: "--block needs --observation\n"},
		{name: "investigate --from needs --to", args: []string{"investigate", "q", "--from", "now-1h"}, code: 2, err: "--from and --to go together\n"},
		{name: "investigate --private needs one subject", args: []string{"investigate", "q", "--private"}, code: 2, err: "--private needs one of --dashboard or --observation\n"},
		{name: "investigate refuses a bad dashboard", args: []string{"investigate", "q", "--dashboard", "d"}, code: 2, err: "\"d\" is not a valid id\n"},
		{name: "investigate refuses a bad observation", args: []string{"investigate", "q", "--observation", "o"}, code: 2, err: "\"o\" is not a valid id\n"},
		{name: "investigate refuses a bad block", args: []string{"investigate", "q", "--observation", id1, "--block", "b"}, code: 2, err: "\"b\" is not a valid id\n"},
		{name: "investigate refuses a bad anchor", args: []string{"investigate", "q", "--at", "nope"}, code: 2, err: "--at: " + anchorError("nope") + "\n"},
		{name: "investigate refuses an empty model", args: []string{"investigate", "q", "--model", ""}, code: 2, err: "--model must not be empty\n"},
		{name: "investigate needs a key", bare: true, args: []string{"--server", "{server}", "investigate", "q"}, code: 1, err: msgSignIn + "\n"},
		{
			name:  "run lists the shared prompts",
			args:  []string{"run"},
			calls: []call{{req: "GET prompts", reply: `{"prompts":[{"name":"Checkout health","body":"b","owner":{"name":"Ada"}}]}`}},
			out:   tab("NAME\tSHARED BY", "Checkout health\tAda"),
		},
		{name: "run says when there are none", args: []string{"run"}, calls: []call{{req: "GET prompts", reply: `{"prompts":[]}`}}, out: "no shared prompts yet; share one from the chat home in the web app\n"},
		{name: "run --json prints the list", args: []string{"run", "--json"}, calls: []call{{req: "GET prompts", reply: `{"prompts":[]}`}}, out: "{reply:0}\n"},
		{
			name:  "run sends a named prompt",
			args:  []string{"run", "checkout ", " health", "--model", "m", "--no-wait"},
			calls: []call{{req: "GET prompts?name=checkout+health", reply: `{"prompts":[{"name":"Checkout health","body":"how is checkout","owner":{"name":"Ada"}}]}`}, {req: "POST observe", body: `{"prompt":"how is checkout","model":"m"}`, status: 202, reply: queued}},
			out:   id1 + "\n",
			err:   "Running \"Checkout health\"\n",
		},
		{name: "run names a missing prompt", args: []string{"run", "nope"}, calls: []call{{req: "GET prompts?name=nope", reply: `{"prompts":[]}`}}, code: 1, err: "no shared prompt named \"nope\"; run observe run to list them\n"},
		{name: "run refuses an empty model", args: []string{"run", "x", "--model", ""}, calls: []call{{req: "GET prompts?name=x", reply: `{"prompts":[{"name":"x","body":"b"}]}`}}, code: 2, err: "--model must not be empty\n"},
		{name: "run refuses a zero timeout", args: []string{"run", "x", "--timeout", "0s"}, code: 2, err: "--timeout must be positive\n"},
		{name: "run reports a failing list", args: []string{"run"}, calls: []call{{req: "GET prompts", status: 500, reply: `{"error":"down","code":"internal"}`}}, code: 1, err: "down (internal)\n"},
		{name: "run reports an unreadable list", args: []string{"run"}, calls: []call{{req: "GET prompts", reply: `[]`, loose: true}}, code: 1, err: unreadableJSON},
		{name: "run needs a key", bare: true, args: []string{"--server", "{server}", "run"}, code: 1, err: msgSignIn + "\n"},
	})
}
