package secretkeys

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type cacheKey struct {
	workspace uuid.UUID
	version   uint32
}

type Keyring struct {
	db      *db.DB
	install sealed.Key

	mu   sync.Mutex
	keys map[cacheKey]sealed.DataKey
}

func New(database *db.DB, install sealed.Key) *Keyring {
	return &Keyring{db: database, install: install, keys: map[cacheKey]sealed.DataKey{}}
}

func (k *Keyring) Set() bool {
	return k.install.Set()
}

func (k *Keyring) Seal(ctx context.Context, purpose string, id pgtype.UUID, plain []byte) ([]byte, error) {
	if !k.Set() {
		return nil, sealed.ErrNoKey
	}
	key, err := k.active(ctx)
	if err != nil {
		return nil, err
	}
	return key.Seal(purpose, id, plain)
}

func (k *Keyring) Open(ctx context.Context, purpose string, id pgtype.UUID, data []byte) ([]byte, error) {
	if !k.Set() {
		return nil, sealed.ErrNoKey
	}
	version, headed := sealed.VersionOf(data)
	if !headed {
		return k.install.Open(ctx, purpose, id, data)
	}
	key, found, err := k.byVersion(ctx, version)
	if err != nil {
		return nil, err
	}
	if found {
		if plain, err := key.Open(purpose, id, data); err == nil {
			return plain, nil
		}
	}
	return k.install.Open(ctx, purpose, id, data)
}

func (k *Keyring) Destroy(ctx context.Context) error {
	err := k.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := q.LockWorkspaceSecretKeys(ctx); err != nil {
			return err
		}
		return q.DeleteWorkspaceSecretKeys(ctx)
	})
	if err != nil {
		return fmt.Errorf("destroy the workspace's secret keys: %w", err)
	}
	k.forget(ctx)
	return nil
}

func (k *Keyring) active(ctx context.Context) (sealed.DataKey, error) {
	row, err := k.db.Queries().GetActiveWorkspaceSecretKey(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return k.create(ctx)
	}
	if err != nil {
		return sealed.DataKey{}, fmt.Errorf("read the workspace's active secret key: %w", err)
	}
	return k.unwrap(row.WorkspaceID, row.Version, row.SealedKey)
}

func (k *Keyring) create(ctx context.Context) (sealed.DataKey, error) {
	var key sealed.DataKey
	err := k.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := q.LockWorkspaceSecretKeys(ctx); err != nil {
			return err
		}
		var err error
		key, err = k.ensureActive(ctx, q)
		return err
	})
	if err != nil {
		return sealed.DataKey{}, fmt.Errorf("create the workspace's secret key: %w", err)
	}
	return key, nil
}

func (k *Keyring) ensureActive(ctx context.Context, q *dbsqlc.Queries) (sealed.DataKey, error) {
	row, err := q.GetActiveWorkspaceSecretKey(ctx)
	if err == nil {
		return k.unwrap(row.WorkspaceID, row.Version, row.SealedKey)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return sealed.DataKey{}, err
	}
	return k.insertActive(ctx, q)
}

func (k *Keyring) insertActive(ctx context.Context, q *dbsqlc.Queries) (sealed.DataKey, error) {
	workspaceID, err := q.CurrentSecretKeyWorkspace(ctx)
	if err != nil {
		return sealed.DataKey{}, err
	}
	version, err := q.NextWorkspaceSecretKeyVersion(ctx)
	if err != nil {
		return sealed.DataKey{}, err
	}
	key, err := sealed.NewDataKey(uint32(version)) //nolint:gosec // the version counts keys of one workspace
	if err != nil {
		return sealed.DataKey{}, err
	}
	wrapped, err := k.install.WrapDataKey(workspaceID.Bytes, key)
	if err != nil {
		return sealed.DataKey{}, err
	}
	if err := q.InsertActiveWorkspaceSecretKey(ctx, dbsqlc.InsertActiveWorkspaceSecretKeyParams{Version: version, SealedKey: wrapped}); err != nil {
		return sealed.DataKey{}, err
	}
	return key, nil
}

func (k *Keyring) byVersion(ctx context.Context, version uint32) (sealed.DataKey, bool, error) {
	at := cacheKey{workspace: workspaceOf(ctx), version: version}
	k.mu.Lock()
	key, cached := k.keys[at]
	k.mu.Unlock()
	if cached {
		return key, true, nil
	}
	row, err := k.db.Queries().GetWorkspaceSecretKey(ctx, int32(version)) //nolint:gosec // VersionOf bounds it to 31 bits
	if errors.Is(err, pgx.ErrNoRows) {
		return sealed.DataKey{}, false, nil
	}
	if err != nil {
		return sealed.DataKey{}, false, fmt.Errorf("read the workspace's secret key: %w", err)
	}
	key, err = k.unwrap(row.WorkspaceID, row.Version, row.SealedKey)
	if err != nil {
		return sealed.DataKey{}, false, nil
	}
	k.mu.Lock()
	k.keys[at] = key
	k.mu.Unlock()
	return key, true, nil
}

func (k *Keyring) unwrap(workspaceID pgtype.UUID, version int32, wrapped []byte) (sealed.DataKey, error) {
	key, err := k.install.UnwrapDataKey(workspaceID.Bytes, uint32(version), wrapped) //nolint:gosec // the column is checked positive
	if err != nil {
		return sealed.DataKey{}, fmt.Errorf("open the workspace's secret key with SLASHOBSERVE_SECRET_KEY: %w", err)
	}
	return key, nil
}

func (k *Keyring) forget(ctx context.Context) {
	w := workspaceOf(ctx)
	k.mu.Lock()
	defer k.mu.Unlock()
	for at := range k.keys {
		if at.workspace == w {
			delete(k.keys, at)
		}
	}
}

func workspaceOf(ctx context.Context) uuid.UUID {
	w, _ := workspace.From(ctx)
	return w.ID
}
