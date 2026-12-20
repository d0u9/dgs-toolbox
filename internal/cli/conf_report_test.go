package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps"
)

// The conf reports read the root --root names, not conf.root: a root given on
// the command line whose hosts.yaml will not parse fails even when the
// configured one is valid.
func TestConfReportsReadTheGivenRoot(t *testing.T) {
	dir := t.TempDir()
	valid, broken, secrets := filepath.Join(dir, "valid"), filepath.Join(dir, "broken"), filepath.Join(dir, "secrets")
	for _, root := range []string{valid, broken} {
		if out, err := runDGS(t, "conf", "init", root, "--secrets", secrets); err != nil {
			t.Fatalf("conf init %s: %v\n%s", root, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(broken, "hosts.yaml"), []byte("hosts: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	confDir := filepath.Join(dir, "config", "conf")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings, err := json.Marshal(map[string]string{"root": valid, "secrets": secrets})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confDir, "config.json"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, report := range []string{"--check", "--targets"} {
		t.Run(report, func(t *testing.T) {
			if _, err := runDGS(t, "-c", filepath.Join(dir, "config"), "conf", report); err != nil {
				t.Fatalf("configured root: %v", err)
			}
			if _, err := runDGS(t, "-c", filepath.Join(dir, "config"), "conf", "--root", broken, report); err == nil {
				t.Fatal("--root: the report read the configured root")
			}
		})
	}
}

func runDGS(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	command := NewRootCommand(apps.All(), func(dgsapp.Launch) error {
		t.Fatal("a report launched the workspace")
		return nil
	}, nil)
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetArgs(args)
	err := command.Execute()
	return out.String(), err
}

func TestConfNodesJSON(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "inventory")
	if out, err := runDGS(t, "conf", "init", root, "--secrets", filepath.Join(dir, "secrets")); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	args := []string{"conf", "nodes", "--json", "--root", root}
	out, err := runDGS(t, args...)
	var data struct{ Nodes []struct{ ID string } }
	if err != nil || json.Unmarshal([]byte(out), &data) != nil || data.Nodes == nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := runDGS(t, append(args, "--node", "missing-node")...); err == nil {
		t.Fatal("unknown node accepted")
	}
}
