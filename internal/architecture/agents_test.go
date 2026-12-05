package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var namedTest = regexp.MustCompile("`(Test[A-Z][A-Za-z]*)`")

// TestGuardsAreNamed keeps AGENTS.md and the guards in step: every test it
// names exists, and every guard in this package is named there.
func TestGuardsAreNamed(t *testing.T) {
	agents, err := os.ReadFile(filepath.Join(repoRoot, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, match := range namedTest.FindAllStringSubmatch(string(agents), -1) {
		named[match[1]] = true
	}
	defined := testsIn(t, filepath.Join(repoRoot, "internal"))
	for name := range named {
		if !defined[name] {
			t.Errorf("AGENTS.md names %s, which no test defines", name)
		}
	}
	for name := range testsIn(t, ".") {
		if !named[name] {
			t.Errorf("guard %s is not named in AGENTS.md", name)
		}
	}
}

// testsIn are the Test functions declared in _test.go files under root.
func testsIn(t *testing.T, root string) map[string]bool {
	t.Helper()
	tests := map[string]bool{}
	positions := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && strings.HasPrefix(function.Name.Name, "Test") {
				tests[function.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tests
}

// sharedLayers hold mechanisms every app uses; none may name one app.
var sharedLayers = []string{"internal/config", "internal/tui", "internal/cli", "internal/app"}

// TestSharedLayersKnowNoApp fails on a string literal in a shared layer that
// is an app's ID: an app adds itself by declaration, not by a case there.
func TestSharedLayersKnowNoApp(t *testing.T) {
	ids := appIDs(t)
	positions := token.NewFileSet()
	for _, layer := range sharedLayers {
		matches, err := filepath.Glob(filepath.Join(repoRoot, layer, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range matches {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if ok && literal.Kind == token.STRING && slices.Contains(ids, strings.Trim(literal.Value, "\"`")) {
					t.Errorf("%s names app %s", positions.Position(literal.Pos()), literal.Value)
				}
				return true
			})
		}
	}
}

// appIDs are the IDs the apps declare, read from their App literals.
func appIDs(t *testing.T) []string {
	t.Helper()
	var ids []string
	matches, err := filepath.Glob(filepath.Join(repoRoot, "internal", "apps", "*", "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	id := regexp.MustCompile(`(?m)^\s+ID:\s+"([a-z-]+)",`)
	for _, path := range matches {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if match := id.FindSubmatch(source); match != nil {
			ids = append(ids, string(match[1]))
		}
	}
	if len(ids) < 3 {
		t.Fatalf("found only %d app IDs: %v", len(ids), ids)
	}
	return ids
}
