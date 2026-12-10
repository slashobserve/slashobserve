package surface

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"slices"
	"testing"
)

var oldAgentName = []byte("Observe" + " Agent")

var keepsTheOldAgentName = []string{
	"internal/db/dbtest/conversations_fixture.sql",
}

func TestTheBuiltInAgentIsCalledObserverEverywhere(t *testing.T) {
	t.Parallel()
	root := os.DirFS("../..")
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains([]string{"node_modules", ".git", ".claude", "dist", "bin", ".venv"}, entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if slices.Contains(keepsTheOldAgentName, name) || path.Base(name) == "CHANGELOG.md" {
			return nil
		}
		body, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if bytes.Contains(body, oldAgentName) {
			t.Errorf("%s still names the built-in agent %q; it is Observer", name, oldAgentName)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
