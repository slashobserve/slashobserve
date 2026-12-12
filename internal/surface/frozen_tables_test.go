package surface

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	frozenChatTable   = `(?:public\.)?"?(?:chats|chat_queued_turns)\b"?`
	lastChatMigration = 108
)

var (
	frozenTableUse = regexp.MustCompile(`(?is)\b(?:from|join|update|into|using)\s+` + frozenChatTable + `|\bfrom\s[^;]{0,300}?,\s*` + frozenChatTable)
	rawGoString    = regexp.MustCompile("(?s)`[^`]*`")
)

func TestNothingReadsOrWritesTheFrozenChatTables(t *testing.T) {
	t.Parallel()
	check := func(where, sql string) {
		for _, match := range frozenTableUse.FindAllString(sql, -1) {
			t.Errorf("%s uses %q, but chats and chat_queued_turns are no longer read or written: a chat is its private conversation", where, strings.Join(strings.Fields(match), " "))
		}
	}
	walk(t, filepath.Join("..", "db", "queries"), func(path string, body []byte) {
		check(path, string(body))
	})
	walk(t, filepath.Join("..", "db", "migrations"), func(path string, body []byte) {
		version, _, _ := strings.Cut(filepath.Base(path), "_")
		if n, err := strconv.Atoi(version); err == nil && n > lastChatMigration {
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

func walk(t *testing.T, root string, visit func(path string, body []byte)) {
	t.Helper()
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		visit(filepath.Join(root, path), body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
