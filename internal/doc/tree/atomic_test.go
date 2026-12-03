package tree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomicUsesDocumentPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subfolder", "record.json")
	if err := WriteFileAtomic(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("second")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "second" {
		t.Fatalf("contents = %q, %v", got, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("document info = %v, %v", info, err)
	}
}

func TestWriteFileAtomicCleansUpAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "existing")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(destination, []byte("document")); err == nil {
		t.Fatal("replacing a directory succeeded")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("directory after failure = %v, %v", entries, err)
	}
}
