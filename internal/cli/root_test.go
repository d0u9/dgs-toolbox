package cli

import (
	"bytes"
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	photosettings "dgs-toolbox/internal/apps/photo/settings"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

func TestRepeatableActionFlagPreservesEachOccurrence(t *testing.T) {
	var got dgsapp.Flags
	app := dgsapp.App{ID: "example", Name: "Example", Actions: []dgsapp.Action{{
		ID: "move", Args: 0,
		Flags: []dgsapp.Flag{{Name: "network", Kind: dgsapp.KindList}},
		Run: func(_ io.Reader, _ io.Writer, _ []string, flags dgsapp.Flags) error {
			got = flags
			return nil
		},
	}}}
	command := NewRootCommand([]dgsapp.App{app}, func(dgsapp.Launch) error { return nil }, nil)
	command.SetArgs([]string{"example", "move", "--network", "from=network-4,to=network-8,address=10.0.1.8", "--network", "from=tailnet,address=10.0.2.8"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	values := got.List("network")
	if !reflect.DeepEqual(values, []string{"from=network-4,to=network-8,address=10.0.1.8", "from=tailnet,address=10.0.2.8"}) {
		t.Fatalf("network flags = %v", values)
	}
}

func TestPhotoImportWithPathsRunsWithoutTUI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(config.EnvPath, filepath.Join(root, "config"))
	source := filepath.Join(root, "card")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "a.JPG"), []byte("synthetic photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	targets := []string{filepath.Join(root, "library,a"), filepath.Join(root, "library-b")}
	for _, target := range targets {
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("CLI import launched TUI")
		return nil
	}, nil)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"photo", "import", source, "--dest", targets[0], "--dest", targets[1], "--ext", "JPG"})
	if err := command.Execute(); err != nil {
		t.Fatal(err, output.String())
	}
	for _, target := range targets {
		if data, err := os.ReadFile(filepath.Join(target, "a.JPG")); err != nil || string(data) != "synthetic photo" {
			t.Fatal("destination occurrence was not preserved", err)
		}
	}
}

func TestPhotoImportFlagsWithoutSourceDoNotOpenTUI(t *testing.T) {
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("invalid CLI invocation launched TUI")
		return nil
	}, nil)
	command.SetArgs([]string{"photo", "import", "--dest", "library"})
	if err := command.Execute(); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestCommandRoutes(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		want  dgsapp.Launch
		flags map[string]string
	}{
		{name: "toolbox", want: dgsapp.Launch{}},
		{name: "demo", args: []string{"demo"}, want: dgsapp.Launch{App: "demo", Command: "demo"}},
		{name: "capture", args: []string{"capture"}, want: dgsapp.Launch{App: "capture", Command: "scan"}},
		{name: "photo", args: []string{"photo"}, want: dgsapp.Launch{App: "photo"}},
		{name: "photo import", args: []string{"photo", "import"}, want: dgsapp.Launch{App: "photo", Command: "import"}},
		{name: "photo encode", args: []string{"photo", "encode"}, want: dgsapp.Launch{App: "photo", Command: "encode"}},
		{name: "geo", args: []string{"geo"}, want: dgsapp.Launch{App: "geo"}},
		{name: "geo gpx", args: []string{"geo", "gpx"}, want: dgsapp.Launch{App: "geo", Command: "gpx"}},
		{name: "cred", args: []string{"cred"}, want: dgsapp.Launch{App: "cred"}},
		{name: "cred keys", args: []string{"cred", "keys"}, want: dgsapp.Launch{App: "cred", Command: "keys"}},
		{name: "cred vault", args: []string{"cred", "vault"}, want: dgsapp.Launch{App: "cred", Command: "vault"}},
		{name: "geo gpx listen", args: []string{"geo", "gpx", "--host", "0.0.0.0", "--port", "9000"}, want: dgsapp.Launch{App: "geo", Command: "gpx"}, flags: map[string]string{"host": "0.0.0.0", "port": "9000"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got dgsapp.Launch
			command := NewRootCommand(apps.All(), func(launch dgsapp.Launch) error {
				got = launch
				return nil
			}, nil)
			command.SetArgs(test.args)
			if err := command.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			// Every workspace flag name the apps declare.
			for _, name := range []string{"dir", "host", "port", "root", "secrets", "services"} {
				given := got.Flags.Declared(name) && got.Flags.Given(name)
				want, wanted := test.flags[name]
				if given != wanted || given && got.Flags.String(name) != want {
					t.Errorf("flag %s given = %t; want %q given = %t", name, given, want, wanted)
				}
			}
			got.Flags = dgsapp.Flags{}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("launch = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestVersionFlagDoesNotStartTUI(t *testing.T) {
	called := false
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		called = true
		return nil
	}, nil)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"--version"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("version started the TUI")
	}
	if got := output.String(); !strings.Contains(got, "dgs version dev") {
		t.Fatalf("output = %q", got)
	}
}

func TestExportConfigFlagWritesDefaultsWithoutStartingTUI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dgs")
	t.Setenv(config.EnvPath, path)
	called := false
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		called = true
		return nil
	}, nil)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"--export-config", path})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("export started the TUI")
	}
	shell := filepath.Join(path, "shell", config.PartFile)
	data, err := os.ReadFile(shell)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"disk": true`) || !strings.Contains(output.String(), shell) {
		t.Fatalf("config=%s output=%q", data, output.String())
	}
}

func TestConfigFlagIsPassedToDirectCommandAndOverridesEnvironment(t *testing.T) {
	var got dgsapp.Launch
	command := NewRootCommand(apps.All(), func(launch dgsapp.Launch) error {
		got = launch
		return nil
	}, nil)
	command.SetArgs([]string{"photo", "import", "-c", "/tmp/explicit-config"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if got.ConfigPath != "/tmp/explicit-config" {
		t.Fatalf("config path = %q", got.ConfigPath)
	}
}

// A report answers on stdout instead of opening the TUI, and it is registered
// from the app's own registry entry rather than special-cased by the CLI.
func TestReportFlagWritesToStdoutWithoutStartingTUI(t *testing.T) {
	t.Setenv(config.EnvPath, filepath.Join(t.TempDir(), "dgs"))
	called := false
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		called = true
		return nil
	}, nil)
	var output bytes.Buffer
	command.SetOut(&output)
	// The recipes are files, so an installation that has not been given them
	// has none: they are laid down first, by the flag that does that.
	command.SetArgs([]string{"capture", "--init"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	command.SetArgs([]string{"capture", "--recipes"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("a report flag started the TUI")
	}
	if !strings.Contains(output.String(), "RECIPES") || !strings.Contains(output.String(), "obsidian_location_daily") {
		t.Fatalf("output = %q", output.String())
	}
}

// Without the flag the same command still launches its session.
func TestAppCommandStillLaunchesWhenNoReportIsRequested(t *testing.T) {
	var got dgsapp.Launch
	command := NewRootCommand(apps.All(), func(launch dgsapp.Launch) error {
		got = launch
		return nil
	}, nil)
	command.SetArgs([]string{"capture"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, dgsapp.Launch{App: "capture", Command: "scan"}) {
		t.Fatalf("launch = %#v", got)
	}
}

// Help must be available without running a workspace or action, including direct
// apps (whose internal leaf is not exposed as a subcommand).
func TestEveryRegisteredCommandHasUsageHelp(t *testing.T) {
	paths := [][]string{{}}
	for _, app := range apps.All() {
		paths = append(paths, []string{app.ID})
		if !app.Direct {
			for _, leaf := range app.Commands {
				paths = append(paths, []string{app.ID, leaf.ID})
			}
		}
		for _, action := range app.Actions {
			paths = append(paths, []string{app.ID, action.ID})
			for _, child := range action.Actions {
				paths = append(paths, []string{app.ID, action.ID, child.ID})
			}
		}
	}
	for _, path := range paths {
		t.Run(strings.Join(path, "/"), func(t *testing.T) {
			var output bytes.Buffer
			command := NewRootCommand(apps.All(), func(dgsapp.Launch) error { t.Fatal("help launched a workspace"); return nil }, nil)
			command.SetOut(&output)
			command.SetErr(&output)
			command.SetArgs(append(append([]string(nil), path...), "--help"))
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			text := output.String()
			if !strings.Contains(strings.ToLower(text), "example") || !strings.Contains(text, "Usage:") {
				t.Fatalf("help lacks usage/examples:\n%s", text)
			}
			if strings.Contains(text, "placeholder") {
				t.Fatalf("stale placeholder help:\n%s", text)
			}
		})
	}
}

func TestActionAndWorkspaceMayNotShareAFlagName(t *testing.T) {
	app := dgsapp.App{ID: "probe", Name: "Probe",
		Commands: []dgsapp.Command{{ID: "run", Name: "Run", Flags: []dgsapp.Flag{{Name: "dest"}}, New: func() tea.Model { return nil }}},
		Actions:  []dgsapp.Action{{ID: "run", Args: 1, Flags: []dgsapp.Flag{{Name: "dest"}}, Run: func(io.Reader, io.Writer, []string, dgsapp.Flags) error { return nil }}},
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a shared flag name was accepted silently")
		}
	}()
	NewRootCommand([]dgsapp.App{app}, func(dgsapp.Launch) error { return nil }, nil)
}

func TestSameNameActionAndWorkspaceRouteByArgumentsAndFlags(t *testing.T) {
	for _, test := range []struct {
		name, root string
		args       []string
		action     bool
	}{
		{name: "workspace"},
		{name: "workspace flag", args: []string{"--root", "example-root"}, root: "example-root"},
		{name: "positional argument", args: []string{"file"}, action: true},
		{name: "action flag with its default value", args: []string{"--force=false"}, action: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var launched dgsapp.Launch
			var ranAction bool
			app := dgsapp.App{ID: "example", Name: "Example",
				Commands: []dgsapp.Command{{ID: "run", Name: "Run", Flags: []dgsapp.Flag{{Name: "root", Apply: func(*config.Config, string) error { return nil }}}}},
				Actions: []dgsapp.Action{{ID: "run", MaxArgs: 1, Flags: []dgsapp.Flag{{Name: "force", Kind: dgsapp.KindBool}},
					Run: func(io.Reader, io.Writer, []string, dgsapp.Flags) error {
						ranAction = true
						return nil
					}}},
			}
			command := NewRootCommand([]dgsapp.App{app}, func(launch dgsapp.Launch) error {
				launched = launch
				return nil
			}, nil)
			command.SetArgs(append([]string{"example", "run"}, test.args...))
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			root := ""
			if launched.Command != "" {
				root = launched.Flags.String("root")
			}
			if ranAction != test.action || (launched.Command != "") == test.action || root != test.root {
				t.Fatalf("ran action = %t, workspace launch = %#v", ranAction, launched)
			}
		})
	}
}

func TestActionGroupUsesExplicitConfigurationAndWritesToStdout(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.EnvPath, t.TempDir())
	app := dgsapp.App{ID: "example", Name: "Example", Actions: []dgsapp.Action{{
		ID: "tools", Actions: []dgsapp.Action{{ID: "show",
			RunWithConfig: func(_ io.Reader, out, errOut io.Writer, _ []string, _ dgsapp.Flags, global config.Config) error {
				if _, err := io.WriteString(errOut, "plan"); err != nil {
					return err
				}
				_, err := io.WriteString(out, global.Dir())
				return err
			}}},
	}}}
	started := 0
	command := NewRootCommand([]dgsapp.App{app}, func(dgsapp.Launch) error {
		t.Fatal("a grouped action launched a workspace")
		return nil
	}, func(global config.Config) {
		if global.Dir() != dir {
			t.Fatal("logger received wrong configuration")
		}
		started++
	})
	var output, diagnostics bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&diagnostics)
	command.SetArgs([]string{"example", "tools", "show", "-c", dir})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if started != 1 || diagnostics.String() != "plan" {
		t.Fatalf("logging start = %d, stderr = %q", started, diagnostics.String())
	}
	if output.String() != dir {
		t.Fatalf("grouped action output = %q, want the explicit configuration dir", output.String())
	}
}

func TestWorkspaceOverrideReachesReportsAndMergedActions(t *testing.T) {
	t.Setenv(config.EnvPath, t.TempDir())
	workspace := dgsapp.Command{ID: "run", Flags: []dgsapp.Flag{{
		Name: "root", Apply: func(global *config.Config, root string) error {
			confsettings.Part.Update(global, func(part *confsettings.Conf) { part.Root = root })
			return nil
		},
	}}}
	writeRoot := func(out io.Writer, global config.Config) error {
		_, err := io.WriteString(out, confsettings.Part.Get(global).Root)
		return err
	}
	for _, test := range []struct {
		name string
		app  dgsapp.App
		args []string
	}{
		{
			name: "report", args: []string{"example", "--check", "--root", "example-root"},
			app: dgsapp.App{ID: "example", Direct: true, Commands: []dgsapp.Command{workspace}, Reports: []dgsapp.Report{{Flag: "check", Run: writeRoot}}},
		},
		{
			name: "merged action", args: []string{"example", "run", "input", "--root", "example-root"},
			app: dgsapp.App{ID: "example", Commands: []dgsapp.Command{workspace}, Actions: []dgsapp.Action{{ID: "run", Args: 1,
				RunWithConfig: func(_ io.Reader, out io.Writer, _ io.Writer, _ []string, _ dgsapp.Flags, global config.Config) error {
					return writeRoot(out, global)
				},
			}}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := NewRootCommand([]dgsapp.App{test.app}, func(dgsapp.Launch) error {
				t.Fatal("report or action launched a workspace")
				return nil
			}, nil)
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(test.args)
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			if output.String() != "example-root" {
				t.Fatalf("root = %q, want workspace override", output.String())
			}
		})
	}
}

func TestPhotoImportPreviewAndCleanupFlagsRunWithoutTUI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(config.EnvPath, filepath.Join(root, "config"))
	source, target := filepath.Join(root, "card"), filepath.Join(root, "library")
	for _, directory := range []string{source, target} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "a.JPG"), []byte("synthetic photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(extra ...string) string {
		t.Helper()
		command := NewRootCommand(apps.All(), func(dgsapp.Launch) error { t.Fatal("CLI launched TUI"); return nil }, nil)
		var output bytes.Buffer
		command.SetOut(&output)
		command.SetArgs(append([]string{"photo", "import", source, "--dest", target}, extra...))
		if err := command.Execute(); err != nil {
			t.Fatal(err, output.String())
		}
		return output.String()
	}
	if output := run("-n", "--move", "--organize", "--delete-state"); !strings.Contains(output, "Dry run") {
		t.Fatal(output)
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
		t.Fatalf("preview changed target: %v %v", entries, err)
	}
	run("--delete-state")
	if _, err := os.Stat(filepath.Join(target, photosettings.Of(config.Default()).PhotoImportStateFile())); !os.IsNotExist(err) {
		t.Fatal("state not cleaned", err)
	}
	if _, err := os.Stat(filepath.Join(target, "a.JPG")); err != nil {
		t.Fatal(err)
	}
}

func TestBoxCommandIsRemoved(t *testing.T) {
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("removed Box command opened a TUI")
		return nil
	}, nil)
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SetArgs([]string{"box"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("removed Box command: %v", err)
	}
}

func TestActionReceivesWhichFlagsWereGiven(t *testing.T) {
	var got dgsapp.Flags
	app := dgsapp.App{ID: "example", Name: "Example", Actions: []dgsapp.Action{{
		ID: "run", Args: 0,
		Flags: []dgsapp.Flag{{Name: "workers", Default: "1"}, {Name: "dest", Kind: dgsapp.KindList}, {Name: "move", Kind: dgsapp.KindBool}},
		Run: func(_ io.Reader, _ io.Writer, _ []string, flags dgsapp.Flags) error {
			got = flags
			return nil
		},
	}}}
	command := NewRootCommand([]dgsapp.App{app}, func(dgsapp.Launch) error { return nil }, nil)
	command.SetArgs([]string{"example", "run", "--dest", "/a", "--workers", "1"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	// A flag given with its default value is still given; move was not.
	if !got.Given("workers") || !got.Given("dest") || got.Given("move") {
		t.Fatalf("given = workers %t, dest %t, move %t", got.Given("workers"), got.Given("dest"), got.Given("move"))
	}
}

func TestPhotoImportProfileRunsWithoutSourceArgument(t *testing.T) {
	root := t.TempDir()
	t.Setenv(config.EnvPath, filepath.Join(root, "config"))
	source, target := filepath.Join(root, "card"), filepath.Join(root, "library")
	for _, dir := range []string{source, target, filepath.Join(root, "config", "photo")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "a.JPG"), []byte("synthetic photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile, _ := json.Marshal(map[string]any{"import": map[string]any{"profiles": map[string]any{"card": map[string]any{"source": source, "dest": []string{target}}}}})
	if err := os.WriteFile(filepath.Join(root, "config", "photo", "config.json"), profile, 0o644); err != nil {
		t.Fatal(err)
	}
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("--profile launched TUI")
		return nil
	}, nil)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"photo", "import", "--profile", "card"})
	if err := command.Execute(); err != nil {
		t.Fatal(err, output.String())
	}
	if _, err := os.Stat(filepath.Join(target, "a.JPG")); err != nil {
		t.Fatal("profile import did not copy", err)
	}
}

func TestPhotoImportProfileAloneListsProfiles(t *testing.T) {
	root := t.TempDir()
	t.Setenv(config.EnvPath, filepath.Join(root, "config"))
	if err := os.MkdirAll(filepath.Join(root, "config", "photo"), 0o755); err != nil {
		t.Fatal(err)
	}
	profiles := `{"import":{"profiles":{"card":{"source":"/card","dest":["/a","/b"]},"phone":{"source":"/phone","dest":["/a"]}}}}`
	if err := os.WriteFile(filepath.Join(root, "config", "photo", "config.json"), []byte(profiles), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		command := NewRootCommand(apps.All(), func(dgsapp.Launch) error { t.Fatal("launched TUI"); return nil }, nil)
		var output bytes.Buffer
		command.SetOut(&output)
		command.SetErr(&output)
		command.SetArgs(append([]string{"photo", "import"}, args...))
		err := command.Execute()
		return output.String(), err
	}
	out, err := run("--profile")
	if err != nil || !strings.Contains(out, "card   /card → /a, /b") || !strings.Contains(out, "phone  /phone → /a") {
		t.Fatalf("listing = %q, %v", out, err)
	}
	// "--profile name" with a space still names the profile.
	if _, err := run("--profile", "nope"); err == nil || !strings.Contains(err.Error(), "configured: card, phone") {
		t.Fatalf("--profile nope = %v", err)
	}
	if _, err := run("--profile=nope"); err == nil || !strings.Contains(err.Error(), "configured: card, phone") {
		t.Fatalf("--profile=nope = %v", err)
	}
}

// Completing an action flag reads the configuration as the action would,
// with the workspace flags given on the same command line applied.
func TestActionFlagCompletionAppliesWorkspaceFlags(t *testing.T) {
	t.Setenv(config.EnvPath, t.TempDir())
	app := dgsapp.App{ID: "example",
		Commands: []dgsapp.Command{{ID: "run", Flags: []dgsapp.Flag{{Name: "root", Apply: func(global *config.Config, root string) error {
			confsettings.Part.Update(global, func(part *confsettings.Conf) { part.Root = root })
			return nil
		}}}}},
		Actions: []dgsapp.Action{{ID: "run", MaxArgs: 1, Flags: []dgsapp.Flag{{Name: "dest",
			Complete: func(_ string, global config.Config) ([]string, error) {
				return []string{confsettings.Part.Get(global).Root}, nil
			}}},
			Run: func(io.Reader, io.Writer, []string, dgsapp.Flags) error { return nil }}},
	}
	command := NewRootCommand([]dgsapp.App{app}, func(dgsapp.Launch) error { return nil }, nil)
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetArgs([]string{"__complete", "example", "run", "--root", "example-root", "--dest", ""})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "example-root\n") {
		t.Fatalf("completion = %q, want the given root", out.String())
	}
}

// A direct app's workspace flags reach its actions: conf init writes into the
// --secrets given, over conf.secrets.
func TestDirectAppWorkspaceFlagsReachActions(t *testing.T) {
	t.Setenv(config.EnvPath, t.TempDir())
	root, secrets := filepath.Join(t.TempDir(), "root"), filepath.Join(t.TempDir(), "secrets")
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error { return nil }, nil)
	command.SetOut(io.Discard)
	command.SetArgs([]string{"conf", "init", root, "--secrets", secrets})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(secrets, "README.md")); err != nil {
		t.Fatalf("secrets root not scaffolded: %v", err)
	}
}

// A workspace flag not marked Actions stays the workspace's: doc's --port
// sets the page's port, and doc's actions refuse it.
func TestWorkspaceFlagWithoutActionsStaysOffActions(t *testing.T) {
	t.Setenv(config.EnvPath, t.TempDir())
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error { return nil }, nil)
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"doc", "verify", "--port", "1"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "unknown flag: --port") {
		t.Fatalf("doc verify --port: %v", err)
	}
}
