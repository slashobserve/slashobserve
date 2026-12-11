package transcript

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/objects"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

var ErrNoPlace = errors.New("the run answers in no chat")

type Reads interface {
	CauseReads
	ThreadReads
	SiblingReads
	DefinitionReads
	GetTranscriptSubject(ctx context.Context, id pgtype.UUID) (dbsqlc.GetTranscriptSubjectRow, error)
	GetAgentBookmark(ctx context.Context, id pgtype.UUID) (dbsqlc.GetAgentBookmarkRow, error)
	GetConversationBookmark(ctx context.Context, id pgtype.UUID) (dbsqlc.GetConversationBookmarkRow, error)
}

type Levels interface {
	Levels(ctx context.Context, p auth.Principal) (folders.Levels, error)
}

type Builder struct {
	Cards  Cards
	Log    *activity.Store
	Access Levels
	Now    func() time.Time
}

// Source is what a run's input is built from: where the run answers, what started it and whose scope it reads in.
type Source struct {
	RunID          string
	Kind           string
	Intent         string
	Finish         string
	ConversationID pgtype.UUID
	ThreadID       pgtype.UUID
	MessageID      pgtype.UUID
	AgentID        pgtype.UUID
	TriggerID      pgtype.UUID
	CreatedAt      time.Time
	ObservationID  string
	ThreadAsk      bool
	ContinueNote   string
	AgentFolders   []pgtype.UUID
	Scoped         bool
	Requester      auth.Principal
}

func SourceOf(run revisions.Run, req revisions.Request) Source {
	s := Source{
		RunID: uuidText(run.ID), Kind: run.RunKind, Intent: run.Intent, Finish: finishOf(req),
		ConversationID: run.ConversationID, ThreadID: run.ThreadID, MessageID: run.MessageID, AgentID: run.AgentID,
		CreatedAt: run.CreatedAt.Time, ObservationID: req.ObservationID, ThreadAsk: req.ThreadAsk, ContinueNote: req.ContinueNote,
		Requester: req.RequestedBy,
	}
	if agent := req.SavedAgent; agent != nil {
		s.Scoped = true
		s.TriggerID, _ = db.ParseUUID(agent.TriggerID)
		for _, f := range agent.FolderIDs {
			if id, err := db.ParseUUID(f); err == nil {
				s.AgentFolders = append(s.AgentFolders, id)
			}
		}
	}
	return s
}

func finishOf(req revisions.Request) string {
	switch {
	case req.Intent == revisions.IntentApply && req.Source == revisions.SourceObserve:
		return ResultVersion
	case req.Intent == revisions.IntentApply:
		return ResultProposal
	}
	return ResultAnswer
}

func (b *Builder) Build(ctx context.Context, q Reads, src Source) (RunInput, error) {
	if !src.ConversationID.Valid {
		return RunInput{}, ErrNoPlace
	}
	reader := readerOf(ctx)
	levels, err := b.Access.Levels(ctx, src.Requester)
	if err != nil {
		return RunInput{}, fmt.Errorf("read the requester's folders: %w", err)
	}
	in := RunInput{
		Version: Version,
		Run:     Run{ID: src.RunID, Kind: src.Kind, Intent: src.Intent, Place: placeOf(src)},
		Layers:  Layers{Thread: []Message{}, Siblings: []Digest{}, References: []Card{}, Changes: []string{}},
		Finish:  Finish{Result: src.Finish, Tool: EndTool},
	}
	if err := b.definition(ctx, q, src, levels, reader, &in); err != nil {
		return RunInput{}, err
	}
	cause, err := ReadCause(ctx, q, CauseRequest{MessageID: src.MessageID, ObservationID: src.ObservationID, ThreadAsk: src.ThreadAsk, ContinueNote: src.ContinueNote})
	if err != nil {
		return RunInput{}, err
	}
	in.Layers.Cause = cause
	view := View{Reader: reader}
	if src.ObservationID != "" {
		view.About = append(view.About, src.ObservationID)
	}
	for _, f := range src.AgentFolders {
		view.WriteFolders = append(view.WriteFolders, uuidText(f))
	}
	ref, err := subjectRef(ctx, q, src.ConversationID)
	if err != nil {
		return RunInput{}, err
	}
	in.Layers.Subject, in.LeftOut.Subject, err = Subject(ctx, b.Cards, src.Requester, ref, view)
	if err != nil {
		return RunInput{}, fmt.Errorf("read the subject card: %w", err)
	}
	if ref.ID != "" {
		view.About = append(view.About, ref.ID)
	}
	if err := b.place(ctx, q, src, cause, &in); err != nil {
		return RunInput{}, err
	}
	in.Layers.References, in.LeftOut.References, err = References(ctx, b.Cards, src.Requester, cause.Refs, in.Layers.Subject, view)
	if err != nil {
		return RunInput{}, fmt.Errorf("read the reference cards: %w", err)
	}
	if err := b.changes(ctx, q, src, levels, &in); err != nil {
		return RunInput{}, err
	}
	return Fit(in, DefaultTotal), nil
}

func readerOf(ctx context.Context) objects.Reader {
	access, inRun := datasource.AccessFrom(ctx)
	return objects.Reader{InRun: inRun, Everyone: access.Audience == datasource.AudienceEveryone, ReadsAdmins: inRun && access.Reads(datasource.AudienceAdmins)}
}

func placeOf(src Source) Place {
	p := Place{ChatID: uuidText(src.ConversationID)}
	if src.ThreadID.Valid {
		id := uuidText(src.ThreadID)
		p.ThreadID = &id
	}
	if src.MessageID.Valid {
		p.MessageID = uuidText(src.MessageID)
	}
	return p
}

func (b *Builder) definition(ctx context.Context, q Reads, src Source, levels folders.Levels, reader objects.Reader, in *RunInput) error {
	var names []FolderName
	for _, f := range levels.Folders() {
		names = append(names, FolderName{Name: f.Title, AdminsOnly: f.AdminsOnly})
	}
	if !src.AgentID.Valid {
		in.Layers.Definition, in.LeftOut.Definition = BuildDefinition(DefinitionInput{Kind: KindObserver, Name: "Observer", Reads: src.Requester.Name, Folders: names}, reader)
		return nil
	}
	def, left, err := ReadDefinition(ctx, q, src.AgentID, src.Requester.Name, names, reader)
	in.Layers.Definition, in.LeftOut.Definition = def, left
	return err
}

func subjectRef(ctx context.Context, q Reads, conversation pgtype.UUID) (objects.Ref, error) {
	row, err := q.GetTranscriptSubject(ctx, conversation)
	if err != nil {
		return objects.Ref{}, fmt.Errorf("read the run's subject: %w", err)
	}
	if !row.SubjectID.Valid {
		return objects.Ref{}, nil
	}
	kind := row.SubjectKind
	if kind == "agent" {
		kind = "saved_agent"
	}
	return objects.Ref{Kind: kind, ID: uuidText(row.SubjectID)}, nil
}

func (b *Builder) place(ctx context.Context, q Reads, src Source, cause Cause, in *RunInput) error {
	before := cause.Message.CreatedAt
	if before.IsZero() {
		before = src.CreatedAt
	}
	place := PlaceRequest{ConversationID: src.ConversationID, ThreadID: src.ThreadID, CauseID: src.MessageID, Before: before}
	thread, left, err := ReadThread(ctx, q, place)
	if err != nil {
		return err
	}
	in.Layers.Thread, in.LeftOut.Thread = thread, left
	if in.Layers.Chat, err = ReadChat(ctx, q, place); err != nil {
		return err
	}
	siblings, err := ReadSiblings(ctx, q, SiblingRequest{Place: place, TriggerID: src.TriggerID})
	if err != nil {
		return err
	}
	in.Layers.Siblings = slices.DeleteFunc(siblings, func(d Digest) bool {
		return slices.ContainsFunc(in.Layers.Chat.Digests, func(c Digest) bool { return c.ThreadID == d.ThreadID })
	})
	return nil
}

func (b *Builder) changes(ctx context.Context, q Reads, src Source, levels folders.Levels, in *RunInput) error {
	if b.Log == nil {
		return nil
	}
	from, err := bookmark(ctx, q, src, in.Layers.Definition.Kind)
	if err != nil {
		return err
	}
	audience, err := folders.AudienceOf(src.Requester, levels)
	if err != nil {
		return fmt.Errorf("read the requester's audience: %w", err)
	}
	now := time.Now
	if b.Now != nil {
		now = b.Now
	}
	summary, err := Changes(ctx, b.Log, audience, Scope{Folders: src.AgentFolders, Scoped: src.Scoped}, from, now(), budgets[LayerChanges])
	if err != nil {
		return fmt.Errorf("read what changed: %w", err)
	}
	for _, g := range summary.Groups {
		in.Layers.Changes = append(in.Layers.Changes, g.line())
	}
	in.LeftOut.Changes = leftOutIf(summary.Cut)
	in.Seen = summary.Position
	return nil
}

func bookmark(ctx context.Context, q Reads, src Source, kind string) (activity.Position, error) {
	var xid pgtype.Uint64
	var seq pgtype.Int8
	var err error
	if kind == KindObserver {
		var row dbsqlc.GetConversationBookmarkRow
		row, err = q.GetConversationBookmark(ctx, src.ConversationID)
		xid, seq = row.SeenXid, row.SeenSeq
	} else {
		var row dbsqlc.GetAgentBookmarkRow
		row, err = q.GetAgentBookmark(ctx, src.AgentID)
		xid, seq = row.SeenXid, row.SeenSeq
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows) || err == nil && !xid.Valid:
		return activity.Position{}, nil
	case err != nil:
		return activity.Position{}, fmt.Errorf("read the run's bookmark: %w", err)
	}
	return activity.At(xid.Uint64, seq.Int64), nil
}
