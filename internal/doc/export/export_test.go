package export

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/outline"
	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
	"dgs-toolbox/internal/doc/view"
)

// stored puts a PDF with content into root under item and returns its digest.
func stored(t *testing.T, root, item, content string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(sum[:])
	path := testStore(t, root).PDF(tree.Item{ID: item}, digest)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return digest
}

func export(t *testing.T, root, target string, files []view.File, items []tree.Item) Plan {
	t.Helper()
	return exportAs(t, root, target, "v", files, items)
}

// exportAs exports files as the View name.
func exportAs(t *testing.T, root, target, name string, files []view.File, items []tree.Item) Plan {
	t.Helper()
	for i := range files {
		files[i].View = name
	}
	plan, err := Compute(context.Background(), target, []string{name}, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) == 0 {
		if _, err := Apply(context.Background(), testStore(t, root), target, []string{name}, plan, items, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	return plan
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(data)
}

func TestExportIsIncremental(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	a1 := stored(t, root, "A", "passport one")
	b1 := stored(t, root, "B", "licence")
	items := treetest.Items([]tree.Item{
		{ID: "A", Type: "passport", Fields: map[string]string{"owner": "emma"}, Revisions: []tree.Revision{{Digest: a1}}},
		{ID: "B", Type: "licence", Revisions: []tree.Revision{{Digest: b1}}},
	})

	plan := export(t, root, target, []view.File{
		{Path: "emma/passport.pdf", Item: "A", Digest: a1, Revision: 1},
		{Path: "emma/licence.pdf", Item: "B", Digest: b1, Revision: 1},
	}, items)
	if len(plan.Add) != 2 || read(t, filepath.Join(target, "emma/passport.pdf")) != "passport one" {
		t.Fatalf("first export: %+v", plan)
	}
	m, err := ReadManifest(target)
	if err != nil || len(m.Files) != 2 || m.Files[1].RevisionFields["owner"] != "emma" {
		t.Fatalf("manifest: %v %+v", err, m)
	}

	// A new HEAD replaces the file; the licence, no longer selected, goes,
	// and so does the folder it leaves empty.
	a2 := stored(t, root, "A", "passport two")
	plan = export(t, root, target, []view.File{{Path: "emma/passport.pdf", Item: "A", Digest: a2, Revision: 2}}, items)
	if len(plan.Replace) != 1 || len(plan.Remove) != 1 || len(plan.Add) != 0 {
		t.Fatalf("second export: %+v", plan)
	}
	if read(t, filepath.Join(target, "emma/passport.pdf")) != "passport two" || read(t, filepath.Join(target, "emma/licence.pdf")) != "<missing>" {
		t.Fatal("second export did not replace and remove")
	}

	// Nothing changed: nothing is written.
	plan = export(t, root, target, []view.File{{Path: "emma/passport.pdf", Item: "A", Digest: a2, Revision: 2}}, items)
	if plan.Changes() != 0 || len(plan.Keep) != 1 {
		t.Fatalf("third export: %+v", plan)
	}

	plan = export(t, root, target, nil, items)
	if len(plan.Remove) != 1 {
		t.Fatalf("empty export: %+v", plan)
	}
	if _, err := os.Stat(filepath.Join(target, "emma")); !os.IsNotExist(err) {
		t.Fatal("empty folder left behind")
	}
}

func TestPublishedCallbackOnlyForWrittenPDFs(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	digest := stored(t, root, "A", "pdf")
	files := []view.File{{Path: "a.pdf", Item: "A", Digest: digest, Revision: 1, View: "v"}}
	items := []tree.Item{{ID: "A", Type: "card"}}
	count := 0
	run := func() {
		plan, err := Compute(context.Background(), target, []string{"v"}, files)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Apply(context.Background(), testStore(t, root), target, []string{"v"}, plan, items, nil, func(a Action) {
			count++
			if a.Item != "A" || a.Digest != digest {
				t.Fatalf("callback: %+v", a)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	run()
	run()
	if count != 1 {
		t.Fatalf("published callback called %d times", count)
	}
}

func TestExportLeavesOtherFilesAlone(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	a := stored(t, root, "A", "passport")
	b := stored(t, root, "B", "bill")
	items := []tree.Item{{ID: "A"}, {ID: "B"}}
	if err := os.WriteFile(filepath.Join(target, "mine.pdf"), []byte("owner's own"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A file the export did not write blocks its path, and nothing is written.
	plan := export(t, root, target, []view.File{{Path: "mine.pdf", Item: "A", Digest: a}, {Path: "b.pdf", Item: "B", Digest: b}}, items)
	if len(plan.Blocked) != 1 || read(t, filepath.Join(target, "b.pdf")) != "<missing>" {
		t.Fatalf("blocked: %+v", plan)
	}
	if _, err := Apply(context.Background(), testStore(t, root), target, []string{"v"}, plan, items, nil, nil); err == nil {
		t.Fatal("Apply wrote a blocked plan")
	}

	// A file changed after export is neither replaced nor removed.
	export(t, root, target, []view.File{{Path: "a.pdf", Item: "A", Digest: a}, {Path: "b.pdf", Item: "B", Digest: b}}, items)
	if err := os.WriteFile(filepath.Join(target, "b.pdf"), []byte("annotated"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan = export(t, root, target, []view.File{{Path: "a.pdf", Item: "A", Digest: a}}, items)
	if len(plan.Left) != 1 || read(t, filepath.Join(target, "b.pdf")) != "annotated" || read(t, filepath.Join(target, "mine.pdf")) != "owner's own" {
		t.Fatalf("left: %+v", plan)
	}
	m, _ := ReadManifest(target)
	if len(m.Files) != 1 {
		t.Fatalf("the manifest still claims a changed file: %+v", m)
	}
	plan = export(t, root, target, []view.File{{Path: "a.pdf", Item: "B", Digest: b}}, items)
	if len(plan.Replace) != 1 {
		t.Fatalf("replace: %+v", plan)
	}
}

func TestExportAdoptsAnIdenticalFile(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	a := stored(t, root, "A", "passport")
	if err := os.WriteFile(filepath.Join(target, "a.pdf"), []byte("passport"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := export(t, root, target, []view.File{{Path: "a.pdf", Item: "A", Digest: a}}, []tree.Item{{ID: "A"}})
	if len(plan.Keep) != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	if m, _ := ReadManifest(target); len(m.Files) != 1 {
		t.Fatalf("manifest: %+v", m)
	}
}

func TestCheckTarget(t *testing.T) {
	root := t.TempDir()
	for _, target := range []string{root, filepath.Join(root, "out"), filepath.Dir(root), "relative"} {
		if CheckTarget(testStore(t, root), target) == nil {
			t.Errorf("%s accepted", target)
		}
	}
	if err := CheckTarget(testStore(t, root), t.TempDir()); err != nil {
		t.Error(err)
	}
}

func TestBadManifestRefused(t *testing.T) {
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, ManifestName), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Compute(context.Background(), target, nil, nil); err == nil {
		t.Fatal("a broken manifest was read")
	}
}

func TestViewsShareATarget(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	a := stored(t, root, "A", "passport")
	b := stored(t, root, "B", "bill")
	items := []tree.Item{{ID: "A"}, {ID: "B"}}
	exportAs(t, root, target, "ids", []view.File{{Path: "ids/a.pdf", Item: "A", Digest: a}}, items)
	exportAs(t, root, target, "bills", []view.File{{Path: "bills/b.pdf", Item: "B", Digest: b}}, items)
	if read(t, filepath.Join(target, "ids/a.pdf")) != "passport" || read(t, filepath.Join(target, "bills/b.pdf")) != "bill" {
		t.Fatal("one View's export removed the other's")
	}
	m, _ := ReadManifest(target)
	if len(m.Views) != 2 || len(m.Files) != 2 {
		t.Fatalf("manifest %+v", m)
	}

	// A path another View exported is blocked, not taken over.
	plan := exportAs(t, root, target, "bills", []view.File{{Path: "ids/a.pdf", Item: "B", Digest: b}}, items)
	if len(plan.Blocked) != 1 || len(plan.Remove) != 1 {
		t.Fatalf("plan %+v", plan)
	}

	// Emptying one View removes only its own files.
	exportAs(t, root, target, "bills", nil, items)
	if read(t, filepath.Join(target, "ids/a.pdf")) != "passport" || read(t, filepath.Join(target, "bills/b.pdf")) != "<missing>" {
		t.Fatal("wrong files removed")
	}
}

func TestAnotherManifestVersionIsRefused(t *testing.T) {
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, ManifestName), []byte(`{"version": 1, "files": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadManifest(target); err == nil {
		t.Fatal("another manifest version was read")
	}
}

func TestJobsAreOutlinesWithAFolder(t *testing.T) {
	mount := []outline.Assembly{{Rule: "ids"}}
	outlines := []outline.Outline{
		{Name: "google", Folder: "/g", Mount: mount},
		{Name: "icloud", Folder: "~/i", Mount: mount},
		{Name: "browse", Mount: mount},
		{Name: "empty", Folder: "/e", Mount: []outline.Assembly{}},
	}
	jobs, problems := Jobs(outlines, nil, nil, "/home", nil)
	if len(problems) != 0 || len(jobs) != 2 || jobs[0].Name() != "google" || jobs[1].Path != "/home/i" {
		t.Fatalf("jobs %+v %v", jobs, problems)
	}
	if jobs, _ = Jobs(outlines, nil, map[string]string{"browse": "/b"}, "/home", []string{"browse"}); len(jobs) != 1 || jobs[0].Path != "/b" {
		t.Fatalf("chosen %+v", jobs)
	}
	_, problems = Jobs(outlines, nil, nil, "/home", []string{"browse", "empty", "gone"})
	if len(problems) != 3 || !strings.Contains(problems[0], "choose a folder") {
		t.Fatalf("problems %v", problems)
	}
}

func TestPlanJobsChecksEverythingFirst(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	a := stored(t, root, "A", "passport")
	b := stored(t, root, "B", "licence")
	items := treetest.Items([]tree.Item{
		{ID: "A", Type: "id_card", Kind: tree.KindRecord, Fields: map[string]string{"owner": "emma"}, Revisions: []tree.Revision{{Digest: a}}},
		{ID: "B", Type: "licence", Kind: tree.KindRecord, Fields: map[string]string{"owner": "emma"}, Revisions: []tree.Revision{{Digest: b}}},
	})
	rule := func(name, take string) view.View {
		return view.View{Name: name, Folders: []view.Folder{{Name: "IDs", Take: view.Values{take}, File: "{owner}"}}}
	}
	both := outline.Outline{Name: "google", Mount: []outline.Assembly{{Rule: "ids"}, {Rule: "same"}}, Rules: []view.View{rule("ids", "id_card"), rule("same", "licence")}}
	one := outline.Outline{Name: "inner", Mount: both.Mount[:1], Rules: both.Rules[:1]}
	google := filepath.Join(out, "google")
	plans, err := PlanJobs(context.Background(), testStore(t, root), []Job{
		{Outline: &both, Path: google}, {Outline: &one, Path: filepath.Join(google, "inner")},
	}, items)
	if err != nil {
		t.Fatal(err)
	}
	if plans[0].Ready() || len(plans[0].Combined.Clashes) != 1 || len(plans[0].Problems) != 1 || len(plans[1].Problems) != 1 {
		t.Fatalf("plans %+v", plans)
	}
	plans, _ = PlanJobs(context.Background(), testStore(t, root), []Job{{Outline: &one, Path: google}}, items)
	if !plans[0].Ready() || len(plans[0].Plan.Add) != 1 || plans[0].Plan.Add[0].View != "inner" {
		t.Fatalf("plan %+v", plans[0])
	}
	// Files planned already, as a Case's are, belong to the job's Owner.
	plan := view.Plan{Files: []view.File{{Path: "card.pdf", Item: "A", Digest: a, Revision: 1}}}
	plans, err = PlanJobs(context.Background(), testStore(t, root), []Job{{Owner: "case-lease", Combined: view.Combine(map[string]view.Plan{"case-lease": plan}), Path: google}}, items)
	if err != nil || !plans[0].Ready() || plans[0].Views[0] != "case-lease" || plans[0].Plan.Add[0].View != "case-lease" {
		t.Fatalf("planned files %+v %v", plans, err)
	}
}

func TestPlanJobsRefusesASnapshotsLostFile(t *testing.T) {
	root, target := t.TempDir(), filepath.Join(t.TempDir(), "out")
	if err := tree.Init(root, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	a := stored(t, root, "A", "passport")
	items := treetest.Items([]tree.Item{{ID: "A", Type: "id_card", Kind: tree.KindRecord, Revisions: []tree.Revision{{Digest: a}}}})
	file := snapshot.File{Path: "card.pdf", Item: "A", Revision: a}
	o := outline.Outline{Name: "phone", Mount: []outline.Assembly{{Snapshot: "visa"}}}
	for _, c := range []struct {
		files []snapshot.File
		ready bool
	}{
		{[]snapshot.File{file}, true},
		{[]snapshot.File{file, {Path: "gone.pdf", Item: "B", Revision: "b"}}, false},
	} {
		fixed := []snapshot.Snapshot{{Name: "visa", Taken: "2026-01-01T00:00:00Z", Files: c.files}}
		plans, err := PlanJobs(context.Background(), testStore(t, root), []Job{{Outline: &o, Fixed: fixed, Path: target}}, items)
		if err != nil {
			t.Fatal(err)
		}
		if plans[0].Ready() != c.ready || !c.ready && (len(plans[0].Plan.Add) != 0 || !strings.Contains(plans[0].Problems[0], "gone.pdf")) {
			t.Fatalf("ready %v, plan %+v", c.ready, plans[0])
		}
	}
}

func TestAgainstOthers(t *testing.T) {
	plans := []JobPlan{{Name: "kindle", Path: "/out/kindle"}, {Name: "icloud", Path: "/trees/books/export"}}
	AgainstOthers(plans, []Other{{Name: "books", Root: "/trees/books"}})
	if len(plans[0].Problems) != 0 {
		t.Fatalf("a folder apart: %v", plans[0].Problems)
	}
	if len(plans[1].Problems) != 1 || !strings.Contains(plans[1].Problems[0], "overlaps the tree books") {
		t.Fatalf("inside another tree: %v", plans[1].Problems)
	}
}

// Snapshots may share one PDF; a manifest entry found only by digest names
// HEAD when HEAD holds that PDF, never merely the first holder.
func TestByDigestPrefersHead(t *testing.T) {
	it := treetest.Item(tree.Item{Revisions: []tree.Revision{
		{ID: "a", Digest: "pdf"},
		{ID: "b", Digest: "pdf"},
		{ID: "c", Digest: "pdf"},
	}, Head: "b"})
	if got := byDigest(it, "pdf").Ref(); got != "b" {
		t.Fatalf("got %s, want HEAD b", got)
	}
	it.Head = "other"
	if got := byDigest(it, "pdf").Ref(); got != "c" {
		t.Fatalf("got %s, want newest c", got)
	}
}

// A run that stops at a new file leaves the files it would remove in place.
func TestFailedAddKeepsOldFiles(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	a := stored(t, root, "A", "trip one")
	b := stored(t, root, "B", "ticket")
	items := []tree.Item{{ID: "A"}, {ID: "B"}}
	export(t, root, target, []view.File{{Path: "trip-a/plan.pdf", Item: "A", Digest: a, Revision: 1}}, items)

	files := []view.File{{Path: "trip-b/ticket.pdf", Item: "B", Digest: b, Revision: 1, View: "v"}}
	plan, err := Compute(context.Background(), target, []string{"v"}, files)
	if err != nil || len(plan.Add) != 1 || len(plan.Remove) != 1 {
		t.Fatalf("plan: %v %+v", err, plan)
	}
	// Something else takes the new name before Apply publishes it.
	if err := os.MkdirAll(filepath.Join(target, "trip-b/ticket.pdf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), testStore(t, root), target, []string{"v"}, plan, items, nil, nil); err == nil {
		t.Fatal("publishing over a folder succeeded")
	}
	if read(t, filepath.Join(target, "trip-a/plan.pdf")) != "trip one" {
		t.Fatal("old file removed although the new one was not written")
	}
	if m, err := ReadManifest(target); err != nil || len(m.Files) != 1 || m.Files[0].Path != "trip-a/plan.pdf" {
		t.Fatalf("manifest: %v %+v", err, m)
	}
}

// On a case-insensitive filesystem a path renamed only in case, of a file or
// a folder, with new content or the same, ends up under the new name.
func TestCaseRename(t *testing.T) {
	probe := t.TempDir()
	if err := os.WriteFile(filepath.Join(probe, "a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(probe, "A")); err != nil {
		t.Skip("case-sensitive filesystem")
	}
	for _, c := range []struct{ name, path, item string }{
		{"new content", "trip-a/Plan.pdf", "B"},
		{"same content", "trip-a/Plan.pdf", "A"},
		{"folder", "Trip-A/plan.pdf", "A"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, target := t.TempDir(), t.TempDir()
			digests := map[string]string{"A": stored(t, root, "A", "trip one"), "B": stored(t, root, "B", "trip two")}
			items := []tree.Item{{ID: "A"}, {ID: "B"}}
			export(t, root, target, []view.File{{Path: "trip-a/plan.pdf", Item: "A", Digest: digests["A"], Revision: 1}}, items)
			export(t, root, target, []view.File{{Path: c.path, Item: c.item, Digest: digests[c.item], Revision: 1}}, items)

			for dir, rest := target, c.path; rest != ""; {
				part, after, _ := strings.Cut(rest, "/")
				names, err := os.ReadDir(dir)
				if err != nil || !slices.ContainsFunc(names, func(e os.DirEntry) bool { return e.Name() == part }) {
					t.Fatalf("%s holds no %s: %v %v", dir, part, err, names)
				}
				dir, rest = filepath.Join(dir, part), after
			}
			want := map[string]string{"A": "trip one", "B": "trip two"}[c.item]
			if got := read(t, filepath.Join(target, c.path)); got != want {
				t.Fatalf("content %q, want %q", got, want)
			}
			if m, err := ReadManifest(target); err != nil || len(m.Files) != 1 || m.Files[0].Path != c.path {
				t.Fatalf("manifest: %v %+v", err, m)
			}
		})
	}
}
