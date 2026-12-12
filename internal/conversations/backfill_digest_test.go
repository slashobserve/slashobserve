package conversations_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func TestTheDigestBackfillWritesWhatTheRunWritesForTheHardCases(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	multibyte := strings.Repeat("日本語🙂", 40)
	root := func(thread string) string {
		return w.text(t, `SELECT message_id::text FROM thread_id_map WHERE thread_id = $1`, thread)
	}

	for _, tc := range []struct {
		name  string
		body  string
		setup func(thread string, run pgtype.UUID)
	}{
		{"a root and an answer of multibyte text cut at 200 bytes", "@observe " + multibyte, func(_ string, run pgtype.UUID) {
			w.saveAnswer(t, run, ed, multibyte, multibyte)
		}},
		{"more than twenty refs, with and without a parent", "@observe why", func(thread string, _ pgtype.UUID) {
			var refs []string
			for i := range 25 {
				parent := ""
				if i%2 == 0 {
					parent = fmt.Sprintf(`, "parent_id": "%s"`, board)
				}
				refs = append(refs, fmt.Sprintf(`{"kind": "panel", "id": "p%d"%s}`, i, parent))
			}
			w.exec(t, `UPDATE messages SET refs = $2::jsonb WHERE id = $1`, root(thread), `{"objects": [`+strings.Join(refs, ",")+`]}`)
		}},
		{"a saved version of a dashboard", "@observe change it", func(_ string, run pgtype.UUID) {
			w.exec(t, `UPDATE runs SET dashboard_id = $2 WHERE id = $1`, run, board)
			w.exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, ref_version, body) SELECT workspace_id, id, 1, 'version', 'dashboard', $2::uuid, 2, '{}' FROM runs WHERE id = $1`, run, board)
		}},
		{"a resolved root", "@observe why", func(thread string, _ pgtype.UUID) {
			wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+thread+"/resolve", ""), http.StatusOK)
		}},
		{"a root of a dashboard conversation", "@observe why", func(thread string, _ pgtype.UUID) {
			if got := w.text(t, `SELECT c.subject_kind FROM conversations c JOIN thread_id_map mp ON mp.conversation_id = c.id WHERE mp.thread_id = $1`, thread); got != "dashboard" {
				t.Errorf("subject kind = %q", got)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			thread, run := w.asked(t, "ed", board, tc.body)
			tc.setup(thread, run)
			w.exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, run)

			w.ended(t, run)

			w.backfillMatches(t, root(thread))
		})
	}
}

func TestTheDigestBackfillReadsTheLatestOfSeveralEndedRuns(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	thread, first := w.asked(t, "ed", board, "@observe why")
	second := id(t, w.reply(t, "ed", thread, `{"body":"and since when?"}`).Message.Run.ID)
	w.exec(t, `UPDATE runs SET state = 'failed', failure_code = 'internal', finished_at = now() - interval '1 hour' WHERE id = $1`, first)
	w.exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, second)
	w.saveAnswer(t, second, ed, "Since the deploy", "The deploy")
	w.ended(t, first)
	w.ended(t, second)

	if d := w.digestOf(t, thread); d.Run == nil || d.Run.ID != second.String() {
		t.Fatalf("digest = %+v, want the second run", d)
	}
	w.backfillMatches(t, w.text(t, `SELECT message_id::text FROM thread_id_map WHERE thread_id = $1`, thread))
}

func TestTheDigestBackfillLeavesARootWithOnlyARunningRunAndAnExistingDigestAlone(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	running, _ := w.asked(t, "ed", board, "@observe still running")
	kept, keptRun := w.asked(t, "ed", board, "@observe already digested")
	ended, endedRun := w.asked(t, "ed", board, "@observe ended")
	w.exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1 OR id = $2`, keptRun, endedRun)
	w.ended(t, keptRun)
	w.ended(t, endedRun)
	rootOf := func(thread string) string {
		return w.text(t, `SELECT message_id::text FROM thread_id_map WHERE thread_id = $1`, thread)
	}
	w.exec(t, `UPDATE messages SET digest = '{"v":1,"root":"written by hand"}' WHERE id = $1`, rootOf(kept))
	w.exec(t, `UPDATE messages SET digest = NULL WHERE id = $1`, rootOf(ended))

	w.runBackfill(t)

	if got := w.text(t, `SELECT coalesce(digest::text, 'none') FROM messages WHERE id = $1`, rootOf(running)); got != "none" {
		t.Errorf("a root whose run is still running got the digest %s", got)
	}
	if got := w.text(t, `SELECT digest ->> 'root' FROM messages WHERE id = $1`, rootOf(kept)); got != "written by hand" {
		t.Errorf("a digest already written was replaced by %q", got)
	}
	if got := w.text(t, `SELECT coalesce(digest::text, 'none') FROM messages WHERE id = $1`, rootOf(ended)); got == "none" {
		t.Error("an ended run's root got no digest")
	}
}
