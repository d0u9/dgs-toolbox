package merge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/export"
	"dgs-toolbox/internal/doc/outline"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
	"dgs-toolbox/internal/doc/view"
)

const passport = `type: passport
kind: document
fields:
  - key: owner
    required: true
    distinguishing: true
  - key: country
    type: country
    required: true
  - key: number
`

const bill = `type: bill
kind: record
fields:
  - key: owner
    required: true
  - key: country
    type: country
    required: true
`

var now = time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)

func newTree(t *testing.T, templates ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := tree.Init(root, now); err != nil {
		t.Fatal(err)
	}
	old, _ := filepath.Glob(filepath.Join(root, tree.TemplatesDir, "*.yaml"))
	for _, path := range old {
		os.Remove(path)
	}
	for _, data := range templates {
		name, _, _ := strings.Cut(strings.TrimPrefix(data, "type: "), "\n")
		if err := os.WriteFile(filepath.Join(root, tree.TemplatesDir, name+".yaml"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// put writes an Item whose revisions hold contents, HEAD on the last.
func put(t *testing.T, root string, item tree.Item, contents ...string) tree.Item {
	t.Helper()
	for _, c := range contents {
		sum := sha256.Sum256([]byte(c))
		d := hex.EncodeToString(sum[:])
		if err := os.MkdirAll(filepath.Dir(testStore(t, root).Sidecar(item.ID)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(testStore(t, root).PDF(tree.Item{ID: item.ID}, d), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		item.Revisions = append(item.Revisions, tree.Revision{Digest: d, Added: now.Format(time.RFC3339)})
	}
	item = treetest.Item(item)
	if err := testStore(t, root).WriteItem(item); err != nil {
		t.Fatal(err)
	}
	return item
}

// outlineOf is an Outline of one rule, which names passports by file.
func outlineOf(name, rule, file string) outline.Outline {
	return outline.Outline{Name: name, Mount: []outline.Assembly{{Rule: rule}},
		Rules: []view.View{{Name: rule, Folders: []view.Folder{{Name: "IDs", Take: view.Values{"passport"}, File: file}}}}}
}

func saveOutline(st *tree.Store, name, rule, file string) error {
	o := outlineOf(name, rule, file)
	if err := outline.SaveRule(st, "", o.Rules[0], now); err != nil {
		return err
	}
	return outline.Save(st, "", o, now)
}

func digest(c string) string {
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

func plan(t *testing.T, root string, src Source) Plan {
	t.Helper()
	p, err := Compute(testStore(t, root), src)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func source(t *testing.T, root string) Source {
	t.Helper()
	src, err := FromTree(testStore(t, root))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestMergeMatchesAndAdds(t *testing.T) {
	full := newTree(t, passport, bill)
	sub := newTree(t, passport, bill)
	put(t, full, tree.Item{ID: "F1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "emma"}, Tags: []string{"home"}, SharedWith: []string{"tom"}}, "old passport")
	put(t, full, tree.Item{ID: "F2", Type: "bill", Kind: tree.KindRecord, Fields: map[string]string{"owner": "emma"}}, "bill 1")
	// The sub-tree has the renewed passport, the same bill, and a new bill.
	put(t, sub, tree.Item{ID: "S1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "EMMA"}, Notes: "renewed in Sydney", Tags: []string{"travel"}, SharedWith: []string{"amy", "tom", "emma"}, Frequent: true, Retired: true, RetiredReason: "moved"}, "new passport")
	put(t, sub, tree.Item{ID: "S2", Type: "bill", Kind: tree.KindRecord, Fields: map[string]string{"owner": "emma"}}, "bill 1")
	put(t, sub, tree.Item{ID: "S3", Type: "bill", Kind: tree.KindRecord, Fields: map[string]string{"owner": "tom"}}, "bill 2")
	if err := saveOutline(testStore(t, sub), "all", "all", "{owner}"); err != nil {
		t.Fatal(err)
	}

	src := source(t, sub)
	p := plan(t, full, src)
	if len(p.New) != 1 || p.New[0].Item != "S3" || len(p.Changed) != 1 || p.Same != 1 || len(p.Outlines) != 1 || len(p.Conflicts) != 0 {
		t.Fatalf("plan: %+v", p)
	}
	c := p.Changed[0]
	if c.Item != "F1" || c.Head != digest("new passport") || len(c.Digests) != 1 || c.Notes != "renewed in Sydney" || len(c.Tags) != 1 || c.Tags[0] != "travel" || strings.Join(c.SharedWith, ",") != "amy" || !c.Frequent || !c.Retired || c.RetiredReason != "moved" {
		t.Fatalf("change: %+v", c)
	}
	result, err := Apply(context.Background(), testStore(t, full), src, p, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.PDFs != 2 || result.Outlines != 1 {
		t.Fatalf("result: %+v", result)
	}
	f1, _, err := testStore(t, full).FindItem("F1")
	if err != nil || f1.Head != digest("new passport") || len(f1.Revisions) != 2 || f1.Fields["owner"] != "EMMA" || f1.Notes != "renewed in Sydney" || len(f1.Tags) != 2 || f1.Tags[0] != "home" || f1.Tags[1] != "travel" {
		t.Fatalf("F1: %v %+v", err, f1)
	}
	if strings.Join(f1.SharedWith, ",") != "amy,tom" {
		t.Fatalf("F1 shared with %v", f1.SharedWith)
	}
	if !f1.Frequent || !f1.Retired || f1.RetiredReason != "moved" || len(f1.History) != 1 || f1.History[0].Action != "merge" || f1.History[0].At != now.Format(time.RFC3339) {
		t.Fatalf("F1 history: %+v", f1)
	}
	for _, key := range []string{"revisions", "head", "notes", "tags", "frequent", "retired"} {
		if _, ok := f1.History[0].Changes[key]; !ok {
			t.Errorf("merge event lacks %s: %+v", key, f1.History[0].Changes)
		}
	}
	s3, _, err := testStore(t, full).FindItem("S3")
	if err != nil {
		t.Fatal(err)
	}
	if len(s3.History) != 1 || s3.History[0].Action != "merge" {
		t.Fatalf("S3 history: %+v", s3.History)
	}

	// Merging again changes nothing.
	p = plan(t, full, src)
	if len(p.New)+len(p.Changed) != 0 || len(p.Outlines) != 0 {
		t.Fatalf("second plan: %+v", p)
	}
}

func TestHeadMovedOnBothSides(t *testing.T) {
	full := newTree(t, passport)
	sub := newTree(t, passport)
	fields := map[string]string{"owner": "emma"}
	put(t, full, tree.Item{ID: "F1", Type: "passport", Kind: tree.KindDocument, Fields: fields}, "a", "b")
	put(t, sub, tree.Item{ID: "S1", Type: "passport", Kind: tree.KindDocument, Fields: fields}, "a", "c")
	src := source(t, sub)
	p := plan(t, full, src)
	if len(p.Conflicts) != 1 || p.Conflicts[0].Kind != ConflictHead {
		t.Fatalf("plan: %+v", p)
	}
	if _, err := Apply(context.Background(), testStore(t, full), src, p, nil, time.Now()); err == nil {
		t.Fatal("applied without a choice")
	}
	if _, err := Apply(context.Background(), testStore(t, full), src, p, map[string]string{"head:F1": Theirs}, time.Now()); err != nil {
		t.Fatal(err)
	}
	f1, _, _ := testStore(t, full).FindItem("F1")
	if f1.Head != digest("c") || len(f1.Revisions) != 3 {
		t.Fatalf("F1: %+v", f1)
	}
}

func TestHeads(t *testing.T) {
	item := func(head string, ds ...string) tree.Item {
		it := tree.Item{Kind: tree.KindDocument, Head: head}
		for _, d := range ds {
			it.Revisions = append(it.Revisions, tree.Revision{Digest: d})
		}
		return treetest.Item(it)
	}
	for _, c := range []struct {
		ours, theirs tree.Item
		head         string
		conflict     bool
	}{
		{item("a", "a"), item("b", "a", "b"), "b", false},
		{item("b", "a", "b"), item("a", "a"), "b", false},
		{item("a", "a", "b"), item("b", "a", "b"), "", true},
		{item("b", "a", "b"), item("c", "a", "c"), "", true},
		{item("a", "a"), item("c", "c"), "c", false},
	} {
		head, conflict := heads(c.ours, c.theirs)
		if head != c.head || conflict != c.conflict {
			t.Errorf("heads(%v, %v) = %s %v", c.ours, c.theirs, head, conflict)
		}
	}
}

func TestTemplateConflictAndUnknownType(t *testing.T) {
	full := newTree(t, passport)
	sub := newTree(t, passport+"  - key: issuer\n")
	src := source(t, sub)
	p := plan(t, full, src)
	if len(p.Conflicts) != 1 || p.Conflicts[0].ID != "template:passport" {
		t.Fatalf("plan: %+v", p)
	}
	if _, err := Apply(context.Background(), testStore(t, full), src, p, map[string]string{"template:passport": Theirs}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(full, tree.TemplatesDir, "passport.yaml")); string(data) != passport+"  - key: issuer\n" {
		t.Fatalf("template: %s", data)
	}

	src.Items = []tree.Item{{ID: "X", Type: "visa", Kind: tree.KindRecord}}
	if p := plan(t, full, src); len(p.Problems) != 1 {
		t.Fatalf("unknown type: %+v", p)
	}
}

func TestImportBackFromTarget(t *testing.T) {
	full := newTree(t, passport)
	it := put(t, full, tree.Item{ID: "F1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "emma"}}, "a", "b")
	target := t.TempDir()
	files := []view.File{
		{Path: "emma/1.pdf", Item: "F1", Digest: digest("a"), Revision: 1},
		{Path: "emma/2.pdf", Item: "F1", Digest: digest("b"), Revision: 2},
	}
	ep, err := export.Compute(context.Background(), target, []string{"all"}, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := export.Apply(context.Background(), testStore(t, full), target, []string{"all"}, ep, []tree.Item{it}, nil, nil); err != nil {
		t.Fatal(err)
	}

	// Into an empty tree: the Item comes back with both revisions and HEAD.
	empty := newTree(t, passport)
	src, err := FromTarget(target, now)
	if err != nil {
		t.Fatal(err)
	}
	p := plan(t, empty, src)
	if len(p.New) != 1 {
		t.Fatalf("plan: %+v", p)
	}
	if _, err := Apply(context.Background(), testStore(t, empty), src, p, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	back, _, err := testStore(t, empty).FindItem("F1")
	if err != nil || len(back.Revisions) != 2 || back.Head != digest("b") || back.Fields["owner"] != "emma" {
		t.Fatalf("back: %v %+v", err, back)
	}
	// Into the tree it came from: nothing to do.
	if p := plan(t, full, src); len(p.New)+len(p.Changed)+len(p.Conflicts) != 0 || p.Same != 1 {
		t.Fatalf("same tree: %+v", p)
	}
}

func TestMergeReplacementRemapsSuccessor(t *testing.T) {
	full := newTree(t, passport)
	sub := newTree(t, passport)
	put(t, full, tree.Item{ID: "F1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "old"}}, "old")
	put(t, full, tree.Item{ID: "F2", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "new"}}, "new")
	put(t, sub, tree.Item{ID: "S1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "old"}, Retired: true, SupersededBy: "S2"}, "old")
	put(t, sub, tree.Item{ID: "S2", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "new"}}, "new")
	src := source(t, sub)
	p := plan(t, full, src)
	if len(p.Changed) != 1 || p.Changed[0].SupersededBy != "F2" {
		t.Fatalf("bad remap: %+v", p)
	}
	if _, err := Apply(context.Background(), testStore(t, full), src, p, nil, now); err != nil {
		t.Fatal(err)
	}
	item, _, err := testStore(t, full).FindItem("F1")
	if err != nil {
		t.Fatal(err)
	}
	if item.SupersededBy != "F2" || !item.Retired {
		t.Fatalf("lost replacement: %+v", item)
	}
}

// A Source Item replaced by an Item in neither tree is a problem, not a
// dangling superseded_by written into this tree.
func TestMergeRefusesDanglingReplacement(t *testing.T) {
	root := newTree(t, passport)
	id, err := tree.NewID(now)
	if err != nil {
		t.Fatal(err)
	}
	s := treetest.Item(tree.Item{ID: id, Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "alex"},
		Revisions: []tree.Revision{{Digest: digest("a"), Added: now.Format(time.RFC3339)}}, Head: digest("a"),
		SupersededBy: "20990101-ghost"})
	p := plan(t, root, Source{Items: []tree.Item{s}, Templates: []Template{}})
	found := false
	for _, problem := range p.Problems {
		found = found || strings.Contains(problem, "neither tree")
	}
	if !found {
		t.Fatalf("problems %v", p.Problems)
	}
}

func TestNewOutlineChangingASharedRuleIsAConflict(t *testing.T) {
	full := newTree(t, passport)
	sub := newTree(t, passport)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(saveOutline(testStore(t, full), "phone", "ids", "{owner}"))
	must(saveOutline(testStore(t, sub), "kindle", "ids", "ids-{owner}"))
	p := plan(t, full, source(t, sub))
	if len(p.Outlines) != 0 || len(p.Conflicts) != 1 || p.Conflicts[0].ID != "outline:kindle" {
		t.Fatalf("plan: %+v", p)
	}
}

func TestMergeCopiesArchivedOriginal(t *testing.T) {
	srcRoot := newTree(t, passport)
	dest := newTree(t, passport)
	item := put(t, srcRoot, tree.Item{ID: "A", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "alice", "country": "AU"}}, "PDF")
	data := []byte("synthetic archived image bytes")
	sum := sha256.Sum256(data)
	original := tree.Original{Digest: hex.EncodeToString(sum[:]), Extension: ".png"}
	item.Revisions[0].Originals = []tree.Original{original}
	item.Revisions[0].SourceDigests = []string{original.Digest}
	if err := os.WriteFile(testStore(t, srcRoot).OriginalPath(item, item.Revisions[0].Digest, original), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := testStore(t, srcRoot).WriteItem(item); err != nil {
		t.Fatal(err)
	}
	src, err := FromTree(testStore(t, srcRoot))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Compute(testStore(t, dest), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, dest), src, plan, nil, now); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(testStore(t, dest).OriginalPath(item, item.Revisions[0].Digest, original))
	if err != nil || string(actual) != string(data) {
		t.Fatalf("original: %v", err)
	}
}

func TestMergeOriginalOnExistingRevision(t *testing.T) {
	sourceRoot := newTree(t, passport)
	dest := newTree(t, passport)
	item := put(t, sourceRoot, tree.Item{ID: "A", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "alice", "country": "AU"}}, "PDF")
	src, err := FromTree(testStore(t, sourceRoot))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Compute(testStore(t, dest), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, dest), src, plan, nil, now); err != nil {
		t.Fatal(err)
	}
	input := []byte("synthetic original image")
	sum := sha256.Sum256(input)
	original := tree.Original{Digest: hex.EncodeToString(sum[:]), Extension: ".png"}
	item.Revisions[0].Originals = []tree.Original{original}
	item.Revisions[0].SourceDigests = []string{original.Digest}
	os.WriteFile(testStore(t, sourceRoot).OriginalPath(item, item.Revisions[0].Digest, original), input, 0600)
	testStore(t, sourceRoot).WriteItem(item)
	src, err = FromTree(testStore(t, sourceRoot))
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Compute(testStore(t, dest), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, dest), src, plan, nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(testStore(t, dest).OriginalPath(item, item.Revisions[0].Digest, original)); err != nil {
		t.Fatal("merge silently omitted original on existing revision")
	}
}

func TestMergeSourceAliasesPreservesTargetOriginal(t *testing.T) {
	srcRoot := newTree(t, passport)
	dest := newTree(t, passport)
	item := put(t, srcRoot, tree.Item{ID: "A", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "alice", "country": "AU"}}, "PDF")
	src, err := FromTree(testStore(t, srcRoot))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Compute(testStore(t, dest), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, dest), src, plan, nil, now); err != nil {
		t.Fatal(err)
	}
	target, err := testStore(t, dest).GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("synthetic original")
	sum := sha256.Sum256(data)
	original := tree.Original{Digest: hex.EncodeToString(sum[:]), Extension: ".png"}
	target.Revisions[0].Originals = []tree.Original{original}
	target.Revisions[0].SourceDigests = []string{original.Digest}
	os.WriteFile(testStore(t, dest).OriginalPath(item, item.Revisions[0].Digest, original), data, 0600)
	testStore(t, dest).WriteItem(target)
	alias := sha256.Sum256([]byte("synthetic alternative input"))
	item.Revisions[0].SourceDigests = []string{hex.EncodeToString(alias[:])}
	testStore(t, srcRoot).WriteItem(item)
	src, err = FromTree(testStore(t, srcRoot))
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Compute(testStore(t, dest), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, dest), src, plan, nil, now); err != nil {
		t.Fatal(err)
	}
	target, err = testStore(t, dest).GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Revisions[0].Originals) == 0 || target.Revisions[0].Originals[0] != original || len(target.Revisions[0].SourceDigests) != 2 {
		t.Fatal("merge dropped original or alternative input")
	}
}

func TestChoosingTheirsForNewAndExistingOutlines(t *testing.T) {
	for _, sameName := range []bool{false, true} {
		t.Run(fmt.Sprint(sameName), func(t *testing.T) {
			full, sub := newTree(t, passport), newTree(t, passport)
			name := "bob"
			if sameName {
				name = "alice"
			}
			if err := saveOutline(testStore(t, full), "alice", "ids", "{owner}"); err != nil {
				t.Fatal(err)
			}
			if err := saveOutline(testStore(t, sub), name, "ids", "ids-{owner}"); err != nil {
				t.Fatal(err)
			}
			src := source(t, sub)
			p := plan(t, full, src)
			if len(p.Conflicts) != 1 {
				t.Fatalf("plan: %+v", p)
			}
			if _, err := Apply(context.Background(), testStore(t, full), src, p, map[string]string{p.Conflicts[0].ID: Theirs}, now); err != nil {
				t.Fatal(err)
			}
			outlines, err := outline.Load(testStore(t, full))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, o := range outlines {
				if o.Name == name {
					found = true
					if o.Rules[0].Folders[0].File != "ids-{owner}" {
						t.Fatalf("%+v", o)
					}
				}
			}
			if !found {
				t.Fatal("chosen Outline missing")
			}
		})
	}
}

// An export of an older revision alone comes back as that revision says, not
// with the fields of the HEAD it left behind.
func TestFromTargetWithoutHeadReadsTheRevisionItHas(t *testing.T) {
	full := newTree(t, passport)
	it := put(t, full, tree.Item{ID: "F1", Type: "passport", Kind: tree.KindDocument, Fields: map[string]string{"owner": "emma", "number": "new"}}, "a", "b")
	it.Revisions[0].Fields = map[string]string{"owner": "emma", "number": "old"}
	target := t.TempDir()
	ep, err := export.Compute(context.Background(), target, []string{"expired"}, []view.File{{Path: "old.pdf", Item: "F1", Digest: digest("a"), Revision: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := export.Apply(context.Background(), testStore(t, full), target, []string{"expired"}, ep, []tree.Item{it}, nil, nil); err != nil {
		t.Fatal(err)
	}
	src, err := FromTarget(target, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := src.Items[0]; got.Head != digest("a") || got.Fields["number"] != "old" || got.CurrentFields()["number"] != "old" {
		t.Fatalf("got %+v", got)
	}
}
