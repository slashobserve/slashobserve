package modelproviders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/llm/listing"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	EnvironmentKey = "environment"

	ListRefreshEvery = 6 * time.Hour

	refreshParallel  = 4
	availabilityPoll = 2 * time.Second
	environmentLabel = "the server's model provider"
)

type Lister interface {
	Available() bool
	List(ctx context.Context, req listing.Request) ([]listing.Model, error)
}

type ModelList struct {
	Models    []listing.Model
	Hidden    []string
	FetchedAt time.Time
	Failure   string
}

func (l ModelList) FailureMessage() string {
	if l.Failure == "" {
		return ""
	}
	return (&listing.Failure{Code: l.Failure}).Error()
}

func modelListOf(row dbsqlc.ModelProviderList) ModelList {
	list := ModelList{Hidden: slices.Clone(row.Hidden), Failure: row.Failure.String, FetchedAt: row.FetchedAt.Time}
	_ = json.Unmarshal(row.Models, &list.Models)
	return list
}

func (s *Service) lists(ctx context.Context) (map[string]ModelList, error) {
	rows, err := s.db.Queries().ListModelProviderLists(ctx)
	if err != nil {
		return nil, errors.Join(errors.New("list model provider lists"), err)
	}
	out := make(map[string]ModelList, len(rows))
	for _, row := range rows {
		out[row.Provider] = modelListOf(row)
	}
	return out, nil
}

func (s *Service) listFor(ctx context.Context, key string) (ModelList, error) {
	lists, err := s.lists(ctx)
	return lists[key], err
}

func (s *Service) Listable() bool { return s.lister != nil }

func (s *Service) requestOf(ctx context.Context, row dbsqlc.ModelProvider) (listing.Request, error) {
	req := listing.Request{Provider: harnessProvider(row.Kind), BaseURL: row.BaseUrl.String}
	if err := s.checkDialable(ctx, row); err != nil {
		var refused *claims.UnavailableError
		if errors.As(err, &refused) {
			return req, &listing.Failure{Code: listing.FailureRefused}
		}
		return req, err
	}
	if len(row.KeyCiphertext) == 0 {
		return req, nil
	}
	key, err := s.key.Open(ctx, sealed.PurposeModelProviderKey, row.ID, row.KeyCiphertext)
	switch {
	case errors.Is(err, sealed.ErrNoKey), errors.Is(err, sealed.ErrUnreadable):
		return req, &listing.Failure{Code: listing.FailureKey}
	case err != nil:
		return req, err
	}
	req.APIKey = string(key)
	return req, nil
}

func (s *Service) fetch(ctx context.Context, key string, build func() (listing.Request, error)) error {
	req, err := build()
	var models []listing.Model
	if err == nil {
		models, err = s.lister.List(ctx, req)
	}
	var failure *listing.Failure
	switch {
	case err == nil:
		raw, err := json.Marshal(models)
		if err != nil {
			return err
		}
		return s.db.Queries().SaveFetchedModels(ctx, dbsqlc.SaveFetchedModelsParams{
			Provider: key, Models: raw, FetchedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
		})
	case errors.As(err, &failure):
		return s.db.Queries().SaveModelListFailure(ctx, dbsqlc.SaveModelListFailureParams{Provider: key, Failure: pgtype.Text{String: failure.Code, Valid: true}})
	}
	return err
}

type listTarget struct {
	key     string
	request func() (listing.Request, error)
}

func (s *Service) targets(ctx context.Context) ([]listTarget, error) {
	rows, err := s.db.Queries().ListModelProviders(ctx)
	if err != nil {
		return nil, errors.Join(errors.New("list model providers"), err)
	}
	var targets []listTarget
	if s.envList.Provider != "" {
		targets = append(targets, listTarget{key: EnvironmentKey, request: func() (listing.Request, error) { return s.envList, nil }})
	}
	for _, row := range rows {
		targets = append(targets, listTarget{key: row.Uid, request: func() (listing.Request, error) { return s.requestOf(ctx, row) }})
	}
	return targets, nil
}

func (s *Service) Refresh(ctx context.Context) error {
	if s.lister == nil || !s.lister.Available() {
		return listing.ErrUnavailable
	}
	targets, err := s.targets(ctx)
	if err != nil {
		return err
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		gate = make(chan struct{}, refreshParallel)
	)
	for _, t := range targets {
		gate <- struct{}{}
		wg.Go(func() {
			defer func() { <-gate }()
			if err := s.fetch(ctx, t.key, t.request); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Service) refreshAfterSave(ctx context.Context, row dbsqlc.ModelProvider) {
	if s.lister == nil || !s.lister.Available() {
		return
	}
	err := s.fetch(ctx, row.Uid, func() (listing.Request, error) { return s.requestOf(ctx, row) })
	if err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, "model list refresh failed", logattrs.Failure("model_list_refresh_failed", err, slog.String("uid", row.Uid))...)
	}
}

func (s *Service) RunLists(ctx context.Context, served *workspace.Served, every time.Duration) {
	if s.lister == nil {
		return
	}
	for {
		wait := availabilityPoll
		if s.lister.Available() {
			s.refreshEveryWorkspace(ctx, served)
			wait = every
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (s *Service) refreshEveryWorkspace(ctx context.Context, served *workspace.Served) {
	for _, w := range served.All() {
		wctx := workspace.With(ctx, w)
		if err := s.Refresh(wctx); err != nil && ctx.Err() == nil && !errors.Is(err, listing.ErrUnavailable) {
			s.logger.WarnContext(wctx, "model list refresh failed", logattrs.Failure("model_list_refresh_failed", err)...)
		}
	}
}

func cleanHidden(models []string) ([]string, *config.FieldError) {
	out := make([]string, 0, len(models))
	for _, m := range models {
		m = strings.TrimSpace(m)
		if m == "" || utf8.RuneCountInString(m) > maxModelRunes || strings.ContainsFunc(m, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			return nil, &config.FieldError{Field: "models", Message: fmt.Sprintf("each model must be 1 to %d characters without spaces", maxModelRunes)}
		}
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	if len(out) > listing.MaxModels {
		return nil, &config.FieldError{Field: "models", Message: fmt.Sprintf("must list at most %d models", listing.MaxModels)}
	}
	return out, nil
}

type hiddenTarget struct {
	label  string
	typed  []string
	stored func(model string) string
	target audit.Target
}

func (s *Service) hiddenTarget(ctx context.Context, id string) (key string, t hiddenTarget, err error) {
	if id == EnvironmentKey {
		if s.env.Provider == "" {
			return "", t, ErrNotFound
		}
		return EnvironmentKey, hiddenTarget{
			label: environmentLabel, typed: s.env.Models, stored: func(m string) string { return m },
			target: audit.Target{Kind: targetKind, ID: EnvironmentKey, Name: environmentLabel},
		}, nil
	}
	var uuid pgtype.UUID
	if uuid.Scan(id) != nil {
		return "", t, ErrNotFound
	}
	row, err := s.db.Queries().GetModelProvider(ctx, uuid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", t, ErrNotFound
	}
	if err != nil {
		return "", t, err
	}
	return row.Uid, hiddenTarget{
		label: row.Label, typed: row.Models, stored: func(m string) string { return StoredModel(row.Uid, m) }, target: targetOf(row),
	}, nil
}

func (s *Service) SetHidden(ctx context.Context, id string, models []string) error {
	hidden, problem := cleanHidden(models)
	if problem != nil {
		return &InvalidError{Fields: []config.FieldError{*problem}}
	}
	key, target, err := s.hiddenTarget(ctx, id)
	if err != nil {
		return err
	}
	return s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		rows, err := q.ListModelProviderLists(ctx)
		if err != nil {
			return err
		}
		before := []string{}
		for _, row := range rows {
			if row.Provider == key {
				before = row.Hidden
			}
		}
		for _, m := range hidden {
			if slices.Contains(before, m) || slices.Contains(target.typed, m) {
				continue
			}
			inUse, err := q.StoredModelInUse(ctx, target.stored(m))
			if err != nil {
				return err
			}
			if inUse {
				return &InUseError{Label: target.label, Model: m}
			}
		}
		if err := q.SaveHiddenModels(ctx, dbsqlc.SaveHiddenModelsParams{Provider: key, Hidden: hidden}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: actionUpdate, Target: target.target, Data: map[string]any{
			"changes": map[string]any{"hidden_models": map[string]any{"from": slices.Clone(before), "to": slices.Clone(hidden)}},
		}})
	})
}
