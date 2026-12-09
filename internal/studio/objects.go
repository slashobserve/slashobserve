package studio

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/objects"
)

func (s *Service) Objects() []objects.Kind {
	return []objects.Kind{savedAgentObjects{s}}
}

type savedAgentObjects struct{ s *Service }

func (savedAgentObjects) Name() string { return "saved_agent" }

func (k savedAgentObjects) Card(ctx context.Context, p auth.Principal, ref objects.Ref, _ int) (objects.Card, error) {
	a, err := k.s.readable(ctx, p, ref.ID)
	if err != nil {
		return objects.Card{}, err
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Saved agent, %s, owned by %s.\n", a.State, a.Owner.Name)
	if len(a.Tools) > 0 {
		fmt.Fprintf(&text, "Tools: %s\n", strings.Join(a.Tools, ", "))
	}
	fmt.Fprintf(&text, "Instructions: %s", a.Instructions)
	card := objects.Card{Ref: objects.Ref{Kind: "saved_agent", ID: a.ID}, Title: a.Name, Text: text.String()}
	if a.ObservationID != "" {
		card.Links = append(card.Links, objects.Ref{Kind: "observation", ID: a.ObservationID})
		if id, err := db.ParseUUID(a.ObservationID); err == nil {
			if placed, err := k.s.Observations.Access(ctx, p, id); err == nil {
				card.Folder, card.AdminsOnly = placed.Folder.String(), placed.AdminsOnly
			}
		}
	}
	for _, uid := range a.DatasourceUIDs {
		card.Links = append(card.Links, objects.Ref{Kind: "datasource", ID: uid})
	}
	return card, nil
}

func (k savedAgentObjects) State(ctx context.Context, p auth.Principal, ref objects.Ref) (lifecycle.View, error) {
	a, err := k.s.readable(ctx, p, ref.ID)
	if err != nil {
		return lifecycle.View{}, err
	}
	return lifecycle.ViewOf(a.State, a.AllowedActions), nil
}

func (s *Service) readable(ctx context.Context, p auth.Principal, rawID string) (Agent, error) {
	id, err := db.ParseUUID(rawID)
	if err != nil {
		return Agent{}, objects.ErrNotFound
	}
	a, err := s.Get(ctx, p, id)
	if errors.Is(err, ErrNotFound) {
		return Agent{}, objects.ErrNotFound
	}
	return a, err
}
