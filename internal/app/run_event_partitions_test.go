package app

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/runevents"
)

func TestAStartWithABusyRunsTableOnlyWarnsAboutRunEventPartitions(t *testing.T) {
	d := dbtest.New(t)
	tx, err := d.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.ExecContext(t.Context(), "UPDATE runs SET state = state"); err != nil {
		t.Fatal(err)
	}
	logger, logs := logtest.New()

	prepareRunEventPartitions(t.Context(), runevents.New(d.DB), logger)

	if !strings.Contains(logs.String(), "run event partitions not prepared") {
		t.Errorf("logs = %s", logs.String())
	}
}
