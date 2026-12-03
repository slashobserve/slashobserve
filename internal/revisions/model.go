package revisions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const CodeModelNotAllowed = "model_not_allowed"

var ErrModelNotAllowed = errors.New("model is not one the agent may run on")

type modelKey struct{}

func WithModels(models []string) Option {
	return func(s *Service) { s.models = slices.Clone(models) }
}

func (s *Service) Models() []string {
	return slices.Clone(s.models)
}

func (s *Service) checkModel(requested *string) (string, error) {
	switch {
	case requested == nil || !s.Available():
		return "", nil
	case !slices.Contains(s.models, *requested):
		return "", fmt.Errorf("%w; pick one of %s", ErrModelNotAllowed, strings.Join(s.models, ", "))
	}
	return *requested, nil
}

func (s *Service) WithRequestedModel(ctx context.Context, requested *string) (context.Context, error) {
	model, err := s.checkModel(requested)
	if err != nil {
		return ctx, err
	}
	return withModel(ctx, model), nil
}

func withModel(ctx context.Context, model string) context.Context {
	return context.WithValue(ctx, modelKey{}, model)
}

func (s *Service) runModel(chosen string) string {
	if slices.Contains(s.models, chosen) {
		return chosen
	}
	if len(s.models) > 0 {
		return s.models[0]
	}
	return ""
}

func (s *Service) modelColumn(ctx context.Context, assignee Assignee) pgtype.Text {
	if !assignee.builtin() || !s.Available() {
		return pgtype.Text{}
	}
	chosen, _ := ctx.Value(modelKey{}).(string)
	model := s.runModel(chosen)
	return pgtype.Text{String: model, Valid: model != ""}
}
