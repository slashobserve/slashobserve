package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/anchor"
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	guard "github.com/slashobserve/slashobserve/internal/placement"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const actionRunShare audit.Action = "run.share"

const CodeWrongThread = "invalid_thread"

var (
	ErrRunNotFound  = errors.New("agent request not found")
	ErrNotShareable = errors.New("only a private question or investigation asked in a chat can be shared, and one asked on Home only into an observation")
	ErrNoAnswer     = errors.New("the request has no answer to share")
	ErrNoteTooLong  = fmt.Errorf("the note and the question together must be at most %d characters; shorten the note", maxBodyRunes)

	errAlreadyShared = errors.New("the request was shared by another call")
	errWrongThread   = &InvalidInputError{Code: CodeWrongThread, Message: "thread_id must be a thread on the dashboard or observation the question was about"}
	errSubjectTarget = &InvalidInputError{Code: CodeWrongThread, Message: "observation_id is only for an answer asked on Home; share a question about a dashboard or an observation there, or into one of its threads with thread_id"}
	errBothTargets   = &InvalidInputError{Code: CodeWrongThread, Message: "send thread_id or observation_id, not both"}
	errHomeThread    = &InvalidInputError{Code: CodeWrongThread, Message: "an answer asked on Home is shared into an observation: thread_id must be a thread on an observation you can comment in"}
	errHomeTarget    = &InvalidInputError{Code: CodeWrongThread, Message: "an answer asked on Home is shared into an observation: send observation_id, or thread_id of a thread on an observation you can comment in"}
	errObservation   = &InvalidInputError{Code: CodeWrongThread, Message: "observation_id must be an observation you can comment in"}
)

type AnswerShower func(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, requestID, observationID pgtype.UUID) error

type AnswerHider func(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, requestID, observationID pgtype.UUID) error

func (s *Service) ShowAnswersWith(show AnswerShower, hide AnswerHider) {
	s.showAnswer, s.hideAnswer = show, hide
}

type ShareInput struct {
	RunID         pgtype.UUID
	ThreadID      pgtype.UUID
	ObservationID pgtype.UUID
	Note          string
}

type Shared struct {
	Thread   Thread
	Message  Message
	Replayed bool
}

type share struct {
	by        auth.Principal
	body      string
	run       revisions.Run
	subject   Target
	finding   pgtype.UUID
	evidence  []byte
	onThePage bool
}

func (s *Service) shareableRun(ctx context.Context, by auth.Principal, id pgtype.UUID) (revisions.Run, error) {
	run, err := revisions.RunResult(s.db.Queries().GetRun(ctx, id))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return revisions.Run{}, ErrRunNotFound
	case err != nil:
		return revisions.Run{}, fmt.Errorf("read agent request: %w", err)
	case run.RequestedByKind != string(by.Kind) || run.RequestedByID.String() != by.ID:
		return revisions.Run{}, ErrRunNotFound
	case !revisions.SharedPrivately(run):
		return revisions.Run{}, ErrNotShareable
	}
	return run, nil
}

func (s *Service) ShareRun(ctx context.Context, by auth.Principal, in ShareInput) (Shared, error) {
	run, err := s.shareableRun(ctx, by, in.RunID)
	if err != nil {
		return Shared{}, err
	}
	if run.ThreadMessageID.Valid {
		return s.sharedBefore(ctx, by, run)
	}
	sh, err := s.shareOf(ctx, by, run, in)
	if err != nil {
		return Shared{}, err
	}
	w, err := s.postShare(ctx, sh, in.ThreadID)
	if errors.Is(err, errAlreadyShared) {
		if run, err = revisions.RunResult(s.db.Queries().GetRun(ctx, in.RunID)); err != nil {
			return Shared{}, fmt.Errorf("read agent request: %w", err)
		}
		return s.sharedBefore(ctx, by, run)
	}
	if err != nil {
		return Shared{}, err
	}
	return Shared{Thread: w.thread, Message: w.message}, nil
}

func sharedBody(prompt, note string) (string, error) {
	if note == "" {
		return prompt, nil
	}
	body := note + "\n\n" + prompt
	if utf8.RuneCountInString(body) > maxBodyRunes {
		return "", ErrNoteTooLong
	}
	return body, nil
}

func (s *Service) shareOf(ctx context.Context, by auth.Principal, run revisions.Run, in ShareInput) (share, error) {
	sh := share{by: by, run: run}
	var err error
	if sh.body, err = sharedBody(run.Input.Prompt, in.Note); err != nil {
		return share{}, err
	}
	if sh.subject, sh.onThePage, err = s.shareTarget(ctx, by, run, in); err != nil {
		return share{}, err
	}
	if revisions.State(run.State) != revisions.StateSucceeded {
		return share{}, ErrNoAnswer
	}
	found, err := s.db.Queries().GetFindingByAgentRequest(ctx, run.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return share{}, ErrNoAnswer
	case err != nil:
		return share{}, fmt.Errorf("read finding of run: %w", err)
	}
	sh.finding, sh.evidence = found.RunAnswer.AnswerID, found.RunAnswer.Evidence
	return sh, nil
}

func (s *Service) shareTarget(ctx context.Context, by auth.Principal, run revisions.Run, in ShareInput) (Target, bool, error) {
	switch {
	case in.ThreadID.Valid && in.ObservationID.Valid:
		return Target{}, false, errBothTargets
	case (run.DashboardID.Valid || run.Input.SubjectObservationID.Valid) && in.ObservationID.Valid:
		return Target{}, false, errSubjectTarget
	case run.DashboardID.Valid:
		return Target{Kind: KindDashboard, ID: run.DashboardID}, false, nil
	case run.Input.SubjectObservationID.Valid:
		return Target{Kind: KindObservation, ID: run.Input.SubjectObservationID}, !in.ThreadID.Valid, nil
	case in.ObservationID.Valid:
		target := Target{Kind: KindObservation, ID: in.ObservationID}
		sc, err := s.scopeOf(ctx, by, target)
		switch {
		case errors.Is(err, ErrTargetNotFound), errors.Is(err, folders.ErrNotFound), errors.Is(err, folders.ErrNoAccess), errors.Is(err, folders.ErrForbidden):
			return Target{}, false, errObservation
		case err != nil:
			return Target{}, false, err
		case !sc.abilities.Comment:
			return Target{}, false, errObservation
		}
		return target, false, nil
	case in.ThreadID.Valid:
		row, _, err := s.writableThread(ctx, by, in.ThreadID)
		if err != nil {
			return Target{}, false, err
		}
		if target := targetOf(row); target.Kind == KindObservation {
			return target, false, nil
		}
		return Target{}, false, errHomeThread
	}
	return Target{}, false, errHomeTarget
}

func (s *Service) postShare(ctx context.Context, sh share, threadID pgtype.UUID) (written, error) {
	opts := writeOptions{hook: s.shareHook(ctx, sh), lockForRun: sh.subject.Kind == KindObservation}
	if threadID.Valid {
		row, sc, err := s.writableThread(ctx, sh.by, threadID)
		if err != nil {
			return written{}, err
		}
		if targetOf(row) != sh.subject {
			return written{}, errWrongThread
		}
		return s.reply(ctx, sh.by, row, sc, ReplyInput{Body: sh.body}, opts)
	}
	sc, err := s.scopeOf(ctx, sh.by, sh.subject)
	if err != nil {
		return written{}, err
	}
	open, err := openInputOf(sh)
	if err != nil {
		return written{}, err
	}
	w, err := s.open(ctx, sh.by, sc, open, opts)
	var exists *ObservationThreadExistsError
	if errors.As(err, &exists) && open.Anchor == nil {
		row, sc, err := s.writableThread(ctx, sh.by, exists.ThreadID)
		if err != nil {
			return written{}, err
		}
		return s.reply(ctx, sh.by, row, sc, ReplyInput{Body: sh.body, BlockID: open.BlockID}, opts)
	}
	return w, err
}

func openInputOf(sh share) (OpenInput, error) {
	in := OpenInput{Target: sh.subject, Body: sh.body}
	if sh.subject.Kind == KindDashboard && sh.run.Input.PanelID.Valid {
		in.PanelID = &sh.run.Input.PanelID.String
	}
	if sh.run.Input.BlockID.Valid {
		block := sh.run.Input.BlockID.String()
		in.BlockID = &block
	}
	if len(sh.run.Input.Anchor) > 0 {
		var at anchor.Anchor
		if err := json.Unmarshal(sh.run.Input.Anchor, &at); err != nil {
			return OpenInput{}, fmt.Errorf("decode the anchor of the run: %w", err)
		}
		in.Anchor = &at
	}
	return in, nil
}

func (s *Service) shareHook(ctx context.Context, sh share) MessageHook {
	return func(q *dbsqlc.Queries, thread Thread, message Message) error {
		messageID, err := uuid.Parse(message.ID)
		if err != nil {
			return fmt.Errorf("message id: %w", err)
		}
		askedIn := pgtype.UUID{Bytes: messageID, Valid: true}
		marked, err := q.ShareRunInThread(ctx, dbsqlc.ShareRunInThreadParams{ID: sh.run.ID, ThreadMessageID: askedIn})
		if err != nil {
			return fmt.Errorf("share agent request: %w", err)
		}
		if marked == 0 {
			return errAlreadyShared
		}
		if err := s.placeAnswer(ctx, q, sh); err != nil {
			return err
		}
		if sh.onThePage {
			if s.showAnswer == nil {
				return errors.New("threads cannot write an answer onto an observation: no answer writer configured")
			}
			if err := s.showAnswer(ctx, q, sh.by, sh.run.ID, sh.subject.ID); err != nil {
				return err
			}
		}
		run := sh.run
		run.ThreadMessageID = askedIn
		if err := replyForRun(ctx, q, run, askedIn); err != nil {
			return err
		}
		return s.recordShare(ctx, q, sh, thread)
	}
}

func (s *Service) placeAnswer(ctx context.Context, q *dbsqlc.Queries, sh share) error {
	var panels []json.RawMessage
	if err := json.Unmarshal(sh.evidence, &panels); err != nil {
		return fmt.Errorf("decode the evidence of the answer: %w", err)
	}
	var refs []string
	for _, panel := range panels {
		found, err := guard.PanelRefs(panel, nil)
		if err != nil {
			return err
		}
		refs = append(refs, found...)
	}
	folder, err := s.subjectFolder(ctx, q, sh.subject)
	if err != nil {
		return err
	}
	if err := s.dashboards.Placement().Save(ctx, q, folders.ContentAnswer, folder, refs); err != nil {
		return err
	}
	return guard.Answer(ctx, q, sh.run.ID, folder)
}

func (s *Service) subjectFolder(ctx context.Context, q *dbsqlc.Queries, subject Target) (pgtype.UUID, error) {
	var folder pgtype.UUID
	var err error
	if subject.Kind == KindDashboard {
		folder, err = q.ShareDashboardPlacement(ctx, subject.ID)
	} else {
		var row dbsqlc.Observation
		row, err = q.LockObservation(ctx, subject.ID)
		folder = row.FolderID
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, ErrTargetNotFound
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("read the folder of the subject: %w", err)
	}
	return folder, nil
}

func (s *Service) recordShare(ctx context.Context, q *dbsqlc.Queries, sh share, thread Thread) error {
	threadID, err := uuid.Parse(thread.ID)
	if err != nil {
		return fmt.Errorf("thread id: %w", err)
	}
	cols, err := actorOf(ctx, sh.by).Columns()
	if err != nil {
		return err
	}
	target := audit.Target{Kind: "run", ID: sh.run.ID.String()}
	subject := uuid.NullUUID{UUID: sh.subject.ID.Bytes, Valid: true}
	if sh.subject.Kind == KindDashboard {
		target.DashboardID = subject
	} else {
		target.ObservationID = subject
	}
	return audit.Record(ctx, q, audit.Event{
		Action: actionRunShare,
		Target: target,
		Thread: uuid.NullUUID{UUID: threadID, Valid: true},
		Chat:   uuid.NullUUID{UUID: sh.run.ChatID.Bytes, Valid: sh.run.ChatID.Valid},
		Data:   map[string]any{"finding_id": sh.finding.String(), "on_the_page": sh.onThePage},
		By:     cols.AuditBy(),
	})
}

func (s *Service) sharedBefore(ctx context.Context, by auth.Principal, run revisions.Run) (Shared, error) {
	message, err := s.ReadMessage(ctx, by, run.ThreadMessageID)
	if err != nil {
		return Shared{}, err
	}
	threadID, err := uuid.Parse(message.ThreadID)
	if err != nil {
		return Shared{}, fmt.Errorf("thread id: %w", err)
	}
	row, sc, err := s.threadAndScope(ctx, by, pgtype.UUID{Bytes: threadID, Valid: true})
	if err != nil {
		return Shared{}, err
	}
	thread, err := s.present(ctx, row, by, sc)
	return Shared{Thread: thread, Message: message, Replayed: true}, err
}
