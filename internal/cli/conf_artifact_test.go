package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfArtifact(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	if out, err := runDGS(t, "conf", "init", root); err != nil {
		t.Fatal(out, err)
	}
	for name, data := range map[string]string{
		"users.yaml":                    "users:\n  alice: {}\n",
		"nodes/host-a.yaml":             "id: host-a\nowner: alice\nartifacts:\n  tools: {}\n",
		"artifacts/tools/artifact.yaml": "files:\n  - copy: note.txt\n",
		"artifacts/tools/note.txt":      "only this",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	blocked := filepath.Join(dir, "blocked")
	if out, err := runDGS(t, "conf", "artifact", "export", "node:host-a", "tools", "--root", root, "--secrets", filepath.Join(root, "artifacts", "tools", "store"), "--to", blocked); err == nil || !strings.Contains(err.Error()+out, "overlaps") {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(blocked); !os.IsNotExist(err) {
		t.Fatal("wrote rejected artifact")
	}
	dest := filepath.Join(dir, "out")
	if out, err := runDGS(t, "conf", "artifact", "export", "node:host-a", "tools", "--root", root, "--to", dest, "--yes"); err != nil {
		t.Fatal(out, err)
	}
	target := filepath.Join(dest, "artifacts", "note.txt")
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := runDGS(t, "conf", "artifact", "export", "node:host-a", "tools", "--root", root, "--to", dest, "--overwrite", "--yes"); err != nil {
		t.Fatal(out, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "only this" {
		t.Fatal(err)
	}
}
