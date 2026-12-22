package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/ocr"
	"dgs-toolbox/internal/doc/tree"
)

func TestServeReusesProcessURL(t *testing.T) {
	root, _ := setup(t, true)
	logPath := filepath.Join(t.TempDir(), "diagnostic.log")
	file, err := os.Create(logPath)
	must(t, err)
	defer file.Close()
	settings := Settings{Addr: "127.0.0.1:0", Root: root, CacheDir: t.TempDir(), Logger: slog.New(slog.NewJSONHandler(file, nil))}
	first, err := Serve(settings)
	must(t, err)
	if !strings.HasPrefix(first, "http://127.0.0.1:") || !strings.HasSuffix(first, "/") {
		t.Fatalf("Serve URL = %q, want a loopback URL with a trailing slash", first)
	}
	second, err := Serve(Settings{Addr: "invalid address"})
	must(t, err)
	if second != first {
		t.Fatalf("second Serve URL = %q, want initial URL %q", second, first)
	}
	must(t, os.Mkdir(filepath.Join(root, tree.ChangeMarkName), 0o700))
	response, err := http.Get(first + "api/history?probe=synthetic")
	must(t, err)
	_, err = io.Copy(io.Discard, response.Body)
	must(t, err)
	must(t, response.Body.Close())
	if response.StatusCode != 500 {
		t.Fatalf("status = %d", response.StatusCode)
	}
	data, err := os.ReadFile(logPath)
	must(t, err)
	var record map[string]any
	must(t, json.Unmarshal(data, &record))
	if record["status"] != float64(500) || record["path"] != "/api/history" || record["error"] == nil {
		t.Fatalf("record = %v", record)
	}

}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}

// setup is a tree and, apart from it, a folder of scans in subfolders.
func setup(t *testing.T, init bool) (root, scans string) {
	t.Helper()
	root = t.TempDir()
	if init {
		must(t, tree.Init(root, time.Now()))
	}
	scans = t.TempDir()
	write(t, filepath.Join(scans, "emma", "licence.pdf"), "%PDF-1.4 x")
	write(t, filepath.Join(scans, "emma", "renewed.pdf"), "%PDF renewed")
	write(t, filepath.Join(scans, "notes.txt"), "n")
	write(t, filepath.Join(scans, ".hidden", "h.pdf"), "h")
	return root, scans
}

func do(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localRequest(method, target, strings.NewReader(body)))
	return rec
}

func state(t *testing.T, h http.Handler) stateJSON {
	t.Helper()
	var s stateJSON
	must(t, json.Unmarshal(do(h, "GET", "/api/state", "").Body.Bytes(), &s))
	return s
}

func source(t *testing.T, h http.Handler, dir string) []sourceFileJSON {
	t.Helper()
	var out struct{ Files []sourceFileJSON }
	rec := do(h, "GET", "/api/source?dir="+url.QueryEscape(dir), "")
	must(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out.Files
}

func q(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestSourceListsPDFsUnderTheFolder(t *testing.T) {
	root, scans := setup(t, false)
	files := source(t, Handler(Settings{Root: root}), scans)
	if len(files) != 2 || files[0].Path != "emma/licence.pdf" || files[1].Path != "emma/renewed.pdf" {
		t.Fatalf("files = %+v", files)
	}
	if rec := do(Handler(Settings{Root: root}), "GET", "/api/source?dir=relative", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("relative dir: %d", rec.Code)
	}
}

func TestSourceFileServesOnlyPDFsUnderTheFolder(t *testing.T) {
	root, scans := setup(t, false)
	h := Handler(Settings{Root: root})
	get := func(path string) *httptest.ResponseRecorder {
		return do(h, "GET", "/api/source/file?dir="+url.QueryEscape(scans)+"&path="+url.QueryEscape(path), "")
	}
	if rec := get("emma/licence.pdf"); rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 x" {
		t.Fatalf("PDF: %d %q", rec.Code, rec.Body.String())
	}
	outside := filepath.Join(t.TempDir(), "secret.pdf")
	write(t, outside, "secret")
	must(t, os.Symlink(outside, filepath.Join(scans, "link.pdf")))
	for _, p := range []string{"notes.txt", "../secret.pdf", outside, ".hidden/h.pdf", "link.pdf", ""} {
		if rec := get(p); rec.Code != http.StatusNotFound {
			t.Errorf("%q: got %d, want 404", p, rec.Code)
		}
	}
}

func TestImportRevisionHeadAndFields(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	if raw := do(h, "GET", "/api/state", "").Body.String(); strings.Contains(raw, "null") {
		t.Fatalf("empty tree sends null: %s", raw)
	}
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"},"notes":"kept for records","tags":["Travel Plans","travel-plans"]}`
	if rec := do(h, "POST", "/api/import", body); rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", "/api/import", body); rec.Code != http.StatusConflict {
		t.Fatalf("second import: %d", rec.Code)
	}
	item := state(t, h).Items[0]
	if item.Notes != "kept for records" {
		t.Fatalf("notes = %q", item.Notes)
	}
	if len(item.Tags) != 1 || item.Tags[0] != "travel-plans" {
		t.Fatalf("import tags = %v", item.Tags)
	}
	if rec := do(h, "POST", "/api/items/meta", `{"item":"`+item.ID+`","tags":["Visa","visa"]}`); rec.Code != http.StatusOK {
		t.Fatalf("tags: %d %s", rec.Code, rec.Body.String())
	}
	item = state(t, h).Items[0]
	if len(item.Tags) != 1 || item.Tags[0] != "visa" {
		t.Fatalf("edited tags = %v", item.Tags)
	}
	files := source(t, h, scans)
	if files[0].Item != item.ID || files[1].Item != "" {
		t.Fatalf("marks: %+v", files)
	}
	first := item.Head
	rec := do(h, "POST", "/api/revisions", `{"dir":`+q(scans)+`,"path":"emma/renewed.pdf","item":"`+item.ID+`","notes":"renewed in 2026","tags":["Current","current"],"revision_tags":["Reissued"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if item = state(t, h).Items[0]; len(item.Revisions) != 2 || item.Head == first || item.Notes != "renewed in 2026" || len(item.Tags) != 1 || item.Tags[0] != "current" {
		t.Fatalf("after add: %+v", item)
	}
	if rev := item.Revisions[1]; len(rev.Tags) != 1 || rev.Tags[0] != "reissued" || strings.Join(item.Revisions[0].Tags, ",") != "travel-plans" {
		t.Fatalf("revision tags: %+v", item.Revisions)
	}
	if rec := do(h, "POST", "/api/items/meta", `{"item":"`+item.ID+`","digest":"`+first+`","revision_tags":["Original"]}`); rec.Code != http.StatusOK {
		t.Fatalf("revision tags: %d %s", rec.Code, rec.Body.String())
	}
	if item = state(t, h).Items[0]; len(item.Revisions[0].Tags) != 1 || item.Revisions[0].Tags[0] != "original" {
		t.Fatalf("after revision tags: %+v", item.Revisions)
	}
	if rec := do(h, "GET", "/api/revision?item="+item.ID+"&digest="+first, ""); rec.Body.String() != "%PDF-1.4 x" {
		t.Fatalf("revision: %d", rec.Code)
	}
	// An Outline's tree names a revision by its PDF's digest, not its ref.
	if rec := do(h, "GET", "/api/revision?item="+item.ID+"&digest="+item.Revisions[0].Digest, ""); rec.Body.String() != "%PDF-1.4 x" {
		t.Fatalf("revision by PDF digest: %d %s", rec.Code, rec.Body.String())
	}
	do(h, "POST", "/api/head", `{"item":"`+item.ID+`","digest":"`+first+`"}`)
	do(h, "POST", "/api/fields", `{"item":"`+item.ID+`","fields":{"owner":"emma","country":"CN"}}`)
	if item = state(t, h).Items[0]; item.Head == first || item.Fields["country"] != "中国" || item.FieldsAt(first)["country"] != "澳大利亚" {
		t.Fatalf("after head and fields: %+v", item)
	}
	// The tree's own items folder is not offered for import.
	if files := source(t, h, root); len(files) != 0 {
		t.Fatalf("tree root offers %+v", files)
	}
	if rec := do(h, "POST", "/api/revisions/delete", `{"item":"`+item.ID+`","digest":"`+first+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("delete revision: %d %s", rec.Code, rec.Body.String())
	}
	if item = state(t, h).Items[0]; len(item.Revisions) != 2 || item.Head == first {
		t.Fatalf("after delete revision: %+v", item)
	}
	if rec := do(h, "POST", "/api/revisions/delete", `{"item":"`+item.ID+`","digest":"`+item.Revisions[0].Ref()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("delete old snapshot: %s", rec.Body.String())
	}
	item = state(t, h).Items[0]
	if rec := do(h, "POST", "/api/revisions/delete", `{"item":"`+item.ID+`","digest":"`+item.Head+`"}`); rec.Code == http.StatusOK {
		t.Fatal("deleted final revision")
	}
}

func TestChangeTypePageAndAPI(t *testing.T) {
	root, scans := setup(t, true)
	write(t, filepath.Join(root, tree.TemplatesDir, "student_id.yaml"), "type: student_id\nkind: document\nfields:\n  - key: owner\n    required: true\n    distinguishing: true\n  - key: country\n    type: country\n    required: true\n  - key: school\n    required: true\n")
	h := Handler(Settings{Root: root})
	if rec := do(h, "GET", "/change-type/", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Current Item") {
		t.Fatalf("page: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/import", `{"dir":`+q(scans)+`,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`); rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	id := state(t, h).Items[0].ID
	if rec := do(h, "POST", "/api/change-type", `{"item":"`+id+`","type":"student_id","fields":{"owner":"emma"}}`); rec.Code == http.StatusOK {
		t.Fatal("missing field accepted")
	}
	if rec := do(h, "POST", "/api/change-type", `{"item":"`+id+`","type":"student_id","fields":{"owner":"emma","country":"AU","school":"Uni"}}`); rec.Code != http.StatusOK {
		t.Fatalf("change: %d %s", rec.Code, rec.Body.String())
	}
	item := state(t, h).Items[0]
	if item.ID != id || item.Type != "student_id" || len(item.History) != 2 || item.History[1].At == "" {
		t.Fatalf("changed: %+v", item)
	}
}

func TestFrequentAndLog(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	if rec := do(h, "GET", "/log/", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "log.js") {
		t.Fatalf("log page: %d", rec.Code)
	}
	for _, path := range []string{"emma/licence.pdf", "emma/renewed.pdf"} {
		body := `{"dir":` + q(scans) + `,"path":"` + path + `","type":"id_card","fields":{"owner":"` + path[5:9] + `","country":"AU"}}`
		if rec := do(h, "POST", "/api/import", body); rec.Code != http.StatusOK {
			t.Fatalf("import %s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	id := state(t, h).Items[0].ID
	if rec := do(h, "POST", "/api/items/meta", `{"item":"`+id+`","frequent":true}`); rec.Code != http.StatusOK {
		t.Fatalf("frequent: %d %s", rec.Code, rec.Body.String())
	}
	for _, item := range state(t, h).Items {
		if item.Frequent != (item.ID == id) {
			t.Fatalf("frequent: %+v", item)
		}
	}
	if rec := do(h, "POST", "/api/items/meta", `{"item":"`+id+`","retired":true,"reason":"left"}`); rec.Code != http.StatusOK {
		t.Fatalf("retired: %d %s", rec.Code, rec.Body.String())
	}
	if item := state(t, h).Items[0]; !item.Retired || item.RetiredReason != "left" {
		t.Fatalf("retired: %+v", item)
	}
	do(h, "POST", "/api/items/meta", `{"item":"`+id+`","retired":false}`)
	var log struct{ Entries []tree.LogEntry }
	if err := json.Unmarshal(do(h, "GET", "/api/history", "").Body.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != 5 || log.Entries[0].Item != id || log.Entries[0].Event.Action != "unretire" {
		t.Fatalf("log: %+v", log.Entries)
	}
	if err := json.Unmarshal(do(h, "GET", "/api/history?item="+id, "").Body.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != 4 || log.Entries[3].Event.Action != "import" {
		t.Fatalf("one Item's log: %+v", log.Entries)
	}
}

func TestImportRefusedOutsideATree(t *testing.T) {
	root, scans := setup(t, false)
	rec := do(Handler(Settings{Root: root}), "POST", "/api/import", `{"dir":`+q(scans)+`,"path":"emma/licence.pdf","type":"id_card"}`)
	if rec.Code == http.StatusOK {
		t.Fatal("imported into a plain folder")
	}
	if _, err := os.Stat(filepath.Join(root, tree.ItemsDir)); err == nil {
		t.Fatal("items folder created")
	}
}

func TestPagesAreServed(t *testing.T) {
	root, _ := setup(t, false)
	h := Handler(Settings{Root: root})
	if rec := do(h, "GET", "/", ""); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/browse/" {
		t.Fatalf("/: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, p := range []string{"/browse/", "/import/", "/outlines/", "/explore/", "/explore.js", "/outlinetree.js", "/skeletonui.js", "/common.js", "/browse.js", "/import.js", "/app.css", "/ui/tags.js", "/ui/tags.css", "/ui/filedialog.js", "/ui/files/dir"} {
		if rec := do(h, "GET", p, ""); rec.Code != http.StatusOK {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestTextAndSuggestions(t *testing.T) {
	root, scans := setup(t, true)
	var mu sync.Mutex
	reads := 0
	h := Handler(Settings{Root: root, CacheDir: t.TempDir(), ReadPage: func(path string, page int) (ocr.Page, int, error) {
		mu.Lock()
		reads++
		mu.Unlock()
		return ocr.Page{Source: ocr.SourceRecognised, Lines: []ocr.Line{
			{Text: "有效期限 2016.01.01-2036.01.01"}, {Text: "11010519491231002X"}}}, 2, nil
	}})
	target := "/api/text?dir=" + url.QueryEscape(scans) + "&path=emma/licence.pdf&page=1"
	for range 2 {
		var out textJSON
		must(t, json.Unmarshal(do(h, "GET", target, "").Body.Bytes(), &out))
		got := out.Suggestions["id_card"]
		if !out.Available || out.Count != 2 || got["number"] != (suggestion{"11010519491231002X", 1, 1}) || got["expires"] != (suggestion{"2036.01.01", 1, 0}) {
			t.Fatalf("out = %+v", out)
		}
	}
	if reads != 1 {
		t.Fatalf("read %d times, want once", reads)
	}
	if rec := do(h, "GET", "/api/text?dir="+url.QueryEscape(scans)+"&path=notes.txt", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("non-PDF: %d", rec.Code)
	}
}

func TestAheadReadsInTheBackground(t *testing.T) {
	root, scans := setup(t, true)
	read := make(chan string, 8)
	cache := t.TempDir()
	h := Handler(Settings{Root: root, CacheDir: cache, ReadPage: func(path string, page int) (ocr.Page, int, error) {
		read <- filepath.Base(path)
		return ocr.Page{}, 1, nil
	}})
	rec := do(h, "POST", "/api/ahead", `{"dir":`+q(scans)+`,"paths":["emma/renewed.pdf","notes.txt","../x.pdf"]}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"queued":1`) {
		t.Fatalf("ahead: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case got := <-read:
		if got != "renewed.pdf" {
			t.Fatalf("read %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing read in advance")
	}
	// The worker stores the page after reading it; wait for that to finish, so
	// the cache folder is not being written while the test removes it.
	for deadline := time.Now().Add(2 * time.Second); ; {
		kept, _ := filepath.Glob(filepath.Join(cache, "*", "*", "*", "*.json"))
		parts, _ := filepath.Glob(filepath.Join(cache, "*", "*", "*", ".page-*"))
		if len(kept) > 0 && len(parts) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the page read in advance was never stored")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTextWhereRecognitionIsMissing(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root, ReadPage: func(string, int) (ocr.Page, int, error) { return ocr.Page{}, 0, ocr.ErrUnavailable }})
	var out textJSON
	must(t, json.Unmarshal(do(h, "GET", "/api/text?dir="+url.QueryEscape(scans)+"&path=emma/licence.pdf", "").Body.Bytes(), &out))
	if out.Error == "" || out.Available {
		t.Fatalf("out = %+v", out)
	}
}

func TestNotes(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	rec := do(h, "POST", "/api/import", `{"dir":`+q(scans)+`,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`)
	var item tree.Item
	must(t, unmarshalItem(rec.Body.Bytes(), &item))
	rec = do(h, "POST", "/api/items/meta", `{"item":"`+item.ID+`","notes":" kept for the visa "}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"notes":"kept for the visa"`) {
		t.Fatal(rec.Body.String())
	}
	if do(h, "POST", "/api/items/meta", `{"item":"NOPE","notes":"x"}`).Code != http.StatusNotFound {
		t.Fatal("notes on a missing Item")
	}
}

func TestTypeFromFiledItems(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root, CacheDir: t.TempDir(), ReadPage: func(path string, page int) (ocr.Page, int, error) {
		return ocr.Page{Lines: []ocr.Line{{Text: "居民身份证 姓名 住址 公民身份号码"}}}, 1, nil
	}})
	text := func(path string) textJSON {
		var out textJSON
		must(t, json.Unmarshal(do(h, "GET", "/api/text?dir="+url.QueryEscape(scans)+"&path="+path+"&page=0", "").Body.Bytes(), &out))
		return out
	}
	if out := text("emma/licence.pdf"); out.Type != "" || len(out.Types) != 0 {
		t.Fatalf("nothing filed, yet %+v", out.Types)
	}
	rec := do(h, "POST", "/api/import", `{"dir":`+q(scans)+`,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if out := text("emma/renewed.pdf"); out.Type != "id_card" || out.Types[0].Score < 0.99 {
		t.Fatalf("%+v", out.Types)
	}
	if out := text("emma/licence.pdf"); out.Type != "" {
		t.Fatal("a filed PDF was compared with itself")
	}
}

func TestCasesAndTheirExport(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`
	if rec := do(h, "POST", "/api/import", body); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	id := state(t, h).Items[0].ID
	for _, change := range []string{
		`{"op":"new","name":"lease","title":"Lease"}`,
		`{"op":"need","name":"lease","text":"photo ID"}`,
		`{"op":"meet","name":"lease","need":0,"item":"` + id + `"}`,
	} {
		if rec := do(h, "POST", "/api/defs/cases", change); rec.Code != 200 {
			t.Fatalf("%s: %s", change, rec.Body.String())
		}
	}
	if rec := do(h, "POST", "/api/defs/cases", `{"op":"add","name":"lease","item":"NOPE"}`); rec.Code != 400 {
		t.Fatal("an Item the tree lacks went in")
	}
	out := t.TempDir()
	plan := do(h, "POST", "/api/cases/export/plan", `{"name":"lease","folder":`+q(out)+`}`)
	if !strings.Contains(plan.Body.String(), `"ready":true`) || !strings.Contains(plan.Body.String(), `"id_card.pdf"`) {
		t.Fatal(plan.Body.String())
	}
	if rec := do(h, "POST", "/api/cases/export", `{"name":"lease","folder":`+q(out)+`}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if data, err := os.ReadFile(filepath.Join(out, "id_card.pdf")); err != nil || string(data) != "%PDF-1.4 x" {
		t.Fatalf("exported: %q %v", data, err)
	}
	if rec := do(h, "POST", "/api/defs/cases", `{"op":"archive","name":"lease"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"digest":`) {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/cases", `{"op":"remove","name":"lease","item":"`+id+`"}`); rec.Code != 400 {
		t.Fatal("an archived Case changed")
	}
	if rec := do(h, "POST", "/api/defs/cases/trash", `{"name":"lease"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "trash", "cases", "lease-*.yaml")); len(matches) != 1 {
		t.Fatal("a deleted Case is not in the trash")
	}
}

func TestTreesAreChosenByName(t *testing.T) {
	papers, scans := setup(t, true)
	books, _ := setup(t, true)
	h := Handler(Settings{Trees: []Tree{{Name: "papers", Root: papers}, {Name: "books", Root: books}}})
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`
	if rec := do(h, "POST", "/api/import?tree=books", body); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var s stateJSON
	must(t, json.Unmarshal(do(h, "GET", "/api/state?tree=books", "").Body.Bytes(), &s))
	if s.Name != "books" || len(s.Items) != 1 || len(s.Trees) != 2 {
		t.Fatalf("books: %+v", s)
	}
	if first := state(t, h); first.Name != "papers" || len(first.Items) != 0 {
		t.Fatalf("no tree named is the first: %+v", first)
	}
	if rec := do(h, "GET", "/api/state?tree=nope", ""); rec.Code != 404 {
		t.Fatal("an unknown tree answered")
	}
}

func TestCreateWithoutPDFAndAttach(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	rec := do(h, "POST", "/api/import", `{"no_pdf":true,"type":"id_card","fields":{"owner":"alex","country":"AU"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var item tree.Item
	must(t, unmarshalItem(rec.Body.Bytes(), &item))
	ref := item.Current()
	if ref == "" || item.CurrentDigest() != "" {
		t.Fatalf("item: %+v", item)
	}
	rec = do(h, "GET", "/api/revision?item="+item.ID+"&digest="+ref, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing attachment: %d", rec.Code)
	}
	rec = do(h, "POST", "/api/attach", `{"item":`+q(item.ID)+`,"digest":`+q(ref)+`,"dir":`+q(scans)+`,"path":"emma/licence.pdf"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("attach: %d %s", rec.Code, rec.Body.String())
	}
	must(t, unmarshalItem(rec.Body.Bytes(), &item))
	if len(item.Revisions) != 2 || item.Current() == ref || item.CurrentDigest() == "" {
		t.Fatalf("attached: %+v", item)
	}
	rec = do(h, "GET", "/api/revision?item="+item.ID+"&digest="+item.Current(), "")
	if rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 x" {
		t.Fatalf("serve: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", "/api/revisions", `{"no_pdf":true,"item":`+q(item.ID)+`,"fields":{}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("renew: %d %s", rec.Code, rec.Body.String())
	}
	must(t, unmarshalItem(rec.Body.Bytes(), &item))
	if len(item.Revisions) != 2 || item.Current() != ref || item.CurrentDigest() != "" {
		t.Fatalf("renewed: %+v", item)
	}
}

func TestOutlinesGroupSaveDelete(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`
	if rec := do(h, "POST", "/api/import", body); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	o := `{"name":"people","mount":[{"rule":"ids"}],"rules":[{"name":"ids","folders":[{"name":"{country:alpha2}","each":"country","folders":[{"name":"emma","take":["id_card"],"file":"{type}"}]}]}]}`
	rec := do(h, "POST", "/api/outlines/group", o)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"path":"AU/emma","count":1`) ||
		!strings.Contains(rec.Body.String(), `"path":"AU/emma/id_card.pdf"`) {
		t.Fatal(rec.Body.String())
	}
	id := regexp.MustCompile(`"item":"([0-9A-Z]+)"`).FindStringSubmatch(rec.Body.String())[1]
	why := do(h, "POST", "/api/outlines/explain", `{"outline":`+o+`,"item":"`+id+`"}`)
	if why.Code != 200 || !strings.Contains(why.Body.String(), `"result":"placed"`) || !strings.Contains(why.Body.String(), `at AU/emma/id_card.pdf`) {
		t.Fatal(why.Body.String())
	}
	lost := do(h, "POST", "/api/outlines/explain", `{"outline":{"name":"p","mount":[{"rule":"lost"}],"rules":[{"name":"lost","folders":[{"name":"x","take":["id_card"],"file":"{number}"}]}]},"item":"`+id+`"}`)
	if lost.Code != 200 || !strings.Contains(lost.Body.String(), `"lacking":["number"]`) {
		t.Fatal(lost.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/outlines", `{"outline":`+o+`}`); rec.Code != 400 {
		t.Fatal("an Outline naming a rule the tree lacks was saved")
	}
	if rec := do(h, "POST", "/api/defs/rules", `{"rule":{"name":"ids","folders":[]}}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/outlines", `{"outline":`+o+`}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var list outlinesJSON
	must(t, json.Unmarshal(do(h, "GET", "/api/defs/outlines", "").Body.Bytes(), &list))
	if len(list.Outlines) != 1 || list.Outlines[0].Name != "people" || len(list.Outlines[0].Rules) != 1 {
		t.Fatalf("%+v", list)
	}
	if rec := do(h, "POST", "/api/defs/outlines/trash", `{"name":"people"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/outlines", `{"outline":{"name":"X","mount":[]}}`); rec.Code != 400 {
		t.Fatal("bad outline saved")
	}
}

func TestOutlinesExportIntoTheirFolder(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`
	if rec := do(h, "POST", "/api/import", body); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/rules", `{"rule":{"name":"ids","folders":[{"name":"IDs","take":["id_card"],"file":"{owner}"}]}}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	o := `{"name":"phone","about":"read on the phone","mount":[{"rule":"ids"}]}`
	if rec := do(h, "POST", "/api/defs/outlines", `{"outline":`+o+`}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/export/plan", `{"outlines":["phone"]}`); !strings.Contains(rec.Body.String(), "choose a folder") {
		t.Fatalf("no folder: %s", rec.Body.String())
	}
	out := t.TempDir()
	if rec := do(h, "POST", "/api/export", `{"outlines":["phone"],"folders":{"phone":`+q(out)+`}}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(out, "IDs", "emma.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotKeepsWhatWasTaken(t *testing.T) {
	root, scans := setup(t, true)
	h := Handler(Settings{Root: root})
	body := `{"dir":` + q(scans) + `,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`
	if rec := do(h, "POST", "/api/import", body); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/rules", `{"rule":{"name":"ids","folders":[{"name":"IDs","take":["id_card"],"file":"{owner}"}]}}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/defs/rules", `{"rule":{"name":"ids","folders":[]}}`); rec.Code == 200 {
		t.Fatal("a new rule replaced another")
	}
	if rec := do(h, "POST", "/api/snapshots/take", `{"rule":"ids","name":"visa"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := do(h, "POST", "/api/snapshots/take", `{"rule":"ids","name":"visa"}`); rec.Code == 200 {
		t.Fatal("a Snapshot replaced another")
	}
	// The rule changes; the Snapshot still has IDs/emma.pdf, put
	// in the Outline's tree as the folder old/visa.
	if rec := do(h, "POST", "/api/defs/rules", `{"rule":{"name":"ids","folders":[{"name":"Cards","take":["id_card"],"file":"{owner}"}]},"previous":"ids"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	o := `{"name":"phone","mount":[{"rule":"ids"},{"snapshot":"visa","at":"old"}]}`
	if rec := do(h, "POST", "/api/defs/outlines", `{"outline":`+o+`}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var list struct {
		Snapshots []snapshotJSON `json:"snapshots"`
	}
	must(t, json.Unmarshal(do(h, "GET", "/api/defs/snapshots", "").Body.Bytes(), &list))
	if len(list.Snapshots) != 1 || list.Snapshots[0].Root.Count != 1 || list.Snapshots[0].Root.Children[0].Files[0].Path != "IDs/emma.pdf" || list.Snapshots[0].Used[0] != "phone" {
		t.Fatalf("%+v", list)
	}
	out := t.TempDir()
	if rec := do(h, "POST", "/api/export", `{"outlines":["phone"],"folders":{"phone":`+q(out)+`}}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, p := range []string{"old/visa/IDs/emma.pdf", "Cards/emma.pdf"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Fatal(err)
		}
	}
	if rec := do(h, "POST", "/api/defs/snapshots/trash", `{"name":"visa"}`); rec.Code == 200 {
		t.Fatal("a Snapshot an Outline uses was deleted")
	}
	// Renamed, it is renamed in the Outline too.
	list.Snapshots[0].Name = "visa-2026"
	sn, _ := json.Marshal(list.Snapshots[0].Snapshot)
	if rec := do(h, "POST", "/api/defs/snapshots", `{"snapshot":`+string(sn)+`,"previous":"visa"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var outlines outlinesJSON
	must(t, json.Unmarshal(do(h, "GET", "/api/defs/outlines", "").Body.Bytes(), &outlines))
	if outlines.Outlines[0].Mount[1].Snapshot != "visa-2026" {
		t.Fatalf("%+v", outlines.Outlines[0])
	}
}

// unmarshalItem checks the common successful Item-change envelope.
func unmarshalItem(data []byte, item *tree.Item) error {
	var answer struct {
		Item tree.Item `json:"item"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return err
	}
	*item = answer.Item
	return nil
}

func TestSourceBrowsingRecoversWhenTreeIsInitialized(t *testing.T) {
	root, scans := setup(t, false)
	h := Handler(Settings{Root: root})
	if files := source(t, h, scans); len(files) != 2 {
		t.Fatalf("source files: %+v", files)
	}
	if state(t, h).Tree {
		t.Fatal("uninitialized folder was a tree")
	}
	must(t, tree.Init(root, time.Now()))
	after := state(t, h)
	if !after.Tree || len(after.Templates) != 1 {
		t.Fatalf("initialized state: %+v", after)
	}
	if files := source(t, h, scans); len(files) != 2 {
		t.Fatalf("source files after init: %+v", files)
	}
}

func TestFieldsUseTheRevisionsOwnType(t *testing.T) {
	root, scans := setup(t, true)
	write(t, filepath.Join(root, tree.TemplatesDir, "student_id.yaml"), "type: student_id\nkind: document\nfields:\n  - key: owner\n    required: true\n    distinguishing: true\n  - key: school\n    required: true\n")
	h := Handler(Settings{Root: root})
	if rec := do(h, "POST", "/api/import", `{"dir":`+q(scans)+`,"path":"emma/licence.pdf","type":"id_card","fields":{"owner":"emma","country":"AU"}}`); rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	item := state(t, h).Items[0]
	first := item.Head
	if rec := do(h, "POST", "/api/change-type", `{"item":"`+item.ID+`","type":"student_id","fields":{"owner":"emma","school":"Uni"}}`); rec.Code != http.StatusOK {
		t.Fatalf("change type: %d %s", rec.Code, rec.Body.String())
	}
	edit := func(digest, fields string) *httptest.ResponseRecorder {
		return do(h, "POST", "/api/fields", `{"item":"`+item.ID+`","digest":"`+digest+`","fields":`+fields+`}`)
	}
	if rec := edit(first, `{"owner":"emma","school":"Uni"}`); rec.Code == http.StatusOK {
		t.Fatal("the first revision took fields of the Item's new type")
	}
	if rec := edit(first, `{"owner":"emma","country":"CN"}`); rec.Code != http.StatusOK {
		t.Fatalf("edit first revision: %d %s", rec.Code, rec.Body.String())
	}
	item = state(t, h).Items[0]
	last := item.Revisions[len(item.Revisions)-1]
	if last.Type != "id_card" || last.Fields["country"] != "中国" {
		t.Fatalf("snapshot of the first revision: %+v", last)
	}
	must(t, os.Remove(filepath.Join(root, tree.TemplatesDir, "id_card.yaml")))
	h = Handler(Settings{Root: root})
	before := len(item.Revisions)
	if rec := edit(first, `{"owner":"emma","country":"AU"}`); rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "no Template for type id_card") {
		t.Fatalf("no Template: %d %s", rec.Code, rec.Body.String())
	}
	if got := len(state(t, h).Items[0].Revisions); got != before {
		t.Fatalf("a refused edit left %d revisions, want %d", got, before)
	}
	// The Item is an id_card now, but this revision's Template is there.
	if rec := edit(item.Revisions[1].Ref(), `{"owner":"emma","school":"Other"}`); rec.Code != http.StatusOK {
		t.Fatalf("edit a revision whose Template is there: %d %s", rec.Code, rec.Body.String())
	}
}
