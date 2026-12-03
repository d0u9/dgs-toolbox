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
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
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
	if msg := runOperation(1, renameEntry, a, b)().(operationMsg); msg.err == nil {
		t.Fatal("rename over an existing name succeeded")
	}
	if got, _ := os.ReadFile(b); string(got) != "b" {
		t.Fatalf("b.txt holds %q", got)
	}
	if msg := runOperation(2, deleteEntry, a, "")().(operationMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	if _, err := os.Lstat(a); err == nil {
		t.Fatal("deleted file still there")
	}
	found := false
	filepath.WalkDir(home, func(path string, entry os.DirEntry, _ error) error {
		found = found || (entry != nil && entry.Name() == "a.txt" && path != a)
		return nil
	})
	if !found {
		t.Fatal("deleted file is not in the trash")
	}
}
