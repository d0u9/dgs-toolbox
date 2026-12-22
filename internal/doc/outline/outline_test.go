package outline

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
	"dgs-toolbox/internal/doc/view"
)

func item(id, typ string, fields map[string]string, digests ...string) tree.Item {
	it := tree.Item{ID: id, Type: typ, Kind: tree.KindDocument, Fields: fields}
	for _, d := range digests {
		it.Revisions = append(it.Revisions, tree.Revision{Digest: d})
	}
	return treetest.Item(it)
}

func TestTrashPreservesBytesAndRefusesCollision(t *testing.T) {
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.FixedZone("test", 3600))
	for _, dir := range []string{Dir, RulesDir} {
		t.Run(dir, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, dir, "alice.yaml")
			data := []byte("# original bytes\nname: alice\nmount: []\n")
			if dir == RulesDir {
				data = []byte("# original bytes\nname: alice\nfolders: []\n")
			}
			if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(source, data, 0o644); err != nil {
				t.Fatal(err)
			}
			trash := Trash
			if dir == RulesDir {
				trash = TrashRule
			}
			dest, err := trash(testStore(t, root), "alice", now)
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(root, tree.TrashDir, dir, "alice-20261006T110000Z.yaml")
			if dest != want {
				t.Fatalf("trash = %s, want %s", dest, want)
			}
			got, err := os.ReadFile(dest)
			if err != nil || string(got) != string(data) {
				t.Fatalf("trash bytes = %q, %v", got, err)
			}
			if _, err := os.Stat(source); !os.IsNotExist(err) {
				t.Fatalf("source remains: %v", err)
			}
			if err := os.WriteFile(source, data, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := trash(testStore(t, root), "alice", now); err == nil {
				t.Fatal("accepted trash collision")
			}
			got, err = os.ReadFile(source)
			if err != nil || string(got) != string(data) {
				t.Fatal("collision changed source")
			}
		})
	}
	if path, err := Trash(testStore(t, t.TempDir()), "alice", now); err != nil || path != "" {
		t.Fatalf("missing Outline: %q, %v", path, err)
	}
	if _, err := TrashRule(testStore(t, t.TempDir()), "alice", now); err == nil {
		t.Fatal("accepted missing rule")
	}
}

func TestRenamePreservesOriginalBytes(t *testing.T) {
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	for _, kind := range []string{"outline", "rule", "save-rule"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			rule := view.View{Name: "alice", Folders: []view.Folder{{Name: "IDs"}}}
			dir := RulesDir
			if kind == "outline" {
				dir = Dir
				if err := Save(testStore(t, root), "", Outline{Name: "alice", Mount: []Assembly{}}, now); err != nil {
					t.Fatal(err)
				}
			} else if err := SaveRule(testStore(t, root), "", rule, now); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(root, dir, "alice.yaml")
			data, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "outline":
				err = Save(testStore(t, root), "alice", Outline{Name: "bob", Mount: []Assembly{}}, now)
			case "rule":
				err = RenameRule(testStore(t, root), "alice", "bob", now)
			default:
				rule.Name = "bob"
				err = SaveRule(testStore(t, root), "alice", rule, now)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(root, tree.TrashDir, dir, "alice-20261006T120000Z.yaml"))
			if err != nil || string(got) != string(data) {
				t.Fatalf("trash bytes = %q, %v", got, err)
			}
			if _, err := os.Stat(source); !os.IsNotExist(err) {
				t.Fatalf("source remains: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, dir, "bob.yaml")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// ids is a rule putting passports in one folder.
func ids(name, folder string) view.View {
	return view.View{Name: name, Folders: []view.Folder{{Name: folder, Take: view.Values{"passport"}, File: "{owner}"}}}
}

func TestSaveRefusesWhatCannotBeRead(t *testing.T) {
	st, now := testStore(t, t.TempDir()), time.Now()
	if err := SaveRule(st, "", ids("ids", "IDs"), now); err != nil {
		t.Fatal(err)
	}
	mount := []Assembly{{Rule: "ids"}}
	for _, bad := range []Outline{
		{Name: "C", Mount: mount},
		{Name: "c"},
		{Name: "c", Folder: "relative", Mount: mount},
		{Name: "c", Mount: []Assembly{{Rule: "gone"}}},
		{Name: "c", Mount: []Assembly{{}}},
		{Name: "c", Mount: []Assembly{{Rule: "ids", Snapshot: "ids"}}},
		{Name: "c", Mount: []Assembly{{Rule: "ids", At: "../out"}}},
		{Name: "c", Mount: []Assembly{{Snapshot: "visa", As: "a/b"}}},
	} {
		if err := Save(st, "", bad, now); err == nil {
			t.Errorf("%+v saved", bad)
		}
	}
	for _, bad := range []view.View{{Name: "R", Folders: []view.Folder{}}, {Name: "r"}, ids("r", "{owner#}"), ids("r", "../x")} {
		if err := SaveRule(st, "", bad, now); err == nil {
			t.Errorf("%+v saved", bad)
		}
	}
	if err := SaveRule(st, "", ids("ids", "Other"), now); err == nil {
		t.Error("a new rule replaced ids")
	}
	for _, text := range []string{"name: c\nmount: []\nextra: 1\n", "name: c\nrules: [ids]\n", "name: c\nmount: [{rule: gone}]\n"} {
		if err := st.WriteDefinition(Dir, "c", []byte(text)); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(st); err == nil {
			t.Errorf("%q read", text)
		}
	}
}

func TestRulesAreShared(t *testing.T) {
	st, now := testStore(t, t.TempDir()), time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(SaveRule(st, "", ids("ids", "IDs"), now))
	must(SaveRule(st, "", ids("cars", "Cars"), now))
	must(Save(st, "", Outline{Name: "phone", Mount: []Assembly{{Rule: "ids"}}}, now))
	must(Save(st, "", Outline{Name: "kindle", Mount: []Assembly{{Rule: "ids"}, {Rule: "cars"}}}, now))
	data, err := os.ReadFile(st.DefinitionPath(Dir, "phone"))
	if err != nil || string(data) != "name: phone\nmount:\n    - rule: ids\n" {
		t.Fatalf("%q %v", data, err)
	}
	must(SaveRule(st, "ids", ids("ids", "Papers"), now))
	list, err := Load(st)
	if err != nil || list[0].Name != "kindle" || list[0].Rules[0].Folders[0].Name != "Papers" || list[1].Rules[0].Folders[0].Name != "Papers" {
		t.Fatalf("%v %+v", err, list)
	}
	must(RenameRule(st, "ids", "people", now))
	rules, used, err := Rules(st)
	if err != nil || len(rules) != 2 || rules[1].Name != "people" || len(used["people"]) != 2 {
		t.Fatalf("%v %+v %v", err, rules, used)
	}
	if _, err := TrashRule(st, "people", now); err == nil {
		t.Fatal("a rule in use was deleted")
	}
	if _, err := Trash(st, "kindle", now); err != nil {
		t.Fatal(err)
	}
	if _, err := TrashRule(st, "cars", now); err != nil {
		t.Fatal(err)
	}
}

// A Snapshot is a folder of its name at the path the Outline gives it,
// checked against the rules' PDFs like another rule's.
func TestGroupMountsSnapshots(t *testing.T) {
	items := []tree.Item{
		item("A", "passport", map[string]string{"owner": "alex"}, "d1", "d2"),
		item("B", "passport", map[string]string{"owner": "emma"}, "d3"),
	}
	visa := snapshot.Snapshot{Name: "visa", Taken: "2026-09-26T10:00:00Z", Files: []snapshot.File{
		{Path: "alex.pdf", Item: "A", Revision: "d1"},
		{Path: "gone.pdf", Item: "Z", Revision: "r9"},
	}}
	now := time.Unix(0, 0)
	o := Outline{Name: "mine", Rules: []view.View{ids("ids", "ids")}, Mount: []Assembly{{Rule: "ids"}, {Snapshot: "visa", At: "ids/2026"}}}
	g, err := Group(o, []snapshot.Snapshot{visa}, items, view.Types{}, now)
	if err != nil {
		t.Fatal(err)
	}
	top := g.Root.Children[0]
	if top.Count != 3 || len(top.Children) != 1 || top.Children[0].Name != "2026" {
		t.Fatalf("%+v", top)
	}
	folder := top.Children[0].Children[0]
	if folder.Snapshot != "visa" || folder.Path != "ids/2026/visa" || folder.Files[0].Path != "ids/2026/visa/alex.pdf" || folder.Files[0].Digest != "d1" || folder.Files[0].View != "02-visa" {
		t.Fatalf("%+v", folder)
	}
	if len(g.Lost) != 1 || g.Lost[0].Path != "ids/2026/visa/gone.pdf" || g.Complete() {
		t.Fatalf("%+v", g.Lost)
	}
	xs, err := Explain(o, []snapshot.Snapshot{visa}, items, view.Types{}, "A", now)
	if err != nil || len(xs) != 2 || xs[0].Path != "ids/2026/visa/alex.pdf" || xs[1].Path != "ids/alex.pdf" {
		t.Fatalf("%+v %v", xs, err)
	}

	// Put where a rule's PDF is, it clashes and the export fails.
	visa.Files = visa.Files[:1]
	o.Mount = []Assembly{{Rule: "ids"}, {Snapshot: "visa", As: "ids"}}
	if g, err = Group(o, []snapshot.Snapshot{visa}, items, view.Types{}, now); err != nil || len(g.Clashes) != 1 || g.Clashes[0].Path != "ids/alex.pdf" {
		t.Fatalf("%v %+v", err, g.Clashes)
	}
	if xs, err = Explain(o, []snapshot.Snapshot{visa}, items, view.Types{}, "A", now); err != nil || len(xs) != 2 || xs[0].Result != view.Clashing {
		t.Fatalf("%+v %v", xs, err)
	}
	if _, err := Group(o, nil, items, view.Types{}, now); err == nil {
		t.Fatal("a Snapshot the tree lacks was put in")
	}
}
