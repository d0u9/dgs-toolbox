package fileexplorer

import (
	"os"
	"path/filepath"
	"testing"
)

// A rename never replaces a file of the new name, and a delete goes to the
// trash, where it can be taken back.
func TestOperationsKeepWhatTheyDoNotMeanToChange(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "work")
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{a: "a", b: "b"} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if msg := runOperation(1, renameEntry, a, b, nil)().(operationMsg); msg.err == nil {
		t.Fatal("rename over an existing name succeeded")
	}
	if got, _ := os.ReadFile(b); string(got) != "b" {
		t.Fatalf("b.txt holds %q", got)
	}
	trashed := filepath.Join(home, "trashed.txt")
	trash := func(path string) (string, error) { return trashed, os.Rename(path, trashed) }
	if msg := runOperation(2, deleteEntry, a, "", trash)().(operationMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	if _, err := os.Lstat(a); err == nil {
		t.Fatal("deleted file still there")
	}
	if got, err := os.ReadFile(trashed); err != nil || string(got) != "a" {
		t.Fatalf("trashed file holds %q: %v", got, err)
	}
}
