package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCreateOnFilesystemWithoutExclusivePublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker")
	unsupported := func(_, _ string) error { return syscall.ENOTSUP }
	publish := func(from, to string) error {
		return move(from, to, func(from, to string) error {
			return moveExclusive(from, to, unsupported, unsupported)
		})
	}
	if err := create(path, []byte("marker"), 0, Options{Durability: Truth}, publish); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "marker" {
		t.Fatalf("published %q: %v", data, err)
	}
}

func TestCreateSucceedsWhenPublishedStagingNameRemains(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "marker")
	publish := func(from, to string) error {
		if err := LinkExclusive(from, to); err != nil {
			return err
		}
		return errors.Join(ErrSourceLeft, syscall.EACCES)
	}
	if err := create(path, []byte("marker"), 0, Options{Durability: Truth}, publish); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "marker" {
		t.Fatalf("directory entries: %v, %v", entries, err)
	}
}
