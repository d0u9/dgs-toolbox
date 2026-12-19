package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDirectoryRefusesSymlinkBelowRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveDirectory(root, "link"); err == nil {
		t.Fatal("resolved a directory symlink below the vault root")
	}
	if _, _, err := ResolveDirectory(root, "../outside"); err == nil {
		t.Fatal("resolved a directory above the vault root")
	}
	if _, _, err := ResolveDirectory(root, "."); err != nil {
		t.Fatal(err)
	}
}
