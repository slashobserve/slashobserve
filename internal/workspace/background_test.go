package workspace_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type contextRoot struct {
	count  int
	reason string
}

var contextsWithoutAWorkspace = map[string]contextRoot{
	"cmd/slashobserve-server/main.go":       {1, "the process root; app.Run names the default workspace before its first query"},
	"internal/app/app.go":                   {2, "the HTTP server's base context, whose requests get their workspace from the first middleware, and the shutdown deadline, which runs no query"},
	"internal/app/healthcheck.go":           {1, "the healthcheck subcommand only calls the readiness URL"},
	"internal/server/queryparams.go":        {1, "loads the embedded API document"},
	"internal/server/server.go":             {1, "loads the embedded API document for the contract check"},
	"internal/audit/routes.go":              {1, "loads the embedded API document"},
	"internal/cli/root.go":                  {1, "the observe CLI, which never reaches the database"},
	"internal/audit/audittest/audittest.go": {1, "a test helper whose database has a test workspace"},
	"internal/db/dbtest/dbtest.go":          {8, "a test helper: admin connections and template setup outside any workspace"},
}

func TestOnlyListedCodeStartsAContextWithoutAWorkspace(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	found := map[string]int{}
	for _, tree := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			if n := freshContexts(t, path); n > 0 {
				rel, _ := filepath.Rel(root, path)
				found[filepath.ToSlash(rel)] = n
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for file, n := range found {
		if listed := contextsWithoutAWorkspace[file]; listed.count != n {
			t.Errorf("%s starts %d contexts with context.Background or context.TODO, %d listed: derive from a context that carries the workspace, or list it with its reason", file, n, listed.count)
		}
	}
	for file := range contextsWithoutAWorkspace {
		if found[file] == 0 {
			t.Errorf("%s is listed but starts no context; remove it", file)
		}
	}
}

func freshContexts(t *testing.T, path string) int {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, spec := range file.Imports {
		if importPath, _ := strconv.Unquote(spec.Path.Value); importPath == "context" {
			name = "context"
			if spec.Name != nil {
				name = spec.Name.Name
			}
		}
	}
	if name == "" {
		return 0
	}
	n := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if sel, ok := node.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == name && (sel.Sel.Name == "Background" || sel.Sel.Name == "TODO") {
				n++
			}
		}
		return true
	})
	return n
}
