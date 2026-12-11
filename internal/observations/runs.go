package observations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/logattrs"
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

type conclusion struct {
	runID    pgtype.UUID
	title    string
	markdown string
	evidence []json.RawMessage
	windows  []answers.Window
	from, to time.Time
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

func conclusionText(in conclusion) string {
	return cutRunes("## "+in.title+"\n\n"+in.markdown, MaxTextRunes)
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (s *Service) writeConclusionBlocks(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, abilities folders.Abilities, who actor.Actor, in conclusion) error {
	if in.runID.Valid {
		written, err := q.RunHasTextBlock(ctx, dbsqlc.RunHasTextBlockParams{ObservationID: parent.ID, RunID: in.runID})
		if err != nil {
			return fmt.Errorf("check run result: %w", err)
		}
		if written {
			return nil
		}
	}
	state, ok := addedState(abilities)
	if !ok {
		return folders.ErrForbidden
	}
	if err := placement.Answer(ctx, q, in.runID, parent.FolderID); err != nil {
		return err
	}
	under, err := conclusionPosition(ctx, q, parent.ID, in.runID)
	if err != nil {
		return err
	}
	added, err := s.insertConclusionBlocks(ctx, q, parent, in, state, who, under)
	if err != nil || !in.runID.Valid {
		return err
	}
	return citeBlocks(ctx, q, parent, in.runID, added, who)
}

func (s *Service) insertConclusionBlocks(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, in conclusion, state BlockState, who actor.Actor, under *int) ([]string, error) {
	text, err := json.Marshal(TextBody{Markdown: conclusionText(in)})
	if err != nil {
		return nil, fmt.Errorf("encode text block: %w", err)
	}
	blocks := []preparedBlock{{kind: KindText, body: text, width: WidthFull}}
	blocks = append(blocks, s.conclusionPanels(ctx, in)...)
	var added []string
	for i, b := range blocks {
		if under != nil {
			b.position = new(*under + i)
		}
		row, err := s.insertBlock(ctx, q, parent, b, state, who)
		switch {
		case errors.Is(err, ErrTooManyPanels), errors.Is(err, ErrTooManyBlocks):
			if b.kind == KindText {
				return nil, err
			}
			s.logger.WarnContext(ctx, "run evidence not added: the observation is full",
				slog.String("agent_request_id", in.runID.String()), slog.String("observation_id", parent.ID.String()))
			return added, nil
		case err != nil:
			return nil, err
		}
		added = append(added, row.ID.String())
	}
	return added, nil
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

func (s *Service) conclusionPanels(ctx context.Context, in conclusion) []preparedBlock {
	var out []preparedBlock
	for i, panel := range in.evidence {
		from, to := in.from, in.to
		if i < len(in.windows) {
			from, to = in.windows[i].From, in.windows[i].To
		}
		raw, err := json.Marshal(PanelBody{Panel: panel, From: &from, To: &to})
		if err == nil {
			raw, err = normalBody(KindPanel, raw)
		}
		if err != nil {
			s.logger.WarnContext(ctx, "run evidence panel skipped",
				logattrs.Failure("invalid_panel", err, slog.String("agent_request_id", in.runID.String()), slog.Int("evidence", i))...)
			continue
		}
		out = append(out, preparedBlock{kind: KindPanel, body: raw, width: WidthFull})
	}
	return out
}

func citeBlocks(ctx context.Context, q *dbsqlc.Queries, parent dbsqlc.Observation, runID pgtype.UUID, cited []string, who actor.Actor) error {
	run, err := q.RunBlockOfRun(ctx, dbsqlc.RunBlockOfRunParams{ObservationID: parent.ID, RunID: runID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("read run block: %w", err)
	}
	body, err := json.Marshal(runBody{RunID: runID.String(), Cites: cited})
	if err != nil {
		return fmt.Errorf("encode run block: %w", err)
	}
	updated, err := q.UpdateBlock(ctx, dbsqlc.UpdateBlockParams{
		ID: run.ID, Version: run.Version, FromStates: BlockMachine.From(BlockUpdate),
		Body: body, Width: run.Width, Position: run.Position, AgentText: true,
	})
	if err != nil {
		return fmt.Errorf("update run block: %w", err)
	}
	return appendEvent(ctx, q, activity.TypeObservationBlockUpdated, who, parent.ID, blockEvent(parent, updated))
}
