package tree

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestUndoTrashNeverReplacesAFileThatTookThePlace(t *testing.T) {
	dir := t.TempDir()
	taken := trashedFile{from: filepath.Join(dir, "a.pdf"), to: filepath.Join(dir, "trash-a.pdf")}
	free := trashedFile{from: filepath.Join(dir, "b.png"), to: filepath.Join(dir, "trash-b.png")}
	record := write(t, filepath.Join(dir, "trash-a.yaml"), "record")
	write(t, taken.from, "newer")
	write(t, taken.to, "deleted")
	write(t, free.to, "original")

	cause := errors.New("sidecar not written")
	err := undoTrash(cause, []trashedFile{taken, free}, record)
	if !errors.Is(err, cause) || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("error: %v", err)
	}
	for path, want := range map[string]string{taken.from: "newer", taken.to: "deleted", free.from: "original", record: "record"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s: %q %v, want %q", filepath.Base(path), got, err, want)
		}
	}
}

func TestTrashRevisionPutsThePDFBackWhenAnOriginalIsMissing(t *testing.T) {
	root := newTree(t)
	st, tpl := testStoreAt(root), idCard(t, root)
	first, _ := docImage(t, 100)
	item, err := st.Import(context.Background(), ImportRequest{Source: first, Template: tpl, Fields: map[string]string{"owner": "alice", "country": "AU"}, KeepOriginal: true, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := docImage(t, 200)
	item, err = st.AddRevisionWithMetadata(context.Background(), item.ID, second, tpl, nil, RevisionMetadata{KeepOriginal: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	rev, _ := item.Revision(item.Head)
	if err := os.Remove(st.OriginalPath(item, rev.Digest, rev.Originals[0])); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.TrashRevision(item.ID, rev.Ref(), now); err == nil {
		t.Fatal("deleted a revision whose original is missing")
	}
	if _, err := os.Stat(st.PDF(item, rev.Digest)); err != nil {
		t.Errorf("PDF not put back: %v", err)
	}
	left, err := os.ReadDir(filepath.Join(st.meta, TrashDir))
	if err != nil || len(left) != 0 {
		t.Errorf("trash: %v %v", left, err)
	}
}
