package revisions

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func (w *world) sharedChatOf(dash pgtype.UUID) pgtype.UUID {
	w.t.Helper()
	var chat pgtype.UUID
	err := w.d.SQLDB(w.t).QueryRowContext(w.t.Context(), `SELECT id FROM conversations WHERE dashboard_id = $1 AND visibility = 'shared'`, dash).Scan(&chat)
	if err != nil {
		w.t.Fatal(err)
	}
	return chat
}

func (w *world) inThread(dash, root pgtype.UUID, by auth.Principal) Run {
	w.t.Helper()
	run, err := w.svc.Submit(w.t.Context(), EnqueueParams{DashboardID: dash, ThreadMessageID: root, Prompt: "Add a panel", BaseVersion: 1, By: by, Trigger: "mention"})
	if err != nil {
		w.t.Fatal(err)
	}
	w.d.Exec(w.t, `UPDATE runs SET conversation_id = $1, thread_id = $2 WHERE id = $3`, w.sharedChatOf(dash), root, run.ID)
	return run
}

func (w *world) resolve(root pgtype.UUID, by auth.Principal) {
	w.t.Helper()
	w.d.Exec(w.t, `UPDATE messages SET resolved_at = now(), resolved_by_kind = 'user', resolved_by_id = $2, resolved_by_name = $3 WHERE id = $1`, root, mustUUID(w.t, by.ID), by.Name)
}

func (w *world) author(chat pgtype.UUID, kind string, id uuid.UUID, name string) pgtype.UUID {
	w.t.Helper()
	var message pgtype.UUID
	err := w.d.SQLDB(w.t).QueryRowContext(w.t.Context(), `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, $3, $4, 'hello') RETURNING id`, chat, kind, id, name).Scan(&message)
	if err != nil {
		w.t.Fatal(err)
	}
	return message
}

func (w *world) reply(chat, root pgtype.UUID, by auth.Principal) {
	w.t.Helper()
	w.d.Exec(w.t, `INSERT INTO messages (workspace_id, conversation_id, thread_id, author_kind, author_id, author_name, body)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, 'user', $3, $4, 'reply')`, chat, root, mustUUID(w.t, by.ID), by.Name)
}

func (w *world) sharedChats(p auth.Principal, query string) []map[string]any {
	w.t.Helper()
	raw := w.want(p, http.MethodGet, "/chats?visibility=shared"+query, nil, http.StatusOK)["chats"].([]any)
	out := make([]map[string]any, len(raw))
	for i, c := range raw {
		out[i] = c.(map[string]any)
	}
	return out
}

func threadsOf(t *testing.T, chat map[string]any) map[string]any {
	t.Helper()
	return chat["threads"].(map[string]any)
}

func TestAChatListCountsItsThreadsByState(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleCommenter)
	checkout, payments := w.dashboard("Checkout", pgtype.UUID{}), w.dashboard("Payments", pgtype.UUID{})

	w.threadMessage(checkout, ada)
	resolved, finished, queued := w.threadMessage(checkout, ada), w.threadMessage(checkout, ada), w.threadMessage(checkout, ada)
	w.resolve(resolved, ada)
	done := w.inThread(checkout, finished, ada)
	w.d.Exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, done.ID)
	w.inThread(checkout, queued, ada)

	running := w.threadMessage(payments, ada)
	started := w.inThread(payments, running, ada)
	w.d.Exec(t, `UPDATE runs SET state = 'running', started_at = clock_timestamp(), session = '{"attempt": 1, "live": {"cost_usd": 3}}', attempt = 1 WHERE id = $1`, started.ID)

	byDashboard := map[string]map[string]any{}
	for _, chat := range w.sharedChats(ada, "") {
		byDashboard[chat["dashboard_title"].(string)] = chat
	}
	want := map[string]map[string]any{
		"Checkout": {"total": 4.0, "running": 1.0, "open": 3.0, "resolved": 1.0},
		"Payments": {"total": 1.0, "running": 1.0, "open": 1.0, "resolved": 0.0},
	}
	if len(byDashboard) != len(want) {
		t.Fatalf("listed %d shared chats: %v", len(byDashboard), byDashboard)
	}
	for title, counts := range want {
		got := threadsOf(t, byDashboard[title])
		for key, n := range counts {
			if got[key] != n {
				t.Errorf("%s threads.%s = %v, want %v (%v)", title, key, got[key], n, got)
			}
		}
	}
}

func TestAPrivateChatCountsOnlyTheTurnsThatBecameThreads(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	opened := w.want(ada, http.MethodPost, "/chats", map[string]any{"subject": map[string]any{"kind": "home"}}, http.StatusCreated)
	if got := threadsOf(t, opened); got["total"] != 0.0 || got["running"] != 0.0 || got["open"] != 0.0 || got["resolved"] != 0.0 {
		t.Errorf("an empty chat counts %v", got)
	}
	if got, ok := opened["participants"].([]any); !ok || len(got) != 0 {
		t.Errorf("an empty chat lists participants %v", opened["participants"])
	}

	started := w.start(ada, map[string]any{"prompt": "Why is checkout slow?"})
	chat := started["chat_id"].(string)
	chatID, me := mustUUID(t, chat), uuid.MustParse(ada.ID)
	counts := func() map[string]any {
		t.Helper()
		return threadsOf(t, w.want(ada, http.MethodGet, "/chats/"+chat, nil, http.StatusOK)["chat"].(map[string]any))
	}
	if got := counts(); got["total"] != 1.0 || got["running"] != 1.0 || got["open"] != 1.0 {
		t.Errorf("the first turn is a running thread, got %v", got)
	}

	w.author(chatID, "user", me, "Ada")
	if got := counts(); got["total"] != 1.0 {
		t.Errorf("a message with no reply and no run is no thread, got %v", got)
	}
	root := w.author(chatID, "user", me, "Ada")
	w.reply(chatID, root, ada)
	w.d.Exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, mustUUID(t, started["id"].(string)))
	for name, shown := range map[string]map[string]any{
		"list":   w.want(ada, http.MethodGet, "/chats", nil, http.StatusOK)["chats"].([]any)[0].(map[string]any),
		"detail": w.want(ada, http.MethodGet, "/chats/"+chat, nil, http.StatusOK)["chat"].(map[string]any),
	} {
		got := threadsOf(t, shown)
		if got["total"] != 2.0 || got["open"] != 2.0 || got["resolved"] != 0.0 || got["running"] != 0.0 {
			t.Errorf("%s: a turn with a reply joins the finished one, got %v", name, got)
		}
	}
}

func TestAChatListsUpToFiveDistinctAuthorsEarliestFirst(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleCommenter)
	dash := w.dashboard("Checkout", pgtype.UUID{})
	w.threadMessage(dash, ada)
	chat := w.sharedChatOf(dash)

	agent := uuid.New()
	w.author(chat, "agent", agent, "Observer")
	for _, name := range []string{"Bea", "Cy", "Dee", "Eli"} {
		w.author(chat, "user", uuid.New(), name)
	}
	w.author(chat, "user", uuid.MustParse(ada.ID), "Ada Lovelace")
	w.d.Exec(t, `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body, state)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 'user', $2, 'Queued', 'later', 'queued')`, chat, uuid.New())

	listed := w.sharedChats(ada, "")
	if len(listed) != 1 {
		t.Fatalf("listed %v", listed)
	}
	participants := listed[0]["participants"].([]any)
	if len(participants) != maxChatParticipants {
		t.Fatalf("participants = %v", participants)
	}
	var names []string
	for _, p := range participants {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	if names[0] != "Ada Lovelace" || names[1] != "Observer" || names[2] != "Bea" || names[4] != "Dee" {
		t.Errorf("order and last-written name = %v", names)
	}
	first, second := participants[0].(map[string]any), participants[1].(map[string]any)
	if first["kind"] != "user" || first["id"] != ada.ID || first["tint"] == nil {
		t.Errorf("a person = %v", first)
	}
	if second["kind"] != "agent" || second["id"] != agent.String() || second["tint"] != nil {
		t.Errorf("an agent = %v", second)
	}
}

func TestAChatListFiltersByWhatTheChatIsAbout(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleCommenter)
	checkout, payments := w.dashboard("Checkout", pgtype.UUID{}), w.dashboard("Payments", pgtype.UUID{})
	w.threadMessage(checkout, ada)
	w.threadMessage(payments, ada)
	w.start(ada, map[string]any{"prompt": "Why is checkout slow?"})

	count := func(query string) int {
		return len(w.want(ada, http.MethodGet, "/chats"+query, nil, http.StatusOK)["chats"].([]any))
	}
	checkoutID, paymentsID := uuid.UUID(checkout.Bytes).String(), uuid.UUID(payments.Bytes).String()
	cases := map[string]int{
		"?visibility=shared":                                 2,
		"?visibility=shared&subject=dashboard":               2,
		"?visibility=shared&subject=dashboard:" + checkoutID: 1,
		"?visibility=shared&subject=dashboard:" + paymentsID: 1,
		"?visibility=shared&subject=observation":             0,
		"?subject=home":                                      1,
	}
	for query, want := range cases {
		if got := count(query); got != want {
			t.Errorf("GET /chats%s listed %d, want %d", query, got, want)
		}
	}
}

func TestAPersonTintIsTheOneTheWebDerivesFromTheID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		kind string
		id   string
		want int
	}{
		{"user", "e3c85218-b35f-43a4-9e67-ec2baf17d4c4", 1},
		{"user", "00000000-0000-0000-0000-000000000001", 2},
	}
	for _, tc := range tests {
		got := personTint(tc.kind, tc.id)
		if got == nil || *got != tc.want {
			t.Errorf("personTint(%s, %s) = %v, want %d", tc.kind, tc.id, got, tc.want)
		}
	}
	for _, kind := range []string{"service_account", "agent"} {
		if got := personTint(kind, "e3c85218-b35f-43a4-9e67-ec2baf17d4c4"); got != nil {
			t.Errorf("personTint(%s) = %d, want none", kind, *got)
		}
	}
}
