package revisions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
)

type RerunParams struct {
	From      *string
	To        *string
	TimeZone  *string
	AsOf      *string
	ClearAsOf bool
	Model     *string
	Effort    *string
}

func (p RerunParams) changesNothing() bool {
	return p.From == nil && p.To == nil && p.TimeZone == nil && p.AsOf == nil && !p.ClearAsOf && p.Model == nil && p.Effort == nil
}

type rerunKey struct{}

func withRerunOf(ctx context.Context, root pgtype.UUID) context.Context {
	return context.WithValue(ctx, rerunKey{}, root)
}

func rerunOf(ctx context.Context) pgtype.UUID {
	root, _ := ctx.Value(rerunKey{}).(pgtype.UUID)
	return root
}

func RerunRoot(row dbsqlc.AgentRequest) pgtype.UUID {
	if row.RerunOf.Valid {
		return row.RerunOf
	}
	return row.ID
}

func (s *Service) Rerun(ctx context.Context, id pgtype.UUID, by auth.Principal, p RerunParams) (dbsqlc.AgentRequest, error) {
	row, err := s.requesterRow(ctx, id, by)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	states, err := s.buildStates(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	build := states[row.ID]
	if !slices.Contains(allowedActions(factsOf(row, build, by, false, true)), ActionRerun) {
		return dbsqlc.AgentRequest{}, s.refusal(ctx, row, build, by, ActionRerun, "")
	}
	again, err := rerunRow(row, by, p, time.Now())
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if again, err = s.rerunChoice(ctx, again, p); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	assignee := assigneeOf(row)
	if assignee.builtin() && !s.Available() {
		return dbsqlc.AgentRequest{}, ErrUnavailable
	}
	if err := checkAssignee(ctx, s.db.Queries(), assignee, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	return s.resubmit(ctx, again, by, assignee, pgtype.UUID{}, continuation{})
}

func (s *Service) rerunChoice(ctx context.Context, again dbsqlc.AgentRequest, p RerunParams) (dbsqlc.AgentRequest, error) {
	model := p.Model
	if model == nil && p.Effort != nil && again.Model.Valid && s.Available() {
		models, err := s.catalogue.For(ctx)
		if err != nil {
			return again, err
		}
		if models.Lost(again.Model.String) {
			return again, fmt.Errorf("%w; %s is no longer offered", catalogue.ErrModelNotAllowed, again.Model.String)
		}
		kept := models.RunModel(again.Model.String)
		model = &kept
	}
	choice, err := s.ResolveChoice(ctx, model, p.Effort)
	if err != nil {
		return again, err
	}
	if choice.Model != "" {
		again.Model = pgtype.Text{String: choice.Model, Valid: true}
	}
	if choice.Effort != "" {
		again.Effort = pgtype.Text{String: choice.Effort, Valid: true}
	}
	return again, nil
}

func rerunRow(row dbsqlc.AgentRequest, by auth.Principal, p RerunParams, now time.Time) (dbsqlc.AgentRequest, error) {
	if p.changesNothing() {
		return row, refused("a re-run takes a new from and to, as_of, time_zone, model or effort")
	}
	scope := RunScopeOf(row)
	asOf, err := rerunAsOf(row, by, p, now)
	if err != nil {
		return row, err
	}
	from, to := p.From, p.To
	if from == nil && to == nil {
		from, to = windowOf(row, scope)
	}
	clock := now
	if asOf != nil {
		clock = *asOf
	}
	start, end, err := investigateWindow(from, to, clock, asOf != nil)
	if err != nil {
		return row, refused("%s", err.Error())
	}
	if p.TimeZone != nil {
		zone, err := CheckTimeZone(*p.TimeZone)
		if err != nil {
			return row, &StartError{Message: err.Error(), Cause: err}
		}
		scope.TimeZone = zone
	}
	scope.From, scope.To, scope.AsOf = "", "", asOf
	if start != nil {
		scope.From, scope.To = *from, *to
	}
	again := row
	again.ContextFrom, again.ContextTo = timestamptz(start), timestamptz(end)
	again.AsOf = timestamptz(asOf)
	again.TimeZone = pgtype.Text{String: scope.TimeZone, Valid: scope.TimeZone != ""}
	again.Scope = encodeScope(scope)
	again.RerunOf = RerunRoot(row)
	return again, nil
}

func rerunAsOf(row dbsqlc.AgentRequest, by auth.Principal, p RerunParams, now time.Time) (*time.Time, error) {
	switch {
	case p.ClearAsOf:
		return nil, nil
	case p.AsOf != nil:
		at, err := CheckAsOf(*p.AsOf, by, now)
		if errors.Is(err, ErrForbidden) {
			return nil, err
		}
		if err != nil {
			return nil, &StartError{Message: err.Error(), Cause: err}
		}
		return &at, nil
	}
	if err := keepAsOf(row, by); err != nil {
		return nil, err
	}
	return optionalTime(row.AsOf), nil
}

func windowOf(row dbsqlc.AgentRequest, scope Scope) (from, to *string) {
	switch {
	case scope.From != "" && scope.To != "":
		return &scope.From, &scope.To
	case row.ContextFrom.Valid && row.ContextTo.Valid:
		start, end := strconv.FormatInt(row.ContextFrom.Time.UnixMilli(), 10), strconv.FormatInt(row.ContextTo.Time.UnixMilli(), 10)
		return &start, &end
	}
	return nil, nil
}

func timestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

type runVersionJSON struct {
	ID        string  `json:"id"`
	State     State   `json:"state"`
	From      *string `json:"from"`
	To        *string `json:"to"`
	AsOf      *string `json:"as_of"`
	CreatedAt string  `json:"created_at"`
}

func (s *Service) runVersions(ctx context.Context, row dbsqlc.AgentRequest) ([]runVersionJSON, error) {
	if !row.ChatID.Valid {
		return []runVersionJSON{}, nil
	}
	rows, err := s.db.Queries().ListRunVersions(ctx, dbsqlc.ListRunVersionsParams{Root: RerunRoot(row), ChatID: row.ChatID})
	if err != nil {
		return nil, err
	}
	out := make([]runVersionJSON, len(rows))
	for i, v := range rows {
		out[i] = runVersionJSON{
			ID: v.ID.String(), State: State(v.State),
			From: httpapi.FormatOptionalTime(optionalTime(v.ContextFrom)), To: httpapi.FormatOptionalTime(optionalTime(v.ContextTo)),
			AsOf: httpapi.FormatOptionalTime(optionalTime(v.AsOf)), CreatedAt: httpapi.FormatTime(v.CreatedAt.Time),
		}
	}
	return out, nil
}
