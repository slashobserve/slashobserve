package modelproviders

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/egress"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
	"github.com/slashobserve/slashobserve/internal/llm/pricing"
	"github.com/slashobserve/slashobserve/internal/sealed"
)

const defaultAnthropicEffort = "medium"

func (s *Service) For(ctx context.Context) (catalogue.Catalogue, error) {
	if s.env.Provider == "" {
		return catalogue.Catalogue{}, nil
	}
	rows, err := s.db.Queries().ListModelProviders(ctx)
	if err != nil {
		return catalogue.Catalogue{}, fmt.Errorf("list model providers: %w", err)
	}
	lists, err := s.lists(ctx)
	if err != nil {
		return catalogue.Catalogue{}, err
	}
	costLimited, err := s.costLimited(ctx)
	if err != nil {
		return catalogue.Catalogue{}, err
	}
	parts := make([]catalogue.Catalogue, 0, len(rows)+1)
	parts = append(parts, s.envCatalogue(lists[EnvironmentKey], costLimited))
	for _, row := range rows {
		parts = append(parts, s.catalogueOf(row, lists[row.Uid], costLimited))
	}
	return catalogue.Merge(parts...), nil
}

func (s *Service) costLimited(ctx context.Context) (bool, error) {
	if s.limits == nil {
		return false, nil
	}
	settings, err := s.limits.For(ctx)
	if err != nil {
		return false, fmt.Errorf("read the workspace cost limits: %w", err)
	}
	return settings.AgentRunMaxCostUSD > 0 || settings.AgentDailyMaxCostUSD > 0, nil
}

func (s *Service) envCatalogue(list ModelList, costLimited bool) catalogue.Catalogue {
	in := s.env
	in.Fetched, in.Hidden, in.PricedOnly = list.Models, list.Hidden, costLimited
	return catalogue.New(in)
}

func (s *Service) catalogueOf(row dbsqlc.ModelProvider, list ModelList, costLimited bool) catalogue.Catalogue {
	effort, questionEffort := row.DefaultEffort.String, row.DefaultEffort.String
	if row.Kind == KindAnthropic {
		effort = cmp.Or(effort, defaultAnthropicEffort)
		questionEffort = cmp.Or(row.DefaultEffort.String, config.DefaultQuestionEffort)
	}
	prices := s.prices
	if row.Kind == KindOpenAICompatible {
		prices = pricing.Table{}
	}
	return catalogue.New(catalogue.Input{
		Provider:       row.Uid,
		ProviderLabel:  row.Label,
		Record:         true,
		Models:         row.Models,
		Fetched:        list.Models,
		Hidden:         list.Hidden,
		PricedOnly:     costLimited,
		Efforts:        effortsOf(row.Kind),
		Effort:         effort,
		QuestionEffort: questionEffort,
		Prices:         prices,
	})
}

func unavailable(reason string) error { return &claims.UnavailableError{Reason: reason} }

func (s *Service) ProviderSettings(ctx context.Context, base claims.ModelSettings, stored string) (claims.ModelSettings, bool, error) {
	uid, model, named := parseStored(stored)
	if !named {
		return base, false, nil
	}
	row, err := s.db.Queries().GetModelProviderByUID(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return base, true, unavailable("the model provider this run asked for no longer exists")
	}
	if err != nil {
		return base, true, fmt.Errorf("get model provider: %w", err)
	}
	settings := base
	settings.Model = model
	settings.Effort = row.DefaultEffort.String
	if base.Provider == config.LLMProviderReplay {
		return settings, true, nil
	}
	if err := s.checkDialable(ctx, row); err != nil {
		return base, true, err
	}
	settings.Provider = harnessProvider(row.Kind)
	settings.BaseURL = row.BaseUrl.String
	settings.APIKey = ""
	if len(row.KeyCiphertext) > 0 {
		key, err := s.key.Open(ctx, sealed.PurposeModelProviderKey, row.ID, row.KeyCiphertext)
		switch {
		case errors.Is(err, sealed.ErrNoKey):
			return base, true, unavailable("SLASHOBSERVE_SECRET_KEY is not set, so the key of model provider " + row.Label + " cannot be read")
		case errors.Is(err, sealed.ErrUnreadable):
			return base, true, unavailable("the key of model provider " + row.Label + " cannot be read with the current SLASHOBSERVE_SECRET_KEY; enter it again")
		case err != nil:
			return base, true, err
		}
		settings.APIKey = string(key)
	}
	return settings, true, nil
}

func (s *Service) checkDialable(ctx context.Context, row dbsqlc.ModelProvider) error {
	if !row.BaseUrl.Valid {
		return nil
	}
	host, problem := endpointOf(row.BaseUrl.String)
	if problem != nil {
		return unavailable("the address of model provider " + row.Label + " is refused: " + problem.Message)
	}
	list, err := s.domains.Allowed(ctx)
	if err != nil {
		return err
	}
	switch err := s.refusal(list, &host, false); {
	case errors.Is(err, egress.ErrNotAllowed):
		return unavailable(host.host + " is not on the outbound allowlist, so model provider " + row.Label + " cannot be called")
	case errors.Is(err, ErrAddressRefused):
		return unavailable("the address of model provider " + row.Label + " cannot be called while the outbound allowlist is set by configuration")
	case err != nil:
		return err
	}
	return nil
}
