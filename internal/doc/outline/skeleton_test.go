package outline

import (
	"path/filepath"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
	"dgs-toolbox/internal/doc/view"
)

func TestInPlaceSkeletonDefinitionsRoundTripAndFirstMountWins(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(0, 0)
	if err := tree.InitWithLayout(root, now, "in-place"); err != nil {
		t.Fatal(err)
	}
	st, err := tree.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	rule := view.View{Name: "identity", Folders: []view.Folder{{Name: "IDs", Take: view.Values{"id_card"}}}}
	if err := SaveRule(st, "", rule, now); err != nil {
		t.Fatal(err)
	}
	o := Outline{Name: "current", Mount: []Assembly{{Rule: "identity", At: "first"}, {Rule: "identity", At: "second"}}, Defaults: view.Defaults{Valid: "today"}, Pins: map[string]view.Pin{"second/IDs": {Items: []string{"alice"}, Numbers: map[string]int{"alice": 9}}}}
	if err := Save(st, "", o, now); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(st)
	if err != nil || len(loaded) != 1 || len(loaded[0].Mount) != 2 || loaded[0].Pins["second/IDs"].Numbers["alice"] != 9 {
		t.Fatal(loaded, err)
	}
	item := treetest.Item(tree.Item{ID: "alice", Type: "id_card", Kind: tree.KindDocument, Head: "d", Fields: map[string]string{"name": "Card"}, Revisions: []tree.Revision{{Digest: "d", Path: "card.pdf"}}})
	types := view.TypesOf([]tree.Template{{Type: "id_card", Lineage: []string{"id_card"}}})
	group, err := Group(loaded[0], nil, []tree.Item{item}, types, now)
	if err != nil || len(group.Files) != 1 || group.Files[0].Path != "second/IDs/09-Card.pdf" {
		t.Fatal(group, err)
	}
	loaded[0].Pins = nil
	group, err = Group(loaded[0], nil, []tree.Item{item}, types, now)
	if err != nil || len(group.Files) != 1 || group.Files[0].Path != "first/IDs/01-Card.pdf" {
		t.Fatal(group, err)
	}
	if err := RenameRule(st, "identity", "papers", now); err != nil {
		t.Fatal(err)
	}
	loaded, err = Load(st)
	if err != nil || loaded[0].Mount[0].Rule != "papers" {
		t.Fatal("rename mount", loaded, err)
	}
	// A rule draws folders; one that names files by a path is refused.
	if err := st.WriteDefinition(RulesDir, "flat", []byte("name: flat\nselection: head\nfile: '{id}.pdf'\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRule(st, filepath.Join(root, RulesDir, "flat.yaml")); err == nil {
		t.Fatal("a rule without folders accepted")
	}
}

func TestInPlaceEmptySkeletonCanBeSavedAndReloaded(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(0, 0)
	if err := tree.InitWithLayout(root, now, "in-place"); err != nil {
		t.Fatal(err)
	}
	st, err := tree.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveRule(st, "", view.View{Name: "empty", Folders: []view.Folder{}}, now); err != nil {
		t.Fatal(err)
	}
	if err := Save(st, "", Outline{Name: "empty", Mount: []Assembly{}}, now); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(st)
	if err != nil || len(loaded) != 1 || loaded[0].Mount == nil {
		t.Fatal("empty mount lost", loaded, err)
	}
}

func TestSnapshotKeepsItemsPlacedByEarlierMounts(t *testing.T) {
	now := time.Unix(0, 0)
	rule := view.View{Name: "identity", Folders: []view.Folder{{Name: "IDs", Take: view.Values{"id_card"}}}}
	o := Outline{Name: "all", Rules: []view.View{rule}, Mount: []Assembly{{Rule: "identity"}, {Snapshot: "tax", At: "alice"}}}
	tax := snapshot.Snapshot{Name: "tax", Taken: now.Format(time.RFC3339), Files: []snapshot.File{{Path: "2023/card.pdf", Item: "alice", Revision: "d"}}}
	item := treetest.Item(tree.Item{ID: "alice", Type: "id_card", Kind: tree.KindDocument, Head: "d", Fields: map[string]string{"name": "Card"}, Revisions: []tree.Revision{{Digest: "d", Path: "card.pdf"}}})
	types := view.TypesOf([]tree.Template{{Type: "id_card", Lineage: []string{"id_card"}}})
	group, err := Group(o, []snapshot.Snapshot{tax}, []tree.Item{item}, types, now)
	if err != nil || len(group.Files) != 2 || group.Files[0].Path != "IDs/01-Card.pdf" || group.Files[1].Path != "alice/tax/2023/card.pdf" {
		t.Fatal(group.Files, err)
	}
}
