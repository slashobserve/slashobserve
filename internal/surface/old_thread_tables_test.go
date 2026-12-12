package surface

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	oldThreadTable         = `(?:public\.)?"?(?:threads|thread_messages|thread_id_map|thread_mentions|thread_reads)\b"?`
	lastOldThreadMigration = 115
)

var oldThreadTableUse = regexp.MustCompile(`(?is)\b(?:from|join|update|into|using)\s+` + oldThreadTable + `|\bfrom\s[^;]{0,300}?,\s*` + oldThreadTable)

func TestNothingReadsOrWritesTheOldThreadTables(t *testing.T) {
	t.Parallel()
	check := func(where, sql string) {
		for _, match := range oldThreadTableUse.FindAllString(sql, -1) {
			t.Errorf("%s uses %q, but a thread is a message and its conversation, read through thread_homes and thread_roots", where, strings.Join(strings.Fields(match), " "))
		}
	}
	walk(t, filepath.Join("..", "db", "queries"), func(path string, body []byte) {
		check(path, string(body))
	})
	walk(t, filepath.Join("..", "db", "migrations"), func(path string, body []byte) {
		version, _, _ := strings.Cut(filepath.Base(path), "_")
		if n, err := strconv.Atoi(version); err == nil && n > lastOldThreadMigration {
			check(path, string(body))
		}
	})
	for _, root := range []string{filepath.Join("..", "..", "cmd"), filepath.Join("..", "..", "pkg"), ".."} {
		walk(t, root, func(path string, body []byte) {
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "dbsqlc") || strings.Contains(path, filepath.Join("db", "dbtest")) {
				return
			}
			for _, literal := range rawGoString.FindAllString(string(body), -1) {
				check(path, literal)
			}
		})
	}
}
