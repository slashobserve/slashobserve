package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/conversations/digest"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func placedInThread(run revisions.Run) bool {
	return run.ConversationID.Valid && run.ThreadID.Valid
}

func endPlacedRun(ctx context.Context, q *dbsqlc.Queries, run revisions.Run) error {
	if !placedInThread(run) {
		return nil
	}
	body, hidden, err := placedReplyBody(ctx, q, run, pgtype.UUID{})
	if err != nil {
		return err
	}
	author, err := replyAuthor(ctx, q, run)
	if err != nil {
		return err
	}
	cols, err := author.Columns()
	if err != nil {
		return err
	}
	_, _, err = insertRunMessage(ctx, q, threadHome{conversation: run.ConversationID, root: run.ThreadID}, cols, run.ID, body)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("insert run message: %w", err)
	}
	return writeDigest(ctx, q, run, hidden)
}

func writeDigest(ctx context.Context, q *dbsqlc.Queries, run revisions.Run, hidden bool) error {
	if !placedInThread(run) {
		return nil
	}
	root, err := q.GetDigestRoot(ctx, run.ThreadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the thread root to digest: %w", err)
	}
	facts, err := digestFacts(ctx, q, run, root, hidden)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(digest.Build(facts))
	if err != nil {
		return fmt.Errorf("encode digest: %w", err)
	}
	if err := q.SetMessageDigest(ctx, dbsqlc.SetMessageDigestParams{ID: run.ThreadID, Digest: encoded}); err != nil {
		return fmt.Errorf("write digest: %w", err)
	}
	return nil
}

func digestFacts(ctx context.Context, q *dbsqlc.Queries, run revisions.Run, root dbsqlc.GetDigestRootRow, hidden bool) (digest.Facts, error) {
	facts := digest.Facts{
		Root:     root.Body,
		Run:      &digest.Run{ID: run.ID.String(), State: run.State, ResultKind: run.ResultKind},
		Refs:     refsOfRoot(root.Refs),
		Resolved: root.Resolved,
	}
	if err := addResult(ctx, q, run, hidden, &facts); err != nil {
		return digest.Facts{}, err
	}
	if run.ResultVersion.Valid && run.DashboardID.Valid {
		facts.Links = append(facts.Links, digest.Ref{Kind: "dashboard", ID: run.DashboardID.String()})
	}
	return facts, nil
}

func addResult(ctx context.Context, q *dbsqlc.Queries, run revisions.Run, hidden bool, facts *digest.Facts) error {
	finding, err := q.GetFindingByAgentRequest(ctx, run.ID)
	if err == nil {
		facts.Answer = &digest.AnswerFacts{Title: finding.RunAnswer.Title, LeadingCause: finding.RunAnswer.RootCauseSummary.String, Restricted: hidden}
		if !hidden {
			facts.Links = append(facts.Links, digest.Ref{Kind: "answer", ID: finding.RunAnswer.ID.String()})
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read the answer of run: %w", err)
	}
	if run.ResultKind != string(revisions.ResultProposal) {
		return nil
	}
	title, err := q.GetRunProposalTitle(ctx, run.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read proposal of run: %w", err)
	}
	facts.Proposal = &digest.Proposal{Title: title}
	return nil
}

func refsOfRoot(raw []byte) []digest.Ref {
	var parsed struct {
		Objects []revisions.ContextRef `json:"objects"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return nil
	}
	refs := make([]digest.Ref, len(parsed.Objects))
	for i, object := range parsed.Objects {
		refs[i] = digest.Ref{Kind: object.Kind, ID: object.ID, Parent: object.ParentID}
	}
	return refs
}
