package conversations_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
)

const homesTheMapDoesNotName = `SELECT count(*) FROM (
	(SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_id_map EXCEPT SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_homes)
	UNION ALL
	(SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_homes EXCEPT SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_id_map)
) differing`

func TestEveryThreadTheServiceOpensIsTheHomeThatThreadHomesFinds(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	obs := w.observation(t, ed, w.general, "Outage")
	for _, target := range []string{
		`"target":"dashboard:` + board.String() + `","body":"on the board"`,
		`"target":"dashboard:` + board.String() + `","version":1,"panel_id":"note","body":"on a panel"`,
		`"target":"annotation:` + w.annotation(t, ed, board).String() + `","body":"on a note"`,
		`"target":"proposal:` + w.proposal(t, ed, board).String() + `","body":"on a proposal"`,
		`"target":"observation:` + obs.String() + `","body":"on the page"`,
	} {
		thread := w.open(t, "ed", `{`+target+`}`).Thread.ID
		w.reply(t, "ed", thread, `{"body":"a reply"}`)
	}
	if n := w.count(t, `SELECT count(*) FROM thread_id_map`); n != 5 {
		t.Fatalf("%d threads are mapped, want the 5 that were opened", n)
	}
	if n := w.count(t, homesTheMapDoesNotName); n != 0 {
		t.Errorf("thread_homes and thread_id_map differ on %d rows after the service opened and answered the threads", n)
	}
}
