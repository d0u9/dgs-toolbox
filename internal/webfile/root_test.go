package webfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	inside := filepath.Join(root, "a")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "out")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{root: true, inside: true, outside: false, link: false, filepath.Join(root, "..cache"): false} {
		if got := inRoot(root, path); got != want {
			t.Errorf("inRoot(%s) = %t, want %t", path, got, want)
		}
	}
}
