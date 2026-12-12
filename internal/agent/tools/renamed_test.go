package tools

import (
	"encoding/json"
	"os"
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

func TestTheDocsListEveryOldNameWithItsReplacement(t *testing.T) {
	t.Parallel()
	var want []string
	for _, row := range renamedTools {
		want = append(want, row.old+" "+row.current)
	}
	slices.Sort(want)
	for _, path := range []string{"docs/use/mcp.md", "docs/reference/api-behavior.md"} {
		doc := readDoc(t, path)
		start := strings.Index(doc, "| Old name | Use instead |\n")
		if start < 0 {
			t.Fatalf("%s has no old-name table", path)
		}
		table, _, _ := strings.Cut(doc[start:], "\n\n")
		var got []string
		for _, line := range strings.Split(table, "\n")[2:] {
			got = append(got, strings.NewReplacer("| `", "", "` | `", " ", "` |", "").Replace(line))
		}
		if !slices.Equal(got, want) {
			t.Errorf("the old-name table of %s lists %v, want %v", path, got, want)
		}
	}
}

func TestAnOldNameHasThePhaseOfItsCurrentTool(t *testing.T) {
	t.Parallel()
	for _, row := range renamedTools {
		if got, want := Phase(row.old), Phase(row.current); got != want {
			t.Errorf("Phase(%s) = %s, Phase(%s) = %s", row.old, got, row.current, want)
		}
	}
	if got := Phase("create_comment"); got != PhaseWrite {
		t.Errorf("Phase(create_comment) = %s, want %s", got, PhaseWrite)
	}
}

func TestStoredToolNamesBecomeCurrentOnesAndOtherNamesStay(t *testing.T) {
	t.Parallel()
	if got := currentNames([]string{"list_comments", "query_range", "resolve_comment"}); !slices.Equal(got, []string{"list_threads", "query_range", "resolve_thread"}) {
		t.Errorf("currentNames = %v", got)
	}
	if kept, left := keepOffered(currentNames([]string{"list_comments"}), []string{"list_threads"}, "tool", nil); !slices.Equal(kept, []string{"list_threads"}) || len(left) != 0 {
		t.Errorf("a draft naming list_comments keeps %v and leaves out %v", kept, left)
	}
	if currentNames(nil) != nil {
		t.Error("a nil list became non-nil")
	}
}

func TestAnOldSaveFindingNamesItsAnswerAsAFindingAndALeavesAnErrorAlone(t *testing.T) {
	t.Parallel()
	saved := Result{Content: answerSavedOut{AnswerID: "run-1", URL: "u", Replayed: true, Evidence: 2, Note: "n", Causes: []causeOut{{Component: "checkout", Stated: true}}}}
	raw, err := json.Marshal(asSavedFinding(saved).Content)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"finding_id":"run-1","url":"u","replayed":true,"evidence":2,"note":"n","causes":[{"component":"checkout","confidence":null,"band":null,"stated":true}]}`
	if string(raw) != want {
		t.Errorf("save_finding answered %s, want %s", raw, want)
	}
	refused := Result{IsError: true, Content: errorBody{Code: "invalid_request"}}
	if _, same := asSavedFinding(refused).Content.(errorBody); !same {
		t.Errorf("an error became %T", asSavedFinding(refused).Content)
	}
}

var removedSinceV017 = []string{"share_answer", "preview_share_answer"}

func TestAnOldReplyNamesItsThreadAsThreadIDAndLeavesOtherInputAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, in, want string }{
		{"comment_id becomes thread_id", `{"comment_id":"c","body":"hi"}`, `{"body":"hi","thread_id":"c"}`},
		{"a thread_id already sent wins", `{"comment_id":"c","thread_id":"t","body":"hi"}`, `{"body":"hi","thread_id":"t"}`},
		{"input without comment_id is kept", `{"thread_id":"t","body":"hi"}`, `{"thread_id":"t","body":"hi"}`},
		{"input that is not an object is kept", `[1]`, `[1]`},
	} {
		if got := string(asCurrentInput("reply_to_comment", json.RawMessage(c.in))); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	if got := string(asCurrentInput("list_comments", json.RawMessage(`{"comment_id":"c"}`))); got != `{"comment_id":"c"}` {
		t.Errorf("an alias without a translator changed its input to %s", got)
	}
}

func TestEveryToolNameOfV017StillAnswers(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/v0.1.7-tool-names.txt")
	if err != nil {
		t.Fatal(err)
	}
	r := registry(true)
	answering := slices.Concat(r.List(), r.Renamed())
	for _, name := range strings.Fields(string(raw)) {
		if slices.Contains(removedSinceV017, name) {
			continue
		}
		if !slices.ContainsFunc(answering, func(tl Tool) bool { return tl.Name == name }) {
			t.Errorf("%s answered in v0.1.7 and answers to nothing now", name)
		}
	}
}
