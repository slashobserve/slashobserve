package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	guard "github.com/slashobserve/slashobserve/internal/placement"
)

var ErrAlreadyShared = errors.New("the answer is already shared; withdraw the share to share it elsewhere")

type SharePreview struct {
	Question   string
	Target     Target
	ThreadID   pgtype.UUID
	OnThePage  bool
	FindingID  pgtype.UUID
	Restricted *ShareRestriction
}

type ShareRestriction struct {
	RunRead              bool
	Datasources          []string
	Evidence             []string
	Refused              bool
	ReadersWithoutAccess int
}

func (s *Service) PreviewShare(ctx context.Context, by auth.Principal, in ShareInput) (SharePreview, error) {
	run, err := s.shareableRun(ctx, by, in.RunID)
	if err != nil {
		return SharePreview{}, err
	}
	if run.ThreadMessageID.Valid {
		return SharePreview{}, ErrAlreadyShared
	}
	sh, err := s.shareOf(ctx, by, run, in)
	if err != nil {
		return SharePreview{}, err
	}
	out := SharePreview{Question: run.Input.Prompt, Target: sh.subject, OnThePage: sh.onThePage, FindingID: sh.finding}
	if out.ThreadID, err = s.previewThread(ctx, by, sh, in.ThreadID); err != nil {
		return SharePreview{}, err
	}
	err = s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		out.Restricted, err = s.restrictionOf(ctx, q, sh, out.ThreadID)
		return err
	})
	return out, err
}

func (s *Service) previewThread(ctx context.Context, by auth.Principal, sh share, threadID pgtype.UUID) (pgtype.UUID, error) {
	if threadID.Valid {
		row, _, err := s.writableThread(ctx, by, threadID)
		if err != nil {
			return pgtype.UUID{}, err
		}
		if targetOf(row) != sh.subject {
			return pgtype.UUID{}, errWrongThread
		}
		return row.ID, nil
	}
	sc, err := s.scopeOf(ctx, by, sh.subject)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if !sc.abilities.Comment {
		return pgtype.UUID{}, folders.ErrForbidden
	}
	if sh.subject.Kind != KindObservation || sh.run.Input.BlockID.Valid || len(sh.run.Input.Anchor) > 0 {
		return pgtype.UUID{}, nil
	}
	id, err := s.db.Queries().ObservationThread(ctx, sh.subject.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, nil
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("read the page thread of the observation: %w", err)
	}
	return id, nil
}

func (s *Service) restrictionOf(ctx context.Context, q *dbsqlc.Queries, sh share, threadID pgtype.UUID) (*ShareRestriction, error) {
	runRead, err := folders.RunAnswerKeptWithAdmins(ctx, q, sh.run.ID)
	if err != nil {
		return nil, err
	}
	out := ShareRestriction{RunRead: runRead}
	if err := s.restrictedEvidence(ctx, q, sh.evidence, &out); err != nil {
		return nil, err
	}
	if !out.RunRead && len(out.Evidence) == 0 {
		return nil, nil
	}
	folderID, err := s.subjectFolder(ctx, q, sh.subject)
	if err != nil {
		return nil, err
	}
	folder, err := q.ShareFolderPlacement(ctx, folderID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("read the folder of the subject: %w", err)
	}
	out.Refused = err != nil || !folder.AdminsOnly
	if threadID.Valid {
		n, err := q.CountThreadPeopleNotAdmins(ctx, threadID)
		if err != nil {
			return nil, fmt.Errorf("count the people of the thread: %w", err)
		}
		out.ReadersWithoutAccess = int(n)
	}
	return &out, nil
}

func (s *Service) restrictedEvidence(ctx context.Context, q *dbsqlc.Queries, evidence []byte, out *ShareRestriction) error {
	var panels []json.RawMessage
	if err := json.Unmarshal(evidence, &panels); err != nil {
		return fmt.Errorf("decode the evidence of the answer: %w", err)
	}
	for i, panel := range panels {
		refs, err := guard.PanelRefs(panel, nil)
		if err != nil {
			return err
		}
		ds, found, err := s.dashboards.Placement().Restricted(ctx, q, refs)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		out.Evidence = append(out.Evidence, fmt.Sprintf("evidence-%d", i+1))
		if !slices.Contains(out.Datasources, ds) {
			out.Datasources = append(out.Datasources, ds)
		}
	}
	return nil
}
