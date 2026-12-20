package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func TestLoggingBoundaries(t *testing.T) {
	positions := token.NewFileSet()
	appSubpackages := readAllowlist(t, "app-layer-subpackages.txt")
	t.Run("negative fixtures", func(t *testing.T) {
		for _, name := range []string{"Default", "Output", "SetOutput", "SetFlags", "SetPrefix", "New"} {
			if !forbiddenDiagnostic("internal/geo/example.go", "log", name) {
				t.Errorf("allowed log.%s", name)
			}
		}
		for _, name := range []string{"internal/geo/example.go", "internal/verifiedcopy/example.go", "internal/apps/geo/domain/example.go"} {
			if loggingAdapterAllowed(name, appSubpackages) {
				t.Errorf("allowed adapter in %s", name)
			}
		}
	})
	err := fs.WalkDir(os.DirFS(repoRoot), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && name != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor") {
			return fs.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(positions, path.Join(repoRoot, name), nil, 0)
		if err != nil {
			return err
		}
		checkLoggingFile(t, positions, name, file, appSubpackages)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkLoggingFile(t *testing.T, positions *token.FileSet, name string, file *ast.File, appSubpackages map[string]bool) {
	imports := map[string]string{}
	for _, imp := range file.Imports {
		pkg := strings.Trim(imp.Path.Value, `"`)
		alias := path.Base(pkg)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "." && (pkg == "log" || pkg == "log/slog" || pkg == "fmt" || pkg == "os") {
			t.Errorf("%s dot imports %s", name, pkg)
		}
		if pkg == module+"internal/logging" && !loggingAdapterAllowed(name, appSubpackages) {
			t.Errorf("%s imports the logging adapter", name)
		}
		imports[alias] = pkg
	}
	checkPackageLoggers(t, positions, file, imports)
	ast.Inspect(file, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.CallExpr:
			if id, ok := expr.Fun.(*ast.Ident); ok && (id.Name == "println" || id.Name == "print") && id.Obj == nil {
				t.Errorf("%s uses %s", positions.Position(id.Pos()), id.Name)
			}
		case *ast.SelectorExpr:
			id, ok := expr.X.(*ast.Ident)
			if ok && id.Obj == nil && forbiddenDiagnostic(name, imports[id.Name], expr.Sel.Name) {
				t.Errorf("%s uses %s.%s", positions.Position(expr.Pos()), id.Name, expr.Sel.Name)
			}
		}
		return true
	})
}

func checkPackageLoggers(t *testing.T, positions *token.FileSet, file *ast.File, imports map[string]string) {
	for _, declaration := range file.Decls {
		variables, ok := declaration.(*ast.GenDecl)
		if !ok || variables.Tok != token.VAR {
			continue
		}
		ast.Inspect(variables, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := selector.X.(*ast.Ident)
			if !ok || id.Obj != nil {
				return true
			}
			pkg, name := imports[id.Name], selector.Sel.Name
			if (pkg == "log/slog" && (name == "Logger" || name == "New")) || (pkg == module+"internal/logging" && (name == "OrDiscard" || name == "Open")) {
				t.Errorf("%s declares a package-level logger", positions.Position(selector.Pos()))
			}
			return true
		})
	}
}

func forbiddenDiagnostic(file, pkg, name string) bool {
	switch pkg {
	case "log":
		if strings.HasPrefix(name, "Print") || strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Panic") || name == "Default" || name == "Output" {
			return true
		}
		if strings.HasPrefix(name, "Set") {
			return path.Dir(file) != "cmd/dgs"
		}
		if name == "New" {
			return path.Dir(file) != "internal/webui" && path.Dir(file) != "internal/logging" && path.Dir(file) != "cmd/dgs"
		}
	case "fmt":
		return strings.HasPrefix(name, "Print")
	case "os":
		return name == "Stderr" && !stderrOwner(file)
	case "log/slog":
		switch name {
		case "Info", "InfoContext", "Warn", "WarnContext", "Error", "ErrorContext", "Debug", "DebugContext", "Log", "LogAttrs", "Default", "SetDefault":
			return true
		}
		if strings.HasPrefix(name, "New") && strings.HasSuffix(name, "Handler") {
			return !strings.HasPrefix(file, "internal/logging/") && !strings.HasPrefix(file, "cmd/dgs/")
		}
	}
	return false
}

func loggingAdapterAllowed(file string, appSubpackages map[string]bool) bool {
	pkg := module + path.Dir(file)
	_, declared := appSubpackages[pkg]
	return appLayer(pkg) || declared || pkg == module+"internal/app" || pkg == module+"internal/webui"
}

func stderrOwner(file string) bool {
	switch path.Dir(file) {
	case "cmd/dgs", "cmd/mockcapture", "internal/tui/clipboard":
		return true
	}
	switch file {
	case "internal/processgate/ssh.go", "internal/processgate/tree.go", "internal/processgate/rsync.go":
		return true
	}
	return false
}
