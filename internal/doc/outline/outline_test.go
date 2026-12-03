package outline

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/view"
)

func TestExpandOutlineFolderHome(t *testing.T) {
	home := t.TempDir()
	for input, want := range map[string]string{"~": home, "~/papers": filepath.Join(home, "papers"), "~alice/papers": "~alice/papers"} {
		if got := Expand(input, home); got != want {
			t.Errorf("Expand(%q) = %q, want %q", input, got, want)
		}
	}
}

func item(id, typ string, fields map[string]string, digests ...string) tree.Item {
	it := tree.Item{ID: id, Type: typ, Kind: tree.KindDocument, Fields: fields}
	for _, d := range digests {
		it.Revisions = append(it.Revisions, tree.Revision{Digest: d})
	}
	it.Head = digests[len(digests)-1]
	return it
}

func TestGroupNestsEveryRuleAndCounts(t *testing.T) {
	items := []tree.Item{
		item("A", "car", map[string]string{"country": "中国", "make": "Honda", "plate": "浙AT73C7"}, "d1"),
		item("B", "car", map[string]string{"country": "CN", "make": "Honda", "plate": "浙AF3897"}, "d2"),
		item("C", "car", map[string]string{"country": "CN", "make": "Honda", "plate": "浙AF3897"}, "d3"),
		item("D", "car", map[string]string{"country": "CN", "make": "Honda"}, "d4"),
		item("E", "passport", map[string]string{"country": "CN", "owner": "alex"}, "d5"),
	}
	o := Outline{Name: "mine", Rules: []view.View{
		{Name: "cars", Node: view.Node{Selection: view.Head, Order: map[string][]string{"plate": {"浙AF3897", "浙AT73C7"}}, If: "type == car", File: "{country:alpha2} {make}/{#}-{plate}/{id}.{ext}"}},
		{Name: "ids", Node: view.Node{Selection: view.Head, If: "type == passport", File: "ids/{owner}.{ext}"}},
	}}
	g, err := Group(o, nil, items, view.Types{})
	if err != nil {
		t.Fatal(err)
	}
	if g.Root.Count != 4 || len(g.Root.Children) != 2 {
		t.Fatalf("%+v", g.Root)
	}
	top := g.Root.Children[0]
	if top.Name != "CN Honda" || top.Count != 3 || len(top.Children) != 2 {
		t.Fatalf("%+v", top)
	}
	first, second := top.Children[0], top.Children[1]
	if first.Name != "01-浙AF3897" || first.Count != 2 || first.Path != "CN Honda/01-浙AF3897" || len(first.Files) != 2 {
		t.Fatalf("%+v", first)
	}
	if first.Files[0].Path != "CN Honda/01-浙AF3897/B.pdf" || first.Files[0].View != "cars" {
		t.Fatalf("%+v", first.Files[0])
	}
	if second.Name != "02-浙AT73C7" || second.Files[0].Item != "A" {
		t.Fatalf("%+v", second)
	}
	if ids := g.Root.Children[1]; ids.Name != "ids" || ids.Files[0].View != "ids" {
		t.Fatalf("%+v", ids)
	}
	if m := g.Plans["cars"].Missing; len(m) != 1 || m[0].Item != "D" {
		t.Fatalf("%+v", m)
	}
}

func TestSaveRenamesAndRefuses(t *testing.T) {
	root := t.TempDir()
	rule := view.View{Name: "all", Node: view.Node{File: "{owner}.{ext}"}}
	if err := Save(testStore(t, root), "", Outline{Name: "a", Folder: "~/x", Rules: []view.View{rule}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := Save(testStore(t, root), "a", Outline{Name: "b", Rules: []view.View{rule}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	list, err := Load(testStore(t, root))
	if err != nil || len(list) != 1 || list[0].Name != "b" || list[0].Rules[0].Selection != view.Head {
		t.Fatalf("%v %+v", err, list)
	}
	if _, err := os.Stat(filepath.Join(root, Dir, "a.yaml")); !os.IsNotExist(err) {
		t.Fatal("a.yaml is still there")
	}
	for _, bad := range []Outline{
		{Name: "C"},
		{Name: "c", Folder: "relative"},
		{Name: "c", Rules: []view.View{rule, rule}},
		{Name: "c", Rules: []view.View{{Name: "r", Node: view.Node{File: "{owner#}"}}}},
		{Name: "c", Rules: []view.View{{Name: "r", Node: view.Node{File: "../x"}}}},
	} {
		if err := Save(testStore(t, root), "", bad, time.Now()); err == nil {
			t.Fatalf("%+v saved", bad)
		}
	}
	if _, err := Parse([]byte("name: c\nrules: []\nextra: 1\n")); err == nil {
		t.Fatal("an unknown key parsed")
	}
}

func TestRulesAreSharedRenamedAndSplit(t *testing.T) {
	root := t.TempDir()
	ids := view.View{Name: "ids", Node: view.Node{File: "{owner}.{ext}"}}
	cars := view.View{Name: "cars", Node: view.Node{File: "cars/{id}.{ext}"}}
	if err := Save(testStore(t, root), "", Outline{Name: "phone", Rules: []view.View{ids}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := Save(testStore(t, root), "", Outline{Name: "kindle", Rules: []view.View{ids, cars}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, Dir, "phone.yaml"))
	if string(data) != "name: phone\nrules:\n    - ids\n" {
		t.Fatalf("%q", data)
	}
	// Editing the rule in one Outline changes it in both.
	ids.File = "ids/{owner}.{ext}"
	if err := Save(testStore(t, root), "phone", Outline{Name: "phone", Rules: []view.View{ids}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	list, err := Load(testStore(t, root))
	if err != nil || list[0].Name != "kindle" || list[0].Rules[0].File != "ids/{owner}.{ext}" {
		t.Fatalf("%v %+v", err, list)
	}
	if err := Fresh(testStore(t, root), []string{"ids"}); err == nil {
		t.Fatal("a new rule could replace ids")
	}
	if err := RenameRule(testStore(t, root), "ids", "people", time.Now()); err != nil {
		t.Fatal(err)
	}
	rules, used, err := Rules(testStore(t, root))
	if err != nil || len(rules) != 2 || rules[1].Name != "people" || len(used["people"]) != 2 {
		t.Fatalf("%v %+v %v", err, rules, used)
	}
	if _, err := TrashRule(testStore(t, root), "people", time.Now()); err == nil {
		t.Fatal("a rule in use was deleted")
	}
	if _, err := Trash(testStore(t, root), "kindle", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := TrashRule(testStore(t, root), "cars", time.Now()); err != nil {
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
	items[0].Revisions[0].ID, items[0].Revisions[1].ID, items[1].Revisions[0].ID = "r1", "r2", "r3"
	items[0].Head, items[1].Head = "r2", "r3"
	visa := snapshot.Snapshot{Name: "visa", Taken: "2026-09-26T10:00:00Z", Files: []snapshot.File{
		{Path: "alex.pdf", Item: "A", Revision: "r1"},
		{Path: "gone.pdf", Item: "Z", Revision: "r9"},
	}}
	o := Outline{Name: "mine",
		Rules:     []view.View{{Name: "ids", Node: view.Node{Selection: view.Head, File: "ids/{owner}.{ext}"}}},
		Snapshots: []Mount{{Name: "visa", At: "ids/2026"}}}
	g, err := Group(o, []snapshot.Snapshot{visa}, items, view.Types{})
	if err != nil {
		t.Fatal(err)
	}
	ids := g.Root.Children[0]
	if ids.Count != 3 || len(ids.Children) != 1 || ids.Children[0].Name != "2026" {
		t.Fatalf("%+v", ids)
	}
	folder := ids.Children[0].Children[0]
	if folder.Snapshot != "visa" || folder.Path != "ids/2026/visa" || folder.Files[0].Path != "ids/2026/visa/alex.pdf" || folder.Files[0].Digest != "d1" || folder.Files[0].View != "visa" {
		t.Fatalf("%+v", folder)
	}
	if len(g.Lost) != 1 || g.Lost[0].Path != "ids/2026/visa/gone.pdf" || g.Complete() {
		t.Fatalf("%+v", g.Lost)
	}

	// Put where a rule's PDF is, it clashes and the export fails.
	o.Snapshots = []Mount{{Name: "visa", At: ""}}
	o.Rules[0].File = "visa/{owner}.{ext}"
	visa.Files = visa.Files[:1]
	if g, err = Group(o, []snapshot.Snapshot{visa}, items, view.Types{}); err != nil || len(g.Clashes) != 1 || g.Clashes[0].Path != "visa/alex.pdf" {
		t.Fatalf("%v %+v", err, g.Clashes)
	}
	if _, err := Group(o, nil, items, view.Types{}); err == nil {
		t.Fatal("a Snapshot the tree lacks was put in")
	}
	o.Snapshots = []Mount{{Name: "ids"}}
	if err := o.Validate(); err != nil {
		t.Fatalf("a Snapshot could not share a rule's name: %v", err)
	}
	o.Snapshots = []Mount{{Name: "ids"}, {Name: "ids", At: "old"}}
	if err := o.Validate(); err == nil {
		t.Fatal("two Snapshots of one name were put in")
	}
	o.Snapshots = []Mount{{Name: "visa", At: "../out"}}
	if err := o.Validate(); err == nil {
		t.Fatal("a Snapshot was put outside the tree")
	}
	o.Snapshots = []Mount{{Name: "visa", At: "ids", As: "a/b"}}
	if err := o.Validate(); err == nil {
		t.Fatal("a Snapshot's folder name held a /")
	}

	// As names its folder in place of the Snapshot's name.
	o.Rules[0].File = "ids/{owner}.{ext}"
	o.Snapshots = []Mount{{Name: "visa", At: "ids", As: "签证"}}
	if g, err = Group(o, []snapshot.Snapshot{visa}, items, view.Types{}); err != nil {
		t.Fatal(err)
	}
	if f := g.Root.Children[0].Children[0]; f.Snapshot != "visa" || f.Path != "ids/签证" || f.Files[0].Path != "ids/签证/alex.pdf" {
		t.Fatalf("%+v", f)
	}
}

func TestTrashPreservesBytesAndRefusesCollision(t *testing.T) {
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.FixedZone("test", 3600))
	for _, dir := range []string{Dir, RulesDir} {
		t.Run(dir, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, dir, "alice.yaml")
			data := []byte("# original bytes\nname: alice\nrules: []\n")
			if dir == RulesDir {
				data = []byte("# original bytes\nname: alice\nfile: '{owner}.{ext}'\n")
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
			rule := view.View{Name: "alice", Node: view.Node{Selection: view.Head, File: "{owner}.{ext}"}}
			dir := RulesDir
			if kind == "outline" {
				dir = Dir
				if err := Save(testStore(t, root), "", Outline{Name: "alice"}, now); err != nil {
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
				err = Save(testStore(t, root), "alice", Outline{Name: "bob"}, now)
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
