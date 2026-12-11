package observations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/placement"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/usertext"
)

const defaultRunTitle = "Investigation"

type RunOpen struct {
	Run           revisions.Run
	By            auth.Principal
	ObservationID pgtype.UUID
	Strict        bool
}

type runBody struct {
	RunID string   `json:"run_id"`
	Cites []string `json:"cites"`
}

type runPlace struct {
	observation pgtype.UUID
	folder      pgtype.UUID
	abilities   folders.Abilities
}

func (s *Service) OpenForRun(ctx context.Context, q *dbsqlc.Queries, in RunOpen) (pgtype.UUID, error) {
	for range maxFolderRetries {
		id, err := s.openForRun(ctx, q, in)
		if !errors.Is(err, errFolderMoved) {
			return id, err
		}
	}
	return pgtype.UUID{}, fmt.Errorf("observation changed folders %d times in a row: %w", maxFolderRetries, errFolderMoved)
}

func (s *Service) openForRun(ctx context.Context, q *dbsqlc.Queries, in RunOpen) (pgtype.UUID, error) {
	place, ok, err := s.placeRun(ctx, in)
	if err != nil || !ok {
		return pgtype.UUID{}, err
	}
	state, ok := addedState(place.abilities)
	if !ok {
		return pgtype.UUID{}, folders.ErrForbidden
	}
	who := actor.In(ctx, in.By, in.Run.ID.String())
	parent, err := s.runParent(ctx, q, in, place, who)
	if err != nil {
		return pgtype.UUID{}, err
	}
	under, err := positionUnder(ctx, q, parent.ID, in.Run.Input.BlockID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	err = s.insertRunBlock(ctx, q, parent, in.Run.ID, under, state, who)
	switch {
	case errors.Is(err, ErrTooManyBlocks):
		s.logger.WarnContext(ctx, "run block not added: the observation is full",
			slog.String("agent_request_id", in.Run.ID.String()), slog.String("observation_id", parent.ID.String()))
		return pgtype.UUID{}, nil
	case err != nil:
		return pgtype.UUID{}, err
	}
	return parent.ID, nil
}

func (s *Service) insertRunBlock(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, runID pgtype.UUID, under *int, state BlockState, who actor.Actor) error {
	body, err := json.Marshal(runBody{RunID: runID.String(), Cites: []string{}})
	if err != nil {
		return fmt.Errorf("encode run block: %w", err)
	}
	_, err = s.insertBlock(ctx, q, parent, preparedBlock{kind: KindRun, body: body, width: WidthFull, position: under}, state, who)
	return err
}

func (s *Service) placeRun(ctx context.Context, in RunOpen) (runPlace, bool, error) {
	if in.ObservationID.Valid {
		row, _, abilities, err := s.open(ctx, in.By, in.ObservationID)
		switch {
		case errors.Is(err, ErrNotFound):
			if in.Strict {
				return runPlace{}, false, err
			}
		case err != nil:
			return runPlace{}, false, err
		case !abilities.Comment:
			if in.Strict {
				return runPlace{}, false, folders.ErrForbidden
			}
		default:
			return runPlace{observation: row.ID, folder: row.FolderID, abilities: abilities}, true, nil
		}
	}
	if in.Run.DashboardID.Valid {
		place, ok, err := s.dashboardPlace(ctx, in.By, in.Run.DashboardID)
		if err != nil || ok {
			return place, ok, err
		}
	}
	folder, err := s.access.CreationFolder(ctx, in.By, pgtype.UUID{})
	switch {
	case errors.Is(err, folders.ErrForbidden):
		return runPlace{}, false, nil
	case err != nil:
		return runPlace{}, false, err
	}
	_, abilities, err := s.access.Folder(ctx, in.By, folder.ID)
	if err != nil {
		return runPlace{}, false, err
	}
	return runPlace{folder: folder.ID, abilities: abilities}, true, nil
}

func (s *Service) dashboardPlace(ctx context.Context, by auth.Principal, dashboardID pgtype.UUID) (runPlace, bool, error) {
	access, err := s.access.Dashboard(ctx, by, dashboardID)
	switch {
	case err == nil && access.Abilities.Edit:
		return runPlace{folder: access.Folder.ID, abilities: access.Abilities}, true, nil
	case err == nil, errors.Is(err, folders.ErrNotFound), errors.Is(err, folders.ErrNoAccess):
		return runPlace{}, false, nil
	}
	return runPlace{}, false, err
}

func (s *Service) runParent(ctx context.Context, q *dbsqlc.Queries, in RunOpen, place runPlace, who actor.Actor) (dbsqlc.Observation, error) {
	if place.observation.Valid {
		locked, err := q.LockObservation(ctx, place.observation)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return dbsqlc.Observation{}, ErrNotFound
		case err != nil:
			return dbsqlc.Observation{}, fmt.Errorf("lock observation: %w", err)
		case locked.FolderID != place.folder:
			return dbsqlc.Observation{}, errFolderMoved
		}
		return locked, nil
	}
	cols, err := who.Columns()
	if err != nil {
		return dbsqlc.Observation{}, err
	}
	created, err := s.createObservation(ctx, q, dbsqlc.CreateObservationParams{
		FolderID:      place.folder,
		Title:         runTitle(in.Run.Input.Prompt),
		TimeFrom:      in.Run.Input.ContextFrom,
		TimeTo:        in.Run.Input.ContextTo,
		CreatedByKind: cols.Kind,
		CreatedByID:   cols.ID,
		CreatedByName: cols.Name,
		Origin:        cols.Origin,
		OriginClient:  cols.Client,
		RunID:         cols.RunID,
	})
	if err != nil {
		return dbsqlc.Observation{}, fmt.Errorf("create observation: %w", err)
	}
	if err := appendEvent(ctx, q, activity.TypeObservationCreated, who, created.ID, eventData{Title: created.Title}); err != nil {
		return dbsqlc.Observation{}, err
	}
	return created, nil
}

func runTitle(prompt string) string {
	if title := usertext.ShortTitle(prompt); title != "" {
		return title
	}
	return defaultRunTitle
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func checkConclusion(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, abilities folders.Abilities, runID pgtype.UUID) error {
	if runID.Valid {
		copied, err := q.RunHasTextBlock(ctx, dbsqlc.RunHasTextBlockParams{ObservationID: parent.ID, RunID: runID})
		if err != nil {
			return fmt.Errorf("check run result: %w", err)
		}
		if copied {
			return nil
		}
	}
	if _, ok := addedState(abilities); !ok {
		return folders.ErrForbidden
	}
	return placement.Answer(ctx, q, runID, parent.FolderID)
}

func positionUnder(ctx context.Context, q *dbsqlc.Queries, observationID, blockID pgtype.UUID) (*int, error) {
	if !blockID.Valid {
		return nil, nil
	}
	block, err := q.BlockByID(ctx, blockID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the block the run was asked on: %w", err)
	case block.ObservationID != observationID:
		return nil, nil
	}
	return new(int(block.Position) + 1), nil
}

func conclusionPosition(ctx context.Context, q *dbsqlc.Queries, observationID, runID pgtype.UUID) (*int, error) {
	if !runID.Valid {
		return nil, nil
	}
	run, err := revisions.RunResult(q.GetRun(ctx, runID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read run: %w", err)
	}
	if !run.Input.BlockID.Valid && len(run.Input.Anchor) == 0 {
		return nil, nil
	}
	runBlock, err := q.RunBlockOfRun(ctx, dbsqlc.RunBlockOfRunParams{ObservationID: observationID, RunID: runID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return positionUnder(ctx, q, observationID, run.Input.BlockID)
	case err != nil:
		return nil, fmt.Errorf("read run block: %w", err)
	}
	return new(int(runBlock.Position) + 1), nil
}
