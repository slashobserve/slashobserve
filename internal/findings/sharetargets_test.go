package findings_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
)

func (r rig) chatQuestion(t *testing.T, by auth.Principal, dashboard pgtype.UUID) pgtype.UUID {
	t.Helper()
	var raw string
	if err := r.db.SQLDB(t).QueryRowContext(reading(t.Context()), `WITH chat AS (
  INSERT INTO chats (owner_kind, owner_id) VALUES ($1, $2::uuid) RETURNING id)
INSERT INTO agent_requests (intent, kind, prompt, requested_by_kind, requested_by_id, requested_by_name, chat_id, dashboard_id, context_from, context_to)
SELECT 'ask', CASE WHEN $5::uuid IS NULL THEN 'build' ELSE 'investigate' END, 'why', $1, $2::uuid, $3, chat.id, $5, $4::timestamptz - interval '1 hour', $4::timestamptz FROM chat RETURNING id::text`,
		string(by.Kind), by.ID, by.Name, windowTo, dashboard).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return mustUUID(t, raw)
}

func (r rig) observationIn(t *testing.T, folder pgtype.UUID, title string) string {
	t.Helper()
	var raw string
	if err := r.db.SQLDB(t).QueryRowContext(reading(t.Context()), `INSERT INTO observations (folder_id, title, created_by_kind, created_by_id, created_by_name)
VALUES ($1, $2, 'user', $3::uuid, 'Seed') RETURNING id::text`, folder, title, editor.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestShareTargetsListOnlyObservationsTheRequesterCanCommentInAndSayWhichRefuse(t *testing.T) {
	r := newRig(t)
	r.observationIn(t, r.general(t), "Checkout errors")
	r.observationIn(t, foldertest.Restricted(t, r.db, "Payroll", payrollGroup), "Payroll run")
	resolved := r.observationIn(t, r.general(t), "Old outage")
	r.db.Exec(t, `UPDATE observations SET state = 'resolved', summary = 's', resolved_at = now() WHERE id = $1::uuid`, resolved)
	adminsOnly := r.observationIn(t, foldertest.AdminsOnly(t, r.db, "Audit"), "Audit review")

	run := r.chatQuestion(t, admin, pgtype.UUID{})
	r.save(t, admin, findings.SaveInput{AgentRequestID: run})
	if _, err := r.service.ShareTargets(reading(t.Context()), admin, run, findings.TargetQuery{Limit: 10}); !errors.Is(err, findings.ErrNoAnswerToShare) {
		t.Fatalf("a running question: err = %v, want no answer", err)
	}
	r.db.Exec(t, `UPDATE agent_requests SET state = 'succeeded', status = 'succeeded', result_kind = 'observation', finished_at = now() WHERE id = $1`, run)

	if _, err := r.service.ShareTargets(reading(t.Context()), editor, run, findings.TargetQuery{Limit: 10}); !errors.Is(err, findings.ErrNotFound) {
		t.Fatalf("another person: err = %v, want not found", err)
	}
	got, err := r.service.ShareTargets(reading(t.Context()), admin, run, findings.TargetQuery{State: "open", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got.Restricted != nil || len(got.Targets) != 3 {
		t.Fatalf("targets = %+v restricted %+v, want the three open observations an Admin can comment in", got.Targets, got.Restricted)
	}
	for _, target := range got.Targets {
		if target.ID == resolved || target.Refused {
			t.Fatalf("target %+v", target)
		}
	}

	r.db.Exec(t, `UPDATE agent_requests SET read_restricted = true WHERE id = $1`, run)
	got, err = r.service.ShareTargets(reading(t.Context()), admin, run, findings.TargetQuery{State: "open", Limit: 10})
	if err != nil || got.Restricted == nil || !got.Restricted.RunRead {
		t.Fatalf("restricted run: %+v, %v", got, err)
	}
	for _, target := range got.Targets {
		if target.Refused != (target.ID != adminsOnly) {
			t.Errorf("%s refused = %v, want refused everywhere but where only Admins read", target.Title, target.Refused)
		}
	}
	body := findings.ShareTargetsJSONOf(got)
	if body.Restricted == nil || body.Restricted.Code != "restricted_answer" || body.NextCursor != nil {
		t.Fatalf("body = %+v", body)
	}
}

func TestShareTargetsRefuseAQuestionAboutADashboard(t *testing.T) {
	r := newRig(t)
	run := r.request(t, editor, r.open)
	if _, err := r.service.ShareTargets(reading(t.Context()), editor, run, findings.TargetQuery{Limit: 10}); !errors.Is(err, findings.ErrNotShareable) {
		t.Fatalf("a question outside a chat: err = %v, want not shareable", err)
	}
	run = r.chatQuestion(t, editor, r.open)
	if _, err := r.service.ShareTargets(reading(t.Context()), editor, run, findings.TargetQuery{Limit: 10}); !errors.Is(err, findings.ErrSharedOnSubject) {
		t.Fatalf("a chat question about a dashboard: err = %v, want shared on its subject", err)
	}
}
