package app

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/secretkeys"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheFirstStartSealsTheStoredSecretsOfEveryServedWorkspace(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, logs := logtest.New()
	install := sealed.Key("0123456789abcdef0123456789abcdef")
	other := workspace.Workspace{ID: uuid.New()}
	d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'second', 'Second')`, other.ID)
	stored := map[uuid.UUID]uuid.UUID{}
	for _, w := range []workspace.Workspace{workspace.Default(), other} {
		id := uuid.New()
		legacy, err := install.Seal(t.Context(), sealed.PurposeDatasourceSecrets, pgtype.UUID{Bytes: id, Valid: true}, []byte(`{"password":"p"}`))
		if err != nil {
			t.Fatal(err)
		}
		d.Exec(t, `INSERT INTO datasources (id, workspace_id, uid, type, name, config, secrets, secret_names) VALUES ($1, $2, 'ds', 'prometheus', 'ds', '{}'::jsonb, $3, ARRAY['password'])`, id, w.ID, legacy)
		stored[w.ID] = id
	}
	ring := secretkeys.New(d.DB, install, logger)
	if err := resealStoredSecrets(t.Context(), ring, workspace.NewServed(workspace.Default(), other), logger); err != nil {
		t.Fatal(err)
	}
	for workspaceID, id := range stored {
		var raw []byte
		if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT secrets FROM datasources WHERE id = $1`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if version, headed := sealed.VersionOf(raw); !headed || version != 1 {
			t.Errorf("workspace %s: stored secret has version %d, headed %v", workspaceID, version, headed)
		}
		var keys int
		if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM workspace_secret_keys WHERE workspace_id = $1 AND state = 'active'`, workspaceID).Scan(&keys); err != nil || keys != 1 {
			t.Errorf("workspace %s has %d active keys, %v", workspaceID, keys, err)
		}
	}
	logs.AssertAbsent(t, "password")
}
