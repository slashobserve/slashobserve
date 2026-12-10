package tools

import (
	"slices"
	"strings"
	"testing"
)

func TestEveryRenamedToolPointsAtACurrentToolAndNoRegisteredName(t *testing.T) {
	t.Parallel()
	r := registry(false)
	for _, row := range renamedTools {
		if !slices.ContainsFunc(r.List(), func(tl Tool) bool { return tl.Name == row.current }) {
			t.Errorf("%s is renamed to %s, which no tool is called", row.old, row.current)
		}
		if slices.ContainsFunc(r.List(), func(tl Tool) bool { return tl.Name == row.old }) {
			t.Errorf("%s is renamed but List still has it", row.old)
		}
	}
}

func TestARenamedToolKeepsTheHintsAndSchemaOfItsCurrentToolAndNamesItInItsDescription(t *testing.T) {
	t.Parallel()
	r := registry(false)
	aliases := r.Renamed()
	if len(aliases) != len(renamedTools) {
		t.Fatalf("Renamed lists %d tools, want %d", len(aliases), len(renamedTools))
	}
	for _, alias := range aliases {
		row := renamedTools[slices.IndexFunc(renamedTools, func(x renamed) bool { return x.old == alias.Name })]
		current := toolByName(t, r, row.current)
		if alias.ReadOnly != current.ReadOnly || alias.Destructive != current.Destructive || alias.PersonOnly != current.PersonOnly || alias.MinRole != current.MinRole || alias.MCPOnly != current.MCPOnly {
			t.Errorf("%s differs from %s in its hints or role", alias.Name, current.Name)
		}
		if string(alias.InputSchema) != string(current.InputSchema) {
			t.Errorf("%s takes a different schema from %s", alias.Name, current.Name)
		}
		if want := "Deprecated: this name answers until v0.1.9; use " + current.Name + ". " + current.Description; alias.Description != want {
			t.Errorf("%s is described as %q", alias.Name, alias.Description)
		}
	}
}

func TestARenamedToolIsNeverCountedInTheRegistry(t *testing.T) {
	t.Parallel()
	r := registry(false)
	listed := toolNames(r.List(), func(Tool) bool { return true })
	for _, alias := range r.Renamed() {
		if slices.Contains(listed, alias.Name) {
			t.Errorf("List holds %s", alias.Name)
		}
		if leftOutOfRuns[alias.Name] != "" || destructiveTools[alias.Name] {
			t.Errorf("%s is keyed in a table that holds current names only", alias.Name)
		}
	}
}

func TestTheMCPDocsListEveryOldNameWithItsReplacement(t *testing.T) {
	t.Parallel()
	doc := readDoc(t, "docs/use/mcp.md")
	start := strings.Index(doc, "| Old name | Use instead |\n")
	if start < 0 {
		t.Fatal("docs/use/mcp.md has no old-name table")
	}
	table, _, _ := strings.Cut(doc[start:], "\n\n")
	var got []string
	for _, line := range strings.Split(table, "\n")[2:] {
		got = append(got, strings.NewReplacer("| `", "", "` | `", " ", "` |", "").Replace(line))
	}
	var want []string
	for _, row := range renamedTools {
		want = append(want, row.old+" "+row.current)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the old-name table lists %v, want %v", got, want)
	}
}
