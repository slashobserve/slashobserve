package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func observationIn(ctx context.Context, t *testing.T, q *dbsqlc.Queries, folder, by pgtype.UUID, title string) dbsqlc.Observation {
	t.Helper()
	row, err := q.CreateObservation(ctx, dbsqlc.CreateObservationParams{FolderID: folder, Title: title, CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada"})
	if err != nil {
		t.Fatalf("create observation %s: %v", title, err)
	}
	return row
}

func blockIn(ctx context.Context, q *dbsqlc.Queries, observation, by, snapshot pgtype.UUID, position int32) error {
	kind := "text"
	if snapshot.Valid {
		kind = "snapshot"
	}
	_, err := q.InsertBlock(ctx, dbsqlc.InsertBlockParams{ObservationID: observation, Kind: kind, State: "live", Position: position, Width: "full", Body: []byte(`{}`), SnapshotID: snapshot, CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada"})
	return err
}

func snapshotIn(ctx context.Context, q *dbsqlc.Queries, observation, by pgtype.UUID) (dbsqlc.Snapshot, error) {
	now := time.Now()
	return q.InsertSnapshot(ctx, dbsqlc.InsertSnapshotParams{
		ObservationID: observation, Panel: []byte(`{}`), Query: []byte(`[]`), Frames: []byte(`{}`),
		TimeFrom: pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}, TimeTo: pgtype.Timestamptz{Time: now, Valid: true},
		CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada", DatasourceUids: []string{},
	})
}

func findingIn(ctx context.Context, q *dbsqlc.Queries, by, dashboard, observation pgtype.UUID) error {
	now := time.Now()
	_, err := q.InsertFinding(ctx, dbsqlc.InsertFindingParams{
		DashboardID: dashboard, ObservationID: observation, Title: "Cause", Markdown: "text", Evidence: []byte(`[]`),
		TimeFrom: pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}, TimeTo: pgtype.Timestamptz{Time: now, Valid: true},
		CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada",
	})
	return err
}

func rcaIn(ctx context.Context, q *dbsqlc.Queries, observation, by pgtype.UUID, revision int32) (dbsqlc.ObservationRca, error) {
	return q.InsertRCA(ctx, dbsqlc.InsertRCAParams{ObservationID: observation, Revision: revision, Title: "RCA", ObservationState: "open", Content: []byte(`{}`), CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada"})
}

func TestObservationsAndFindingsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	annotationB, err := q.InsertAnnotation(w.b, dbsqlc.InsertAnnotationParams{DashboardID: boardB.ID, TimeFrom: pgtype.Timestamptz{Time: time.Now(), Valid: true}, Text: "deploy", Tags: []string{}})
	if err != nil {
		t.Fatal(err)
	}

	obsA := observationIn(w.a, t, q, opsA.ID, w.user, "Outage")
	obsB := observationIn(w.b, t, q, opsB.ID, w.user, "Outage")
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM observations WHERE id = $1`, obsB.ID); got != w.bID {
		t.Errorf("an observation created in workspace B landed in %s", got)
	}
	if _, err := q.ObservationByID(w.a, obsB.ID); err == nil {
		t.Error("workspace A reads workspace B's observation")
	}
	if n, err := q.DeleteObservation(w.a, obsB.ID); err != nil || n != 0 {
		t.Errorf("workspace A deleted %d of workspace B's observations, %v", n, err)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM observations`); n != 1 {
		t.Errorf("workspace A sees %d observations, want its own 1", n)
	}
	if _, err := q.CreateObservation(w.a, dbsqlc.CreateObservationParams{FolderID: opsB.ID, Title: "Stray", CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"}); sqlState(err) != foreignKeyViolation {
		t.Errorf("an observation of workspace A in workspace B's folder = %v, want a foreign key refusal", err)
	}

	if err := blockIn(w.b, q, obsB.ID, w.user, pgtype.UUID{}, 0); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM observation_blocks WHERE observation_id = $1`, obsB.ID); got != w.bID {
		t.Errorf("a block made in workspace B landed in %s", got)
	}
	if err := blockIn(w.a, q, obsB.ID, w.user, pgtype.UUID{}, 1); sqlState(err) != foreignKeyViolation {
		t.Errorf("a block from workspace A on workspace B's observation = %v, want a foreign key refusal", err)
	}
	snapshotB, err := snapshotIn(w.b, q, obsB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := snapshotIn(w.a, q, obsB.ID, w.user); sqlState(err) != foreignKeyViolation {
		t.Errorf("a snapshot from workspace A on workspace B's observation = %v, want a foreign key refusal", err)
	}
	if err := blockIn(w.a, q, obsA.ID, w.user, snapshotB.ID, 0); sqlState(err) != foreignKeyViolation {
		t.Errorf("a block of workspace A showing workspace B's snapshot = %v, want a foreign key refusal", err)
	}
	if err := blockIn(w.b, q, obsB.ID, w.user, snapshotB.ID, 2); err != nil {
		t.Errorf("workspace B shows its own snapshot: %v", err)
	}

	if err := findingIn(w.b, q, w.user, boardB.ID, obsB.ID); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM findings WHERE observation_id = $1`, obsB.ID); got != w.bID {
		t.Errorf("a finding saved in workspace B landed in %s", got)
	}
	if err := findingIn(w.a, q, w.user, boardA.ID, obsB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a finding from workspace A on workspace B's observation = %v, want a foreign key refusal", err)
	}
	if err := findingIn(w.a, q, w.user, boardB.ID, obsA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a finding from workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM findings`); n != 0 {
		t.Errorf("workspace A sees %d findings of workspace B", n)
	}

	if err := q.InsertObservationDashboard(w.a, dbsqlc.InsertObservationDashboardParams{ObservationID: obsA.ID, DashboardID: boardB.ID, CreatedByKind: "user", CreatedByID: w.user}); sqlState(err) != foreignKeyViolation {
		t.Errorf("an output of workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if err := q.InsertObservationDashboard(w.b, dbsqlc.InsertObservationDashboardParams{ObservationID: obsB.ID, DashboardID: boardB.ID, CreatedByKind: "user", CreatedByID: w.user}); err != nil {
		t.Errorf("workspace B records its own output: %v", err)
	}
	if err := q.InsertObservationPin(w.a, dbsqlc.InsertObservationPinParams{ObservationID: obsA.ID, DashboardID: boardA.ID, AnnotationID: annotationB.ID}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a pin of workspace A on workspace B's annotation = %v, want a foreign key refusal", err)
	}
	if err := q.InsertObservationPin(w.b, dbsqlc.InsertObservationPinParams{ObservationID: obsB.ID, DashboardID: boardB.ID, AnnotationID: annotationB.ID}); err != nil {
		t.Errorf("workspace B pins its own annotation: %v", err)
	}

	rcaB, err := rcaIn(w.b, q, obsB.ID, w.user, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rcaIn(w.a, q, obsB.ID, w.user, 2); sqlState(err) != foreignKeyViolation {
		t.Errorf("an RCA from workspace A on workspace B's observation = %v, want a foreign key refusal", err)
	}
	if _, err := q.CreateRCAPublicLink(w.a, dbsqlc.CreateRCAPublicLinkParams{RcaID: rcaB.ID, TokenHash: opaquetoken.Hash("pub_a"), DisplayPrefix: "pub_a", CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a public link of workspace A on workspace B's RCA = %v, want a foreign key refusal", err)
	}
	if _, err := q.CreatePublicLink(w.a, dbsqlc.CreatePublicLinkParams{DashboardID: boardB.ID, TokenHash: opaquetoken.Hash("pub_b"), DisplayPrefix: "pub_b", Variables: "frozen", Selections: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a public link of workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	hash := opaquetoken.Hash("pub_inb")
	if _, err := q.CreatePublicLink(w.b, dbsqlc.CreatePublicLinkParams{DashboardID: boardB.ID, TokenHash: hash, DisplayPrefix: "pub_inb", Variables: "frozen", Selections: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.PublicLinkWorkspace(w.a, hash); err == nil {
		t.Error("workspace A looks up workspace B's public link by its token")
	}
	if got, err := q.PublicLinkWorkspace(w.b, hash); err != nil || got.String() != w.bID {
		t.Errorf("workspace B finds its link's workspace as %v, %v, want %s", got, err, w.bID)
	}

	if n, err := q.DeleteObservation(w.b, obsB.ID); err != nil || n != 1 {
		t.Fatalf("workspace B deleted %d of its observations, %v", n, err)
	}
	for _, table := range []string{"observation_blocks", "snapshots", "observation_rcas", "observation_links", "findings"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, w.bID); n != 0 {
			t.Errorf("deleting the observation left %d rows in %s", n, table)
		}
	}
}

func TestEvidencePinsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	obsA := observationIn(w.a, t, q, opsA.ID, w.user, "Outage")
	obsB := observationIn(w.b, t, q, opsB.ID, w.user, "Outage")
	blockA, err := q.InsertBlock(w.a, dbsqlc.InsertBlockParams{ObservationID: obsA.ID, Kind: "text", State: "live", Width: "full", Body: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	blockB, err := q.InsertBlock(w.b, dbsqlc.InsertBlockParams{ObservationID: obsB.ID, Kind: "text", State: "live", Width: "full", Body: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	chatIn := func(workspaceID string) (chat, run pgtype.UUID) {
		chat = pgUUID(t, rawScalar[string](t, raw, `INSERT INTO chats (workspace_id, owner_kind, owner_id) VALUES ($1, 'user', $2) RETURNING id::text`, workspaceID, w.user))
		run = pgUUID(t, rawScalar[string](t, raw, `INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin) VALUES ($1, 'ask', 'ask', 'user', $2, 'Ada', 'person') RETURNING id::text`, workspaceID, w.user))
		return chat, run
	}
	chatA, runA := chatIn(w.aID)
	chatB, runB := chatIn(w.bID)

	pin := func(ctx context.Context, chat, run, observation, block pgtype.UUID) error {
		_, err := q.InsertEvidencePin(ctx, dbsqlc.InsertEvidencePinParams{ChatID: chat, AgentRequestID: run, EvidenceID: "e1", ObservationID: observation, BlockID: block, PinnedByID: w.user})
		return err
	}
	if err := pin(w.b, chatB, runB, obsB.ID, blockB.ID); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM evidence_pins`); got != w.bID {
		t.Errorf("a pin made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM evidence_pins`); n != 0 {
		t.Errorf("workspace A sees %d pins of workspace B", n)
	}
	if err := pin(w.a, chatA, runA, obsB.ID, blockB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a pin of workspace A on workspace B's block = %v, want a foreign key refusal", err)
	}
	if err := pin(w.a, chatA, runA, obsA.ID, blockB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a pin of workspace A naming workspace B's block = %v, want a foreign key refusal", err)
	}
	if err := pin(w.a, chatB, runA, obsA.ID, blockA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a pin of workspace A naming workspace B's chat = %v, want a foreign key refusal", err)
	}
	if err := pin(w.a, chatA, runB, obsA.ID, blockA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a pin of workspace A naming workspace B's run = %v, want a foreign key refusal", err)
	}
	if err := pin(w.a, chatA, runA, obsA.ID, blockA.ID); err != nil {
		t.Errorf("workspace A pins its own block: %v", err)
	}
}

func TestDeletingAnObservationKeepsItsRunAndMarksTheRunRestrictedInAnAdminsOnlyFolder(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	for _, in := range []struct {
		name        string
		ctx         context.Context
		workspaceID string
		owner       bool
	}{{"through the app role in workspace B", w.b, w.bID, false}, {"on the owner path", w.a, w.aID, true}} {
		ops := folderIn(in.ctx, t, q, "Admins "+in.name)
		raw.Exec(t, `UPDATE folders SET admins_only = true WHERE id = $1`, ops.ID)
		obs := observationIn(in.ctx, t, q, ops.ID, w.user, "Outage")
		run := rawScalar[string](t, raw, `INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin) VALUES ($1, 'investigate', 'ask', 'user', $2, 'Ada', 'person') RETURNING id::text`, in.workspaceID, w.user)
		raw.Exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body) VALUES ($1, $2, 1, 'block', 'observation', $3, '{}')`, in.workspaceID, run, obs.ID)

		remove := func(queries *dbsqlc.Queries, ctx context.Context) (int64, error) {
			return queries.DeleteObservation(ctx, obs.ID)
		}
		var n int64
		var err error
		if in.owner {
			err = raw.InOwnerTx(t.Context(), func(owner *dbsqlc.Queries) error {
				n, err = remove(owner, t.Context())
				return err
			})
		} else {
			n, err = remove(q, in.ctx)
		}
		if err != nil || n != 1 {
			t.Fatalf("deleting the observation %s removed %d rows, %v", in.name, n, err)
		}
		if got := rawScalar[bool](t, raw, `SELECT read_restricted FROM runs WHERE id = $1`, run); !got {
			t.Errorf("the run of an observation in an admins-only folder is not restricted after the delete %s", in.name)
		}
		if got := rawScalar[bool](t, raw, `SELECT observation_id IS NULL FROM run_rows WHERE id = $1`, run); !got {
			t.Errorf("the run still names the deleted observation %s", in.name)
		}
	}
}

func TestObservationsOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 32); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', $2, 1, 'user', $3, 'Ed', 'direct') RETURNING id::text`, workspace.DefaultID, general, user)
	annotation := rawScalar[string](t, raw, `INSERT INTO annotations (workspace_id, dashboard_id, time_from, text) VALUES ($1, $2, now(), 'deploy') RETURNING id::text`, workspace.DefaultID, dash)
	obs := rawScalar[string](t, raw, `INSERT INTO observations (folder_id, title, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 'Outage', 'user', $2, 'Ed') RETURNING id::text`, general, user)
	snapshot := rawScalar[string](t, raw, `INSERT INTO snapshots (observation_id, panel, query, frames, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, '{}', '[]', '{}', now() - interval '1 hour', now(), 'user', $2, 'Ed') RETURNING id::text`, obs, user)
	block := rawScalar[string](t, raw, `INSERT INTO observation_blocks (observation_id, kind, position, body, snapshot_id, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 'snapshot', 0, '{}', $2, 'user', $3, 'Ed') RETURNING id::text`, obs, snapshot, user)
	rca := rawScalar[string](t, raw, `INSERT INTO observation_rcas (observation_id, revision, title, observation_state, content, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 1, 'RCA', 'open', '{}', 'user', $2, 'Ed') RETURNING id::text`, obs, user)
	raw.Exec(t, `INSERT INTO observation_dashboards (observation_id, dashboard_id, created_by_kind, created_by_id) VALUES ($1, $2, 'user', $3)`, obs, dash, user)
	raw.Exec(t, `INSERT INTO observation_pins (observation_id, dashboard_id, annotation_id) VALUES ($1, $2, $3)`, obs, dash, annotation)
	raw.Exec(t, `INSERT INTO findings (dashboard_id, observation_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, $2, 'Cause', 'text', now() - interval '1 hour', now(), 'user', $3, 'Ed')`, dash, obs, user)
	raw.Exec(t, `INSERT INTO public_links (dashboard_id, token_hash, display_prefix, variables, created_by_kind, created_by_id) VALUES ($1, sha256('a'), 'pub_a', 'frozen', 'user', $2)`, dash, user)
	raw.Exec(t, `INSERT INTO public_links (rca_id, token_hash, display_prefix, variables, created_by_kind, created_by_id) VALUES ($1, sha256('b'), 'pub_b', 'frozen', 'user', $2)`, rca, user)
	chat := rawScalar[string](t, raw, `INSERT INTO chats (owner_kind, owner_id) VALUES ('user', $1) RETURNING id::text`, user)
	run := rawScalar[string](t, raw, `INSERT INTO agent_requests (prompt, intent, requested_by_kind, requested_by_id, requested_by_name, chat_id) VALUES ('why', 'ask', 'user', $1, 'Ed', $2) RETURNING id::text`, user, chat)
	raw.Exec(t, `INSERT INTO evidence_pins (chat_id, agent_request_id, evidence_id, observation_id, block_id, pinned_by_id) VALUES ($1, $2, 'e1', $3, $4, $5)`, chat, run, obs, block, user)
	tables := []string{"observations", "observation_blocks", "observation_dashboards", "observation_pins", "observation_rcas", "snapshots", "evidence_pins", "findings", "public_links"}
	quoted := "'" + strings.Join(tables, "', '") + "'"
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN (` + quoted + `)`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range tables {
		want := 1
		if table == "public_links" {
			want = 2
		}
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != want {
			t.Errorf("%s has %d rows in the one workspace, want %d", table, n, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('observations_updated_idx'::regclass)`); !strings.Contains(got, "(workspace_id, updated_at DESC, id DESC)") {
		t.Errorf("the observations listing index is %s, want it led by workspace_id", got)
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('findings_creator_idx'::regclass)`); !strings.Contains(got, "(workspace_id, created_by_id, created_at DESC, id DESC)") {
		t.Errorf("the findings creator index is %s, want it led by workspace_id", got)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if got, err := q.ObservationByID(ctx, pgUUID(t, obs)); err != nil || got.Title != "Outage" {
		t.Errorf("the one workspace reads its observation as %q, %v", got.Title, err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if _, err := q.ObservationByID(other, pgUUID(t, obs)); err == nil {
		t.Error("another workspace reads the observation")
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the upgrade")
	}
}

func TestTakingTheObservationMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	general := folderIn(w.a, t, q, "Kept")
	obsA := observationIn(w.a, t, q, general.ID, w.user, "Kept")
	if err := blockIn(w.a, q, obsA.ID, w.user, pgtype.UUID{}, 0); err != nil {
		t.Fatal(err)
	}
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	obsB := observationIn(w.b, t, q, opsB.ID, w.user, "Gone")
	if err := blockIn(w.b, q, obsB.ID, w.user, pgtype.UUID{}, 0); err != nil {
		t.Fatal(err)
	}
	if err := findingIn(w.b, q, w.user, boardB.ID, obsB.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreatePublicLink(w.b, dbsqlc.CreatePublicLinkParams{DashboardID: boardB.ID, TokenHash: opaquetoken.Hash("pub_gone"), DisplayPrefix: "pub_gone", Variables: "frozen", Selections: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"}); err != nil {
		t.Fatal(err)
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, 32); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM observations`); n != 1 {
		t.Errorf("%d observations after the way back, want only the default workspace's", n)
	}
	for table, want := range map[string]int{"observation_blocks": 1, "findings": 0, "public_links": 0} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	for index, want := range map[string]string{"observations_updated_idx": "(updated_at DESC, id DESC)", "findings_creator_idx": "(created_by_id, created_at DESC, id DESC)"} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s after the way back is %s, want %s", index, got, want)
		}
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"access_requests", "activity", "agent_request_builds", "agent_requests", "audit_events", "chat_queued_turns", "chats", "evidence_pins", "findings", "inbox_cursors", "inbox_item_states", "oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "observation_blocks", "observation_dashboards", "observation_pins", "observation_rcas", "observations", "proposal_revisions", "proposals", "public_links", "run_sessions", "run_tokens", "snapshots", "thread_mentions", "thread_messages", "thread_reads", "threads", "user_invites"}) {
		t.Errorf("after the way back: %s", problem)
	}
}
