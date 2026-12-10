package workspacesettings_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

func TestOnlyAReservedKeyIsReservedAndNoSettingIsOne(t *testing.T) {
	if !workspacesettings.IsReservedKey(workspacesettings.StarterImportKey) {
		t.Error("the starter import key is not reserved")
	}
	if workspacesettings.IsReservedKey("starter_other") || workspacesettings.IsReservedKey("") {
		t.Error("a key that is not reserved reads as reserved")
	}
	for _, info := range config.WorkspaceSettingInfos() {
		if workspacesettings.IsReservedKey(info.Key) {
			t.Errorf("the setting %s is reserved", info.Key)
		}
	}
	for _, key := range config.WorkspaceLimitKeys() {
		if workspacesettings.IsReservedKey(key) {
			t.Errorf("the limit %s is reserved", key)
		}
	}
	keys := workspacesettings.ReservedKeys()
	keys[0] = "changed"
	if !slices.Contains(workspacesettings.ReservedKeys(), workspacesettings.StarterImportKey) {
		t.Error("a caller changed the reserved keys")
	}
}

func TestAReservedKeyIsNeitherListedReadNorChangedThroughSettings(t *testing.T) {
	d := dbtest.New(t)
	store, _ := storeFor(t, d, loadEnv(t, nil))
	storeRow(t, d, workspace.DefaultID, workspacesettings.StarterImportKey, `{"folder_id": "x"}`, "workspace")
	ctx := defaultCtx(t)
	entries, err := store.Entries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if workspacesettings.IsReservedKey(e.Key) {
			t.Errorf("the settings list shows %s", e.Key)
		}
	}
	if got, err := store.For(ctx); err != nil || got != config.DefaultWorkspaceSettings() {
		t.Errorf("settings = %+v, %v", got, err)
	}
	value := "{}"
	for _, c := range []workspacesettings.Change{{Key: workspacesettings.StarterImportKey, Value: &value}, {Key: workspacesettings.StarterImportKey}} {
		var unknown *workspacesettings.UnknownSettingError
		if _, err := store.Apply(ctx, []workspacesettings.Change{c}, nil); !errors.As(err, &unknown) {
			t.Errorf("changing %s = %v, want an unknown setting", c.Key, err)
		}
	}
	var stored string
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT value FROM workspace_settings WHERE key = $1`, workspacesettings.StarterImportKey).Scan(&stored); err != nil || stored != `{"folder_id": "x"}` {
		t.Errorf("the stored row is %q (%v)", stored, err)
	}
}
