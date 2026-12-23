package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	repoRoot     = "../.."
	maxFuncLines = 80
	module       = "dgs-toolbox/"
	tuiPackage   = module + "internal/tui"
)

func TestImportBoundaries(t *testing.T) {
	allowed := readAllowlist(t, "tui-imports.txt")
	appSubpackages := readAllowlist(t, "app-layer-subpackages.txt")
	const format = `{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`
	command := exec.Command("go", "list", "-f", format, "./...")
	command.Dir = repoRoot
	output, err := command.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		from, imports := fields[0], fields[1:]
		for _, target := range imports {
			if within(from, module+"internal/apps/conf") && target == module+"internal/processgate" {
				t.Errorf("%s must resolve export destinations through internal/destination", from)
			}
			if from == module+"internal/config" && (strings.HasPrefix(target, module) || strings.Contains(strings.Split(target, "/")[0], ".")) && target != module+"internal/homepath" {
				t.Errorf("%s cannot depend on %s", from, target)
			}
			if target == tuiPackage && !useAllowance(allowed, from) {
				t.Errorf("%s is a new importer of %s", from, target)
			}
			if protectedPackage(target, appSubpackages) && !appLayer(from) && !useAllowance(appSubpackages, from) && !appConfigImport(from, target) {
				t.Errorf("%s cannot import %s", from, target)
			}
		}
	}
	checkUnusedAllowances(t, allowed)
	checkUnusedAllowances(t, appSubpackages)
}

func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

func protectedPackage(path string, appSubpackages map[string]bool) bool {
	_, appSubpackage := appSubpackages[path]
	return within(path, tuiPackage) || within(path, module+"internal/config") ||
		within(path, module+"internal/app") || appRoot(path) || appSubpackage
}

func appConfigImport(from, target string) bool {
	return from == module+"internal/app" && target == module+"internal/config"
}

func appLayer(path string) bool {
	return within(path, tuiPackage) || appRoot(path) ||
		path == module+"internal/cli" || strings.HasPrefix(path, module+"cmd/")
}

func appRoot(path string) bool {
	const apps = module + "internal/apps"
	return within(path, apps) && strings.Count(path, "/") <= strings.Count(apps, "/")+1
}

func TestFunctionLength(t *testing.T) {
	allowed := readAllowlist(t, "long-functions.txt")
	err := fs.WalkDir(os.DirFS(repoRoot), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor") {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) == ".go" {
			return checkFunctionFile(t, allowed, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	checkUnusedAllowances(t, allowed)
}

func checkFunctionFile(t *testing.T, allowed map[string]bool, path string) error {
	positions := token.NewFileSet()
	source, err := parser.ParseFile(positions, filepath.Join(repoRoot, path), nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, declaration := range source.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}
		start := positions.PositionFor(function.Pos(), false).Line
		end := positions.PositionFor(function.End(), false).Line
		if lines := end - start + 1; lines > maxFuncLines {
			key := path + " " + functionName(t, positions, function)
			if !useAllowance(allowed, key) {
				t.Errorf("%s has %d lines (limit %d)", key, lines, maxFuncLines)
			}
		}
	}
	return nil
}

func functionName(t *testing.T, positions *token.FileSet, function *ast.FuncDecl) string {
	if function.Recv == nil {
		return function.Name.Name
	}
	var receiver strings.Builder
	if err := printer.Fprint(&receiver, positions, function.Recv.List[0].Type); err != nil {
		t.Fatal(err)
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(receiver.String(), "*"), "[")
	return name + "." + function.Name.Name
}

func readAllowlist(t *testing.T, name string) map[string]bool {
	t.Helper()
	contents, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]bool)
	for entry := range strings.SplitSeq(strings.TrimSpace(string(contents)), "\n") {
		if entry == "" {
			continue
		}
		if _, exists := entries[entry]; exists {
			t.Fatalf("%s: duplicate entry %q", name, entry)
		}
		entries[entry] = false
	}
	return entries
}

func useAllowance(allowed map[string]bool, key string) bool {
	if _, ok := allowed[key]; !ok {
		return false
	}
	allowed[key] = true
	return true
}

func checkUnusedAllowances(t *testing.T, allowed map[string]bool) {
	t.Helper()
	for key, used := range allowed {
		if !used {
			t.Errorf("stale allowlist entry %q", key)
		}
	}
}

// TestWritesNameTheirDurability fails on an atomicfile.Options that leaves
// Durability to its zero value: whether a file can be rebuilt after a crash
// is a decision each write states.
func TestWritesNameTheirDurability(t *testing.T) {
	err := fs.WalkDir(os.DirFS(repoRoot), "internal", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") || strings.HasPrefix(path, "internal/atomicfile/") {
			return err
		}
		positions := token.NewFileSet()
		source, err := parser.ParseFile(positions, filepath.Join(repoRoot, path), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(source, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok || !isOptionsType(literal.Type) {
				return true
			}
			for _, element := range literal.Elts {
				if pair, ok := element.(*ast.KeyValueExpr); ok && fmt.Sprint(pair.Key) == "Durability" {
					return true
				}
			}
			t.Errorf("%s: atomicfile.Options without Durability", positions.Position(literal.Pos()))
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestDirectWritesAreListed fails where a function outside atomicfile creates,
// writes, moves or links a file through package os and direct-writes.txt does
// not list it. The list holds owners of a side effect and writers of staged
// files; anything else goes through atomicfile.
func TestDirectWritesAreListed(t *testing.T) {
	allowed := readAllowlist(t, "direct-writes.txt")
	for _, root := range []string{"cmd", "internal"} {
		err := fs.WalkDir(os.DirFS(repoRoot), root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") || strings.HasPrefix(path, "internal/atomicfile/") {
				return err
			}
			return checkDirectWrites(t, allowed, path)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	checkUnusedAllowances(t, allowed)
}

func checkDirectWrites(t *testing.T, allowed map[string]bool, path string) error {
	positions := token.NewFileSet()
	source, err := parser.ParseFile(positions, filepath.Join(repoRoot, path), nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, declaration := range source.Decls {
		key := path + " declaration"
		if function, ok := declaration.(*ast.FuncDecl); ok {
			key = path + " " + functionName(t, positions, function)
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok && fmt.Sprint(selector.X) == "os" && directWrites[selector.Sel.Name] && !useAllowance(allowed, key) {
				t.Errorf("%s: %s uses os.%s; write through internal/atomicfile", positions.Position(selector.Pos()), key, selector.Sel.Name)
			}
			return true
		})
	}
	return nil
}

// directWrites are the functions of package os that give a file its bytes or
// its name.
var directWrites = map[string]bool{
	"WriteFile": true, "Create": true, "CreateTemp": true, "OpenFile": true,
	"Rename": true, "Link": true, "Symlink": true, "CopyFS": true,
}

func isOptionsType(expression ast.Expr) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	return ok && fmt.Sprint(selector.X) == "atomicfile" && selector.Sel.Name == "Options"
}
