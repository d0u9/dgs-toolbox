package gpx

import (
	"bytes"
	"dgs-toolbox/internal/geo/gpxedit"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"dgs-toolbox/internal/geo/sidecar"
)

func TestHistoryRestoresExactSidecarBytesAndPrivateMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := os.WriteFile(path, []byte(`<gpx creator="recorder"></gpx>`), 0o644); err != nil {
		t.Fatal(err)
	}
	target := sidecar.PathFor(path)
	if err := os.WriteFile(target, []byte("new state"), 0o644); err != nil {
		t.Fatal(err)
	}
	previous := []byte("{ \"version\": 1 }\n")
	if err := writeDisk(path, diskState{data: previous, exists: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("restored bytes = %q, %v", got, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("history sidecar info = %v, %v", info, err)
	}
}

func TestSaveDraftReleasesHistoryOnlyOnSuccess(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(map[bool]string{false: "failed", true: "saved"}[saved], func(t *testing.T) {
			path := testSession(t).drafts.create("Synthetic")
			defer testSession(t).drafts.remove(path)
			for _, name := range []string{"One", "Two"} {
				file, _ := testSession(t).drafts.get(path)
				file.Names = map[string]string{gpxedit.FileNameKey: name}
				if err := testSession(t).saveSidecar(path, file); err != nil {
					t.Fatal(err)
				}
			}
			if moved, err := testSession(t).history.step(path, true); !moved || err != nil {
				t.Fatalf("undo = %v, %v", moved, err)
			}
			target := filepath.Join(t.TempDir(), "saved.gpx")
			if !saved {
				target = filepath.Join(t.TempDir(), "missing", "saved.gpx")
			}
			body, err := json.Marshal(map[string]string{"path": path, "target": target})
			if err != nil {
				t.Fatal(err)
			}
			request := localRequest(http.MethodPost, "/api/save-as", bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			testHandler(t, Settings{}).ServeHTTP(response, request)
			if (response.Code == http.StatusOK) != saved {
				t.Fatalf("save-as = %d %s", response.Code, response.Body)
			}
			if _, exists := testSession(t).drafts.get(path); exists == saved {
				t.Fatalf("draft exists = %v after saved = %v", exists, saved)
			}
			want := 1
			if saved {
				want = 0
			}
			if undo, redo := testSession(t).history.counts(path); undo != want || redo != want {
				t.Fatalf("history = (%d, %d), want (%d, %d)", undo, redo, want, want)
			}
		})
	}
}

func TestUndoRedoUnsavedEdits(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := ownRenameGPX(t)
	defer testSession(t).pending.forget(path)
	track := func() trackJSON {
		var got trackJSON
		get(t, server, "/api/track?path="+url.QueryEscape(path), &got)
		return got
	}
	rename := func(name string) {
		if code, _ := send(t, server, http.MethodPut, "/api/part-name", map[string]any{"path": path, "key": "t0", "name": name}); code != http.StatusOK {
			t.Fatalf("rename %s = %d", name, code)
		}
	}
	step := func(kind string) {
		if code, _ := send(t, server, http.MethodPost, "/api/"+kind, map[string]any{"path": path}); code != http.StatusOK {
			t.Fatalf("%s = %d", kind, code)
		}
	}
	rename("One")
	rename("Two")
	if got := track(); got.Parts[0].Name != "Two" || got.Undo != 2 || got.Redo != 0 {
		t.Fatalf("after edits: %q undo %d redo %d", got.Parts[0].Name, got.Undo, got.Redo)
	}
	step("undo")
	if got := track(); got.Parts[0].Name != "One" || got.Undo != 1 || got.Redo != 1 {
		t.Fatalf("after undo: %q undo %d redo %d", got.Parts[0].Name, got.Undo, got.Redo)
	}
	step("undo")
	if got := track(); got.Parts[0].Name != "Walk" || got.Unsaved {
		t.Fatalf("back to disk: %q unsaved %v", got.Parts[0].Name, got.Unsaved)
	}
	step("redo")
	if got := track(); got.Parts[0].Name != "One" || !got.Unsaved {
		t.Fatalf("after redo: %q", got.Parts[0].Name)
	}
	rename("Three")
	if got := track(); got.Redo != 0 {
		t.Fatal("a new edit kept the redo")
	}
	step("redo") // nothing to redo is not an error
	send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path})
	// The save is one more step: undoing it leaves the edits unsaved again.
	if got := track(); got.Undo != 3 || got.Redo != 0 || got.Parts[0].Name != "Three" || got.Unsaved {
		t.Fatalf("after save: undo %d redo %d %q unsaved %v", got.Undo, got.Redo, got.Parts[0].Name, got.Unsaved)
	}
}
