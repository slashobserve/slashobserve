package observations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

var _ answers.Observations = (*Service)(nil)

func conclusionOf(c answers.Conclusion) (conclusion, error) {
	evidence := make([]json.RawMessage, len(c.Evidence))
	windows := make([]answers.Window, len(c.Evidence))
	for i, panel := range c.Evidence {
		raw, err := json.Marshal(panel)
		if err != nil {
			return conclusion{}, fmt.Errorf("encode evidence panel: %w", err)
		}
		evidence[i] = raw
		windows[i] = c.WindowOf(panel.ID)
	}
	return conclusion{runID: c.RunID, title: c.Title, markdown: answers.WithCauses(c.Markdown, c.Causes), evidence: evidence, windows: windows, from: c.From, to: c.To}, nil
}

func (s *Service) WriteConclusion(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, c answers.Conclusion) (pgtype.UUID, bool, error) {
	in, err := conclusionOf(c)
	if err != nil {
		return pgtype.UUID{}, false, err
	}
	who := actor.In(ctx, by, c.RunID.String())
	if c.Into.Valid {
		return c.Into, false, s.writeIntoObservation(ctx, q, by, who, c.Into, in)
	}
	if c.RunID.Valid {
		id, err := s.store.db.Queries().RunObservation(ctx, c.RunID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return pgtype.UUID{}, false, fmt.Errorf("read run observation: %w", err)
		case id.Valid:
			return id, false, s.writeIntoObservation(ctx, q, by, who, id, in)
		}
	}
	id, err := s.createForConclusion(ctx, q, by, who, c, in)
	return id, err == nil, err
}

func (s *Service) CommentTargets(ctx context.Context, by auth.Principal, q answers.TargetQuery) ([]answers.ObservationTarget, string, error) {
	listing, err := s.List(ctx, by, ListFilter{State: State(q.State), Query: q.Query, Commentable: true}, httpapi.PageRequest{Limit: q.Limit, Cursor: q.Cursor})
	if errors.Is(err, ErrInvalidCursor) {
		return nil, "", answers.ErrInvalidCursor
	}
	if err != nil {
		return nil, "", err
	}
	out := make([]answers.ObservationTarget, len(listing.Observations))
	for i, row := range listing.Observations {
		out[i] = answers.ObservationTarget{
			ID: row.ID, Title: row.Title, State: string(row.State), FolderID: row.Folder.ID.String(), FolderTitle: row.Folder.Title,
			AdminsOnly: row.Folder.AdminsOnly, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, listing.NextCursor, nil
}

func (s *Service) writeIntoObservation(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, who actor.Actor, id pgtype.UUID, in conclusion) error {
	locked, err := q.LockObservation(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("lock observation: %w", err)
	}
	_, abilities, err := s.locate(ctx, by, locked.FolderID)
	if err != nil {
		return err
	}
	return s.writeConclusionBlocks(ctx, q, locked, abilities, who, in)
}

func (s *Service) createForConclusion(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, who actor.Actor, c answers.Conclusion, in conclusion) (pgtype.UUID, error) {
	place, err := s.conclusionPlace(ctx, by, c)
	if err != nil {
		return pgtype.UUID{}, err
	}
	state, ok := addedState(place.abilities)
	if !ok {
		return pgtype.UUID{}, folders.ErrForbidden
	}
	cols, err := who.Columns()
	if err != nil {
		return pgtype.UUID{}, err
	}
	title, err := validateTitle(cutRunes(c.Title, MaxTitleRunes))
	if err != nil {
		title = defaultRunTitle
	}
	params := dbsqlc.CreateObservationParams{
		FolderID:      place.folder,
		Title:         title,
		CreatedByKind: cols.Kind,
		CreatedByID:   cols.ID,
		CreatedByName: cols.Name,
		Origin:        cols.Origin,
		OriginClient:  cols.Client,
		RunID:         cols.RunID,
	}
	if params.TimeFrom, params.TimeTo, err = conclusionWindow(ctx, q, c); err != nil {
		return pgtype.UUID{}, err
	}
	created, err := s.createObservation(ctx, q, params)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("create observation: %w", err)
	}
	if err := appendEvent(ctx, q, activity.TypeObservationCreated, who, created.ID, eventData{Title: created.Title}); err != nil {
		return pgtype.UUID{}, err
	}
	if err := s.addConclusionRunBlock(ctx, q, created, c.RunID, state, who); err != nil {
		return pgtype.UUID{}, err
	}
	if err := s.writeConclusionBlocks(ctx, q, created, place.abilities, who, in); err != nil {
		return pgtype.UUID{}, err
	}
	if c.RunID.Valid {
		if err := q.SetRunObservation(ctx, dbsqlc.SetRunObservationParams{ID: c.RunID, ObservationID: created.ID}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("link run to observation: %w", err)
		}
	}
	return created.ID, nil
}

func conclusionWindow(ctx context.Context, q *dbsqlc.Queries, c answers.Conclusion) (from, to pgtype.Timestamptz, err error) {
	if validateRange(&c.From, &c.To) == nil {
		return timestamptz(&c.From), timestamptz(&c.To), nil
	}
	if !c.RunID.Valid {
		return from, to, nil
	}
	return runWindow(ctx, q, c.RunID)
}

func (s *Service) addConclusionRunBlock(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, runID pgtype.UUID, state BlockState, who actor.Actor) error {
	if !runID.Valid {
		return nil
	}
	err := s.insertRunBlock(ctx, q, parent, runID, nil, state, who)
	if errors.Is(err, ErrTooManyBlocks) {
		s.logger.WarnContext(ctx, "run block not added: the observation is full",
			slog.String("agent_request_id", runID.String()), slog.String("observation_id", parent.ID.String()))
		return nil
	}
	return err
}

func runWindow(ctx context.Context, q *dbsqlc.Queries, runID pgtype.UUID) (from, to pgtype.Timestamptz, err error) {
	run, err := revisions.RunResult(q.GetRun(ctx, runID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return from, to, nil
	case err != nil:
		return from, to, fmt.Errorf("read the run of the conclusion: %w", err)
	}
	if validateRange(timePtr(run.Input.ContextFrom), timePtr(run.Input.ContextTo)) != nil {
		return from, to, nil
	}
	return run.Input.ContextFrom, run.Input.ContextTo, nil
}

func (s *Service) conclusionPlace(ctx context.Context, by auth.Principal, c answers.Conclusion) (runPlace, error) {
	if !c.FolderID.Valid && c.DashboardID.Valid {
		place, ok, err := s.dashboardPlace(ctx, by, c.DashboardID)
		if err != nil || ok {
			return place, err
		}
	}
	folder, err := s.access.CreationFolder(ctx, by, c.FolderID)
	switch {
	case errors.Is(err, folders.ErrNotFound):
		return runPlace{}, answers.ErrFolderNotFound
	case err != nil:
		return runPlace{}, err
	}
	_, abilities, err := s.access.Folder(ctx, by, folder.ID)
	if err != nil {
		return runPlace{}, err
	}
	return runPlace{folder: folder.ID, abilities: abilities}, nil
}

func (s *Service) Placement(ctx context.Context, by auth.Principal, id pgtype.UUID) (folders.Folder, folders.Abilities, error) {
	_, folder, abilities, err := s.open(ctx, by, id)
	if errors.Is(err, ErrNotFound) {
		return folders.Folder{}, folders.Abilities{}, answers.ErrNotFound
	}
	return folder, abilities, err
}
