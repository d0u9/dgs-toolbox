package processgate

import (
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitUnavailableOnEmptyPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, _, err := GitRoot().Execute(t.Context(), t.TempDir())
	if !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("missing git: %v", err)
	}
}

func TestGitMissingDirectory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	_, _, err := GitRoot().Execute(t.Context(), filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("missing working directory: %v", err)
	}
}
