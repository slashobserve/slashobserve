package transcript

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/objects"
	"github.com/slashobserve/slashobserve/internal/origin"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type buildEnv struct {
	*causeEnv
	ada     auth.Principal
	folder  pgtype.UUID
	builder *Builder
}

func newBuildEnv(t *testing.T) *buildEnv {
	t.Helper()
	e := &buildEnv{causeEnv: newCauseEnv(t)}
	var id, folder string
	mustScan(t, e.d, &id, `WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('test', 'Ada', 'ada@example.com', 'Ada', 'editor') RETURNING id, role),
m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT $1, id, role FROM u) SELECT id::text FROM u`, workspaceID)
	e.ada = auth.Principal{Kind: auth.KindUser, ID: id, Name: "Ada", Role: auth.RoleEditor}
	mustScan(t, e.d, &folder, `SELECT folder_ids[1]::text FROM agents WHERE id = $1`, e.agent)
	e.folder = parse(t, folder)
	cards := objects.New(
		shelf{name: "saved_agent", cards: map[string]objects.Card{e.agent: {Title: "Latency watcher", Text: "Saved agent, version 3."}}},
		shelf{name: "dashboard", cards: map[string]objects.Card{"d1": {Title: "Checkout latency", Text: "Version 14."}}},
	)
	e.builder = &Builder{Cards: cards, Log: activity.NewStore(e.d.DB, folders.NewAccess(e.d.DB)), Access: folders.NewAccess(e.d.DB), Now: func() time.Time { return at(30) }}
	return e
}

func (e *buildEnv) wake(t *testing.T, body, digest string, minute int, refs string) pgtype.UUID {
	t.Helper()
	id := e.post(t, chatMessage{kind: "wake", body: body, digest: digest, at: at(minute)})
	var firing string
	mustScan(t, e.d, &firing, `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, fired_at, outcome, summary, hop, message_id)
VALUES ($1, $2, $3, 'rule', $4, 'woke', $5, 0, $6) RETURNING id::text`, workspaceID, e.agent, e.trigger, at(minute), body, id.String())
	if refs != "" {
		if _, err := e.d.SQLDB(t).ExecContext(t.Context(), `UPDATE messages SET refs = replace($2, '$firing', $3)::jsonb WHERE id = $1`, id.String(), refs, firing); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (e *buildEnv) source(t *testing.T, own pgtype.UUID) Source {
	return Source{
		RunID: "11111111-1111-4111-8111-111111111111", Kind: "investigate", Intent: "ask", Finish: ResultAnswer,
		ConversationID: e.conversationID(t), ThreadID: own, MessageID: own, AgentID: parseAgent(e.agent),
		TriggerID: parseAgent(e.trigger), CreatedAt: at(20), AgentFolders: []pgtype.UUID{e.folder}, Scoped: true, Requester: e.ada,
	}
}

func parseAgent(id string) pgtype.UUID {
	var out pgtype.UUID
	_ = out.Scan(id)
	return out
}

func (e *buildEnv) changed(t *testing.T, title string) {
	t.Helper()
	var dash pgtype.UUID
	if err := e.d.SQLDB(t).QueryRowContext(t.Context(), `INSERT INTO dashboards (workspace_id, folder_id, title, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
VALUES ($1, $2, $3, 1, 'user', $4, 'Ada', 'direct') RETURNING id`, workspaceID, e.folder, title, e.ada.ID).Scan(&dash); err != nil {
		t.Fatal(err)
	}
	by := actor.Of(e.ada, origin.Origin{Kind: origin.Web}, "")
	(&changesEnv{}).append(t, e.d.DB, activity.Entry{Type: activity.TypeDashboardVersionCreated, TargetID: dash, Owner: activity.OnDashboard(dash), Actor: by, Data: map[string]any{"title": title}})
}

func TestBuildAssemblesASavedAgentWakeFromEveryLayer(t *testing.T) {
	e := newBuildEnv(t)
	e.wake(t, "rule fired once", `{"v":1,"root":"rule fired once","run":{"id":"r1","state":"succeeded","result_kind":"answer"},"answer":{"title":"cart deploy"}}`, 1, "")
	quiet := e.wake(t, "rule fired twice", "", 2, "")
	own := e.wake(t, "p99_latency for checkout > 800 (now 1.2)", "", 20,
		`{"wake":{"firing_id":"$firing","trigger_kind":"rule","hop":0},"objects":[{"kind":"dashboard","id":"d1"},{"kind":"dashboard","id":"gone"}]}`)
	e.post(t, chatMessage{kind: "message", body: "Ada asks: is it the cart?", thread: own.String(), at: at(19)})
	e.changed(t, "Checkout latency")

	in, err := e.builder.Build(t.Context(), e.d.Queries(), e.source(t, own))
	if err != nil {
		t.Fatal(err)
	}
	if in.Version != Version || in.Run.Place.ChatID != e.conversation || in.Run.Place.ThreadID == nil || *in.Run.Place.ThreadID != own.String() || in.Run.Place.MessageID != own.String() {
		t.Errorf("run = %+v", in.Run)
	}
	if in.Finish != (Finish{Result: ResultAnswer, Tool: EndTool}) {
		t.Errorf("finish = %+v", in.Finish)
	}
	if d := in.Layers.Definition; d.Kind != KindSavedAgent || d.Name != "Latency watcher" || !strings.Contains(d.Scope, "Payments") {
		t.Errorf("definition = %+v", d)
	}
	if s := in.Layers.Subject; s == nil || s.Kind != "saved_agent" || s.ID != e.agent || s.Title != "Latency watcher" {
		t.Errorf("subject = %+v", s)
	}
	if c := in.Layers.Cause; c.Kind != "wake" || c.Wake == nil || c.Wake.Value != "1.2" {
		t.Errorf("cause = %+v", c)
	}
	if len(in.Layers.Thread) != 1 || in.Layers.Thread[0].Body != "Ada asks: is it the cart?" {
		t.Errorf("thread = %+v", in.Layers.Thread)
	}
	if len(in.Layers.Chat.Digests) != 1 || in.Layers.Chat.Digests[0].Title != "cart deploy" {
		t.Errorf("chat digests = %+v", in.Layers.Chat.Digests)
	}
	if ids := threadIDs(in.Layers.Siblings); fmt.Sprint(ids) != fmt.Sprint([]string{quiet.String()}) {
		t.Errorf("siblings = %v, want only the wake the chat layer does not already hold", ids)
	}
	if len(in.Layers.References) != 1 || in.Layers.References[0].ID != "d1" || in.LeftOut.References != 1 {
		t.Errorf("references = %+v, left out %d", in.Layers.References, in.LeftOut.References)
	}
	if len(in.Layers.Changes) != 1 || !strings.Contains(in.Layers.Changes[0], "Checkout latency") || in.Seen == (activity.Position{}) {
		t.Errorf("changes = %v, seen %+v", in.Layers.Changes, in.Seen)
	}

	if _, err := e.d.SQLDB(t).ExecContext(t.Context(), `UPDATE agents SET seen_xid = $2::text::xid8, seen_seq = $3 WHERE id = $1`,
		e.agent, fmt.Sprint(in.Seen.Xid()), in.Seen.Seq()); err != nil {
		t.Fatal(err)
	}
	again, err := e.builder.Build(t.Context(), e.d.Queries(), e.source(t, own))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Layers.Changes) != 0 {
		t.Errorf("a second run saw %v again", again.Layers.Changes)
	}
}

func threadIDs(ds []Digest) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.ThreadID
	}
	return out
}

func TestBuildReadsTheObserversBookmarkFromItsChat(t *testing.T) {
	e := newBuildEnv(t)
	observer := e.agentRow(t, `SELECT id::text FROM agents WHERE builtin AND owner_id IS NULL AND workspace_id = $1`, workspaceID)
	var home string
	mustScan(t, e.d, &home, `INSERT INTO conversations (workspace_id, subject_kind, visibility, owner_kind, owner_id)
VALUES ($1, 'home', 'private', 'user', $2) RETURNING id::text`, workspaceID, e.ada.ID)
	ask := e.postIn(t, home, chatMessage{kind: "message", body: "is checkout slow?", at: at(20)})
	e.changed(t, "Checkout latency")
	if _, err := e.d.SQLDB(t).ExecContext(t.Context(), `UPDATE conversations SET seen_xid = pg_current_xact_id(), seen_seq = 1 << 40 WHERE id = $1`, home); err != nil {
		t.Fatal(err)
	}
	src := Source{
		RunID: "22222222-2222-4222-8222-222222222222", Kind: "ask", Intent: "ask", Finish: ResultAnswer,
		ConversationID: parse(t, home), MessageID: ask, AgentID: observer, CreatedAt: at(20), Requester: e.ada,
	}

	in, err := e.builder.Build(t.Context(), e.d.Queries(), src)
	if err != nil {
		t.Fatal(err)
	}
	if in.Layers.Definition.Kind != KindObserver || !strings.HasPrefix(in.Layers.Definition.Scope, "Ada can read") {
		t.Errorf("definition = %+v", in.Layers.Definition)
	}
	if in.Run.Place.ThreadID != nil || in.Layers.Subject != nil || in.LeftOut.Subject != 0 {
		t.Errorf("an inline Home ask = %+v, subject %+v", in.Run.Place, in.Layers.Subject)
	}
	if len(in.Layers.Changes) != 0 {
		t.Errorf("the chat's bookmark is past every change, yet it saw %v", in.Layers.Changes)
	}

	src.AgentID = pgtype.UUID{}
	in, err = e.builder.Build(t.Context(), e.d.Queries(), src)
	if err != nil || in.Layers.Definition.Kind != KindObserver || in.Layers.Definition.Name != "Observer" {
		t.Errorf("a run with no agent row = %+v, %v", in.Layers.Definition, err)
	}
}

func TestBuildRefusesARunWithNoChat(t *testing.T) {
	t.Parallel()
	b := &Builder{}
	if _, err := b.Build(context.Background(), nil, Source{}); !errors.Is(err, ErrNoPlace) {
		t.Errorf("err = %v", err)
	}
}

type failingLevels struct{}

func (failingLevels) Levels(context.Context, auth.Principal) (folders.Levels, error) {
	return folders.Levels{}, errRead
}

func TestBuildFailsWhenTheRequestersFoldersCannotBeRead(t *testing.T) {
	t.Parallel()
	b := &Builder{Access: failingLevels{}}
	if _, err := b.Build(context.Background(), nil, Source{ConversationID: pgtype.UUID{Valid: true}}); !errors.Is(err, errRead) {
		t.Errorf("err = %v", err)
	}
}

func TestSourceOfNamesWhatTheRunMustSave(t *testing.T) {
	t.Parallel()
	trigger, folder := "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444"
	cases := []struct {
		req  revisions.Request
		want string
	}{
		{revisions.Request{Intent: revisions.IntentAsk}, ResultAnswer},
		{revisions.Request{Intent: revisions.IntentApply, Source: revisions.SourceObserve}, ResultVersion},
		{revisions.Request{Intent: revisions.IntentApply, Source: revisions.SourcePrompt}, ResultProposal},
	}
	for _, c := range cases {
		if got := SourceOf(revisions.Run{}, c.req).Finish; got != c.want {
			t.Errorf("%+v finishes with %q, want %q", c.req, got, c.want)
		}
	}
	run := revisions.Run{ID: parseAgent(trigger), RunKind: "investigate", Intent: "ask"}
	src := SourceOf(run, revisions.Request{RequestedBy: dana, SavedAgent: &revisions.AgentScope{TriggerID: trigger, FolderIDs: []string{folder, "nope"}}})
	if !src.Scoped || src.TriggerID != parseAgent(trigger) || !slices.Equal(src.AgentFolders, []pgtype.UUID{parseAgent(folder)}) || src.Requester.ID != dana.ID || src.RunID != trigger {
		t.Errorf("source = %+v", src)
	}
}

type faultyReads struct {
	Reads
	fail string
}

func (f faultyReads) GetDefinitionAgent(ctx context.Context, id pgtype.UUID) (dbsqlc.GetDefinitionAgentRow, error) {
	if f.fail == "definition" {
		return dbsqlc.GetDefinitionAgentRow{}, errRead
	}
	return f.Reads.GetDefinitionAgent(ctx, id)
}

func (f faultyReads) GetCauseMessage(ctx context.Context, id pgtype.UUID) (dbsqlc.GetCauseMessageRow, error) {
	if f.fail == "cause" {
		return dbsqlc.GetCauseMessageRow{}, errRead
	}
	return f.Reads.GetCauseMessage(ctx, id)
}

func (f faultyReads) GetTranscriptSubject(ctx context.Context, id pgtype.UUID) (dbsqlc.GetTranscriptSubjectRow, error) {
	if f.fail == "subject" {
		return dbsqlc.GetTranscriptSubjectRow{}, errRead
	}
	return f.Reads.GetTranscriptSubject(ctx, id)
}

func (f faultyReads) ListThreadLayerMessages(ctx context.Context, arg dbsqlc.ListThreadLayerMessagesParams) ([]dbsqlc.ListThreadLayerMessagesRow, error) {
	if f.fail == "thread" {
		return nil, errRead
	}
	return f.Reads.ListThreadLayerMessages(ctx, arg)
}

func (f faultyReads) ListChatLayerDigests(ctx context.Context, arg dbsqlc.ListChatLayerDigestsParams) ([]dbsqlc.ListChatLayerDigestsRow, error) {
	if f.fail == "chat" {
		return nil, errRead
	}
	return f.Reads.ListChatLayerDigests(ctx, arg)
}

func (f faultyReads) GetSiblingChat(ctx context.Context, id pgtype.UUID) (dbsqlc.GetSiblingChatRow, error) {
	if f.fail == "siblings" {
		return dbsqlc.GetSiblingChatRow{}, errRead
	}
	return f.Reads.GetSiblingChat(ctx, id)
}

func (f faultyReads) GetAgentBookmark(ctx context.Context, id pgtype.UUID) (dbsqlc.GetAgentBookmarkRow, error) {
	if f.fail == "bookmark" {
		return dbsqlc.GetAgentBookmarkRow{}, errRead
	}
	return f.Reads.GetAgentBookmark(ctx, id)
}

func TestAFailedReadOfAnyLayerFailsTheBuild(t *testing.T) {
	e := newBuildEnv(t)
	own := e.wake(t, "rule fired", "", 20, `{"objects":[{"kind":"dashboard","id":"d1"}]}`)
	for _, fail := range []string{"definition", "cause", "subject", "thread", "chat", "siblings", "bookmark"} {
		if _, err := e.builder.Build(t.Context(), faultyReads{Reads: e.d.Queries(), fail: fail}, e.source(t, own)); !errors.Is(err, errRead) {
			t.Errorf("a failed %s read: %v", fail, err)
		}
	}
	for _, kind := range []string{"saved_agent", "dashboard"} {
		b := *e.builder
		b.Cards = objects.New(shelf{name: "saved_agent", err: map[bool]error{true: errRead}[kind == "saved_agent"], cards: map[string]objects.Card{e.agent: {Title: "w"}}},
			shelf{name: "dashboard", err: errRead})
		if _, err := b.Build(t.Context(), e.d.Queries(), e.source(t, own)); !errors.Is(err, errRead) {
			t.Errorf("a failed %s card: %v", kind, err)
		}
	}
	src := e.source(t, own)
	src.Requester.ID = "not a uuid"
	b := *e.builder
	b.Access = okLevels{}
	if _, err := b.Build(t.Context(), e.d.Queries(), src); err == nil {
		t.Error("a requester with no audience built a run input")
	}
	b.Log = nil
	if in, err := b.Build(t.Context(), e.d.Queries(), src); err != nil || len(in.Layers.Changes) != 0 {
		t.Errorf("with no activity log: %v, %v", in.Layers.Changes, err)
	}
}

type okLevels struct{}

func (okLevels) Levels(context.Context, auth.Principal) (folders.Levels, error) {
	return folders.Levels{}, nil
}
