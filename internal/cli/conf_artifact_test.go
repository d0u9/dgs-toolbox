package cli

import (
	"os"
	"path/filepath"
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
	dest := filepath.Join(dir, "out")
	if out, err := runDGS(t, "conf", "artifact", "export", "node:host-a", "tools", "--root", root, "--to", dest); err != nil {
		t.Fatal(out, err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "host-a/tools/note.txt")); err != nil || string(data) != "only this" {
		t.Fatal(err)
	}
}
