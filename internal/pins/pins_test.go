package pins

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

var (
	ada   = auth.Principal{Kind: auth.KindUser, ID: "11111111-1111-4111-8111-111111111111", Name: "Ada", Role: auth.RoleEditor}
	bob   = auth.Principal{Kind: auth.KindUser, ID: "22222222-2222-4222-8222-222222222222", Name: "Bob", Role: auth.RoleEditor}
	admin = auth.Principal{Kind: auth.KindUser, ID: "33333333-3333-4333-8333-333333333333", Name: "Ida", Role: auth.RoleAdmin}
)

type rig struct {
	db      *dbtest.Database
	service *Service
}

func newRig(t *testing.T) rig {
	t.Helper()
	d := dbtest.New(t)
	d.Exec(t, `INSERT INTO users (id, oidc_issuer, oidc_subject, email, name) VALUES
		($1, 'https://idp', 'ada', 'ada@example.com', 'Ada'),
		($2, 'https://idp', 'bob', 'bob@example.com', 'Bob'),
		($3, 'https://idp', 'ida', 'ida@example.com', 'Ida')`, ada.ID, bob.ID, admin.ID)
	return rig{db: d, service: New(d.DB, folders.NewAccess(d.DB))}
}

func (r rig) id(t *testing.T, query string, args ...any) pgtype.UUID {
	t.Helper()
	var raw string
	if err := r.db.SQLDB(t).QueryRowContext(t.Context(), query, args...).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	id, err := db.ParseUUID(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type answer struct{ chat, run pgtype.UUID }

func (r rig) answer(t *testing.T, by auth.Principal) answer {
	t.Helper()
	chat := r.id(t, `INSERT INTO chats (owner_kind, owner_id) VALUES ('user', $1::uuid) RETURNING id::text`, by.ID)
	run := r.id(t, `INSERT INTO agent_requests (intent, prompt, requested_by_kind, requested_by_id, requested_by_name, chat_id) VALUES ('ask', 'checkout errors', 'user', $1::uuid, $2, $3::uuid) RETURNING id::text`, by.ID, by.Name, chat.String())
	r.db.Exec(t, `INSERT INTO findings (agent_request_id, title, markdown, evidence, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ($1::uuid, 'Checkout errors', 'The gateway fails.', '[{"id":"evidence-1","type":"timeseries","title":"Checkout 5xx"}]', now() - interval '1 hour', now(), 'user', $2::uuid, $3)`, run.String(), by.ID, by.Name)
	return answer{chat: chat, run: run}
}

func (r rig) folder(t *testing.T, title string) pgtype.UUID {
	t.Helper()
	return r.id(t, `INSERT INTO folders (title) VALUES ($1) RETURNING id::text`, title)
}

func (r rig) dashboard(t *testing.T, title string, folder pgtype.UUID, author auth.Principal) pgtype.UUID {
	t.Helper()
	id := r.id(t, `INSERT INTO dashboards (title, latest_version, created_by_kind, created_by_id, created_by_name, created_via, folder_id) VALUES ($1, 1, 'user', $2::uuid, $3, 'direct', $4::uuid) RETURNING id::text`, title, author.ID, author.Name, folder.String())
	r.db.Exec(t, `INSERT INTO dashboard_versions (dashboard_id, version, spec, summary, author_kind, author_id, author_name) VALUES ($1::uuid, 1, '{"panels":[]}', 'first', 'user', $2::uuid, $3)`, id.String(), author.ID, author.Name)
	return id
}

func (r rig) observation(t *testing.T, title string, folder pgtype.UUID) pgtype.UUID {
	t.Helper()
	return r.id(t, `INSERT INTO observations (folder_id, title, created_by_kind, created_by_id, created_by_name) VALUES ($1::uuid, $2, 'user', $3::uuid, 'Bob') RETURNING id::text`, folder.String(), title, bob.ID)
}

func (r rig) block(t *testing.T, observation pgtype.UUID, kind, state string, by auth.Principal) pgtype.UUID {
	t.Helper()
	return r.id(t, `INSERT INTO observation_blocks (observation_id, kind, state, position, body, created_by_kind, created_by_id, created_by_name)
		VALUES ($1::uuid, $2, $3, (SELECT count(*) FROM observation_blocks WHERE observation_id = $1::uuid), '{}', 'user', $4::uuid, $5) RETURNING id::text`, observation.String(), kind, state, by.ID, by.Name)
}

func (r rig) general(t *testing.T) pgtype.UUID {
	t.Helper()
	return r.id(t, `SELECT general_folder_id()::text`)
}

func (r rig) titles(t *testing.T, by auth.Principal, chat pgtype.UUID) []string {
	t.Helper()
	pins, err := r.service.List(t.Context(), by, chat)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	out := make([]string, 0, len(pins))
	for _, p := range pins {
		out = append(out, p.Target.Kind+" "+p.Target.Title)
	}
	return out
}

func onDashboard(a answer, dashboard pgtype.UUID, version int32) Input {
	return Input{RequestID: a.run, EvidenceID: "evidence-1", DashboardID: dashboard, Version: version}
}

func onBlock(a answer, observation, block pgtype.UUID) Input {
	return Input{RequestID: a.run, EvidenceID: "evidence-1", ObservationID: observation, BlockID: block}
}

func TestAPinRecordsWhereThePersonAddedTheEvidenceAndTheChatListsIt(t *testing.T) {
	r := newRig(t)
	a := r.answer(t, ada)
	dash := r.dashboard(t, "Checkout overview", r.general(t), ada)
	obs := r.observation(t, "Checkout errors after 20:41", r.general(t))
	block := r.block(t, obs, "panel", "live", ada)

	pin, err := r.service.Pin(t.Context(), ada, a.chat, onDashboard(a, dash, 1))
	if err != nil {
		t.Fatalf("pin to dashboard: %v", err)
	}
	if pin.Target.Title != "Checkout overview" || pin.Target.Version != 1 || pin.PinnedBy.Name != "Ada" || pin.RequestID != a.run.String() {
		t.Fatalf("pin = %+v", pin)
	}
	if _, err := r.service.Pin(t.Context(), ada, a.chat, onBlock(a, obs, block)); err != nil {
		t.Fatalf("pin to observation: %v", err)
	}

	want := []string{"dashboard Checkout overview", "observation Checkout errors after 20:41"}
	if got := r.titles(t, ada, a.chat); !slices.Equal(got, want) {
		t.Fatalf("ada lists %v, want %v", got, want)
	}
	if got := r.titles(t, admin, a.chat); !slices.Equal(got, want) {
		t.Fatalf("an Admin lists %v, want %v", got, want)
	}
	pins, err := r.service.List(t.Context(), ada, a.chat)
	if err != nil {
		t.Fatal(err)
	}
	if pins[1].Target.BlockID != block || pins[1].EvidenceID != "evidence-1" || pins[1].PinnedBy.ID != ada.ID {
		t.Fatalf("observation pin = %+v", pins[1])
	}
}

func TestAPinNeedsTheRequestersOwnChatRunAndEvidence(t *testing.T) {
	r := newRig(t)
	a := r.answer(t, ada)
	other := r.answer(t, ada)
	dash := r.dashboard(t, "Checkout overview", r.general(t), ada)

	cases := []struct {
		name string
		by   auth.Principal
		chat pgtype.UUID
		in   Input
	}{
		{"someone else's chat", bob, a.chat, onDashboard(a, dash, 1)},
		{"an Admin reading the chat", admin, a.chat, onDashboard(a, dash, 1)},
		{"a run of another chat", ada, other.chat, onDashboard(a, dash, 1)},
		{"evidence the answer does not hold", ada, a.chat, Input{RequestID: a.run, EvidenceID: "evidence-2", DashboardID: dash, Version: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := r.service.Pin(t.Context(), tc.by, tc.chat, tc.in); !errors.Is(err, ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}

	r.db.Exec(t, `UPDATE chats SET archived_at = now() WHERE id = $1`, a.chat.String())
	if _, err := r.service.Pin(t.Context(), ada, a.chat, onDashboard(a, dash, 1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("archived chat: err = %v, want ErrNotFound", err)
	}
	if _, err := r.service.List(t.Context(), ada, a.chat); !errors.Is(err, ErrNotFound) {
		t.Fatalf("listing an archived chat: err = %v, want ErrNotFound", err)
	}
}

func TestAPinNeedsAVersionOrBlockThePersonAddedWhereTheyCanSee(t *testing.T) {
	r := newRig(t)
	a := r.answer(t, ada)
	general := r.general(t)
	bobs := r.dashboard(t, "Payments", general, bob)
	hidden := r.folder(t, "Secret")
	r.db.Exec(t, `INSERT INTO folder_permissions (folder_id, group_name, level) VALUES ($1, 'secret-team', 'view')`, hidden.String())
	unseen := r.dashboard(t, "Hidden", hidden, ada)
	obs := r.observation(t, "Checkout errors", general)
	elsewhere := r.observation(t, "Other", general)
	text := r.block(t, obs, "text", "live", ada)
	bobsBlock := r.block(t, obs, "panel", "live", bob)
	misplaced := r.block(t, elsewhere, "panel", "live", ada)

	cases := []struct {
		name string
		in   Input
	}{
		{"a version someone else saved", onDashboard(a, bobs, 1)},
		{"a version that does not exist", onDashboard(a, bobs, 2)},
		{"a dashboard the person cannot view", onDashboard(a, unseen, 1)},
		{"a text block", onBlock(a, obs, text)},
		{"a block someone else added", onBlock(a, obs, bobsBlock)},
		{"a block of another observation", onBlock(a, obs, misplaced)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := r.service.Pin(t.Context(), ada, a.chat, tc.in); !errors.Is(err, ErrTargetNotFound) {
				t.Fatalf("err = %v, want ErrTargetNotFound", err)
			}
		})
	}
	if got := r.titles(t, ada, a.chat); len(got) != 0 {
		t.Fatalf("refused pins were recorded: %v", got)
	}
}

func TestThePinnedListShowsOnlyTargetsTheReaderCanView(t *testing.T) {
	r := newRig(t)
	a := r.answer(t, ada)
	general := r.general(t)
	later := r.folder(t, "Payments team")
	dash := r.dashboard(t, "Checkout overview", later, ada)
	obs := r.observation(t, "Checkout errors", general)
	requested := r.block(t, obs, "panel", "requested", ada)

	for _, in := range []Input{onDashboard(a, dash, 1), onBlock(a, obs, requested)} {
		if _, err := r.service.Pin(t.Context(), ada, a.chat, in); err != nil {
			t.Fatalf("pin: %v", err)
		}
	}
	both := []string{"dashboard Checkout overview", "observation Checkout errors"}
	if got := r.titles(t, ada, a.chat); !slices.Equal(got, both) {
		t.Fatalf("ada lists %v, want %v", got, both)
	}

	r.db.Exec(t, `INSERT INTO folder_permissions (folder_id, group_name, level) VALUES ($1, 'payments', 'view')`, later.String())
	if got, want := r.titles(t, ada, a.chat), []string{"observation Checkout errors"}; !slices.Equal(got, want) {
		t.Fatalf("after the folder is restricted ada lists %v, want %v", got, want)
	}
	if got := r.titles(t, admin, a.chat); !slices.Equal(got, both) {
		t.Fatalf("an Admin lists %v, want %v", got, both)
	}
	if _, err := r.service.List(t.Context(), bob, a.chat); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob listing ada's chat: err = %v, want ErrNotFound", err)
	}

	r.db.Exec(t, `DELETE FROM observation_blocks WHERE id = $1`, requested.String())
	if got := r.titles(t, admin, a.chat); !slices.Equal(got, []string{"dashboard Checkout overview"}) {
		t.Fatalf("after the block is removed an Admin lists %v", got)
	}
}

func TestInputTargetNamesOneDashboardVersionOrOneBlock(t *testing.T) {
	run := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	dash := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	obs := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}
	block := pgtype.UUID{Bytes: [16]byte{4}, Valid: true}
	long := string(make([]rune, 201))
	cases := []struct {
		name string
		in   Input
		want string
	}{
		{"dashboard", Input{RequestID: run, EvidenceID: "evidence-1", DashboardID: dash, Version: 3}, KindDashboard},
		{"observation", Input{RequestID: run, EvidenceID: "evidence-1", ObservationID: obs, BlockID: block}, KindObservation},
		{"no run", Input{EvidenceID: "evidence-1", DashboardID: dash, Version: 3}, ""},
		{"no evidence", Input{RequestID: run, DashboardID: dash, Version: 3}, ""},
		{"evidence id too long", Input{RequestID: run, EvidenceID: long, DashboardID: dash, Version: 3}, ""},
		{"no target", Input{RequestID: run, EvidenceID: "evidence-1"}, ""},
		{"both targets", Input{RequestID: run, EvidenceID: "evidence-1", DashboardID: dash, Version: 3, ObservationID: obs, BlockID: block}, ""},
		{"dashboard without version", Input{RequestID: run, EvidenceID: "evidence-1", DashboardID: dash}, ""},
		{"dashboard with a block", Input{RequestID: run, EvidenceID: "evidence-1", DashboardID: dash, Version: 3, BlockID: block}, ""},
		{"observation without block", Input{RequestID: run, EvidenceID: "evidence-1", ObservationID: obs}, ""},
		{"observation with a version", Input{RequestID: run, EvidenceID: "evidence-1", ObservationID: obs, BlockID: block, Version: 1}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, err := tc.in.Target()
			if tc.want == "" {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("err = %v, want ErrInvalid", err)
				}
				return
			}
			if err != nil || target.Kind != tc.want {
				t.Fatalf("target = %+v, err = %v, want %s", target, err, tc.want)
			}
		})
	}
}
