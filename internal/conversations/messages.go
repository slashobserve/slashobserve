package conversations

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type threadHome struct {
	conversation pgtype.UUID
	root         pgtype.UUID
}

func homeOf(ctx context.Context, q *dbsqlc.Queries, thread pgtype.UUID) (threadHome, error) {
	row, err := q.GetThreadHome(ctx, thread)
	if err != nil {
		return threadHome{}, fmt.Errorf("read the conversation of thread: %w", err)
	}
	return threadHome{conversation: row.ConversationID, root: row.MessageID}, nil
}

func (sc scope) conversationSubject() (string, pgtype.UUID) {
	switch {
	case sc.target.Kind == KindAnnotation && !sc.dashboard.Valid:
		return "home", pgtype.UUID{}
	case sc.target.Kind == KindAnnotation:
		return string(KindDashboard), sc.dashboard
	}
	return string(sc.target.Kind), sc.target.ID
}

func sharedConversation(ctx context.Context, q *dbsqlc.Queries, sc scope) (pgtype.UUID, error) {
	kind, subject := sc.conversationSubject()
	find := dbsqlc.GetSharedConversationParams{SubjectKind: kind, SubjectID: subject}
	id, err := q.GetSharedConversation(ctx, find)
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, wrapConversation(err)
	}
	if id, err = q.InsertSharedConversation(ctx, dbsqlc.InsertSharedConversationParams(find)); errors.Is(err, pgx.ErrNoRows) {
		id, err = q.GetSharedConversation(ctx, find)
	}
	return id, wrapConversation(err)
}

func wrapConversation(err error) error {
	if err != nil {
		return fmt.Errorf("find the conversation of the thread: %w", err)
	}
	return nil
}

func pageThread(p dbsqlc.CreateThreadParams) bool {
	return p.ObservationID.Valid && p.Anchor == nil && !p.BlockID.Valid
}

func isTopLevel(t dbsqlc.Thread) bool {
	return t.ObservationID.Valid && t.Anchor == nil && !t.BlockID.Valid
}

func openThread(ctx context.Context, q *dbsqlc.Queries, sc scope, params dbsqlc.CreateThreadParams) (dbsqlc.Thread, threadHome, error) {
	stamp, err := q.NewMessageStamp(ctx)
	if err != nil {
		return dbsqlc.Thread{}, threadHome{}, fmt.Errorf("stamp thread: %w", err)
	}
	conversation, err := sharedConversation(ctx, q, sc)
	if err != nil {
		return dbsqlc.Thread{}, threadHome{}, err
	}
	params.ID, params.CreatedAt = stamp.ID, stamp.At
	row, err := mirrorCreateThread(ctx, q, params)
	if err != nil {
		return dbsqlc.Thread{}, threadHome{}, err
	}
	home := threadHome{conversation: conversation}
	if !pageThread(params) {
		home.root = row.ID
	}
	return row, home, nil
}

type newMessage struct {
	id        pgtype.UUID
	threadID  pgtype.UUID
	body      string
	createdAt pgtype.Timestamptz
	refs      messageRefs
	clientID  pgtype.UUID
	opening   *openedThread
}

type openedThread struct {
	row  dbsqlc.Thread
	home threadHome
}

func writeMessage(ctx context.Context, q *dbsqlc.Queries, author actor.Actor, email string, m newMessage) (threadMessage, error) {
	cols, err := author.Columns()
	if err != nil {
		return threadMessage{}, err
	}
	home, err := m.home(ctx, q)
	if err != nil {
		return threadMessage{}, err
	}
	if m, err = m.stamped(ctx, q); err != nil {
		return threadMessage{}, err
	}
	in, err := m.insertParams(cols, email, home)
	if err != nil {
		return threadMessage{}, err
	}
	if _, err = q.InsertThreadMessage(ctx, in); errors.Is(err, pgx.ErrNoRows) {
		return threadMessage{}, errReplayed
	} else if err != nil {
		return threadMessage{}, fmt.Errorf("create message: %w", err)
	}
	touch := dbsqlc.TouchThreadParams{At: m.createdAt, RootID: home.root, ConversationID: home.conversation}
	if m.opening != nil {
		touch.RootID = pgtype.UUID{}
	}
	if err := q.TouchThread(ctx, touch); err != nil {
		return threadMessage{}, fmt.Errorf("touch conversation: %w", err)
	}
	err = mirrorCreateMessage(ctx, q, dbsqlc.CreateMessageParams{
		ID: m.id, ThreadID: m.threadID, Body: m.body, AuthorKind: cols.Kind, AuthorID: cols.ID, AuthorName: cols.Name,
		AuthorEmail: in.AuthorEmail, Origin: cols.Origin, OriginClient: cols.Client, CreatedAt: m.createdAt,
		ReplyToID: m.refs.replyTo, ObservationBlockID: m.refs.block, ClientID: m.clientID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return threadMessage{}, errReplayed
	}
	if err != nil {
		return threadMessage{}, fmt.Errorf("create message: %w", err)
	}
	if m.opening != nil {
		err = q.InsertThreadHome(ctx, dbsqlc.InsertThreadHomeParams{ThreadID: m.threadID, ConversationID: home.conversation, MessageID: home.root})
		if err != nil {
			return threadMessage{}, fmt.Errorf("map thread: %w", err)
		}
	}
	return readMessage(ctx, q, m.id)
}

func (m newMessage) stamped(ctx context.Context, q *dbsqlc.Queries) (newMessage, error) {
	if m.id.Valid && m.createdAt.Valid {
		return m, nil
	}
	stamp, err := q.NewMessageStamp(ctx)
	if err != nil {
		return newMessage{}, fmt.Errorf("stamp message: %w", err)
	}
	m.id, m.createdAt = stamp.ID, stamp.At
	return m, nil
}

func (m newMessage) insertParams(cols actor.Columns, email string, home threadHome) (dbsqlc.InsertThreadMessageParams, error) {
	refs, err := m.refsJSON(home)
	if err != nil {
		return dbsqlc.InsertThreadMessageParams{}, err
	}
	in := dbsqlc.InsertThreadMessageParams{
		ID: m.id, ConversationID: home.conversation, ThreadID: home.root, ReplyToID: m.refs.replyTo,
		AuthorKind: cols.Kind, AuthorID: cols.ID, AuthorName: cols.Name, AuthorEmail: pgtype.Text{String: email, Valid: email != ""},
		Origin: cols.Origin, OriginClient: cols.Client, Body: m.body, Refs: refs,
		ClientID: pgtype.Text{String: m.clientID.String(), Valid: m.clientID.Valid}, CreatedAt: m.createdAt,
	}
	if m.opening != nil {
		in.ThreadID = pgtype.UUID{}
		in.DashboardID, in.DashboardVersion = m.opening.row.DashboardID, m.opening.row.DashboardVersion
	}
	return in, nil
}

func (m newMessage) home(ctx context.Context, q *dbsqlc.Queries) (threadHome, error) {
	if m.opening != nil {
		return m.opening.home, nil
	}
	return homeOf(ctx, q, m.threadID)
}

func (m newMessage) refsJSON(home threadHome) ([]byte, error) {
	refs := map[string]any{}
	anchor := map[string]any{}
	if m.opening != nil && home.root.Valid {
		var err error
		if anchor, err = rootAnchor(m.opening.row); err != nil {
			return nil, err
		}
	}
	switch {
	case len(anchor) > 0:
		refs["anchor"] = anchor
	case m.refs.block.Valid:
		refs["anchor"] = map[string]any{"block_id": m.refs.block.String()}
	}
	return json.Marshal(refs)
}

func rootAnchor(t dbsqlc.Thread) (map[string]any, error) {
	anchor := map[string]any{}
	if t.Anchor != nil {
		if err := json.Unmarshal(t.Anchor, &anchor); err != nil {
			return nil, fmt.Errorf("decode thread anchor: %w", err)
		}
	}
	if t.PanelID.Valid {
		anchor["panel_id"] = t.PanelID.String
	}
	if t.BlockID.Valid {
		anchor["block_id"] = t.BlockID.String()
	}
	if t.AnnotationID.Valid {
		anchor["annotation_id"] = t.AnnotationID.String()
	}
	return anchor, nil
}

type runReply struct {
	thread       dbsqlc.Thread
	author       actor.Actor
	run          pgtype.UUID
	body         string
	assignedKind string
	failed       bool
}

func writeRunReply(ctx context.Context, q *dbsqlc.Queries, r runReply) (threadMessage, error) {
	cols, err := r.author.Columns()
	if err != nil {
		return threadMessage{}, err
	}
	home, err := homeOf(ctx, q, r.thread.ID)
	if err != nil {
		return threadMessage{}, err
	}
	id, at, err := insertRunMessage(ctx, q, home, cols, r.run, r.body)
	if err != nil {
		return threadMessage{}, err
	}
	err = mirrorRunReply(ctx, q, dbsqlc.InsertRunReplyParams{
		ID: id, CreatedAt: at, ThreadID: r.thread.ID, Body: r.body, AuthorKind: cols.Kind, AuthorID: cols.ID, AuthorName: cols.Name,
		Origin: cols.Origin, OriginClient: cols.Client, RunID: r.run, RunAssignedKind: r.assignedKind, RunFailed: r.failed,
	})
	if err != nil {
		return threadMessage{}, err
	}
	return readMessage(ctx, q, id)
}

func insertRunMessage(ctx context.Context, q *dbsqlc.Queries, home threadHome, author actor.Columns, run pgtype.UUID, body string) (pgtype.UUID, pgtype.Timestamptz, error) {
	stamp, err := q.NewMessageStamp(ctx)
	if err != nil {
		return pgtype.UUID{}, pgtype.Timestamptz{}, fmt.Errorf("stamp message: %w", err)
	}
	at, err := q.InsertRunReplyMessage(ctx, dbsqlc.InsertRunReplyMessageParams{
		ID: stamp.ID, ConversationID: home.conversation, ThreadID: home.root, RunID: run,
		AuthorKind: author.Kind, AuthorID: author.ID, AuthorName: author.Name, Origin: author.Origin, OriginClient: author.Client, Body: body,
	})
	if err != nil {
		return pgtype.UUID{}, pgtype.Timestamptz{}, err
	}
	if err := q.TouchThread(ctx, dbsqlc.TouchThreadParams{At: at, RootID: home.root, ConversationID: home.conversation}); err != nil {
		return pgtype.UUID{}, pgtype.Timestamptz{}, fmt.Errorf("touch conversation: %w", err)
	}
	return stamp.ID, at, nil
}

func writeEdit(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, body string) (threadMessage, error) {
	if err := q.EditMessageBody(ctx, dbsqlc.EditMessageBodyParams{ID: id, Body: body}); err != nil {
		return threadMessage{}, fmt.Errorf("edit message: %w", err)
	}
	if err := mirrorEditMessage(ctx, q, dbsqlc.EditMessageParams{ID: id, Body: body}); err != nil {
		return threadMessage{}, fmt.Errorf("edit message: %w", err)
	}
	return readMessage(ctx, q, id)
}

func writeStatus(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadStatusParams) (dbsqlc.Thread, error) {
	row, err := mirrorSetStatus(ctx, q, params)
	if err != nil {
		return dbsqlc.Thread{}, err
	}
	if err := q.SyncThreadRoot(ctx, row.ID); err != nil {
		return dbsqlc.Thread{}, fmt.Errorf("copy status to the thread root: %w", err)
	}
	return row, nil
}

func writeAgent(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadAgentParams) error {
	row, err := mirrorSetAgent(ctx, q, params)
	if err != nil {
		return err
	}
	if isTopLevel(row) {
		return writeResponder(ctx, q, row, params)
	}
	if err := q.SyncThreadRoot(ctx, row.ID); err != nil {
		return fmt.Errorf("copy agent to the thread root: %w", err)
	}
	return nil
}

func writeResponder(ctx context.Context, q *dbsqlc.Queries, row dbsqlc.Thread, params dbsqlc.SetThreadAgentParams) error {
	if params.AgentOff {
		if _, err := mirrorSetAgent(ctx, q, dbsqlc.SetThreadAgentParams{ID: row.ID}); err != nil {
			return err
		}
	}
	var responder pgtype.UUID
	var err error
	switch {
	case params.AgentOff || !params.AgentKind.Valid:
	case params.AgentKind.String == string(revisions.AssignBuiltin):
		responder, err = q.ObserverAgent(ctx)
	default:
		responder, err = revisions.AgentOf(ctx, q, revisions.Assignee{Kind: revisions.AssigneeKind(params.AgentKind.String), ID: params.AgentID})
	}
	if err != nil {
		return fmt.Errorf("find the responder's agent row: %w", err)
	}
	if err := q.SetThreadConversationResponder(ctx, dbsqlc.SetThreadConversationResponderParams{ThreadID: row.ID, ResponderID: responder}); err != nil {
		return fmt.Errorf("set the conversation's responder: %w", err)
	}
	return nil
}

func writeRefusal(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, refusal RunRefusal) error {
	if err := q.SetMessageRefusalRef(ctx, dbsqlc.SetMessageRefusalRefParams{ID: id, Code: refusal.Code, Message: refusal.Message}); err != nil {
		return err
	}
	return mirrorRefusal(ctx, q, dbsqlc.SetMessageRunRefusalParams{ID: id, Code: refusal.Code, Message: refusal.Message})
}

func deleteThread(ctx context.Context, q *dbsqlc.Queries, thread pgtype.UUID) error {
	if err := q.SetThreadConversationResponder(ctx, dbsqlc.SetThreadConversationResponderParams{ThreadID: thread}); err != nil {
		return fmt.Errorf("clear the conversation's responder: %w", err)
	}
	if err := q.DeleteThreadMessages(ctx, thread); err != nil {
		return err
	}
	return mirrorDeleteThread(ctx, q, thread)
}

func deleteMessage(ctx context.Context, q *dbsqlc.Queries, message pgtype.UUID) error {
	if err := q.DeleteMessagesByID(ctx, []pgtype.UUID{message}); err != nil {
		return err
	}
	return mirrorDeleteMessage(ctx, q, message)
}

func deleteSharedMessages(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.DeleteSharedMessagesParams) ([]pgtype.UUID, error) {
	deleted, err := mirrorDeleteShared(ctx, q, params)
	if err != nil {
		return nil, err
	}
	return deleted, q.DeleteMessagesByID(ctx, deleted)
}

type threadMessage = dbsqlc.ReadThreadMessagesRow

type listedMessage struct {
	ThreadMessage threadMessage
	Thread        dbsqlc.Thread
}

func readMessages(ctx context.Context, q *dbsqlc.Queries, ids []pgtype.UUID) ([]threadMessage, error) {
	rows, err := q.ReadThreadMessages(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	return rows, nil
}

func readMessage(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID) (threadMessage, error) {
	rows, err := q.ReadThreadMessages(ctx, []pgtype.UUID{id})
	if err != nil {
		return threadMessage{}, fmt.Errorf("read message: %w", err)
	}
	if len(rows) == 0 {
		return threadMessage{}, pgx.ErrNoRows
	}
	return rows[0], nil
}

func readMessageByClient(ctx context.Context, q *dbsqlc.Queries, kind string, author pgtype.UUID, client pgtype.UUID) (threadMessage, error) {
	id, err := q.ThreadMessageIDByClient(ctx, dbsqlc.ThreadMessageIDByClientParams{AuthorKind: kind, AuthorID: author, ClientID: client.String()})
	if err != nil {
		return threadMessage{}, err
	}
	return readMessage(ctx, q, id)
}

func readTranscript(ctx context.Context, q *dbsqlc.Queries, thread, before pgtype.UUID, limit int32) ([]threadMessage, error) {
	ids, err := q.TranscriptMessageIDs(ctx, dbsqlc.TranscriptMessageIDsParams{ThreadID: thread, BeforeID: before, RowLimit: limit})
	if err != nil {
		return nil, err
	}
	rows, err := readMessages(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	position := make(map[pgtype.UUID]int, len(ids))
	for i, id := range ids {
		position[id] = i
	}
	slices.SortFunc(rows, func(a, b threadMessage) int { return cmp.Compare(position[a.ID], position[b.ID]) })
	return rows, nil
}

func readThreadMessages(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.ListThreadMessageIDsParams) ([]listedMessage, error) {
	found, err := q.ListThreadMessageIDs(ctx, params)
	if err != nil {
		return nil, err
	}
	ids := make([]pgtype.UUID, len(found))
	for i, f := range found {
		ids[i] = f.MessageID
	}
	rows, err := readMessages(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[pgtype.UUID]threadMessage, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := make([]listedMessage, 0, len(found))
	for _, f := range found {
		if row, ok := byID[f.MessageID]; ok {
			out = append(out, listedMessage{ThreadMessage: row, Thread: dbsqlc.Thread(f.ThreadRoot)})
		}
	}
	return out, nil
}
