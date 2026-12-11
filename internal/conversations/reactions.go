package conversations

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/events"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	CodeInvalidEmoji     = "invalid_emoji"
	CodeTooManyReactions = "too_many_reactions"
	CodeReactionLimit    = "reaction_limit"
	CodeOutsideRun       = "outside_run"
)

const (
	ReactorPerson    = "person"
	ReactorAgent     = "agent"
	maxMessageEmojis = 20
	maxRunReactions  = 10
)

var (
	errInvalidEmoji       = &InvalidInputError{Code: CodeInvalidEmoji, Message: "a reaction is one emoji"}
	errTooManyEmojis      = &InvalidInputError{Code: CodeTooManyReactions, Message: "a message has at most 20 different reactions; add yours to one it already has"}
	errRunReactionLimit   = &InvalidInputError{Code: CodeReactionLimit, Message: "an agent may react at most 10 times in one run"}
	errReactionOutsideRun = &InvalidInputError{Code: CodeOutsideRun, Message: "in a run, an agent reacts only to messages in the run's conversation"}
)

type Reactor struct {
	Agent revisions.Assignee
	RunID pgtype.UUID
}

type Reaction struct {
	Emoji  string
	Count  int
	Mine   bool
	Actors []ReactionActor
}

type ReactionActor struct {
	Kind string
	ID   string
	Name string
}

type reacting struct {
	kind  string
	id    pgtype.UUID
	name  string
	run   pgtype.UUID
	in    pgtype.UUID
	since pgtype.Timestamptz
}

func (s *Service) React(ctx context.Context, by auth.Principal, as Reactor, messageID pgtype.UUID, emoji string) ([]Reaction, error) {
	return s.toggleReaction(ctx, by, as, messageID, emoji, true)
}

func (s *Service) Unreact(ctx context.Context, by auth.Principal, as Reactor, messageID pgtype.UUID, emoji string) ([]Reaction, error) {
	return s.toggleReaction(ctx, by, as, messageID, emoji, false)
}

func (s *Service) toggleReaction(ctx context.Context, by auth.Principal, as Reactor, messageID pgtype.UUID, emoji string, on bool) ([]Reaction, error) {
	if !ValidEmoji(emoji) {
		return nil, errInvalidEmoji
	}
	live, err := s.reactionTarget(ctx, by, messageID)
	if err != nil {
		return nil, err
	}
	var out []Reaction
	err = s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		who, err := reactorOf(ctx, q, by, as)
		if err != nil {
			return err
		}
		row, err := q.GetMessageForReaction(ctx, messageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the reacted message: %w", err)
		}
		if who.run.Valid && row.ConversationID != who.in {
			return errReactionOutsideRun
		}
		if _, err := q.LockReactedMessage(ctx, messageID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("lock the reacted message: %w", err)
		}
		changed, err := applyReaction(ctx, q, who, messageID, emoji, on)
		if err != nil {
			return err
		}
		if changed && live != nil {
			live.Author = events.NewAuthor(who.kind, who.id.String(), who.name)
			if err := events.Notify(ctx, q, 0, live); err != nil {
				return err
			}
		}
		reactions, err := reactionsOf(ctx, q, viewer{kind: who.kind, id: who.id}, []pgtype.UUID{messageID})
		out = reactions[messageID]
		return err
	})
	if err != nil {
		return nil, err
	}
	return nonNilReactions(out), nil
}

func applyReaction(ctx context.Context, q *dbsqlc.Queries, who reacting, messageID pgtype.UUID, emoji string, on bool) (bool, error) {
	key := dbsqlc.DeleteReactionParams{MessageID: messageID, ActorKind: who.kind, ActorID: who.id, Emoji: emoji}
	if !on {
		n, err := q.DeleteReaction(ctx, key)
		if err != nil {
			return false, fmt.Errorf("remove the reaction: %w", err)
		}
		return n > 0, nil
	}
	emojis, err := q.MessageEmojis(ctx, messageID)
	if err != nil {
		return false, fmt.Errorf("read the message's reactions: %w", err)
	}
	if !slices.Contains(emojis, emoji) && len(emojis) >= maxMessageEmojis {
		return false, errTooManyEmojis
	}
	if who.run.Valid {
		if err := q.LockRunReactions(ctx, who.run); err != nil {
			return false, fmt.Errorf("lock the run's reactions: %w", err)
		}
	}
	n, err := q.InsertReaction(ctx, dbsqlc.InsertReactionParams{MessageID: messageID, ActorKind: who.kind, ActorID: who.id, ActorName: who.name, Emoji: emoji})
	if err != nil {
		return false, fmt.Errorf("add the reaction: %w", err)
	}
	if n == 0 || !who.run.Valid {
		return n > 0, nil
	}
	count, err := q.CountRunReactions(ctx, dbsqlc.CountRunReactionsParams{AgentID: who.id, ConversationID: who.in, Since: who.since})
	if err != nil {
		return false, fmt.Errorf("count the run's reactions: %w", err)
	}
	if count > maxRunReactions {
		return false, errRunReactionLimit
	}
	return true, nil
}

func (s *Service) reactionTarget(ctx context.Context, by auth.Principal, messageID pgtype.UUID) (*events.Event, error) {
	q := s.db.Queries()
	row, err := q.GetMessageForReaction(ctx, messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read the reacted message: %w", err)
	}
	if !row.InThread {
		if !row.OpenChat || !by.Role.AtLeast(auth.RoleAdmin) && !ownsChat(by, row) {
			return nil, ErrNotFound
		}
		return nil, nil
	}
	thread, err := q.GetThreadOfMessage(ctx, messageID)
	if err != nil {
		return nil, threadLookup(err)
	}
	sc, err := s.scopeOfThread(ctx, by, thread)
	if err != nil {
		return nil, err
	}
	if sc.target.Kind != KindDashboard {
		return nil, nil
	}
	live := &events.Event{
		Type:        events.TypeCommentUpdated,
		DashboardID: thread.DashboardID.String(),
		CommentID:   messageID.String(),
		PanelID:     thread.PanelID.String,
		Status:      thread.Status,
	}
	if messageID != thread.ID {
		live.ParentID = thread.ID.String()
	}
	return live, nil
}

func ownsChat(by auth.Principal, row dbsqlc.GetMessageForReactionRow) bool {
	id, err := db.ParseUUID(by.ID)
	return err == nil && row.ChatOwnerKind.String == string(by.Kind) && row.ChatOwnerID == id
}

func reactorOf(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, as Reactor) (reacting, error) {
	switch {
	case as.RunID.Valid:
		row, err := q.ReactingAgentOfRun(ctx, as.RunID)
		if errors.Is(err, pgx.ErrNoRows) {
			return reacting{}, ErrNotFound
		}
		if err != nil {
			return reacting{}, fmt.Errorf("read the agent of the run: %w", err)
		}
		return reacting{kind: ReactorAgent, id: row.ID, name: row.Name, run: as.RunID, in: row.ConversationID, since: row.CreatedAt}, nil
	case as.Agent.Kind == revisions.AssignGrant || as.Agent.Kind == revisions.AssignServiceAccount:
		return agentReactor(ctx, q, as.Agent)
	case by.Kind == auth.KindServiceAccount:
		id, err := db.ParseUUID(by.ID)
		if err != nil {
			return reacting{}, fmt.Errorf("service account id: %w", err)
		}
		return agentReactor(ctx, q, revisions.Assignee{Kind: revisions.AssignServiceAccount, ID: id})
	}
	id, err := db.ParseUUID(by.ID)
	if err != nil {
		return reacting{}, fmt.Errorf("reacting person id: %w", err)
	}
	return reacting{kind: ReactorPerson, id: id, name: cmp.Or(by.Name, by.Email)}, nil
}

func agentReactor(ctx context.Context, q *dbsqlc.Queries, assignee revisions.Assignee) (reacting, error) {
	id, err := revisions.AgentOf(ctx, q, assignee)
	if err != nil {
		return reacting{}, err
	}
	name, err := q.AgentName(ctx, id)
	if err != nil {
		return reacting{}, fmt.Errorf("read the reacting agent's name: %w", err)
	}
	return reacting{kind: ReactorAgent, id: id, name: name}, nil
}

type viewer struct {
	kind string
	id   pgtype.UUID
}

func viewerOf(ctx context.Context, q *dbsqlc.Queries, by auth.Principal) (viewer, error) {
	id, err := db.ParseUUID(by.ID)
	if err != nil {
		return viewer{}, fmt.Errorf("reader id: %w", err)
	}
	if by.Kind != auth.KindServiceAccount {
		return viewer{kind: ReactorPerson, id: id}, nil
	}
	agent, err := q.AgentOfAssignee(ctx, dbsqlc.AgentOfAssigneeParams{Kind: string(revisions.AssignServiceAccount), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return viewer{}, nil
	}
	if err != nil {
		return viewer{}, fmt.Errorf("read the reader's agent: %w", err)
	}
	return viewer{kind: ReactorAgent, id: agent}, nil
}

func (s *Service) reactionsFor(ctx context.Context, by auth.Principal, ids []pgtype.UUID) (map[pgtype.UUID][]Reaction, error) {
	q := s.db.Queries()
	v, err := viewerOf(ctx, q, by)
	if err != nil {
		return nil, err
	}
	return reactionsOf(ctx, q, v, ids)
}

func reactionsOf(ctx context.Context, q *dbsqlc.Queries, v viewer, ids []pgtype.UUID) (map[pgtype.UUID][]Reaction, error) {
	rows, err := q.ListReactions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list reactions: %w", err)
	}
	out := map[pgtype.UUID][]Reaction{}
	for _, r := range rows {
		list := out[r.MessageID]
		i := slices.IndexFunc(list, func(x Reaction) bool { return x.Emoji == r.Emoji })
		if i < 0 {
			list = append(list, Reaction{Emoji: r.Emoji})
			i = len(list) - 1
		}
		list[i].Count++
		list[i].Actors = append(list[i].Actors, ReactionActor{Kind: r.ActorKind, ID: r.ActorID.String(), Name: r.ActorName})
		if v.id.Valid && r.ActorKind == v.kind && r.ActorID == v.id {
			list[i].Mine = true
		}
		out[r.MessageID] = list
	}
	return out, nil
}

func nonNilReactions(list []Reaction) []Reaction {
	if list == nil {
		return []Reaction{}
	}
	return list
}
