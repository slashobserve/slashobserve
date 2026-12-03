package revisions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func modelService(models ...string) *Service {
	s := &Service{}
	WithBuiltInAgent()(s)
	WithModels(models)(s)
	return s
}

func TestAStartTakesOnlyAListedModel(t *testing.T) {
	s := modelService("default-m", "other-m")
	for _, tt := range []struct {
		name      string
		requested *string
		want      string
		refused   bool
	}{
		{name: "none sent", requested: nil, want: ""},
		{name: "the default", requested: new("default-m"), want: "default-m"},
		{name: "another listed one", requested: new("other-m"), want: "other-m"},
		{name: "an unlisted one", requested: new("third-m"), refused: true},
		{name: "empty", requested: new(""), refused: true},
		{name: "a listed one with spaces", requested: new(" other-m"), refused: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.checkModel(tt.requested)
			if tt.refused {
				if !errors.Is(err, ErrModelNotAllowed) || !strings.Contains(err.Error(), "default-m, other-m") {
					t.Fatalf("checkModel = %v, want ErrModelNotAllowed naming the listed models", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("checkModel = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestWithoutTheAgentAModelIsNotChecked(t *testing.T) {
	if got, err := (&Service{}).checkModel(new("any")); err != nil || got != "" {
		t.Fatalf("checkModel = %q, %v, want nothing, so the start answers agent_unavailable", got, err)
	}
}

func TestARunRecordsTheModelItRunsOn(t *testing.T) {
	s := modelService("default-m", "other-m")
	connected := Assignee{Kind: AssignGrant, ID: pgtype.UUID{Valid: true}}
	for _, tt := range []struct {
		name     string
		chosen   string
		assignee Assignee
		want     pgtype.Text
	}{
		{name: "none chosen records the default", want: pgtype.Text{String: "default-m", Valid: true}},
		{name: "a chosen one", chosen: "other-m", want: pgtype.Text{String: "other-m", Valid: true}},
		{name: "one no longer listed falls back to the default", chosen: "gone-m", want: pgtype.Text{String: "default-m", Valid: true}},
		{name: "a connected agent's run records none", chosen: "other-m", assignee: connected},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.chosen != "" {
				ctx = withModel(ctx, tt.chosen)
			}
			if got := s.modelColumn(ctx, tt.assignee); got != tt.want {
				t.Fatalf("modelColumn = %+v, want %+v", got, tt.want)
			}
		})
	}
	if got := (&Service{}).modelColumn(context.Background(), Assignee{}); got.Valid {
		t.Fatalf("without the agent modelColumn = %+v, want none", got)
	}
}
