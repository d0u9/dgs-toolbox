package gpx

import (
	"context"
	"dgs-toolbox/internal/geo/gpxedit"
	"dgs-toolbox/internal/webui"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/clean"
	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gcj02"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/osrm"
	"dgs-toolbox/internal/geo/segment"
	"dgs-toolbox/internal/geo/sidecar"
	"dgs-toolbox/internal/geo/stops"
)

// Router finds a route along the road between two points for a profile.
type Router func(ctx context.Context, profile string, from, to geo.LatLon) (osrm.Route, error)

func (a api) router() Router {
	if a.settings.Router != nil {
		return a.settings.Router
	}
	return osrm.Default().Route
}

// fills lists a track's fills with the distance each route covers.
func fills(a analysis, distances []float64) []fillJSON {
	list := make([]fillJSON, len(a.Cleaning.Fills))
	for i, fill := range a.Cleaning.Fills {
		list[i] = fillJSON{First: fill.First, Last: fill.Last, Points: len(fill.Route), Profile: fill.Profile, At: fill.At}
		first, last := a.keptAt(fill.First), a.keptAt(fill.Last)
		if last < len(distances) && first < len(distances) {
			list[i].Distance = distances[last] - distances[first]
		}
	}
	return list
}

type fillRequest struct {
	Path        string       `json:"path"`
	First       int          `json:"first"`
	Last        int          `json:"last"`
	Profile     string       `json:"profile"`
	Coordinates string       `json:"coordinates"`
	Route       [][2]float64 `json:"route"`
}

// fillEnds checks that a fill can go between two points of a track: both kept
// and recorded, in order, and not across another fill.
func fillEnds(a analysis, first, last int) error {
	n := len(a.Source)
	if first < 0 || last >= n || last <= first {
		return errors.New("choose two points of the track, the start before the end")
	}
	for _, i := range []int{first, last} {
		if a.Result.Removed[i] != clean.Kept || (a.Result.Filled != nil && a.Result.Filled[i]) {
			return fmt.Errorf("point %d is not a recorded point the track keeps", i)
		}
	}
	for _, fill := range a.Cleaning.Fills {
		if first < fill.Last && last > fill.First {
			return errors.New("the stretch crosses a fill already there; remove that one first")
		}
	}
	return nil
}

// routeFill asks the router for the road between two points of a track. It
// sends only those two positions, as cleaning left them.
func (a api) routeFill(w http.ResponseWriter, r *http.Request) {
	var body fillRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if _, ok := a.wayIDs()[body.Profile]; !ok {
		webui.WriteError(w, http.StatusBadRequest, errUnknownWay)
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults())
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if err := fillEnds(result, body.First, body.Last); err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
		return
	}
	from, to := result.Result.Positions[body.First], result.Result.Positions[body.Last]
	route, err := a.route(r.Context(), body.Profile, from, to)
	if err != nil {
		webui.WriteError(w, http.StatusBadGateway, err)
		return
	}
	points, display := make([][2]float64, len(route.Points)), make([][2]float64, len(route.Points))
	for i, p := range route.Points {
		points[i] = [2]float64{p.Lon, p.Lat}
		shown := p
		if body.Coordinates == systemGCJ02 {
			shown = gcj02.FromWGS84(p)
		}
		display[i] = [2]float64{shown.Lon, shown.Lat}
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"route": points, "display": display, "distance": route.Distance, "duration": route.Duration})
}

// saveFill records a route between two points of a track, inserted after the
// first; every later index in the sidecar moves along.
func (a api) saveFill(w http.ResponseWriter, r *http.Request) {
	var body fillRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if _, ok := a.wayIDs()[body.Profile]; !ok {
		webui.WriteError(w, http.StatusBadRequest, errUnknownWay)
		return
	}
	if err := checkRoute(body.Route); err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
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
	if err := fillEnds(result, body.First, body.Last); err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
		return
	}
	file := result.Cleaning
	file.Insert(body.First, len(body.Route))
	file.Fills = append(file.Fills, compose.Fill{
		First:   body.First,
		Last:    body.Last + len(body.Route),
		Profile: body.Profile,
		Route:   body.Route,
		At:      time.Now().UnixMilli(),
	})
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func checkRoute(route [][2]float64) error {
	if len(route) < 2 || len(route) > 100000 {
		return errors.New("the route has no points")
	}
	for _, p := range route {
		if !(p[1] >= -90 && p[1] <= 90 && p[0] >= -180 && p[0] <= 180) || math.IsNaN(p[0]) {
			return errors.New("the route holds a position off the globe")
		}
	}
	return nil
}

// removeFill takes a fill out: its route's points go, and the recorded points
// it replaced come back.
func (a api) removeFill(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path  string `json:"path"`
		Index int    `json:"index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if err := a.checkGPX(body.Path); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	file, _, err := a.loadSidecar(body.Path)
	if err != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, err)
		return
	}
	if body.Index < 0 || body.Index >= len(file.Fills) {
		webui.WriteError(w, http.StatusConflict, errors.New("no such fill; reload the page"))
		return
	}
	first, last := file.Fills[body.Index].Inserted()
	file.Delete(first, last) // the fill goes with its points
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// addTracks records tracks, taken from another file, in a GPX file's sidecar.
// The GPX itself is not written: it is saved, with them, into a new file.
func (state *session) addTracks(target, from string, tracks []gpxfile.Track) error {
	if err := state.checkGPX(target); err != nil {
		return err
	}
	file, _, err := state.loadSidecar(target)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, trk := range tracks {
		file.Added = append(file.Added, compose.AddedFrom(trk, from, now))
	}
	return state.saveSidecar(target, file)
}

// saveAs writes the current edited points, including added tracks, to a new
// GPX. The source file is not written.
func (a api) saveAs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path   string `json:"path"`
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	target, err := filepath.Abs(strings.TrimSpace(body.Target))
	if err != nil || !namedGPX(target) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("the new file must be a named .gpx file"))
		return
	}
	source := body.Path
	if !isDraft(source) {
		source, _ = filepath.Abs(body.Path)
	}
	if sameFile(source, target) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("a changed GPX is saved as a new file; choose another name"))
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
	if _, err := os.Stat(sidecar.PathFor(target)); err == nil {
		webui.WriteError(w, http.StatusConflict, fmt.Errorf("%s: %w", sidecar.PathFor(target), gpxfile.ErrExists))
		return
	}
	if _, err := os.Lstat(target); err == nil {
		webui.WriteError(w, http.StatusConflict, gpxfile.ErrExists)
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	// The new file holds the track as it is being edited: the points cleaning
	// kept, at the positions it gave them, the stretches filled in along the
	// road, and the tracks added from other files — each <trk> named as the
	// page names it. The file's routes and waypoints come with it unchanged.
	if _, err := os.Stat(filepath.Dir(target)); err != nil {
		webui.WriteError(w, statusFor(err), fmt.Errorf("folder %s: %w", filepath.Dir(target), err))
		return
	}
	file := result.Cleaning
	if err := a.composeInto(target, result); err != nil {
		if errors.Is(err, gpxfile.ErrExists) {
			webui.WriteError(w, http.StatusConflict, err)
		} else {
			webui.WriteError(w, statusFor(err), err)
		}
		return
	}
	// Cleaning, fills and added tracks are in the file itself now, so the new
	// sidecar keeps only what still says something about it: the cuts, moved
	// to where those points are in the file written, and a route's plan.
	saved := sidecar.File{
		Version:  sidecar.Version,
		Clean:    clean.Defaults(),
		Segments: movedCuts(result),
		Plan:     file.Plan,
	}
	// Newly created dgs files keep their remaining edit state inside GPX.
	saveErr := a.writeSidecarNow(target, saved)
	if saveErr != nil {
		os.Remove(target)
		webui.WriteError(w, http.StatusInternalServerError, saveErr)
		return
	}
	// The export replaces the workspace entry, never the source on disk.
	if isDraft(body.Path) {
		a.drafts.remove(body.Path)
	} else {
		a.pending.forget(body.Path)
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target})
}

// composeInto writes the file as the page shows it — the edited points, the
// tracks added from other files, and the waypoints and routes under the names
// the page gives them — into a file that is not there yet.
func (state *session) composeInto(target string, result analysis) error {
	file := result.Cleaning
	waypoints := append([]gpxfile.Waypoint(nil), result.File.Waypoints...)
	routes := append([]gpxfile.Route(nil), result.File.Routes...)
	for i := range waypoints {
		var err error
		waypoints[i], err = state.transferWaypoint(result, result.Keys.Waypoints[i], waypoints[i], target)
		if err != nil {
			return err
		}
	}
	for i := range routes {
		if name, ok := file.Names[result.Keys.Routes[i]]; ok {
			routes[i].Name = name
		}
		routes[i].Translations = translatedAs(result, result.Keys.Routes[i], routes[i].Translations)
		routes[i].Lang = langAs(result, result.Keys.Routes[i], routes[i].Lang)
	}
	named := gpxfile.File{
		Name:         result.name,
		Lang:         langAs(result, gpxedit.FileNameKey, result.File.Lang),
		Translations: translatedAs(result, gpxedit.FileNameKey, result.File.Translations),
	}
	return gpxfile.CreateNamed(target, named, waypoints, routes, editedTracks(result))
}

// editedTracks is every track of a file as the page shows it: the points
// cleaning kept, at the positions it gave them, fills included, one <trk> per
// track — the file's own first, then the tracks added from other files. Each
// is named as the page names it, so a renamed track keeps its name in the
// file written.
func editedTracks(a analysis) []gpxfile.Track {
	tracks := []gpxfile.Track{}
	for i := range a.File.Tracks {
		if written, ok := editedTrack(a, i); ok {
			tracks = append(tracks, written)
		}
	}
	return tracks
}

// editedTrack is one of them, by its place in the file as the page shows it.
// It answers false when cleaning left the track no points.
func editedTrack(a analysis, index int) (gpxfile.Track, bool) {
	first, last, ok := a.Analysis.TrackRange(index)
	if !ok {
		return gpxfile.Track{}, false // every point of it was removed
	}
	name := a.File.Tracks[index].Name
	if renamed, given := a.Cleaning.Names[a.Keys.Tracks[index]]; given {
		name = renamed
	}
	written := a.trackOf(first, last, name)
	written.Translations = translatedAs(a, a.Keys.Tracks[index], a.File.Tracks[index].Translations)
	written.Lang = langAs(a, a.Keys.Tracks[index], a.File.Tracks[index].Lang)
	return written, len(written.Segments) > 0
}

// movedCuts are the file's cuts where they fall in the file written: the
// points removed by cleaning are not in it, so a cut moves to the first kept
// point at or after it. Segment names move with the cut they belong to.
func movedCuts(a analysis) segment.Params {
	moved := segment.Params{}
	for _, cut := range a.Cleaning.Segments.Cuts {
		moved.Cuts = append(moved.Cuts, a.keptAt(cut))
	}
	moved.Cuts = segment.Clean(moved.Cuts, len(a.Line))
	for _, name := range a.Cleaning.Segments.Names {
		// A name shows on the segment starting at its point; one whose point
		// cleaning removed shows nowhere, so it is not carried into the file
		// where it would land on another segment.
		if k := sort.SearchInts(a.Index, name.Start); k < len(a.Index) && a.Index[k] == name.Start {
			moved.Names = append(moved.Names, segment.Name{Start: k, Name: name.Name})
		}
	}
	return moved
}
