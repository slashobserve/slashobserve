package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const oldThreadTableName = `\m(thread_id_map|threads|thread_messages|thread_mentions)\M`

func TestOnlyTheChecksOfTheOldTablesStillNameThem(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if got := rawScalar[string](t, raw, `SELECT coalesce(string_agg(viewname, ', ' ORDER BY viewname), '') FROM pg_views WHERE schemaname = 'public' AND definition ~ $1`, oldThreadTableName); got != "" {
		t.Errorf("views that still read the old thread tables: %s", got)
	}
	got := rawScalar[string](t, raw, `SELECT coalesce(string_agg(p.proname, ', ' ORDER BY p.proname), '') FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.prosrc ~ $1`, oldThreadTableName)
	if want := "conversation_mirror_problems, schema_problems"; got != want {
		t.Errorf("functions that read the old thread tables = %q, want only %q", got, want)
	}
}
