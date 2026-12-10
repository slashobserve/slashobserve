package surface

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
)

var oldAgentName = []byte("Observe" + " Agent")

var keepsTheOldAgentName = []string{
	"internal/db/dbtest/conversations_fixture.sql",
}

func filesNamingTheOldAgent(root fs.FS) ([]string, error) {
	var found []string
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
		if entry.Type()&fs.ModeSymlink != 0 || slices.Contains(keepsTheOldAgentName, name) || path.Base(name) == "CHANGELOG.md" {
			return nil
		}
		body, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if bytes.Contains(body, oldAgentName) {
			found = append(found, name)
		}
		return nil
	})
	return found, err
}

func TestTheBuiltInAgentIsCalledObserverEverywhere(t *testing.T) {
	t.Parallel()
	found, err := filesNamingTheOldAgent(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range found {
		t.Errorf("%s still names the built-in agent %q; it is Observer", name, oldAgentName)
	}
}

func TestTheOldNameScanSkipsSymlinksAndChangelogs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/page.md", "Ask "+string(oldAgentName)+".")
	write("docs/fine.md", "Ask Observer.")
	write("sub/CHANGELOG.md", string(oldAgentName))
	if err := os.Symlink(filepath.Join(dir, "docs"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	found, err := filesNamingTheOldAgent(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(found, []string{"docs/page.md"}) {
		t.Errorf("found %v, want only docs/page.md", found)
	}
}
