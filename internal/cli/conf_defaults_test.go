package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps"
)

func TestConfDefaultsJSON(t *testing.T) {
	root := t.TempDir()
	service := filepath.Join(root, "services", "example")
	if err := os.MkdirAll(service, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(service, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("confgen.yaml", "auth: none\ndefaults: document\ntemplate: config.tmpl\noutput: config.json\n")
	query := func(name string) (string, error) {
		var out, errOut bytes.Buffer
		command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
			t.Fatal("defaults launched the workspace")
			return nil
		})
		command.SetOut(&out)
		command.SetErr(&errOut)
		command.SetArgs([]string{"conf", "defaults", name, "--root", root})
		err := command.Execute()
		return out.String(), err
	}
	checkError := func(name string) {
		t.Helper()
		out, err := query(name)
		file := filepath.Join("services", name, "defaults.yaml")
		if out != "" || err == nil || !strings.Contains(err.Error(), name) ||
			strings.Count(err.Error(), file) != 1 || strings.Contains(err.Error(), root) {
			t.Fatalf("defaults %s: output %q, error %v", name, out, err)
		}
	}
	checkError("unknown")
	checkError("example")
	write("defaults.yaml", "invalid: [")
	checkError("example")
	write("defaults.yaml", "enabled: true\ncount: 3\n")
	if out, err := query("example"); err != nil || out != "{\"count\":3,\"enabled\":true}\n" {
		t.Fatalf("defaults: %q, %v", out, err)
	}
}
