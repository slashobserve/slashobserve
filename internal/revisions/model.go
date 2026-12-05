package revisions

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
)

const (
	CodeModelNotAllowed  = catalogue.CodeModelNotAllowed
	CodeEffortNotAllowed = catalogue.CodeEffortNotAllowed
)

var (
	ErrModelNotAllowed  = catalogue.ErrModelNotAllowed
	ErrEffortNotAllowed = catalogue.ErrEffortNotAllowed
)

type choiceKey struct{}

func WithCatalogue(c catalogue.Catalogue) Option {
	return func(s *Service) { s.catalogue = c }
}

func (s *Service) Catalogue() catalogue.Catalogue { return s.catalogue }

func ChoiceCode(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrModelNotAllowed):
		return CodeModelNotAllowed, true
	case errors.Is(err, ErrEffortNotAllowed):
		return CodeEffortNotAllowed, true
	}
	return "", false
}

func (s *Service) checkChoice(model, effort *string) (catalogue.Choice, error) {
	if (model == nil && effort == nil) || !s.Available() {
		return catalogue.Choice{}, nil
	}
	return s.catalogue.Resolve(model, effort)
}

func (s *Service) WithRequestedChoice(ctx context.Context, model, effort *string) (context.Context, error) {
	choice, err := s.checkChoice(model, effort)
	if err != nil {
		return ctx, err
	}
	return withChoice(ctx, choice), nil
}

func withChoice(ctx context.Context, choice catalogue.Choice) context.Context {
	return context.WithValue(ctx, choiceKey{}, choice)
}

func choiceOf(ctx context.Context) catalogue.Choice {
	choice, _ := ctx.Value(choiceKey{}).(catalogue.Choice)
	return choice
}

func (s *Service) modelColumn(ctx context.Context, assignee Assignee) pgtype.Text {
	if !assignee.builtin() || !s.Available() {
		return pgtype.Text{}
	}
	model := s.catalogue.RunModel(choiceOf(ctx).Model)
	return pgtype.Text{String: model, Valid: model != ""}
}

func (s *Service) effortColumn(ctx context.Context, assignee Assignee) pgtype.Text {
	chosen := choiceOf(ctx).Effort
	if !assignee.builtin() || !s.Available() {
		return pgtype.Text{}
	}
	return pgtype.Text{String: chosen, Valid: chosen != ""}
}

func (s *Service) effortOf(row dbsqlc.AgentRequest, usage *Usage) string {
	if usage != nil && usage.Effort != "" {
		return usage.Effort
	}
	if row.Effort.Valid || !row.Model.Valid || !s.Available() {
		return row.Effort.String
	}
	return s.catalogue.RunEffort(s.catalogue.RunModel(row.Model.String), "", RequestOf(row).Investigates())
}
