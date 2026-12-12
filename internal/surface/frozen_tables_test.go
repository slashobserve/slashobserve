package surface

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var frozenTableUse = regexp.MustCompile(`(?i)\b(from|join|update|into|using)\s+(chats|chat_queued_turns)\b`)

func TestNoQueryReadsOrWritesTheFrozenChatTables(t *testing.T) {
	t.Parallel()
	queries := os.DirFS(filepath.Join("..", "db", "queries"))
	err := fs.WalkDir(queries, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".sql") {
			return err
		}
		body, err := fs.ReadFile(queries, path)
		if err != nil {
			return err
		}
		for _, match := range frozenTableUse.FindAllString(string(body), -1) {
			t.Errorf("%s uses %q, but chats and chat_queued_turns are no longer read or written: a chat is its private conversation", path, match)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
