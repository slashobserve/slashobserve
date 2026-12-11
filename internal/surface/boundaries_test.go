package surface

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/slashobserve/slashobserve/"

var forbiddenImports = []struct{ within, never string }{
	{"internal/revisions", "internal/dashboards"},
	{"internal/revisions", "internal/answers"},
	{"internal/revisions", "internal/observations"},
	{"internal/revisions", "internal/conversations"},
	{"internal/revisions", "internal/transcript"},
	{"internal/dashboards", "internal/conversations"},
	{"internal/observations", "internal/conversations"},
	{"internal/annotations", "internal/conversations"},
	{"internal/studio", "internal/conversations"},
	{"internal/conversations", "internal/transcript"},
	{"internal/conversations", "internal/answers"},
	{"internal/search", "internal/answers"},
	{"internal/auth", "internal/mcpauth"},
	{"internal/public", "internal/queryproxy/proxyhttp"},
	{"pkg/grafana", "internal"},
	{"internal/a2a", "internal/runs"},
	{"internal/a2a", "internal/conversations"},
	{"internal/a2a", "internal/revisions"},
}

var networkAndDatabase = []string{"net", "net/http", "database/sql"}

var mcpGoUsers = map[string][]string{
	"github.com/mark3labs/mcp-go/server": {"internal/server/mcp", "internal/mcpauth", "tools/codeserver"},
	"github.com/mark3labs/mcp-go/client": {"internal/inboundmcp"},
}

const a2aGo = "github.com/a2aproject/a2a-go/"

var builtInAgentModule = []string{
	"internal/harness", "internal/drafts", "internal/drafthttp", "internal/draftbudget", "internal/modellists", "internal/modelproviders",
}

func underDir(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, root+"/")
}

func TestPackagesKeepTheirImportBoundaries(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	for _, tree := range []string{"cmd", "internal", "pkg", "tools"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			dir := filepath.ToSlash(filepath.Dir(rel))
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				imported, _ := strconv.Unquote(spec.Path.Value)
				for _, rule := range forbiddenImports {
					if underDir(dir, rule.within) && underDir(strings.TrimPrefix(imported, modulePath), rule.never) {
						t.Errorf("%s imports %s, but %s never imports it", rel, imported, rule.within)
					}
				}
				for _, module := range builtInAgentModule {
					if underDir(strings.TrimPrefix(imported, modulePath), module) && !underDir(dir, module) && !underDir(dir, "internal/app") {
						t.Errorf("%s imports %s, which only internal/app may: the built-in agent is an install switch", rel, imported)
					}
				}
				if underDir(dir, "pkg/grafana") && slices.Contains(networkAndDatabase, imported) {
					t.Errorf("%s imports %s, but pkg/grafana is pure: no network, no database", rel, imported)
				}
				if strings.HasPrefix(imported, a2aGo) && !underDir(dir, "internal/a2a") {
					t.Errorf("%s imports %s, which only internal/a2a may", rel, imported)
				}
				if allowed, ok := mcpGoUsers[imported]; ok && !slices.ContainsFunc(allowed, func(d string) bool { return underDir(dir, d) }) {
					t.Errorf("%s imports %s, which only %v may", rel, imported, allowed)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
