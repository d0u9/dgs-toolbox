package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ownerCell is the Use column of a row in docs/architecture.md: a Go package
// and an exported name in it, or a page asset and a function it exports.
var ownerCell = regexp.MustCompile("^\\| [^|]+ \\| `([^`]+)` `([^`]+)` \\|")

// TestOwnershipTable fails when an owner named in docs/architecture.md no
// longer exists, so the table never sends anyone to a name that moved.
func TestOwnershipTable(t *testing.T) {
	table, err := os.ReadFile(filepath.Join(repoRoot, "docs", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for line := range strings.SplitSeq(string(table), "\n") {
		match := ownerCell.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		rows++
		owner, name := match[1], match[2]
		if strings.HasSuffix(owner, ".js") {
			checkAssetExport(t, owner, name)
			continue
		}
		if !exportedNames(t, owner)[name] {
			t.Errorf("docs/architecture.md: %s has no exported %s", owner, name)
		}
	}
	if rows == 0 {
		t.Fatal("docs/architecture.md: no owner rows found")
	}
}

// exportedNames are the exported functions, methods, types, constants and
// variables declared in a package's non-test files.
func exportedNames(t *testing.T, pkg string) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	dir := filepath.Join(repoRoot, filepath.FromSlash(pkg))
	positions := token.NewFileSet()
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != "." {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(positions, filepath.Join(dir, path), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				names[d.Name.Name] = d.Name.IsExported()
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names[s.Name.Name] = s.Name.IsExported()
					case *ast.ValueSpec:
						for _, n := range s.Names {
							names[n.Name] = n.IsExported()
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Errorf("docs/architecture.md: package %s: %v", pkg, err)
	}
	return names
}

func checkAssetExport(t *testing.T, file, name string) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(repoRoot, "internal", "webui", "assets", file))
	if err != nil {
		t.Errorf("docs/architecture.md: %v", err)
		return
	}
	export := regexp.MustCompile(`export (async )?function ` + regexp.QuoteMeta(name) + `\(`)
	if !export.Match(source) {
		t.Errorf("docs/architecture.md: %s exports no %s", file, name)
	}
}
