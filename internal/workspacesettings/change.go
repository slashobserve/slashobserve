package workspacesettings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const MaxNameRunes = 80

var (
	ErrNameInvalid       = errors.New("the workspace name must be 1 to 80 characters with no line breaks")
	ErrNothingToChange   = errors.New("nothing to change")
	ErrDailySpendOverCap = errors.New("agent_daily_max_cost_usd is above the daily spend limit set for this workspace")
)

type SetByEnvironmentError struct {
	Key         string
	Environment string
}

func (e *SetByEnvironmentError) Error() string {
	return fmt.Sprintf("%s is set by the server's environment (%s); change it there and restart", e.Key, e.Environment)
}

type UnknownSettingError struct{ Key string }

func (e *UnknownSettingError) Error() string { return fmt.Sprintf("unknown setting %q", e.Key) }

type InvalidValueError struct{ Err error }

func (e *InvalidValueError) Error() string { return e.Err.Error() }
func (e *InvalidValueError) Unwrap() error { return e.Err }

type Entry struct {
	Key         string
	Value       string
	Default     string
	Source      string
	Environment string
}

type Change struct {
	Key   string
	Value *string
}

type Changed struct {
	Set   []string
	Reset []string
}

func (s *Store) Entries(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.Queries().ListWorkspaceSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the workspace settings: %w", err)
	}
	stored := make(map[string]dbsqlc.ListWorkspaceSettingsRow, len(rows))
	for _, row := range rows {
		stored[row.Key] = row
	}
	infos := config.WorkspaceSettingInfos()
	out := make([]Entry, 0, len(infos))
	for _, info := range infos {
		entry := Entry{Key: info.Key, Value: info.Default, Default: info.Default, Source: SourceDefault, Environment: info.Environment}
		if row, ok := stored[info.Key]; ok {
			entry.Value, entry.Source = row.Value, row.Source
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *Store) LimitEntries(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.Queries().ListWorkspaceSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the workspace limits: %w", err)
	}
	out := make(map[string]string, len(config.WorkspaceLimitKeys()))
	for _, row := range rows {
		if slices.Contains(config.WorkspaceLimitKeys(), row.Key) {
			out[row.Key] = row.Value
		}
	}
	return out, nil
}

func (s *Store) Change(ctx context.Context, changes []Change) (Changed, error) {
	return s.write(ctx, changes, SourceWorkspace, false)
}

func (s *Store) ChangeLimits(ctx context.Context, changes []Change) (Changed, error) {
	return s.write(ctx, changes, SourceWorkspace, true)
}

func (s *Store) write(ctx context.Context, changes []Change, source string, limits bool) (Changed, error) {
	if len(changes) == 0 {
		return Changed{}, ErrNothingToChange
	}
	var done Changed
	err := s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		done = Changed{}
		if err := q.LockWorkspaceSettings(ctx); err != nil {
			return err
		}
		rows, err := q.ListWorkspaceSettings(ctx)
		if err != nil {
			return err
		}
		stored := make(map[string]dbsqlc.ListWorkspaceSettingsRow, len(rows))
		for _, row := range rows {
			stored[row.Key] = row
		}
		for _, change := range changes {
			if err := s.apply(ctx, q, stored, change, source, limits, &done); err != nil {
				return err
			}
		}
		if limits {
			return nil
		}
		return s.checkCeiling(ctx, q)
	})
	return done, err
}

func (s *Store) apply(ctx context.Context, q *dbsqlc.Queries, stored map[string]dbsqlc.ListWorkspaceSettingsRow, change Change, source string, limits bool, done *Changed) error {
	env, known := environmentOf(change.Key, limits)
	if !known {
		return &UnknownSettingError{Key: change.Key}
	}
	if row, ok := stored[change.Key]; ok && row.Source == SourceEnvironment {
		return &SetByEnvironmentError{Key: change.Key, Environment: env}
	}
	if change.Value == nil {
		done.Reset = append(done.Reset, change.Key)
		return q.DeleteWorkspaceSetting(ctx, change.Key)
	}
	value := strings.TrimSpace(*change.Value)
	if _, err := withRow(config.DefaultWorkspaceSettings(), change.Key, value); err != nil {
		return &InvalidValueError{Err: err}
	}
	done.Set = append(done.Set, change.Key)
	return q.UpsertWorkspaceSetting(ctx, dbsqlc.UpsertWorkspaceSettingParams{Key: change.Key, Value: value, Source: source})
}

func environmentOf(key string, limits bool) (string, bool) {
	if limits {
		return "", slices.Contains(config.WorkspaceLimitKeys(), key)
	}
	for _, info := range config.WorkspaceSettingInfos() {
		if info.Key == key {
			return info.Environment, true
		}
	}
	return "", false
}

func (s *Store) checkCeiling(ctx context.Context, q *dbsqlc.Queries) error {
	rows, err := q.ListWorkspaceSettings(ctx)
	if err != nil {
		return err
	}
	settings := config.DefaultWorkspaceSettings()
	for _, row := range rows {
		if next, err := withRow(settings, row.Key, row.Value); err == nil {
			settings = next
		}
	}
	if ceiling := settings.Limits.DailySpendUSD; ceiling > 0 && settings.AgentDailyMaxCostUSD > ceiling {
		return fmt.Errorf("%w: at most $%g", ErrDailySpendOverCap, ceiling)
	}
	return nil
}

func (s *Store) Name(ctx context.Context) (slug, name string, err error) {
	row, err := s.db.Queries().GetOwnWorkspace(ctx)
	if err != nil {
		return "", "", fmt.Errorf("read the workspace name: %w", err)
	}
	return row.Slug, row.Name, nil
}

func (s *Store) Rename(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameRunes || strings.ContainsAny(name, "\r\n\x00") {
		return "", ErrNameInvalid
	}
	if _, err := s.db.Queries().RenameOwnWorkspace(ctx, name); err != nil {
		return "", fmt.Errorf("rename the workspace: %w", err)
	}
	return name, nil
}
