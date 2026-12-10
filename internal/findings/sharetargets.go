package findings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/placement"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

var (
	ErrNotShareable    = errors.New("only a private question or investigation asked in a chat can be shared")
	ErrSharedOnSubject = errors.New("a question about a dashboard or observation is shared on it, never into another observation")
	ErrAlreadyShared   = errors.New("the answer is already shared; withdraw the share to share it elsewhere")
	ErrNoAnswerToShare = errors.New("the request has not finished with an answer to share")
)

type TargetQuery struct {
	State  string
	Query  string
	Limit  int
	Cursor string
}

type ObservationTarget struct {
	ID          string
	Title       string
	State       string
	FolderID    string
	FolderTitle string
	AdminsOnly  bool
	UpdatedAt   time.Time
}

type ShareTargets struct {
	Targets    []ShareTarget
	Next       string
	Restricted *ShareRestriction
}

type ShareTarget struct {
	ObservationTarget
	Refused bool
}

func (s *Service) ShareTargets(ctx context.Context, by auth.Principal, runID pgtype.UUID, q TargetQuery) (ShareTargets, error) {
	restricted, err := s.shareRestriction(ctx, by, runID)
	if err != nil {
		return ShareTargets{}, err
	}
	found, next, err := s.observations.CommentTargets(ctx, by, q)
	if err != nil {
		return ShareTargets{}, err
	}
	out := ShareTargets{Targets: make([]ShareTarget, len(found)), Next: next, Restricted: restricted}
	for i, target := range found {
		out.Targets[i] = ShareTarget{ObservationTarget: target, Refused: restricted != nil && !target.AdminsOnly}
	}
	return out, nil
}

func (s *Service) shareRestriction(ctx context.Context, by auth.Principal, runID pgtype.UUID) (*ShareRestriction, error) {
	q := s.store.db.Queries()
	if err := sharedIntoObservation(ctx, q, by, runID); err != nil {
		return nil, err
	}
	found, err := q.GetFindingByAgentRequest(ctx, runID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, ErrNoAnswerToShare
	case err != nil:
		return nil, fmt.Errorf("read finding of run: %w", err)
	}
	out := ShareRestriction{RunRead: found.KeptWithAdmins, Refused: true}
	if out.Evidence, out.Datasources, err = s.restrictedEvidence(ctx, q, found.Finding.Evidence); err != nil {
		return nil, err
	}
	if !out.RunRead && len(out.Evidence) == 0 {
		return nil, nil
	}
	return &out, nil
}

func sharedIntoObservation(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, runID pgtype.UUID) error {
	run, err := revisions.RunResult(q.GetAgentRequestByID(ctx, runID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("read agent request: %w", err)
	case run.RequestedByKind != string(by.Kind) || run.RequestedByID.String() != by.ID:
		return ErrNotFound
	case !revisions.SharedPrivately(run):
		return ErrNotShareable
	case run.ThreadMessageID.Valid:
		return ErrAlreadyShared
	case run.DashboardID.Valid || run.Input.SubjectObservationID.Valid:
		return ErrSharedOnSubject
	case revisions.State(run.State) != revisions.StateSucceeded:
		return ErrNoAnswerToShare
	}
	return nil
}

func (s *Service) restrictedEvidence(ctx context.Context, q *dbsqlc.Queries, evidence []byte) (ids, datasources []string, err error) {
	var panels []json.RawMessage
	if err := json.Unmarshal(evidence, &panels); err != nil {
		return nil, nil, fmt.Errorf("decode the evidence of the answer: %w", err)
	}
	for i, panel := range panels {
		refs, err := placement.PanelRefs(panel, nil)
		if err != nil {
			return nil, nil, err
		}
		ds, restricted, err := s.dashboards.Placement().Restricted(ctx, q, refs)
		if err != nil {
			return nil, nil, err
		}
		if !restricted {
			continue
		}
		ids = append(ids, fmt.Sprintf("evidence-%d", i+1))
		if !slices.Contains(datasources, ds) {
			datasources = append(datasources, ds)
		}
	}
	return ids, datasources, nil
}

type ShareTargetJSONItem struct {
	ObservationID string `json:"observation_id"`
	Title         string `json:"title"`
	State         string `json:"state"`
	FolderID      string `json:"folder_id"`
	FolderTitle   string `json:"folder_title"`
	UpdatedAt     string `json:"updated_at"`
	Refused       bool   `json:"refused"`
}

type ShareTargetsRestrictedJSON struct {
	Code        string   `json:"code"`
	RunRead     bool     `json:"run_read"`
	Datasources []string `json:"datasources"`
	Evidence    []string `json:"evidence"`
}

type ShareTargetsJSON struct {
	Targets    []ShareTargetJSONItem       `json:"targets"`
	NextCursor *string                     `json:"next_cursor"`
	Restricted *ShareTargetsRestrictedJSON `json:"restricted"`
}

func ShareTargetsJSONOf(t ShareTargets) ShareTargetsJSON {
	out := ShareTargetsJSON{Targets: make([]ShareTargetJSONItem, len(t.Targets)), NextCursor: httpapi.OptionalString(t.Next)}
	for i, target := range t.Targets {
		out.Targets[i] = ShareTargetJSONItem{
			ObservationID: target.ID, Title: target.Title, State: target.State,
			FolderID: target.FolderID, FolderTitle: target.FolderTitle,
			UpdatedAt: httpapi.FormatTime(target.UpdatedAt), Refused: target.Refused,
		}
	}
	if r := t.Restricted; r != nil {
		code := "restricted_answer"
		if len(r.Evidence) > 0 {
			code = "restricted_content"
		}
		out.Restricted = &ShareTargetsRestrictedJSON{Code: code, RunRead: r.RunRead, Datasources: append([]string{}, r.Datasources...), Evidence: append([]string{}, r.Evidence...)}
	}
	return out
}
