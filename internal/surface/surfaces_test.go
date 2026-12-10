package surface

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/slashobserve/slashobserve/api"
	"github.com/slashobserve/slashobserve/internal/agent/prompts/skill"
	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/cli"
)

func mcpTools() map[string]bool {
	served := map[string]bool{}
	for _, t := range tools.New(tools.Deps{LedgerTool: true}).List() {
		served[t.Name] = !t.AgentOnly
	}
	return served
}

func command(root *cobra.Command, line string, takesArgs bool) string {
	words := strings.Fields(line)
	if len(words) == 0 || words[0] != "observe" {
		return "does not start with observe"
	}
	c, inArgs := root, false
	for _, w := range words[1:] {
		switch {
		case strings.HasPrefix(w, "-"):
			name, _, _ := strings.Cut(strings.TrimLeft(w, "-"), "=")
			if !takesArgs {
				return "names a flag"
			}
			if c.Flag(name) == nil {
				return c.CommandPath() + " has no flag " + w
			}
		case inArgs:
		case subcommand(c, w) != nil:
			c = subcommand(c, w)
		case c.HasSubCommands() && !strings.HasPrefix(w, "<"):
			return c.CommandPath() + " has no command " + w
		case !takesArgs:
			return "names an argument " + w
		default:
			inArgs = true
		}
	}
	return ""
}

func subcommand(c *cobra.Command, name string) *cobra.Command {
	for _, sub := range c.Commands() {
		if sub.Name() == name || slices.Contains(sub.Aliases, name) {
			return sub
		}
	}
	return nil
}

func claudeRules(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	root := os.DirFS("../..")
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return fs.SkipDir
		}
		if d.Name() == "CLAUDE.md" {
			body, err := fs.ReadFile(root, path)
			if err != nil {
				return err
			}
			all.WriteString(strings.Join(strings.Fields(string(body)), " ") + "\n")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

func TestEveryOperationReachesMCPAndTheCLI(t *testing.T) {
	t.Parallel()
	doc, err := api.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	served, root, rules := mcpTools(), cli.Commands(), claudeRules(t)
	unused := maps.Clone(exceptions)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			name := method + " " + path
			raw, _ := json.Marshal(op.Extensions["x-surfaces"])
			var surfaces map[string][]string
			if err := json.Unmarshal(raw, &surfaces); err != nil {
				t.Errorf("%s: x-surfaces %s is not a map of lists", name, raw)
			}
			for key := range surfaces {
				if key != "mcp" && key != "cli" {
					t.Errorf("%s: x-surfaces has %q", name, key)
				}
			}
			for _, tool := range surfaces["mcp"] {
				if !served[tool] {
					t.Errorf("%s names %s, which /mcp does not serve", name, tool)
				}
			}
			for _, line := range surfaces["cli"] {
				if problem := command(root, line, false); problem != "" {
					t.Errorf("%s names %q, which %s", name, line, problem)
				}
			}
			ex, excepted := exceptions[name]
			delete(unused, name)
			for _, s := range []struct{ surface, reason string }{{"mcp", ex.mcp}, {"cli", ex.cli}} {
				switch {
				case len(surfaces[s.surface]) == 0 && s.reason == "":
					t.Errorf("%s lists no %s surface and has no exception", name, s.surface)
				case len(surfaces[s.surface]) > 0 && s.reason != "":
					t.Errorf("%s lists its %s surface, so its exception is stale", name, s.surface)
				}
			}
			if excepted && ex.mcp == "" && ex.cli == "" {
				t.Errorf("%s has an empty exception", name)
			}
		}
	}
	for name := range unused {
		t.Errorf("exception for %s, which is not an operation", name)
	}
	quoted := map[string]bool{}
	for _, ex := range exceptions {
		quoted[ex.mcp], quoted[ex.cli] = true, true
	}
	delete(quoted, "")
	delete(quoted, notBuilt)
	for reason := range quoted {
		if !strings.Contains(rules, reason) {
			t.Errorf("no CLAUDE.md states %q", reason)
		}
	}
}

var notTools = map[string]string{"run_refusal": "a field of open_thread's result"}

func TestARenamedToolIsNeverASurfaceNameTheGuideOrAnOperationMayUse(t *testing.T) {
	t.Parallel()
	served, guide := mcpTools(), skill.Body()
	for _, alias := range tools.New(tools.Deps{LedgerTool: true}).Renamed() {
		if _, named := served[alias.Name]; named {
			t.Errorf("%s is a current tool name", alias.Name)
		}
		if strings.Contains(guide, alias.Name) {
			t.Errorf("the guide names %s, an old name", alias.Name)
		}
	}
}

func TestTheObserveGuideNamesOnlyToolsAndCommandsThatExist(t *testing.T) {
	t.Parallel()
	guide, served := skill.Body(), mcpTools()
	verbs := map[string]bool{}
	for name := range served {
		verb, _, _ := strings.Cut(name, "_")
		verbs[verb] = true
	}
	named := 0
	for _, word := range regexp.MustCompile(`\b[a-z]+(?:_[a-z]+)+\b`).FindAllString(guide, -1) {
		verb, _, _ := strings.Cut(word, "_")
		switch {
		case served[word]:
			named++
		case notTools[word] != "":
		case verbs[verb]:
			t.Errorf("the guide names %s, which /mcp does not serve", word)
		}
	}
	for word := range notTools {
		if _, tool := served[word]; tool || !strings.Contains(guide, word) {
			t.Errorf("notTools holds %s, which is a tool or not in the guide", word)
		}
	}
	root, commands := cli.Commands(), 0
	for _, m := range regexp.MustCompile("`(observe(?: [^`]*)?)`").FindAllStringSubmatch(guide, -1) {
		commands++
		if problem := command(root, m[1], true); problem != "" {
			t.Errorf("the guide names %q, which %s", m[1], problem)
		}
	}
	if named < 80 || commands < 30 {
		t.Errorf("the guide names %d tools and %d commands; the patterns no longer find them", named, commands)
	}
}

func TestCommandResolutionRefusesWhatTheCLIDoesNotHave(t *testing.T) {
	t.Parallel()
	root := cli.Commands()
	for _, tc := range []struct {
		line      string
		takesArgs bool
		want      string
	}{
		{"observe dashboards apply --dir <directory>", true, ""},
		{"observe o list", false, ""},
		{"observe observations list", false, ""},
		{"observe <ask>", true, ""},
		{"observe investigate <question>", true, ""},
		{"observe threads open --to agent", true, ""},
		{"observe comments add --to agent", true, ""},
		{"observe comments list", false, ""},
		{"observe threads add", false, ""},
		{"observe dashboards rename", false, "observe dashboards has no command rename"},
		{"observe dashboards apply --nope", true, "observe dashboards apply has no flag --nope"},
		{"observe dashboards apply --dir x", false, "names a flag"},
		{"observe search words", false, "names an argument words"},
		{"obsrve dashboards", false, "does not start with observe"},
	} {
		if got := command(root, tc.line, tc.takesArgs); got != tc.want {
			t.Errorf("command(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}
