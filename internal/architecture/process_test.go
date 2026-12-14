package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestProcessGate(t *testing.T) {
	allowed := map[string]string{"internal/processgate/gate.go": "Run.CommandContext"}
	err := fs.WalkDir(os.DirFS(repoRoot), ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && path != "." && (strings.HasPrefix(e.Name(), ".") || e.Name() == "vendor") {
			return fs.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(repoRoot, path), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		imports := map[string]string{}
		for _, imp := range f.Imports {
			pkg, _ := strconv.Unquote(imp.Path.Value)
			switch pkg {
			case "os", "os/exec", "syscall", "golang.org/x/sys/unix", "golang.org/x/sys/windows":
			default:
				continue
			}
			name := filepath.Base(pkg)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "." || (pkg == "os/exec" && allowed[path] == "") {
				t.Errorf("unapproved process import in %s", path)
			}
			imports[name] = pkg
		}
		fn := ""
		ast.Inspect(f, func(n ast.Node) bool {
			if decl, ok := n.(*ast.FuncDecl); ok {
				fn = decl.Name.Name
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || imports[id.Name] == "" {
				return true
			}
			switch sel.Sel.Name {
			case "Command", "CommandContext", "Cmd", "StartProcess", "CreateProcess", "ForkExec", "Exec":
				if fn+"."+sel.Sel.Name != allowed[path] {
					t.Errorf("unapproved process launch in %s (%s)", path, fn)
				}
				delete(allowed, path)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path := range allowed {
		t.Errorf("remove stale process allowance for %s", path)
	}
}
