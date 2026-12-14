package gitrepo

import (
	"errors"
	"testing"
)

func TestMissingGitOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := (Runner{}).Status(t.TempDir()); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("missing executable: %v", err)
	}
}
