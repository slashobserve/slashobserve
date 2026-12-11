package tools_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
)

func TestTheModelToolsListTheCatalogueAndRunsTakeAModelAndEffortFromIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)

	listed := w.ok(w.viewer, "list_models", nil)
	models := listed.list("models")
	if listed.str("default_model") != "anthropic/claude" || len(models) != 2 {
		t.Fatalf("list_models = %s", listed.raw)
	}
	wantIn(t, listed, `"id":"anthropic/haiku"`, `"efforts":["low","medium","high"]`, `"default_effort":"medium"`)
	wantCode(t, w.call(w.viewer, "list_models", map[string]any{"x": 1}), "invalid_request")

	started := w.ok(w.editor, "start_run", map[string]any{"prompt": "why is checkout slow", "model": "anthropic/haiku", "effort": "low"})
	if started.str("model") != "haiku" || started.str("effort") != "low" {
		t.Errorf("start_run = %s", started.raw)
	}
	wantCode(t, w.call(w.editor, "start_run", map[string]any{"prompt": "x", "model": "gpt-9"}), "model_not_allowed")
	wantCode(t, w.call(w.editor, "start_run", map[string]any{"prompt": "x", "effort": "max"}), "effort_not_allowed")
}

func TestRunToolsStartListAndControlARequestersRuns(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	id := w.dashboard(w.editor, w.general, "Shop")

	started := w.ok(w.editor, "start_run", map[string]any{"prompt": "why is checkout slow", "new_chat": true})
	run := started.str("id")
	if started.str("state") != "queued" || started.str("intent") != "ask" {
		t.Fatalf("start_run = %s", started.raw)
	}
	chat, _ := started.body["chat_id"].(string)
	if chat == "" {
		t.Fatalf("a new chat has no id: %s", started.raw)
	}
	revise := w.ok(w.editor, "start_run", map[string]any{"prompt": "add a latency panel", "kind": "revise", "dashboard_id": id, "base_version": 1})
	wantIn(t, revise, `"intent":"apply"`, id)
	withContext := w.ok(w.editor, "start_run", map[string]any{"prompt": "why is cart slow", "context": []map[string]any{{"kind": "dashboard", "id": id}, {"kind": "service", "id": "cart"}}})
	wantIn(t, withContext, `"kind":"dashboard"`, `"name":"Shop"`, `"id":"cart"`)
	wantIn(t, w.ok(w.editor, "start_run", map[string]any{"prompt": "x", "context": []map[string]any{{"kind": "dashboard", "id": unknownID}}}), `"context":[]`, `"context_dropped":1`)
	wantCode(t, w.call(w.editor, "start_run", map[string]any{"prompt": "x", "context": []map[string]any{{"kind": "person", "id": "x"}}}), "invalid_request")
	for _, tc := range []struct {
		name  string
		input map[string]any
		code  string
	}{
		{"an investigation", map[string]any{"prompt": "x", "kind": "investigate"}, "invalid_request"},
		{"a range on a revise", map[string]any{"prompt": "x", "kind": "revise", "dashboard_id": id, "from": "now-1h", "to": "now"}, "invalid_request"},
		{"an unknown dashboard", map[string]any{"prompt": "x", "kind": "revise", "dashboard_id": unknownID}, "not_found"},
		{"no prompt", map[string]any{}, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) { wantCode(t, w.call(w.editor, "start_run", tc.input), tc.code) })
	}

	listed := w.ok(w.editor, "list_runs", map[string]any{"state": []string{"queued"}, "limit": 1})
	if len(listed.list("runs")) != 1 || listed.body["next_cursor"] == nil {
		t.Errorf("list_runs = %s", listed.raw)
	}
	wantCode(t, w.call(w.editor, "list_runs", map[string]any{"state": []string{"sleeping"}}), "invalid_request")
	wantCode(t, w.call(w.editor, "list_runs", map[string]any{"scope": "theirs"}), "invalid_request")
	wantCode(t, w.call(w.editor, "list_runs", map[string]any{"cursor": "nope"}), "invalid_request")
	wantIn(t, w.ok(w.editor, "get_run", map[string]any{"id": run}), `"prompt":"why is checkout slow"`)
	wantCode(t, w.call(w.viewer, "get_run", map[string]any{"id": run}), "not_found")
	wantCode(t, w.call(w.editor, "get_run", map[string]any{"id": "x"}), "invalid_request")
	if o := w.ok(w.viewer, "list_runs", nil); len(o.list("runs")) != 0 {
		t.Errorf("another person's runs are listed: %s", o.raw)
	}

	chats := w.ok(w.editor, "list_chats", nil)
	wantIn(t, chats, chat)
	wantTotalCount(t, chats, len(chats.list("chats")))
	wantIn(t, w.ok(w.editor, "get_chat", map[string]any{"id": chat}), `"turns"`)
	scoped := w.ok(w.editor, "set_chat_scope", map[string]any{"id": chat, "datasource_uids": []string{"prom"}})
	wantIn(t, scoped, `"prom"`)
	wantCode(t, w.call(w.editor, "set_chat_scope", map[string]any{"id": chat, "datasource_uids": []string{""}}), "invalid_request")
	wantCode(t, w.call(w.viewer, "get_chat", map[string]any{"id": chat}), "not_found")
	opened := w.ok(w.editor, "open_chat", map[string]any{"subject": map[string]any{"kind": "dashboard", "id": id}})
	wantIn(t, opened, `"visibility":"private"`, `"turns":0`, id)
	wantIn(t, w.ok(w.editor, "list_chats", map[string]any{"subject": "dashboard:" + id, "visibility": "private", "mine": true}), opened.str("id"))
	if listed := w.ok(w.editor, "list_chats", map[string]any{"visibility": "shared"}); len(listed.list("chats")) != 0 {
		t.Errorf("shared chats = %s", listed.raw)
	}
	wantCode(t, w.call(w.editor, "open_chat", map[string]any{"subject": map[string]any{"kind": "dashboard", "id": unknownID}}), "not_found")
	wantCode(t, w.call(w.editor, "open_chat", map[string]any{"subject": map[string]any{"kind": "home", "id": id}}), "invalid_request")
	state := w.ok(w.editor, "set_chat_state", map[string]any{"id": opened.str("id"), "pinned": true, "read": true, "muted": true})
	if state.body["pinned_at"] == nil || state.body["read_at"] == nil || state.body["muted"] != true || state.body["archived_at"] != nil {
		t.Errorf("set_chat_state = %s", state.raw)
	}
	if listed := w.ok(w.editor, "list_chats", map[string]any{"pinned": true}); len(listed.list("chats")) == 0 {
		t.Errorf("a pinned chat is not listed: %s", listed.raw)
	}
	wantIn(t, w.ok(w.editor, "set_chat_state", map[string]any{"id": opened.str("id"), "pinned": false, "archived": true}), `"pinned_at":null`)
	wantIn(t, w.ok(w.editor, "set_chat_state", map[string]any{"id": opened.str("id"), "archived": false}), `"archived_at":null`)
	wantCode(t, w.call(w.editor, "set_chat_state", map[string]any{"id": opened.str("id")}), "invalid_request")
	wantCode(t, w.call(w.viewer, "set_chat_state", map[string]any{"id": opened.str("id"), "pinned": true}), "not_found")
	if read := w.ok(w.editor, "read_chat", map[string]any{"id": chat}); len(read.list("messages")) == 0 || read.body["read_only"] != false {
		t.Errorf("read_chat = %s", read.raw)
	}
	if one := w.ok(w.editor, "read_chat", map[string]any{"id": chat, "limit": 1}); len(one.list("messages")) != 1 {
		t.Errorf("read_chat with a limit = %s", one.raw)
	}
	wantCode(t, w.call(w.viewer, "read_chat", map[string]any{"id": chat}), "not_found")
	if past := w.ok(w.editor, "get_chat", map[string]any{"id": chat, "offset": 50}); len(past.list("turns")) != 0 || past.body["truncated"] == true {
		t.Errorf("get_chat past its turns = %s", past.raw)
	}
	for _, tc := range []struct {
		name, tool string
		input      map[string]any
		says       string
	}{
		{"a chat id", "get_chat", map[string]any{"id": "x"}, "id must be a UUID"},
		{"a negative offset", "get_chat", map[string]any{"id": chat, "offset": -1}, "offset must be 0 or more"},
		{"a chat id to read", "read_chat", map[string]any{"id": "x"}, "id must be a UUID"},
		{"a message cursor", "read_chat", map[string]any{"id": chat, "cursor": "nope"}, "cursor is not valid"},
		{"a message limit", "read_chat", map[string]any{"id": chat, "limit": 201}, "limit"},
		{"a chat cursor", "list_chats", map[string]any{"cursor": "nope"}, "cursor is not valid"},
		{"a chat scope", "list_chats", map[string]any{"scope": "theirs"}, "scope must be mine or all"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := w.call(w.editor, tc.tool, tc.input)
			wantCode(t, o, "invalid_request")
			wantIn(t, o, tc.says)
		})
	}

	renamed := w.ok(w.editor, "rename_run", map[string]any{"id": run, "title": "Checkout"})
	wantIn(t, renamed, `"title":"Checkout"`)
	wantIn(t, w.ok(w.editor, "rename_run", map[string]any{"id": run, "title": nil}), `"title":"why is checkout slow"`)
	wantCode(t, w.call(w.editor, "rename_run", map[string]any{"id": run, "title": 3}), "invalid_request")
	if o := w.ok(w.editor, "pin_run", map[string]any{"id": run}); o.body["pinned_at"] == nil {
		t.Errorf("pin_run = %s", o.raw)
	}
	if o := w.ok(w.editor, "unpin_run", map[string]any{"id": run}); o.body["pinned_at"] != nil {
		t.Errorf("unpin_run = %s", o.raw)
	}

	canceled := w.ok(w.editor, "cancel_run", map[string]any{"id": run})
	wantIn(t, canceled, `"state":"canceled"`)
	retried := w.ok(w.editor, "retry_run", map[string]any{"id": run})
	if retried.str("id") == run || retried.str("state") != "queued" {
		t.Errorf("retry_run = %s", retried.raw)
	}
	wantCode(t, w.call(w.editor, "conclude_run", map[string]any{"id": run}), "not_concludable")
	wantCode(t, w.call(w.editor, "continue_run", map[string]any{"id": run, "note": "go on"}), "not_continuable")
	wantCode(t, w.call(w.editor, "rerun_run", map[string]any{"id": run}), "invalid_request")
	wantCode(t, w.call(w.editor, "rerun_run", map[string]any{"id": run, "from": "now-2h"}), "invalid_request")
	if o := w.call(w.editor, "rerun_run", map[string]any{"id": run, "from": "now-2h", "to": "now-1h"}); o.IsError && o.code() == "invalid_request" {
		t.Errorf("a re-run with a window = %s", o.raw)
	}
	wantCode(t, w.call(w.viewer, "cancel_run", map[string]any{"id": run}), "not_found")
	archived := w.ok(w.editor, "archive_run", map[string]any{"id": run})
	if archived.body["archived"] != true {
		t.Errorf("archive_run = %s", archived.raw)
	}
}

func TestAChatAnswerIsPreviewedThenSharedOnceIntoItsDashboard(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	id := w.dashboard(w.editor, w.general, "Shop")
	req := w.chatRun(w.editor).run
	w.exec(`UPDATE runs SET dashboard_id = $1 WHERE id = $2`, id, req)
	run := tools.Run{Mode: tools.ModeInvestigate, RequestID: req, DashboardID: id}
	w.okIn(w.editor, run, "save_answer", map[string]any{"title": "Why", "markdown": "Checkout ran out of memory.", "evidence": []any{rawJSON(`{"type":"timeseries","title":"Up","datasource":"prom","queries":[{"query":"vector(1)"}]}`)},
		"from": "2026-12-04T00:00:00Z", "to": "2026-12-04T01:00:00Z"})
	wantCode(t, w.call(w.editor, "preview_share_answer", map[string]any{"run_id": req}), "no_answer")
	wantCode(t, w.call(w.editor, "share_answer", map[string]any{"run_id": req}), "no_answer")
	w.exec(`UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, req)

	preview := w.ok(w.editor, "preview_share_answer", map[string]any{"run_id": req})
	wantIn(t, preview, `"kind":"dashboard","id":"`+id+`","thread_id":null,"new_thread":true`, `"lead":"Checkout ran out of memory."`, `"not_shared":["chat","steps","ledger","unverified","usage"]`)
	shared := w.ok(w.editor, "share_answer", map[string]any{"run_id": req, "note": "For the on-call"})
	again := w.ok(w.editor, "share_answer", map[string]any{"run_id": req, "note": "For the on-call"})
	if shared.body["replayed"] != false || again.body["replayed"] != true || again.str("thread_id") != shared.str("thread_id") {
		t.Errorf("share_answer = %s then %s", shared.raw, again.raw)
	}
	wantIn(t, w.ok(w.viewer, "list_threads", map[string]any{"target": "dashboard:" + id}), `"body":"For the on-call\n\nwhy"`)

	for _, tc := range []struct {
		name, tool string
		by         auth.Principal
		input      map[string]any
		code       string
	}{
		{"a preview after the share", "preview_share_answer", w.editor, map[string]any{"run_id": req}, "already_shared"},
		{"a thread and an observation", "preview_share_answer", w.editor, map[string]any{"run_id": req, "thread_id": unknownID, "observation_id": unknownID}, "invalid_thread"},
		{"another person's run", "preview_share_answer", w.viewer, map[string]any{"run_id": req}, "not_found"},
		{"another person's share", "share_answer", w.viewer, map[string]any{"run_id": req}, "not_found"},
		{"a run outside a chat", "share_answer", w.editor, map[string]any{"run_id": w.request(w.editor, "ask", nil)}, "not_shareable"},
		{"a bad run id", "share_answer", w.editor, map[string]any{"run_id": "x"}, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) { wantCode(t, w.call(tc.by, tc.tool, tc.input), tc.code) })
	}
}
