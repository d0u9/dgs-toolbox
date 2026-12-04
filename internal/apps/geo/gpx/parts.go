// A file's parts — its tracks, routes and waypoints — as the page lists them,
// and what is done to one: deleting it, copying or moving it to another GPX,
// and putting a waypoint somewhere else.
//
// A part is keyed "t0", "r0", "w0". The key counts the file on disk, and the
// parts carried beside it — tracks added from other files, routes and
// waypoints copied into it — follow those on disk. A key therefore stays the
// same while another part is deleted, so a name or an edit keyed by it still
// names the part it was given for.
//
// Deleting and moving are edits like any other: they are held until the file
// is saved, and saving takes them into the GPX itself, which only a GPX dgs
// wrote is. A recording is never written, so only a track added to it here
// can be taken out of it again.

package gpx

import (
	"dgs-toolbox/internal/geo/gpxedit"
	"dgs-toolbox/internal/webui"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/stops"
)

// deletePart takes one track, route or waypoint out of a file. A part of a GPX
// dgs wrote is taken out of the file when the edit is saved; a part carried
// beside the file goes at once, with the edits on its points. A recording is
// never written, so only a track added here can be taken out of it.
func (a api) deletePart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		Key  string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults())
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if result.sidecarErr != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
		return
	}
	at, err := gpxedit.Locate(result.Keys, result.Layout, body.Key)
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	file, err := result.Analysis.DeletePart(body.Key, at)
	if err != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, err)
		return
	}
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// moveWaypoint puts a waypoint somewhere else, for a pin dropped in the wrong
// place. Only a GPX dgs wrote, or a new one not saved yet, holds waypoints
// that may be moved: a recording is never written, and a waypoint of one is
// the position it was recorded at.
func (a api) moveWaypoint(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string  `json:"path"`
		Key  string  `json:"key"`
		Lon  float64 `json:"lon"`
		Lat  float64 `json:"lat"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if !onGlobe(body.Lon, body.Lat) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("the position is off the globe"))
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults())
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if result.sidecarErr != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
		return
	}
	at, err := gpxedit.Locate(result.Keys, result.Layout, body.Key)
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if at.Kind != 'w' {
		webui.WriteError(w, http.StatusBadRequest, errors.New("only a waypoint is moved"))
		return
	}
	if !result.File.IsOurs() && at.Held < 0 {
		webui.WriteError(w, http.StatusUnprocessableEntity, errors.New("this GPX was not written by dgs, so its waypoints stay where they were recorded"))
		return
	}
	file := result.Analysis.MoveWaypoint(body.Key, at, body.Lon, body.Lat)
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// orderParts puts a file's tracks, routes or waypoints in another order. The
// order is held beside the file and taken into the GPX when it is saved, so
// only a GPX dgs wrote, or a new one not saved yet, takes one: a recording is
// never written. The edits on a track's points are kept by point index, so
// when tracks change places every index is moved with its point.
func (a api) orderParts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string   `json:"path"`
		Kind string   `json:"kind"` // "route" or "waypoint"
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	letter := ""
	switch body.Kind {
	case "track":
		letter = "t"
	case "route":
		letter = "r"
	case "waypoint":
		letter = "w"
	default:
		webui.WriteError(w, http.StatusBadRequest, errors.New("only tracks, routes and waypoints are put in order"))
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults())
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if result.sidecarErr != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
		return
	}
	if !result.File.IsOurs() && !isDraft(body.Path) {
		webui.WriteError(w, http.StatusUnprocessableEntity, errors.New("this GPX was not written by dgs, so its parts keep the order they were recorded in"))
		return
	}
	file, err := result.Analysis.OrderParts(letter, body.Keys)
	if err != nil {
		webui.WriteError(w, http.StatusConflict, err)
		return
	}
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// copyPart copies one track, route or waypoint into another GPX of the
// workspace, and takes it out of this one when it is moved rather than copied.
// Only a GPX dgs wrote, or a new one not saved yet, is copied into: a
// recording is never written.
func (a api) copyPart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path   string `json:"path"`
		Key    string `json:"key"`
		Target string `json:"target"`
		Move   bool   `json:"move"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if samePath(body.Path, body.Target) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("choose another GPX to copy into"))
		return
	}
	if status, err := a.checkTarget(body.Target); err != nil {
		webui.WriteError(w, status, err)
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults())
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if result.sidecarErr != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
		return
	}
	at, err := gpxedit.Locate(result.Keys, result.Layout, body.Key)
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if body.Move && at.Disk >= 0 && !result.File.IsOurs() {
		webui.WriteError(w, http.StatusUnprocessableEntity, errors.New("this GPX was not written by dgs, so nothing is taken out of it; copy the part instead"))
		return
	}
	held, _, err := a.loadSidecar(body.Target)
	if err != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, err)
		return
	}
	now := time.Now().UnixMilli()
	name := partName(result, body.Key)
	// A part takes the language its name was in as its own, since the target's
	// default may be another; in the target's default it needs none.
	targetLang := held.Langs[gpxedit.FileNameKey]
	if _, given := held.Langs[gpxedit.FileNameKey]; !given && !isDraft(body.Target) {
		if parsed, err := gpxfile.Open(body.Target); err == nil {
			targetLang = parsed.Lang
		}
	}
	langIn := func(own string) string {
		lang := nameLangOf(result, body.Key, own)
		if strings.EqualFold(lang, targetLang) {
			return ""
		}
		return lang
	}
	switch at.Kind {
	case 't':
		// A track is copied as the page shows it: the points cleaning kept, at
		// the positions it gave them, fills included.
		trk, ok := editedTrack(result, at.Shown)
		if !ok {
			webui.WriteError(w, http.StatusUnprocessableEntity, errors.New("cleaning left this track no points to copy"))
			return
		}
		trk.Name = name
		trk.Lang = langIn(trk.Lang)
		held.Added = append(held.Added, compose.AddedFrom(trk, body.Path, now))
	case 'r':
		rte := result.File.Routes[at.Shown]
		rte.Name = name
		rte.Translations = translatedAs(result, body.Key, rte.Translations)
		rte.Lang = langIn(rte.Lang)
		held.Routes = append(held.Routes, compose.RouteFrom(rte, body.Path, now))
	default:
		wpt := result.File.Waypoints[at.Shown]
		wpt, err = a.transferWaypoint(result, body.Key, wpt, body.Target)
		if err != nil {
			webui.WriteError(w, statusFor(err), err)
			return
		}
		wpt.Name = name
		wpt.Lang = langIn(wpt.Lang)
		held.Waypoints = append(held.Waypoints, compose.WaypointFrom(wpt, body.Path, now))
	}
	if err := a.saveSidecar(body.Target, held); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if !body.Move {
		webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "target": body.Target})
		return
	}
	// The copy is in the target; the part goes from this file the same way
	// deleting it does.
	request, err := http.NewRequest(http.MethodDelete, "/api/part", strings.NewReader(fmt.Sprintf("{%q:%q,%q:%q}", "path", body.Path, "key", body.Key)))
	if err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	recorder := &captured{header: http.Header{}}
	a.deletePart(recorder, request)
	if recorder.status >= 400 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(recorder.status)
		_, _ = w.Write(recorder.body)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "target": body.Target})
}

// captured holds what a handler answered, so one handler can do another's work
// and report what it said.
type captured struct {
	header http.Header
	status int
	body   []byte
}

func (c *captured) Header() http.Header { return c.header }
func (c *captured) Write(data []byte) (int, error) {
	c.body = append(c.body, data...)
	return len(data), nil
}
func (c *captured) WriteHeader(status int) { c.status = status }

// partName is the name the page shows for a part.
func partName(a analysis, key string) string {
	at, err := gpxedit.Locate(a.Keys, a.Layout, key)
	if err != nil {
		return ""
	}
	switch at.Kind {
	case 't':
		return named(a, key, a.File.Tracks[at.Shown].Name, "Track", nameIndex(key))
	case 'r':
		return named(a, key, a.File.Routes[at.Shown].Name, "Route", nameIndex(key))
	}
	return named(a, key, a.File.Waypoints[at.Shown].Name, "Waypoint", nameIndex(key))
}

func nameIndex(key string) int {
	index, err := gpxedit.IndexOf(key)
	if err != nil {
		return 0
	}
	return index
}

// samePath says whether two paths name the same file. A draft is named by the
// path it was given; a file on disk by where it is.
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	if isDraft(a) || isDraft(b) {
		return false
	}
	left, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	right, err := filepath.Abs(b)
	return err == nil && left == right
}

func onGlobe(lon, lat float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

// checkTarget refuses a GPX that parts cannot be put into: only a GPX dgs
// wrote, or a new one not saved yet, is; a recording is never written.
func (state *session) checkTarget(path string) (int, error) {
	if err := state.checkGPX(path); err != nil {
		return statusFor(err), err
	}
	if isDraft(path) {
		return 0, nil
	}
	target, err := state.openGPX(path)
	if err != nil {
		return statusFor(err), err
	}
	if !target.IsOurs() {
		return http.StatusUnprocessableEntity, errors.New("that GPX was not written by dgs, so nothing is written into it; convert it to a dgs GPX first")
	}
	return 0, nil
}

// joinParts joins tracks of the workspace, from any files, into one track
// added to a GPX dgs wrote. The tracks joined are not changed.
func (a api) joinParts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Parts []struct {
			Path string `json:"path"`
			Key  string `json:"key"`
		} `json:"parts"`
		Target string `json:"target"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || strings.ContainsAny(name, "\n\r") {
		webui.WriteError(w, http.StatusBadRequest, errors.New("name the joined track, on one line"))
		return
	}
	if len(body.Parts) < 2 {
		webui.WriteError(w, http.StatusBadRequest, errors.New("choose at least two tracks to join"))
		return
	}
	if status, err := a.checkTarget(body.Target); err != nil {
		webui.WriteError(w, status, err)
		return
	}
	analysed := map[string]analysis{}
	seen := map[string]bool{}
	var tracks []gpxfile.Track
	for _, part := range body.Parts {
		id := pendingKey(part.Path) + "\n" + part.Key
		if seen[id] {
			webui.WriteError(w, http.StatusBadRequest, errors.New("a track is named twice; each is joined once"))
			return
		}
		seen[id] = true
		result, ok := analysed[part.Path]
		if !ok {
			var err error
			if result, err = a.analyse(part.Path, stops.Defaults()); err != nil {
				webui.WriteError(w, statusFor(err), err)
				return
			}
			if result.sidecarErr != nil {
				webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
				return
			}
			analysed[part.Path] = result
		}
		at, err := gpxedit.Locate(result.Keys, result.Layout, part.Key)
		if err != nil {
			webui.WriteError(w, statusFor(err), err)
			return
		}
		if at.Kind != 't' {
			webui.WriteError(w, http.StatusBadRequest, errors.New("only tracks are joined"))
			return
		}
		// A track is joined as the page shows it, like a copy.
		trk, ok := editedTrack(result, at.Shown)
		if !ok {
			continue // cleaning left it no points
		}
		trk.Name = partName(result, part.Key)
		tracks = append(tracks, trk)
	}
	if len(tracks) < 2 {
		webui.WriteError(w, http.StatusUnprocessableEntity, errors.New("fewer than two of these tracks have points left to join"))
		return
	}
	joined, err := compose.Join(tracks, name)
	if err != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, err)
		return
	}
	if err := a.addTracks(body.Target, body.Parts[0].Path, []gpxfile.Track{joined}); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "target": body.Target})
}
