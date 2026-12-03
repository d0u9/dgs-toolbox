package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCreate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "note.md")
	if err := Create(path, []byte("first"), 0o755, Options{Mode: 0o640, Durability: Truth}); err != nil {
		t.Fatal(err)
	}
	if err := Create(path, []byte("second"), 0o755, Options{Durability: Truth}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second Create = %v, want fs.ErrExist", err)
	}
	got, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if string(got) != "first" || info.Mode().Perm() != 0o640 {
		t.Fatalf("file = %q %v", got, info.Mode())
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Fatalf("staging left behind: %v", entries)
	}
	if err := Create(filepath.Join(dir, "missing", "x"), nil, 0, Options{Durability: Cache}); err == nil {
		t.Fatal("created under a missing parent with no dirMode")
	}
	if ModeOf(path, 0o600) != 0o640 || ModeOf(filepath.Join(dir, "none"), 0o600) != 0o600 {
		t.Fatal("ModeOf")
	}
}
