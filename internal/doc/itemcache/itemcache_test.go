package itemcache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
)

func newTree(t *testing.T, ids ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := tree.Init(root, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		write(t, root, id, "one")
	}
	return root
}

func write(t *testing.T, root, id, value string) {
	t.Helper()
	item := treetest.Item(tree.Item{ID: id, Type: "bill", Kind: "record", Fields: map[string]string{"issuer": value},
		Revisions: []tree.Revision{{ID: "r1", Added: "2026-01-01"}}})
	if err := testStore(t, root).WriteItem(item); err != nil {
		t.Fatal(err)
	}
}

// same fails unless the cache answers as the sidecars say, compared as the
// page receives them.
func same(t *testing.T, c *Cache, root string) {
	t.Helper()
	got, err := c.Items()
	if err != nil {
		t.Fatal(err)
	}
	want, err := testStore(t, root).LoadItems()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Fatalf("cache %s\nsidecars %s", a, b)
	}
}

func TestRebuiltFromSidecarsMatches(t *testing.T) {
	root, dir := newTree(t, "A", "B"), t.TempDir()
	same(t, New(testStore(t, root), dir, nil), root)
	// A second run takes the kept file, and answers the same.
	same(t, New(testStore(t, root), dir, nil), root)
	os.RemoveAll(dir)
	same(t, New(testStore(t, root), dir, nil), root)
}

func TestAMissingMarkIsWritten(t *testing.T) {
	root := newTree(t, "A")
	if _, err := New(testStore(t, root), "", nil).Items(); err != nil {
		t.Fatal(err)
	}
	if token, _ := testStore(t, root).ReadChangeMark(); token == "" {
		t.Fatal("no change mark after the first read")
	}
}

func TestWroteReadsOnlyTheItemsNamed(t *testing.T) {
	root := newTree(t, "B")
	c := New(testStore(t, root), t.TempDir(), nil)
	same(t, c, root)
	write(t, root, "A", "new")
	write(t, root, "C", "new")
	write(t, root, "B", "changed")
	if err := c.Wrote("A", "B", "C"); err != nil {
		t.Fatal(err)
	}
	same(t, c, root)
	os.RemoveAll(filepath.Dir(testStore(t, root).Sidecar("B")))
	if err := c.Wrote("B"); err != nil {
		t.Fatal(err)
	}
	same(t, c, root)
}

func TestAChangeElsewhereIsSeenByItsMark(t *testing.T) {
	root := newTree(t, "A")
	c := New(testStore(t, root), "", nil)
	same(t, c, root)
	write(t, root, "A", "elsewhere")
	// Without a new mark the cache does not look.
	if items, _ := c.Items(); items[0].Fields["issuer"] != "one" {
		t.Fatal("read the tree with no change marked")
	}
	if _, err := testStore(t, root).WriteChangeMark(); err != nil {
		t.Fatal(err)
	}
	same(t, c, root)
}

func TestAnUnreadableOrOtherFileIsRebuilt(t *testing.T) {
	root, dir := newTree(t, "A"), t.TempDir()
	c := New(testStore(t, root), dir, nil)
	same(t, c, root)
	for _, content := range []string{"not json", `{"version":999}`} {
		if err := os.WriteFile(c.file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		same(t, New(testStore(t, root), dir, nil), root)
	}
	if _, err := os.Stat(filepath.Dir(c.file)); err != nil {
		t.Fatal(err)
	}
}

func TestACopyChangedLeavesTheCache(t *testing.T) {
	root := newTree(t, "A")
	c := New(testStore(t, root), "", nil)
	items, _ := c.Items()
	items[0].Fields["issuer"] = "changed"
	same(t, c, root)
}

func TestInPlaceCacheRebuildPreservesPaths(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	if err := tree.InitWithLayout(root, time.Unix(0, 0), "in-place"); err != nil {
		t.Fatal(err)
	}
	st, err := tree.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	item := treetest.Item(tree.Item{ID: "alice", Type: "id_card", Revisions: []tree.Revision{{Digest: "digest", Path: "Books/card.pdf"}}})
	if err := st.WriteItem(item); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteChangeMark(); err != nil {
		t.Fatal(err)
	}
	c := New(st, dir, nil)
	same(t, c, root)
	same(t, New(st, dir, nil), root)
	for _, version := range []int{Version - 1, Version} {
		bad := item
		bad.Revisions = []tree.Revision{{Digest: "digest", Path: "../outside.pdf"}}
		data, err := json.Marshal(onDisk{Version: version, Root: root, Token: c.token, Items: []tree.Item{bad}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.file, data, 0600); err != nil {
			t.Fatal(err)
		}
		same(t, New(st, dir, nil), root)
	}
	if err := os.Remove(c.file); err != nil {
		t.Fatal(err)
	}
	same(t, New(st, dir, nil), root)
}

func TestSaveFailureReportsAndKeepsItems(t *testing.T) {
	root := newTree(t, "A")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	var reported []error
	c := New(testStore(t, root), file, func(err error) { reported = append(reported, err) })
	same(t, c, root)
	if len(reported) != 1 {
		t.Fatalf("reported %d errors", len(reported))
	}
	same(t, c, root)
	if len(reported) != 1 {
		t.Fatal("in-memory cache was lost")
	}
}
