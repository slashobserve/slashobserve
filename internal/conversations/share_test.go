package conversations_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

func evidenceOn(t *testing.T, datasource string) []spec.Panel {
	t.Helper()
	d, err := answers.EvidenceSpecWith("e", from, to, []json.RawMessage{json.RawMessage(`{"type":"timeseries","title":"Errors","datasource":"` + datasource + `","queries":[{"query":"vector(1)"}]}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return d.Panels
}

func (w *world) chatAsk(t *testing.T, by auth.Principal, dashboard, subject any) pgtype.UUID {
	t.Helper()
	chat := w.uuid(t, `INSERT INTO chats (workspace_id, owner_kind, owner_id) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2) RETURNING id`, string(by.Kind), by.ID)
	w.exec(t, `INSERT INTO conversations (id, workspace_id, subject_kind, visibility, owner_kind, owner_id) VALUES ($1, '00000000-0000-0000-0000-000000000001', 'home', 'private', 'person', $2)`, chat, by.ID)
	run := w.uuid(t, `INSERT INTO runs (workspace_id, dashboard_id, conversation_id, kind, intent, input, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, $3, 'ask', 'ask', jsonb_strip_nulls(jsonb_build_object('subject_observation_id', $2::uuid)), $4, $5, $6, 'person') RETURNING id`, dashboard, subject, chat, string(by.Kind), by.ID, by.Name)
	w.exec(t, `INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ($1, '00000000-0000-0000-0000-000000000001', $2, $3, $4, $5, 'Why did checkout fail?')`, run, chat, string(by.Kind), by.ID, by.Name)
	w.exec(t, `UPDATE runs SET message_id = id WHERE id = $1`, run)
	return run
}

func (w *world) answered(t *testing.T, by auth.Principal, run pgtype.UUID, dashboard pgtype.UUID, evidence []spec.Panel) answers.Answer {
	t.Helper()
	w.exec(t, `UPDATE runs SET state = 'succeeded' WHERE id = $1`, run)
	f, _, err := w.answers.Save(ctxAs(t, by), by, answers.SaveInput{AgentRequestID: run, AskDashboardID: dashboard, Title: "Cache", Markdown: "The cache is cold.", From: from, To: to, Evidence: evidence})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAChatAnswerAboutADashboardIsSharedIntoANewThreadThereOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	run := w.chatAsk(t, ed, board, nil)
	f := w.answered(t, ed, run, board, evidenceOn(t, "prom"))

	preview, err := w.svc.PreviewShare(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run})
	if err != nil || preview.Target.Kind != conversations.KindDashboard || preview.Target.ID != board || preview.OnThePage || preview.ThreadID.Valid ||
		preview.Question != "Why did checkout fail?" || preview.FindingID.String() != f.ID || preview.Restricted != nil {
		t.Fatalf("preview = %+v %v", preview, err)
	}

	shared, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run, Note: "FYI"})

	if err != nil || shared.Replayed || shared.Message.Body != "FYI\n\nWhy did checkout fail?" || shared.Thread.Target.ID != board {
		t.Fatalf("shared = %+v %v", shared, err)
	}
	if got := w.text(t, `SELECT string_agg(body, ' / ' ORDER BY created_at) FROM thread_messages WHERE thread_id = $1`, shared.Thread.ID); got != "FYI\n\nWhy did checkout fail? / Answered." {
		t.Errorf("thread = %q", got)
	}
	if n := w.count(t, `SELECT count(*) FROM audit_events WHERE action = 'run.share' AND NOT data ? 'finding_id'`); n != 1 {
		t.Errorf("run.share = %d", n)
	}
	again, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run})
	if err != nil || !again.Replayed || again.Message.ID != shared.Message.ID || again.Thread.ID != shared.Thread.ID {
		t.Errorf("again = %+v %v", again, err)
	}
	if _, err := w.svc.PreviewShare(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run}); !errors.Is(err, conversations.ErrAlreadyShared) {
		t.Errorf("preview after the share = %v", err)
	}

	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/threads/"+shared.Thread.ID+"/share", ""), http.StatusNoContent)

	if n := w.count(t, `SELECT count(*) FROM threads`); n != 0 {
		t.Errorf("the withdraw left the thread it opened")
	}
	if n := w.count(t, `SELECT count(*) FROM run_rows WHERE id = $1 AND thread_message_id IS NULL`, run); n != 1 {
		t.Error("the run still names the withdrawn message")
	}
	if n := w.count(t, `SELECT count(*) FROM audit_events WHERE action = 'run.withdraw' AND NOT data ? 'finding_id'`); n != 1 {
		t.Errorf("run.withdraw = %d", n)
	}
	if _, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run}); err != nil {
		t.Errorf("sharing again after a withdraw = %v", err)
	}
}

func TestAShareIntoAnExistingThreadIsWithdrawnOnlyWhileNobodyElseWroteThere(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "co", auth.RoleCommenter)
	board := w.dashboard(t, ed, w.general, "Checkout")
	th := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"My thread"}`)
	run := w.chatAsk(t, ed, board, nil)
	w.answered(t, ed, run, board, nil)

	shared, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run, ThreadID: id(t, th.Thread.ID)})
	if err != nil || shared.Thread.ID != th.Thread.ID {
		t.Fatalf("shared = %+v %v", shared, err)
	}
	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/threads/"+th.Thread.ID+"/share", ""), http.StatusNoContent)
	if got := w.text(t, `SELECT string_agg(body, ' / ') FROM thread_messages WHERE thread_id = $1`, th.Thread.ID); got != "My thread" {
		t.Errorf("after the withdraw = %q", got)
	}
	wantError(t, w.api.do(t, "ed", "DELETE", "/api/v1/threads/"+th.Thread.ID+"/share", ""), http.StatusNotFound, "not_found", "no answer of yours is shared in this thread")

	if _, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: run, ThreadID: id(t, th.Thread.ID)}); err != nil {
		t.Fatal(err)
	}
	w.reply(t, "co", th.Thread.ID, `{"body":"Thanks"}`)
	wantError(t, w.api.do(t, "ed", "DELETE", "/api/v1/threads/"+th.Thread.ID+"/share", ""), http.StatusConflict, "others_wrote", "someone else wrote in this thread, so the answer stays shared there")
	wantError(t, w.api.do(t, "co", "DELETE", "/api/v1/threads/"+th.Thread.ID+"/share", ""), http.StatusNotFound, "not_found", "no answer of yours is shared in this thread")
}

func TestAShareIsRefusedForTheWrongRunOrTarget(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	other := w.user(t, "other", auth.RoleEditor)
	ad := w.user(t, "ad", auth.RoleAdmin)
	board := w.dashboard(t, ed, w.general, "Checkout")
	elsewhere := w.dashboard(t, ed, w.general, "Elsewhere")
	obs := w.observation(t, ed, w.general, "Outage")
	hidden := w.observation(t, ad, w.restricted(t, "Payments", "payments"), "Ledger")
	boardThread := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"here"}`).Thread.ID
	elsewhereThread := w.open(t, "ed", `{"target":"dashboard:`+elsewhere.String()+`","body":"there"}`).Thread.ID

	onBoard := w.chatAsk(t, ed, board, nil)
	w.answered(t, ed, onBoard, board, nil)
	home := w.chatAsk(t, ed, nil, nil)
	w.answered(t, ed, home, pgtype.UUID{}, nil)
	queued := w.chatAsk(t, ed, board, nil)
	unanswered := w.chatAsk(t, ed, board, nil)
	w.exec(t, `UPDATE runs SET state = 'succeeded' WHERE id = $1`, unanswered)
	notChat := w.uuid(t, `INSERT INTO runs (workspace_id, dashboard_id, kind, intent, input, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 'revise', 'apply', '{"prompt": "x", "base_version": 1}', 'user', $2, 'ed', 'person') RETURNING id`, board, ed.ID)
	others := w.chatAsk(t, other, board, nil)

	for _, tc := range []struct {
		name string
		in   conversations.ShareInput
		want error
		code string
	}{
		{"an unknown run", conversations.ShareInput{RunID: id(t, unknownID)}, conversations.ErrRunNotFound, ""},
		{"someone else's run", conversations.ShareInput{RunID: others}, conversations.ErrRunNotFound, ""},
		{"a run that is not a chat ask", conversations.ShareInput{RunID: notChat}, conversations.ErrNotShareable, ""},
		{"a run still queued", conversations.ShareInput{RunID: queued}, conversations.ErrNoAnswer, ""},
		{"a run with no saved answer", conversations.ShareInput{RunID: unanswered}, conversations.ErrNoAnswer, ""},
		{"a note too long", conversations.ShareInput{RunID: onBoard, Note: strings.Repeat("n", 3990)}, conversations.ErrNoteTooLong, ""},
		{"both targets", conversations.ShareInput{RunID: home, ThreadID: id(t, boardThread), ObservationID: obs}, nil, "send thread_id or observation_id, not both"},
		{"an observation for a dashboard answer", conversations.ShareInput{RunID: onBoard, ObservationID: obs}, nil, "observation_id is only for an answer asked on Home; share a question about a dashboard or an observation there, or into one of its threads with thread_id"},
		{"a thread on another dashboard", conversations.ShareInput{RunID: onBoard, ThreadID: id(t, elsewhereThread)}, nil, "thread_id must be a thread on the dashboard or observation the question was about"},
		{"a Home answer with no target", conversations.ShareInput{RunID: home}, nil, "an answer asked on Home is shared into an observation: send observation_id, or thread_id of a thread on an observation you can comment in"},
		{"a Home answer into a dashboard thread", conversations.ShareInput{RunID: home, ThreadID: id(t, boardThread)}, nil, "an answer asked on Home is shared into an observation: thread_id must be a thread on an observation you can comment in"},
		{"a Home answer into a hidden observation", conversations.ShareInput{RunID: home, ObservationID: hidden}, nil, "observation_id must be an observation you can comment in"},
		{"a Home answer into an unknown thread", conversations.ShareInput{RunID: home, ThreadID: id(t, unknownID)}, conversations.ErrNotFound, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := w.svc.ShareRun(ctxAs(t, ed), ed, tc.in)
			_, previewErr := w.svc.PreviewShare(ctxAs(t, ed), ed, tc.in)
			var invalid *conversations.InvalidInputError
			switch {
			case tc.want != nil && (!errors.Is(err, tc.want) || !errors.Is(previewErr, tc.want)):
				t.Errorf("share = %v, preview = %v, want %v", err, previewErr, tc.want)
			case tc.want == nil && (!errors.As(err, &invalid) || invalid.Code != conversations.CodeWrongThread || invalid.Message != tc.code || previewErr == nil || previewErr.Error() != tc.code):
				t.Errorf("share = %v, preview = %v, want %q", err, previewErr, tc.code)
			}
		})
	}
	if n := w.count(t, `SELECT count(*) FROM thread_messages`); n != 2 {
		t.Errorf("messages = %d", n)
	}
}

func TestAHomeAnswerIsSharedIntoAnObservationThreadAndAQuestionAboutAnObservationOntoItsPage(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	obs := w.observation(t, ed, w.general, "Outage")

	home := w.chatAsk(t, ed, nil, nil)
	w.answered(t, ed, home, pgtype.UUID{}, nil)
	preview, err := w.svc.PreviewShare(ctxAs(t, ed), ed, conversations.ShareInput{RunID: home, ObservationID: obs})
	if err != nil || preview.OnThePage || preview.ThreadID.Valid || preview.Target.ID != obs {
		t.Fatalf("preview = %+v %v", preview, err)
	}
	shared, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: home, ObservationID: obs})
	if err != nil || shared.Thread.Target.Kind != conversations.KindObservation {
		t.Fatalf("shared = %+v %v", shared, err)
	}

	about := w.chatAsk(t, ed, nil, obs)
	w.answered(t, ed, about, pgtype.UUID{}, nil)
	preview, err = w.svc.PreviewShare(ctxAs(t, ed), ed, conversations.ShareInput{RunID: about})
	if err != nil || !preview.OnThePage || preview.ThreadID.String() != shared.Thread.ID {
		t.Fatalf("preview = %+v %v, want the page thread", preview, err)
	}
	onPage, err := w.svc.ShareRun(ctxAs(t, ed), ed, conversations.ShareInput{RunID: about})
	if err != nil || onPage.Thread.ID != shared.Thread.ID {
		t.Fatalf("on the page = %+v %v", onPage, err)
	}
	if n := w.count(t, `SELECT count(*) FROM run_answers WHERE agent_request_id = $1 AND observation_id = $2`, about, obs); n != 1 {
		t.Errorf("the answer was not shown on the page")
	}

	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/threads/"+shared.Thread.ID+"/share", ""), http.StatusNoContent)

	if n := w.count(t, `SELECT count(*) FROM run_answers WHERE agent_request_id = $1 AND observation_id IS NULL`, about); n != 1 {
		t.Errorf("the withdraw left the answer on the page")
	}
	if n := w.count(t, `SELECT count(*) FROM threads`); n != 0 {
		t.Errorf("threads = %d", n)
	}
}

func TestAnAnswerOnlyAdminsMayReadIsNotSharedWhereOthersRead(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ad := w.user(t, "ad", auth.RoleAdmin)
	w.user(t, "co", auth.RoleCommenter)
	board := w.dashboard(t, ad, w.general, "Checkout")
	th := w.open(t, "co", `{"target":"dashboard:`+board.String()+`","body":"Anyone?"}`)
	run := w.chatAsk(t, ad, board, nil)
	w.answered(t, ad, run, board, evidenceOn(t, "audit"))
	w.exec(t, `UPDATE runs SET read_restricted = true WHERE id = $1`, run)

	preview, err := w.svc.PreviewShare(ctxAs(t, ad), ad, conversations.ShareInput{RunID: run, ThreadID: id(t, th.Thread.ID)})

	if err != nil || preview.Restricted == nil {
		t.Fatalf("preview = %+v %v", preview, err)
	}
	r := preview.Restricted
	if !r.RunRead || !r.Refused || r.ReadersWithoutAccess != 1 || strings.Join(r.Datasources, ",") != "audit" || strings.Join(r.Evidence, ",") != "evidence-1" {
		t.Errorf("restricted = %+v", r)
	}
	var restricted *folders.RestrictedContentError
	if _, err := w.svc.ShareRun(ctxAs(t, ad), ad, conversations.ShareInput{RunID: run, ThreadID: id(t, th.Thread.ID)}); !errors.As(err, &restricted) || restricted.Datasource != "audit" {
		t.Errorf("share with evidence on audit = %v", err)
	}
	readOnly := w.chatAsk(t, ad, board, nil)
	w.answered(t, ad, readOnly, board, evidenceOn(t, "prom"))
	w.exec(t, `UPDATE runs SET read_restricted = true WHERE id = $1`, readOnly)
	if _, err := w.svc.ShareRun(ctxAs(t, ad), ad, conversations.ShareInput{RunID: readOnly, ThreadID: id(t, th.Thread.ID)}); !errors.Is(err, folders.ErrRestrictedAnswer) {
		t.Errorf("share of a run that read audit = %v, want ErrRestrictedAnswer", err)
	}
	vault := w.uuid(t, `INSERT INTO folders (workspace_id, title, admins_only) VALUES ('00000000-0000-0000-0000-000000000001', 'Vault', true) RETURNING id`)
	secret := w.dashboard(t, ad, vault, "Audit")
	inVault := w.chatAsk(t, ad, secret, nil)
	w.answered(t, ad, inVault, secret, evidenceOn(t, "audit"))
	if preview, err := w.svc.PreviewShare(ctxAs(t, ad), ad, conversations.ShareInput{RunID: inVault}); err != nil || preview.Restricted == nil || preview.Restricted.Refused || !preview.Restricted.RunRead {
		t.Errorf("preview into an Admins-only folder = %+v %v", preview, err)
	}
	if _, err := w.svc.ShareRun(ctxAs(t, ad), ad, conversations.ShareInput{RunID: inVault}); err != nil {
		t.Errorf("share into an Admins-only folder = %v", err)
	}
	if n := w.count(t, `SELECT count(*) FROM thread_messages WHERE thread_id = $1`, th.Thread.ID); n != 1 {
		t.Errorf("messages = %d", n)
	}
}
