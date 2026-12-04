package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVolumeTrashRecordsPathRelativeToVolume(t *testing.T) {
	volume := t.TempDir()
	source := filepath.Join(volume, "a note.txt")
	if err := os.WriteFile(source, []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	uid := os.Geteuid()
	root, err := privateVolumeTrash(volume, uid)
	if err != nil {
		t.Fatal(err)
	}
	wantRoot := filepath.Join(volume, ".Trash-"+strconv.Itoa(uid))
	if root != wantRoot {
		t.Fatalf("trash root = %q, want %q", root, wantRoot)
	}
	files, info := filepath.Join(root, "files"), filepath.Join(root, "info")
	if _, err := trashInto(source, filepath.Base(source), files, info, time.Now()); err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.Join(info, "a note.txt.trashinfo"))
	if err != nil || !strings.Contains(string(record), "Path=a%20note.txt\n") {
		t.Fatalf("trash record = %q, %v", record, err)
	}
}

func TestVolumeTrashRefusesSymlinkDirectory(t *testing.T) {
	volume := t.TempDir()
	uid := os.Geteuid()
	if err := os.Symlink(t.TempDir(), filepath.Join(volume, ".Trash-"+strconv.Itoa(uid))); err != nil {
		t.Fatal(err)
	}
	if _, err := privateVolumeTrash(volume, uid); err == nil {
		t.Fatal("accepted a symlink as the volume Trash")
	}
}
