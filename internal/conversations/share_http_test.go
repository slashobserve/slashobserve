package conversations_test

import (
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func TestAnAnswerIsSharedAndPreviewedOverHTTPOnlyByItsRequester(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "other", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	run := w.chatAsk(t, ed, board, nil)
	w.answered(t, ed, run, board, evidenceOn(t, "prom"))
	thread := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Here"}`).Thread.ID
	path := "/api/v1/observe/" + run.String()

	got := decode[map[string]any](t, w.api.do(t, "ed", "GET", path+"/share-preview", ""))
	if got["question"] != "Why did checkout fail?" {
		t.Errorf("preview = %v", got)
	}
	wantError(t, w.api.do(t, "other", "GET", path+"/share-preview", ""), http.StatusNotFound, "not_found", "agent request not found")
	wantError(t, w.api.do(t, "ed", "GET", path+"/share-preview?thread_id=nope", ""), http.StatusBadRequest, "invalid_request", "thread_id must be a UUID")
	wantError(t, w.api.do(t, "ed", "GET", path+"/share-preview?observation_id="+board.String(), ""), http.StatusBadRequest, "invalid_thread", "")

	wantError(t, w.api.do(t, "ed", "POST", path+"/share", `{"thread_id":"nope"}`), http.StatusBadRequest, "invalid_request", "thread_id must be a UUID")
	wantError(t, w.api.do(t, "ed", "POST", path+"/share", `{"note":"a\u0000b"}`), http.StatusBadRequest, "invalid_request", "")
	wantError(t, w.api.do(t, "ed", "POST", path+"/share", `{"thread_id":"`+unknownID+`"}`), http.StatusBadRequest, "invalid_thread", "")
	wantError(t, w.api.do(t, "other", "POST", path+"/share", `{"thread_id":"`+thread+`"}`), http.StatusNotFound, "not_found", "agent request not found")

	shared := w.api.do(t, "ed", "POST", path+"/share", `{"thread_id":"`+thread+`","note":"FYI"}`)
	wantStatus(t, shared, http.StatusCreated)
	if got := decode[map[string]any](t, shared); got["thread_id"] != thread || got["replayed"] != false || got["message_id"] == "" {
		t.Errorf("shared = %v", got)
	}
	replayed := w.api.do(t, "ed", "POST", path+"/share", "")
	wantStatus(t, replayed, http.StatusOK)
	if got := decode[map[string]any](t, replayed); got["replayed"] != true {
		t.Errorf("replayed = %v", got)
	}
	wantError(t, w.api.do(t, "ed", "GET", path+"/share-preview", ""), http.StatusConflict, "already_shared", "")
}

func TestAShareIsRefusedOverHTTPWhenTheAnswerCannotBeShared(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	unanswered := w.chatAsk(t, ed, board, nil)
	notChat := w.uuid(t, `INSERT INTO runs (workspace_id, dashboard_id, kind, intent, input, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 'revise', 'apply', '{"prompt": "x", "base_version": 1}', 'user', $2, 'ed', 'person') RETURNING id`, board, ed.ID)

	wantError(t, w.api.do(t, "ed", "POST", "/api/v1/observe/"+unanswered.String()+"/share", ""), http.StatusConflict, "no_answer", "")
	wantError(t, w.api.do(t, "ed", "GET", "/api/v1/observe/"+unanswered.String()+"/share-preview", ""), http.StatusConflict, "no_answer", "")
	wantError(t, w.api.do(t, "ed", "POST", "/api/v1/observe/"+notChat.String()+"/share", ""), http.StatusConflict, "not_shareable", "")
}
