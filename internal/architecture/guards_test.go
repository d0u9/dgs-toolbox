package architecture

import (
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
			if target == tuiPackage && !useAllowance(allowed, from) {
				t.Errorf("%s is a new importer of %s", from, target)
			}
			if protectedPackage(target) && !appLayer(from) && !appConfigImport(from, target) {
				t.Errorf("%s cannot import %s", from, target)
			}
		}
	}
	checkUnusedAllowances(t, allowed)
}

func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

func protectedPackage(path string) bool {
	return within(path, tuiPackage) || within(path, module+"internal/config") ||
		within(path, module+"internal/app") || within(path, module+"internal/apps")
}

func appConfigImport(from, target string) bool {
	return from == module+"internal/app" && target == module+"internal/config"
}

func appLayer(path string) bool {
	return within(path, tuiPackage) || within(path, module+"internal/apps") ||
		path == module+"internal/cli" || strings.HasPrefix(path, module+"cmd/")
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
