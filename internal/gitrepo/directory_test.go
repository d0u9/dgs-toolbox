package gitrepo

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestStatusMissingDirectory(t *testing.T) {
	_, err := gitRunner(t).Status(filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing working directory: %v", err)
	}
}
