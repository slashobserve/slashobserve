package findings_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
)

func TestShareTargetsListObservationsTheRequesterMayCommentOn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin := w.user(t, "admin", auth.RoleAdmin)
	vi := w.user(t, "vi", auth.RoleViewer)
	co := w.user(t, "co", auth.RoleCommenter)
	run := w.chatRun(t, co)
	w.save(t, co, findings.SaveInput{AgentRequestID: run})
	viewerRun := w.chatRun(t, vi)
	w.save(t, vi, findings.SaveInput{AgentRequestID: viewerRun})
	w.observation(t, admin, w.general, "Checkout down")
	w.observation(t, admin, foldertest.Restricted(t, w.db, "Secret", "sre"), "Hidden incident")
	resolved := w.observation(t, admin, w.general, "Old checkout")
	w.exec(t, `UPDATE observations SET state = 'resolved', resolved_at = now(), summary = 'fixed' WHERE id = $1`, resolved)

	got := decode[findings.ShareTargetsJSON](t, w.api.do(t, "co", "GET", "/api/v1/observe/"+run.String()+"/share-targets?state=open&q=checkout"))

	if len(got.Targets) != 1 || got.Targets[0].Title != "Checkout down" || got.Targets[0].Refused || got.Targets[0].FolderID != w.general.String() ||
		got.Targets[0].State != "open" || got.NextCursor != nil || got.Restricted != nil {
		t.Errorf("targets = %+v", got)
	}
	if got := decode[findings.ShareTargetsJSON](t, w.api.do(t, "vi", "GET", "/api/v1/observe/"+viewerRun.String()+"/share-targets")); len(got.Targets) != 0 {
		t.Errorf("a viewer got targets %+v", got.Targets)
	}
}

func TestShareTargetsOfAnAnswerThatReadAdminOnlyDataAreRefusedOutsideAdminsOnlyFolders(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin := w.user(t, "admin", auth.RoleAdmin)
	run := w.chatRun(t, admin)
	w.save(t, admin, findings.SaveInput{AgentRequestID: run})
	w.exec(t, `UPDATE agent_requests SET read_restricted = true WHERE id = $1`, run)
	w.observation(t, admin, w.general, "Open")
	w.observation(t, admin, foldertest.AdminsOnly(t, w.db, "Admins"), "Kept")

	got := decode[findings.ShareTargetsJSON](t, w.api.do(t, "admin", "GET", "/api/v1/observe/"+run.String()+"/share-targets?limit=5"))

	refused := map[string]bool{}
	for _, target := range got.Targets {
		refused[target.Title] = target.Refused
	}
	if len(refused) != 2 || !refused["Open"] || refused["Kept"] {
		t.Errorf("refused = %v", refused)
	}
	if r := got.Restricted; r == nil || r.Code != "restricted_answer" || !r.RunRead || len(r.Evidence) != 0 {
		t.Errorf("restricted = %+v", got.Restricted)
	}
}

func TestShareTargetsAreRefusedForAnswersThatCannotBeShared(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	w.user(t, "other", auth.RoleViewer)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Board")

	answered := w.chatRun(t, vi)
	w.save(t, vi, findings.SaveInput{AgentRequestID: answered})
	unanswered := w.chatRun(t, vi)
	running := w.chatRun(t, vi)
	w.exec(t, `UPDATE agent_requests SET state = 'running', status = 'running' WHERE id = $1`, running)
	notInChat := w.run(t, vi, nil)
	onDashboard := w.chatRun(t, vi)
	w.exec(t, `UPDATE agent_requests SET dashboard_id = $1, kind = 'investigate' WHERE id = $2`, board, onDashboard)
	shared := w.chatRun(t, vi)
	obs := w.observation(t, ed, w.general, "Thread home")
	thread := w.uuid(t, `INSERT INTO threads (workspace_id, observation_id) VALUES ('00000000-0000-0000-0000-000000000001', $1) RETURNING id`, obs)
	message := w.uuid(t, `INSERT INTO thread_messages (workspace_id, thread_id, body, author_kind, author_id, author_name) VALUES ('00000000-0000-0000-0000-000000000001', $1, 'see', 'user', $2, 'vi') RETURNING id`, thread, vi.ID)
	w.exec(t, `UPDATE agent_requests SET thread_message_id = $1 WHERE id = $2`, message, shared)

	for _, tc := range []struct {
		name, as, run, query string
		status               int
		code, msg            string
	}{
		{"an unknown state", "vi", answered.String(), "?state=closed", 400, "invalid_request", "state must be open or resolved"},
		{"a long query", "vi", answered.String(), "?q=" + strings.Repeat("a", 201), 400, "invalid_request", "q takes at most 200 characters"},
		{"a bad limit", "vi", answered.String(), "?limit=500", 400, "invalid_request", ""},
		{"a bad cursor", "vi", answered.String(), "?cursor=nope", 400, "invalid_request", "cursor is not valid"},
		{"a bad id", "vi", "nope", "", 400, "invalid_request", ""},
		{"an unknown run", "vi", unknownID, "", 404, "not_found", "finding not found"},
		{"someone else's run", "other", answered.String(), "", 404, "not_found", "finding not found"},
		{"a run outside a chat", "vi", notInChat.String(), "", 409, "not_shareable", findings.ErrNotShareable.Error()},
		{"a run already shared", "vi", shared.String(), "", 409, "already_shared", findings.ErrAlreadyShared.Error()},
		{"a run on a dashboard", "vi", onDashboard.String(), "", 409, "not_shareable", findings.ErrSharedOnSubject.Error()},
		{"a running run", "vi", running.String(), "", 409, "no_answer", findings.ErrNoAnswerToShare.Error()},
		{"a run that saved no answer", "vi", unanswered.String(), "", 409, "no_answer", findings.ErrNoAnswerToShare.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, w.api.do(t, tc.as, "GET", "/api/v1/observe/"+tc.run+"/share-targets"+tc.query), tc.status, tc.code, tc.msg)
		})
	}
}

func TestShareTargetJSONNamesWhatIsRestricted(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		restricted *findings.ShareRestriction
		want       string
	}{
		{"none", nil, ""},
		{"the run read Admin-only data", &findings.ShareRestriction{RunRead: true}, "restricted_answer"},
		{"evidence reads Admin-only data", &findings.ShareRestriction{Evidence: []string{"evidence-2"}, Datasources: []string{"audit"}}, "restricted_content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := findings.ShareTargetsJSONOf(findings.ShareTargets{Targets: []findings.ShareTarget{{ObservationTarget: findings.ObservationTarget{ID: "o", Title: "T", UpdatedAt: from}, Refused: true}}, Next: "n", Restricted: tc.restricted})
			if len(got.Targets) != 1 || got.Targets[0].UpdatedAt != "2026-11-20T10:00:00Z" || !got.Targets[0].Refused || *got.NextCursor != "n" {
				t.Errorf("targets = %+v", got)
			}
			code := ""
			if got.Restricted != nil {
				code = got.Restricted.Code
			}
			if code != tc.want {
				t.Errorf("code = %q, want %q", code, tc.want)
			}
		})
	}
}

func TestASharePreviewListsWhatIsSharedAndNeverShared(t *testing.T) {
	t.Parallel()
	panels := evidence(t, 2)
	f := findings.Finding{
		ID: "f1", Title: "Checkout", Markdown: "# Pods ran out of memory\nmore", From: from, To: to, AsOf: &to, Evidence: panels,
		Windows:  map[string]findings.Window{"evidence-2": {From: from.Add(-to.Sub(from)), To: to}},
		Claims:   []findings.Claim{{Text: "Errors at 12%", Figures: []findings.Figure{{Text: "12%", Value: 12}}}},
		Coverage: findings.Coverage{Checked: []string{"prom"}, Names: map[string]string{"prom": "Prometheus"}},
	}
	for _, tc := range []struct {
		name       string
		restricted *findings.ShareRestriction
		code       string
	}{
		{"unrestricted", nil, ""},
		{"restricted answer", &findings.ShareRestriction{RunRead: true, Refused: true, ReadersWithoutAccess: 3}, "restricted_answer"},
		{"restricted content", &findings.ShareRestriction{Evidence: []string{"evidence-1"}}, "restricted_content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := findings.SharePreviewJSONOf(f, findings.SharePreview{RunID: "r", Question: "why", Datasources: map[string][]string{"evidence-1": {"prom"}}, Restricted: tc.restricted})
			if got.FindingID != "f1" || got.Shared.Lead != "Pods ran out of memory" || len(got.Shared.Evidence) != 2 || got.Shared.Evidence[0].Datasources[0] != "prom" ||
				got.Shared.Evidence[1].From != "2026-11-20T09:00:00Z" || *got.AsOf != "2026-11-20T11:00:00Z" || *got.Shared.CheckedDatasources[0].Name != "Prometheus" ||
				strings.Join(got.NotShared, ",") != "chat,steps,ledger,unverified,usage" {
				t.Errorf("preview = %+v", got)
			}
			code := ""
			if got.Restricted != nil {
				code = got.Restricted.Code
			}
			if code != tc.code {
				t.Errorf("code = %q, want %q", code, tc.code)
			}
		})
	}
}
