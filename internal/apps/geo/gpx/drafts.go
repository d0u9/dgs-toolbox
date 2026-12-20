package gpx

import (
	"dgs-toolbox/internal/diagnostic"
	"dgs-toolbox/internal/geo/gpxedit"
	"dgs-toolbox/internal/webui"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"dgs-toolbox/internal/geo/clean"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"dgs-toolbox/internal/geo/stops"
)

// A draft is a new GPX not yet on disk: an empty file that tracks are added
// to, kept in this process's memory until it is saved. Its path is
// "draft:<id>/<name>.gpx", so it reads like a file everywhere else; what a
// sidecar holds for a file on disk, a draft holds here.
const draftPrefix = "draft:"

type draftStore struct {
	session *session
	mu      sync.Mutex
	next    int
	drafts  map[string]sidecar.File
	photos  map[string]map[string][]byte
}

var errNoDraft = fmt.Errorf("the new GPX is gone — it was never saved, and dgs has restarted since: %w", os.ErrNotExist)

func isDraft(path string) bool { return strings.HasPrefix(path, draftPrefix) }

func (s *draftStore) create(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	path := fmt.Sprintf("%s%d/%s.gpx", draftPrefix, s.next, name)
	s.drafts[path] = sidecar.File{Version: sidecar.Version, Clean: clean.Defaults()}
	return path
}

func (s *draftStore) get(path string) (sidecar.File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, ok := s.drafts[path]
	return cloneSidecar(file), ok
}

func (s *draftStore) set(path string, file sidecar.File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.drafts[path]; !ok {
		return errNoDraft
	}
	s.drafts[path] = file
	return nil
}

func (s *draftStore) remove(path string) {
	s.mu.Lock()
	delete(s.drafts, path)
	delete(s.photos, path)
	s.mu.Unlock()
	s.session.history.forget(path)
}

// checkGPX says whether a path is a GPX the server can read: a .gpx file on
// disk, or a draft.
func (state *session) checkGPX(path string) error {
	if !strings.EqualFold(filepath.Ext(path), ".gpx") {
		return errNotGPX
	}
	if isDraft(path) {
		if _, ok := state.drafts.get(path); !ok {
			return errNoDraft
		}
		return nil
	}
	_, err := os.Stat(path)
	return err
}

// openGPX reads a GPX file, or a draft's empty one.
func (state *session) openGPX(path string) (*gpxfile.File, error) {
	if isDraft(path) {
		if _, ok := state.drafts.get(path); !ok {
			return nil, errNoDraft
		}
		// A draft has nothing on disk: the waypoints and routes held for it
		// are laid over it as they are over any other file.
		return &gpxfile.File{Name: draftName(path)}, nil
	}
	return gpxfile.Open(path)
}

// loadSidecar reads what was done to a GPX: its sidecar, or a draft's record.
func (state *session) loadSidecar(path string) (sidecar.File, bool, error) {
	// Edits not saved yet are what the file reads as, over what is on disk.
	if file, ok := state.pending.get(path); ok {
		return file, true, nil
	}
	if isDraft(path) {
		file, ok := state.drafts.get(path)
		if !ok {
			return file, false, errNoDraft
		}
		return file, true, nil
	}
	if parsed, err := gpxfile.Open(path); err == nil && parsed.IsOurs() {
		data, found, err := gpxfile.ReadState(path)
		if err != nil {
			return sidecar.File{}, false, err
		}
		if found {
			var file sidecar.File
			if err := json.Unmarshal(data, &file); err != nil {
				return sidecar.File{}, false, err
			}
			if file.Version > sidecar.Version {
				return sidecar.File{}, false, fmt.Errorf("embedded state version %d is newer than this build reads", file.Version)
			}
			file.Clean = file.Clean.Normalize()
			return file, true, nil
		}
		return sidecar.File{Version: sidecar.Version, Clean: clean.Defaults()}, false, nil
	}
	return sidecar.Load(path)
}

// saveSidecar records what was done to a GPX. Nothing reaches disk here: the
// edits are held in memory until they are saved, as pending.go describes. A
// draft has no disk of its own, so it keeps its own record as before.
func (state *session) saveSidecar(path string, file sidecar.File) error {
	state.history.record(path, state.heldState(path))
	if isDraft(path) {
		return state.drafts.set(path, file)
	}
	if err := state.checkGPX(path); err != nil {
		return diagnostic.WithReason(err, "GPX file cannot be edited")
	}
	state.pending.set(path, file)
	return nil
}

// writeSidecarNow writes what was done to a GPX where it belongs: into the
// GPX itself when dgs wrote it, and into the sidecar beside it otherwise.
// Only saving calls this, and the file it writes for a GPX dgs did not write
// is the sidecar, never the recording.
func (state *session) writeSidecarNow(path string, file sidecar.File) (err error) {
	defer func() { err = diagnostic.WithReason(err, "GPX edits cannot be written") }()
	if isDraft(path) {
		return state.drafts.set(path, file)
	}
	parsed, err := gpxfile.Open(path)
	if err != nil || !parsed.IsOurs() {
		return sidecar.Save(path, file)
	}
	// A GPX dgs wrote is ours to write: what was done to it goes into the file
	// itself rather than staying beside it. Its tracks are written as the page
	// shows them — the points cleaning kept, at their edited positions, fills
	// included — so other programs read the same; the cleaning is then spent.
	cleaned := file.Clean.Active() || len(file.Tracks) > 0 || len(file.Fills) > 0
	var shown analysis
	if cleaned {
		if shown, err = state.analyseWith(path, stops.Defaults(), file, true, nil); err != nil {
			return err
		}
		if shown.sidecarErr != nil {
			return shown.sidecarErr
		}
	}
	return gpxfile.Update(path, func(staged string) error {
		remaining, err := gpxedit.WriteParts(staged, photoDir(path), parsed, file)
		if err != nil {
			return err
		}
		if cleaned {
			if err := replaceTracks(staged, editedTracks(shown)); err != nil {
				return err
			}
			remaining.Clean, remaining.Tracks, remaining.Fills = clean.Defaults(), nil, nil
			remaining.Segments = movedCuts(shown)
		}
		if !remaining.Active() {
			return gpxfile.WriteState(staged, nil)
		}
		remaining.Version = sidecar.Version
		data, err := json.Marshal(remaining)
		if err != nil {
			return err
		}
		return gpxfile.WriteState(staged, data)
	})
}

func draftName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// discardSidecar deletes a GPX file's sidecar: its cleaning, cuts, fills and
// added tracks go, and the file reads as recorded. The GPX is not touched.
func (a api) discardSidecar(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if isDraft(body.Path) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("a new GPX has no sidecar; remove it from the workspace instead"))
		return
	}
	if err := a.checkGPX(body.Path); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	// Everything done to the file goes, saved or not.
	a.pending.forget(body.Path)
	if _, err := os.Stat(sidecar.PathFor(body.Path)); errors.Is(err, os.ErrNotExist) {
		if parsed, err := gpxfile.Open(body.Path); err == nil && parsed.IsOurs() {
			if err := gpxfile.WriteState(body.Path, nil); err != nil {
				webui.WriteError(w, statusFor(err), err)
				return
			}
			webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
	}
	if err := os.Remove(sidecar.PathFor(body.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// newDraft starts a new, empty GPX in memory.
func (a api) newDraft(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	name, err := gpxName(body.Name)
	if err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"path": a.drafts.create(strings.TrimSuffix(name, ".gpx"))})
}

func (a api) discardDraft(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if !isDraft(body.Path) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("only an unsaved draft can be discarded"))
		return
	}
	a.drafts.remove(body.Path)
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// replaceTracks puts tracks in place of every <trk> of a GPX dgs wrote.
func replaceTracks(path string, tracks []gpxfile.Track) error {
	parsed, err := gpxfile.Open(path)
	if err != nil {
		return err
	}
	for i := len(parsed.Tracks) - 1; i >= 0; i-- {
		if err := gpxfile.RemovePart(path, gpxfile.PartTrack, i); err != nil {
			return err
		}
	}
	if len(tracks) == 0 {
		return nil
	}
	return gpxfile.Append(path, tracks)
}
