package cli

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps"
)

func TestExportConfigCombinesShellAndRegisteredApps(t *testing.T) {
	dir := t.TempDir()
	shell := filepath.Join(dir, "shell")
	if err := os.Mkdir(shell, 0o755); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"top_bar\":{\"disk\":false}}\n")
	if err := os.WriteFile(filepath.Join(shell, "config.json"), original, 0o600); err != nil {
		t.Fatal(err)
	}
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("export launched the workspace")
		return nil
	}, nil)
	command.SetOut(io.Discard)
	command.SetArgs([]string{"--export-config", dir})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"capture", "photo", "doc", "geo", "conf", "plugins", "cred"} {
		if data, err := os.ReadFile(filepath.Join(dir, name, "config.json")); err != nil || len(data) == 0 {
			t.Errorf("%s default was not exported: %v", name, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(shell, "config.json")); err != nil || string(data) != string(original) {
		t.Errorf("shell config changed: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo")); !os.IsNotExist(err) {
		t.Errorf("demo unexpectedly has a configuration directory: %v", err)
	}
}
