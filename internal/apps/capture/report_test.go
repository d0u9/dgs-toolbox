package capture

import (
	capturesettings "dgs-toolbox/internal/apps/capture/settings"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dgs-toolbox/internal/apps/capture/organizer"
	"dgs-toolbox/internal/config"
)

// starterConfig is an installation that has been given the files this version
// ships, which is what a reader has after --init. Writing them is how the tests
// get them, so the command that writes them is exercised too.
func starterConfig(t *testing.T) config.Config {
	t.Helper()
	global := config.At(t.TempDir())
	if err := writeStarters(io.Discard, global); err != nil {
		t.Fatal(err)
	}
	return global
}

// The report is written from what loaded, so it cannot drift from what Route
// offers: every Recipe and every Action it names must appear.
func TestRecipeReportCoversTheWholeRegistry(t *testing.T) {
	global := starterConfig(t)
	var out strings.Builder
	if err := writeRecipeReport(&out, global); err != nil {
		t.Fatal(err)
	}
	report := out.String()

	recipes := loadRecipes(global).Set.All()
	for _, recipe := range recipes {
		if !strings.Contains(report, string(recipe.ID)) {
			t.Errorf("report omits recipe %q", recipe.ID)
		}
		for _, id := range recipe.Actions {
			if !strings.Contains(report, string(id)) {
				t.Errorf("report omits action %q of recipe %q", id, recipe.ID)
			}
		}
	}
	if !strings.Contains(report, "RECIPES  9") {
		t.Errorf("report does not count the recipes:\n%s", report)
	}
	if !strings.Contains(report, "obsidian_daily.yaml") {
		t.Errorf("report does not say which file a recipe came from:\n%s", report)
	}
}

// A requirement is written by field id, and the ids exist nowhere else a reader
// can look them up, so the report lists them with their input type.
func TestRecipeReportNamesFieldsAndTheirInputTypes(t *testing.T) {
	var out strings.Builder
	if err := writeRecipeReport(&out, starterConfig(t)); err != nil {
		t.Fatal(err)
	}
	report := out.String()

	for _, want := range []string{
		"content*",                // required, marked
		"tags",                    // optional, unmarked
		"start_at* (conditional)", // required only when the predicate holds
		"content                  multiline",
		"due_at                   datetime",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report is missing %q:\n%s", want, report)
		}
	}
}

// The Actions document is a catalogue someone writes a Recipe against, so an
// Action the binary carries and the document does not name is a trap: the
// Recipe they write from it is missing something they had no way to know
// about. The document is not read for what an Action does — only for whether
// it is named at all.
func TestActionsDocumentNamesEveryAction(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller information")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "apps", "capture", "actions.md")
	document, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range organizer.Actions() {
		if !strings.Contains(string(document), string(def.ID)) {
			t.Fatalf("docs/apps/capture/actions.md does not name %q — add it there in the same change", def.ID)
		}
	}
}

// The example Recipes and templates are copied by hand into a real
// configuration, so one that no longer loads is found here rather than by
// whoever copied it.
func TestExampleRecipesAndTemplatesLoad(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller information")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "examples")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		global, err := config.Registry{capturesettings.Part.Registration()}.LoadDir(filepath.Join(root, entry.Name()))
		if err == nil {
			err = global.PartErr("capture")
		}
		if err != nil {
			t.Errorf("examples/%s: %v", entry.Name(), err)
			continue
		}
		loaded := organizer.Load(capturesettings.Of(global).CaptureRecipesDir())
		if len(loaded.Failures) > 0 {
			t.Errorf("examples/%s: %v", entry.Name(), loaded.Failures)
		}
		if workflows := organizer.LoadWorkflows(capturesettings.Of(global).CaptureWorkflowsDir()); len(workflows.Failures) > 0 {
			t.Errorf("examples/%s: %v", entry.Name(), workflows.Failures)
		}
		// An example's entry templates are where its vault would keep them,
		// under vault/ beside the configuration.
		settings := obsidianSettings(global)
		settings.TemplateDir = filepath.Join(root, entry.Name(), "vault", capturesettings.Of(global).CaptureObsidian().Templates)
		if _, err := os.Stat(settings.TemplateDir); err != nil {
			continue
		}
		for _, name := range []string{organizer.DailyEntryTemplate, organizer.LocationEntryTemplate, organizer.TimelineEntryTemplate} {
			if _, err := os.Stat(filepath.Join(settings.TemplateDir, name)); err != nil {
				continue
			}
			if _, err := organizer.LoadTemplate(settings, name); err != nil {
				t.Errorf("examples/%s/%s: %v", entry.Name(), name, err)
			}
		}
		if _, err := os.Stat(filepath.Join(settings.TemplateDir, organizer.DailyNoteTemplate)); err == nil {
			if err := organizer.CheckNoteTemplate(settings); err != nil {
				t.Errorf("examples/%s/%s: %v", entry.Name(), organizer.DailyNoteTemplate, err)
			}
		}
	}
}

// The entry templates are read from the vault's folder for them, the one the
// Obsidian plugin renders with, and never from the configuration directory: a
// copy kept there would drift from the plugin's.
func TestObsidianSettingsReadTemplatesFromTheVault(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "capture", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(body string) config.Config {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "capture", config.PartFile), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		global, err := config.Registry{capturesettings.Part.Registration()}.LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return global
	}

	vault := t.TempDir()
	settings := obsidianSettings(write(`{"obsidian": {"vault": "` + vault + `"}}`))
	if want := filepath.Join(vault, capturesettings.DefaultCaptureObsidianTemplates); settings.TemplateDir != want {
		t.Errorf("default TemplateDir = %q, want %q", settings.TemplateDir, want)
	}
	settings = obsidianSettings(write(`{"obsidian": {"vault": "` + vault + `", "templates": "Entries"}}`))
	if want := filepath.Join(vault, "Entries"); settings.TemplateDir != want {
		t.Errorf("configured TemplateDir = %q, want %q", settings.TemplateDir, want)
	}
	// Without a vault there is nowhere to read them from, and the compiled-in
	// defaults are all there is; the old configuration folder is not read.
	settings = obsidianSettings(write(`{"obsidian": {}}`))
	if settings.TemplateDir != "" {
		t.Errorf("TemplateDir without a vault = %q", settings.TemplateDir)
	}
	settings = obsidianSettings(write(`{"obsidian": {"vault": "` + vault + `", "templates": ""}}`))
	if settings.TemplateDir != "" {
		t.Errorf("TemplateDir with templates emptied = %q", settings.TemplateDir)
	}
}
