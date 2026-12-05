package workspacesettings

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	sourceEnvironment = "environment"
	sourceWorkspace   = "workspace"
)

var (
	ErrSetByEnvironment = errors.New("the setting is set by the server's environment")
	ErrInvalidValue     = errors.New("invalid workspace setting value")
)

type Store struct {
	db *db.DB
}

func New(database *db.DB) *Store {
	return &Store{db: database}
}

func (s *Store) For(ctx context.Context) (config.WorkspaceSettings, error) {
	rows, err := s.db.Queries().ListWorkspaceSettings(ctx)
	if err != nil {
		return config.WorkspaceSettings{}, fmt.Errorf("read the workspace settings: %w", err)
	}
	settings := config.DefaultWorkspaceSettings()
	for _, row := range rows {
		next, err := settings.With(row.Key, row.Value)
		switch {
		case errors.Is(err, config.ErrUnknownWorkspaceSetting):
			continue
		case err != nil:
			return config.WorkspaceSettings{}, fmt.Errorf("read the workspace settings: %w", err)
		}
		settings = next
	}
	return settings, nil
}

func (s *Store) Set(ctx context.Context, key, raw string) error {
	raw = strings.TrimSpace(raw)
	_, err := config.DefaultWorkspaceSettings().With(key, raw)
	switch {
	case errors.Is(err, config.ErrUnknownWorkspaceSetting):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", ErrInvalidValue, err)
	}
	return s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := q.LockWorkspaceSettings(ctx); err != nil {
			return err
		}
		current, err := q.GetWorkspaceSetting(ctx, key)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && current.Source == sourceEnvironment {
			return ErrSetByEnvironment
		}
		return q.UpsertWorkspaceSetting(ctx, dbsqlc.UpsertWorkspaceSettingParams{Key: key, Value: raw, Source: sourceWorkspace})
	})
}

func (s *Store) SeedFromEnvironment(ctx context.Context, given map[string]string) error {
	keys := slices.AppendSeq(make([]string, 0, len(given)), maps.Keys(given))
	slices.Sort(keys)
	err := s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := q.LockWorkspaceSettings(ctx); err != nil {
			return err
		}
		for _, key := range keys {
			if err := q.UpsertWorkspaceSetting(ctx, dbsqlc.UpsertWorkspaceSettingParams{Key: key, Value: given[key], Source: sourceEnvironment}); err != nil {
				return err
			}
		}
		return q.DeleteWorkspaceSettingsFromEnvironmentExcept(ctx, keys)
	})
	if err != nil {
		return fmt.Errorf("store the environment's workspace settings: %w", err)
	}
	return nil
}
