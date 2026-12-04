package gpx

import (
	geosettings "dgs-toolbox/internal/apps/geo/settings"
	"dgs-toolbox/internal/geo/gpxedit"
	"dgs-toolbox/internal/webui"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/desktop"
	"dgs-toolbox/internal/filebrowse"
	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/clean"
	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gcj02"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"dgs-toolbox/internal/geo/stops"
	"dgs-toolbox/internal/geo/track"
)

// baseMap is a base map as the page receives it. URLs are the tile templates
// with any {s} already expanded; Overlay, when present, is drawn above the
// tiles, as road names above satellite imagery.
type baseMap struct {
	Name string `json:"name"`
	// URLs are raster tile templates; Style, instead, is a whole vector style
	// the page draws under the tracks. A map has one or the other.
	URLs        []string `json:"urls,omitempty"`
	Style       string   `json:"style,omitempty"`
	Overlay     []string `json:"overlay,omitempty"`
	Attribution string   `json:"attribution"`
	MaxZoom     int      `json:"maxZoom"`
	Coordinates string   `json:"coordinates"` // "wgs84" or "gcj02"
}

const (
	systemWGS84 = "wgs84"
	systemGCJ02 = "gcj02"
)

// builtInMaps are offered on every page, before the configured ones. Gaode
// and Esri need no key; Gaode draws in GCJ-02, as maps published in China must.
var builtInMaps = []baseMap{
	{
		Name:        "OpenStreetMap",
		URLs:        []string{"https://tile.openstreetmap.org/{z}/{x}/{y}.png"},
		Attribution: "© OpenStreetMap contributors",
		MaxZoom:     19,
		Coordinates: systemWGS84,
	},
	{
		// A vector style rather than raster tiles: dark blue-grey, with roads
		// that still read under a coloured track.
		Name:        "OpenFreeMap Fiord",
		Style:       "https://tiles.openfreemap.org/styles/fiord",
		Attribution: "© OpenFreeMap © OpenMapTiles © OpenStreetMap contributors",
		MaxZoom:     20,
		Coordinates: systemWGS84,
	},
	{
		Name:        "Gaode",
		URLs:        subdomains("https://webrd0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}", "1", "2", "3", "4"),
		Attribution: "© AutoNavi",
		MaxZoom:     18,
		Coordinates: systemGCJ02,
	},
	{
		Name:        "Gaode Satellite",
		URLs:        subdomains("https://wprd0{s}.is.autonavi.com/appmaptile?style=6&x={x}&y={y}&z={z}", "1", "2", "3", "4"),
		Overlay:     subdomains("https://wprd0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scl=1&style=8&ltype=11&x={x}&y={y}&z={z}", "1", "2", "3", "4"),
		Attribution: "© AutoNavi",
		MaxZoom:     18,
		Coordinates: systemGCJ02,
	},
	{
		Name:        "Esri World Imagery",
		URLs:        []string{"https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}"},
		Attribution: "Esri, Maxar, Earthstar Geographics",
		MaxZoom:     19,
		Coordinates: systemWGS84,
	},
}

// subdomains expands {s} in a template, once per subdomain.
func subdomains(template string, names ...string) []string {
	if !strings.Contains(template, "{s}") {
		return []string{template}
	}
	urls := make([]string, len(names))
	for i, name := range names {
		urls[i] = strings.ReplaceAll(template, "{s}", name)
	}
	return urls
}

type api struct {
	*session
	settings Settings
}

func (a api) config(w http.ResponseWriter, r *http.Request) {
	tiles := append([]baseMap{}, builtInMaps...)
	for _, tile := range a.settings.Tiles {
		tiles = append(tiles, configuredMap(tile))
	}
	dem := a.settings.DEM
	if dem.URL == "" {
		dem = geosettings.Of(config.Config{}).GeoGPXDEMSource()
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{
		"root": a.settings.Root, "places": filebrowse.Places(a.settings.Root), "tiles": tiles, "ways": a.ways(), "canReveal": isLocal(r),
		"dem": map[string]any{"url": dem.URL, "encoding": dem.Encoding, "maxZoom": dem.MaxZoom},
	})
}

func configuredMap(tile geosettings.GeoGPXTile) baseMap {
	m := baseMap{
		Name:        tile.Name,
		URLs:        subdomains(tile.URL, "a", "b", "c"),
		Attribution: tile.Attribution,
		MaxZoom:     tile.MaxZoom,
		Coordinates: tile.Coordinates,
	}
	if m.MaxZoom == 0 {
		m.MaxZoom = 19
	}
	if m.Coordinates == "" {
		m.Coordinates = systemWGS84
	}
	return m
}

// trackJSON is a track as the page draws it: parallel arrays, one entry per
// point, so a long track stays compact. Missing values are null.
type trackJSON struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Renamed bool   `json:"renamed,omitempty"` // the name was given here, not the file's own
	// Translations are the GPX's name in other languages, keyed by BCP 47 tag;
	// Lang is the language of its name and of every part's without its own.
	Translations map[string]string `json:"translations,omitempty"`
	Lang         string            `json:"lang,omitempty"`
	Undo         int               `json:"undo"`   // edits that can be undone
	Redo         int               `json:"redo"`   // edits that can be redone
	Points       [][2]float64      `json:"points"` // [lon, lat], the order map libraries take
	Segments     []int             `json:"segments"`
	Distance     []float64         `json:"distance"`  // metres from the start
	Elevation    []*float64        `json:"elevation"` // metres
	Speed        []*float64        `json:"speed"`     // metres per second
	Time         []*int64          `json:"time"`      // Unix milliseconds
	Stats        statsJSON         `json:"stats"`
	Stops        []stopJSON        `json:"stops"`
	// Parts are what the file holds, for listing and showing one at a time:
	// each <trk> (its points are first..last of the arrays above), then each
	// <rte> and <wpt>.
	Parts []partJSON `json:"parts"`
	// Plan is the route the file was written from, when it was planned here.
	Plan *compose.Plan `json:"plan,omitempty"`
	// Coordinates is the system positions are drawn in: "wgs84", or "gcj02"
	// when the request asked for positions to lay over a GCJ-02 map. Only
	// points, stop centres and bounds change; distances and speeds do not.
	Coordinates string `json:"coordinates"`
	// StopParams are the stay-point thresholds the stops were found with.
	StopParams stopParamsJSON `json:"stopParams"`
	// Removed says per point what cleaning removed it: "" when kept, or
	// "manual", "spike", "drift", "stop". A removed point keeps its source
	// position and time, has no elevation or speed, and adds no distance.
	Removed []clean.Rule `json:"removed"`
	// Original is every point's source position, present when cleaning moved
	// any; Points then holds the moved positions.
	Original [][2]float64 `json:"original,omitempty"`
	Clean    cleanJSON    `json:"clean"`
	// Pieces are the segments the cuts divide what cleaning kept into, in
	// source point indices; neighbours share the point at their cut. (Segments
	// above are the recorder's own <trkseg>s.)
	Pieces []segmentJSON `json:"pieces"`
	// Cuts are the saved cuts and CutCandidates the proposed ones, one per
	// stop, as source point indices.
	Cuts          []int `json:"cuts"`
	CutCandidates []int `json:"cutCandidates"`
	// Fills are the stretches filled in along the road: each route's points
	// are first+1 to first+points; the recorded points after them up to last
	// are removed as "fill".
	Fills []fillJSON `json:"fills"`
	// Added counts the tracks added from other files, not yet saved into a GPX.
	Added int `json:"added"`
	// Draft is set for a new GPX not yet saved: it lives in memory only.
	Draft bool `json:"draft,omitempty"`
	// Ours is set for a GPX this program wrote: its parts are renamed in the
	// file itself. A file from a recorder keeps its names in the sidecar.
	Ours bool `json:"ours,omitempty"`

	// Unsaved is set while edits are held in this process and not on disk.
	Unsaved bool `json:"unsaved,omitempty"`
}

// fillJSON is one fill as the page lists it.
type fillJSON struct {
	First    int     `json:"first"`
	Last     int     `json:"last"`
	Points   int     `json:"points"`
	Profile  string  `json:"profile"`
	Distance float64 `json:"distance"` // metres along the route, from first to last
	At       int64   `json:"at,omitempty"`
}

// cleanJSON is a track's cleaning: its settings as the sidecar holds them (or
// the defaults, all off, without one) and what they did.
type cleanJSON struct {
	Params   clean.Params `json:"params"`
	Sidecar  string       `json:"sidecar,omitempty"` // path of the sidecar, when there is one
	Embedded bool         `json:"embedded,omitempty"`
	Error    string       `json:"error,omitempty"` // why the sidecar could not be read
	Counts   clean.Counts `json:"counts"`
}

// partJSON is one track, route or waypoint of a file. Key names it for the
// page: "t0", "r0", "w0".
type partJSON struct {
	Key  string `json:"key"`
	Kind string `json:"kind"` // "track", "route" or "waypoint"
	Name string `json:"name"`
	// Translations are the name in other languages, keyed by BCP 47 tag;
	// Lang is the language of the name when the part says, else "".
	Translations map[string]string `json:"translations,omitempty"`
	Lang         string            `json:"lang,omitempty"`
	Type         string            `json:"type,omitempty"` // a track's <type>
	First        int               `json:"first"`          // a track's first point index
	Last         int               `json:"last"`
	// Clean are the filters a track's points are cleaned with: its own, or
	// the file's when it has none.
	Clean       *clean.Filters  `json:"clean,omitempty"`
	Segments    int             `json:"segments,omitempty"`
	Points      [][2]float64    `json:"points,omitempty"` // a route's path, a waypoint's position
	Distance    float64         `json:"distance,omitempty"`
	Description string          `json:"description,omitempty"`
	Photos      []sidecar.Photo `json:"photos,omitempty"`
	Elevation   *float64        `json:"elevation,omitempty"`
	Time        *int64          `json:"time,omitempty"`
	Bounds      [2][2]float64   `json:"bounds"`
	// Added is set on a track added from another file: its place among the
	// added tracks, and the file it came from.
	Added *addedJSON `json:"added,omitempty"`
}

type addedJSON struct {
	Index int    `json:"index"`
	From  string `json:"from"`
}

type stopJSON struct {
	First     int        `json:"first"` // index of the first point in the stop
	Last      int        `json:"last"`
	Center    [2]float64 `json:"center"`  // [lon, lat]
	Anchor    int        `json:"anchor"`  // kept sample nearest the stop time midpoint
	Arrival   int64      `json:"arrival"` // Unix milliseconds
	Departure int64      `json:"departure"`
	Duration  float64    `json:"duration"` // seconds
}

type stopParamsJSON struct {
	Distance float64 `json:"distance"` // metres
	Duration float64 `json:"duration"` // seconds
}

type statsJSON struct {
	Distance float64       `json:"distance"`
	Duration float64       `json:"duration"` // seconds
	Ascent   float64       `json:"ascent"`
	Descent  float64       `json:"descent"`
	Start    *time.Time    `json:"start"`
	End      *time.Time    `json:"end"`
	Bounds   [2][2]float64 `json:"bounds"`     // [[west, south], [east, north]] of every point
	View     [2][2]float64 `json:"viewBounds"` // the same for the bulk of the points; frame views with it
	// InChina says some point lies where GCJ-02 maps are offset from WGS-84.
	InChina bool `json:"inChina"`
}

func (a api) track(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	params, err := stopParams(query.Get("stopDistance"), query.Get("stopDuration"))
	if err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
		return
	}
	coordinates := query.Get("coordinates")
	if coordinates == "" {
		coordinates = systemWGS84
	}
	if coordinates != systemWGS84 && coordinates != systemGCJ02 {
		webui.WriteError(w, http.StatusBadRequest, errors.New("coordinates must be systemWGS84 or gcj02"))
		return
	}
	analysis, err := a.analyse(query.Get("path"), params)
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	response := a.trackResponse(analysis)
	if coordinates == systemGCJ02 {
		toGCJ02(&response)
	}
	webui.WriteJSON(w, http.StatusOK, response)
}

// stopParams reads the stay-point thresholds of a request: metres and seconds,
// each falling back to its default when absent.
func stopParams(distance, duration string) (stops.Params, error) {
	params := stops.Defaults()
	if distance != "" {
		value, err := strconv.ParseFloat(distance, 64)
		if err != nil || !(value > 0) || math.IsInf(value, 0) {
			return params, errors.New("stopDistance must be a positive number of metres")
		}
		params.Distance = value
	}
	if duration != "" {
		value, err := strconv.ParseFloat(duration, 64)
		if err != nil || !(value > 0) || value > 1e9 {
			return params, errors.New("stopDuration must be a positive number of seconds")
		}
		params.Duration = time.Duration(value * float64(time.Second))
	}
	return params, nil
}

// analysis is one GPX file with everything the page and the TUI show of it.
// source is every recorded point; line is what cleaning kept, at its cleaned
// positions, and index maps each of its points back to source. Distances,
// stats and stops are measured on line, with stop indices into line.
type analysis struct {
	path string
	name string
	gpxedit.Analysis
	sidecar    bool
	sidecarErr error
}

var errNotGPX = errors.New("not a .gpx file")

func (state *session) analyse(path string, params stops.Params) (analysis, error) {
	if !strings.EqualFold(filepath.Ext(path), ".gpx") {
		return analysis{}, errNotGPX
	}
	// A sidecar that cannot be read does not stop the track being shown; the
	// page says why and shows it uncleaned.
	cleaning, found, sidecarErr := state.loadSidecar(path)
	return state.analyseWith(path, params, cleaning, found, sidecarErr)
}

// analyseWith is analyse over a given state of what was done to the file,
// rather than the one held for it or kept beside it.
func (state *session) analyseWith(path string, params stops.Params, cleaning sidecar.File, found bool, sidecarErr error) (analysis, error) {
	if !strings.EqualFold(filepath.Ext(path), ".gpx") {
		return analysis{}, errNotGPX
	}
	onDisk, err := state.openGPX(path)
	if err != nil {
		return analysis{}, err
	}
	derived, err := gpxedit.Analyse(onDisk, cleaning, params)
	if err != nil {
		found, sidecarErr = false, fmt.Errorf("%s: %w", sidecar.PathFor(path), err)
	}
	return analysis{
		path:       path,
		name:       displayName(path, derived.File.Name, derived.Cleaning.Names),
		Analysis:   derived,
		sidecar:    found,
		sidecarErr: sidecarErr,
	}, nil
}

// displayName is what a GPX is called: the name given here, then its own
// <name>, then its file name. The file name may change; the name stays.
func displayName(path, own string, names map[string]string) string {
	if given := strings.TrimSpace(names[gpxedit.FileNameKey]); given != "" {
		return given
	}
	if own != "" {
		return own
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func (state *session) trackResponse(a analysis) trackJSON {
	line, distances, stats, source := a.Line, a.Distances, a.Stats, a.Source
	speeds := track.Speeds(line, distances, track.DefaultSpeedWindow)
	n := len(source)

	response := trackJSON{
		Path:      a.path,
		Name:      a.name,
		Points:    make([][2]float64, n),
		Segments:  make([]int, n),
		Distance:  make([]float64, n),
		Elevation: make([]*float64, n),
		Speed:     make([]*float64, n),
		Time:      make([]*int64, n),
		Stats: statsJSON{
			Distance: stats.Distance,
			Duration: stats.Duration.Seconds(),
			Ascent:   stats.Ascent,
			Descent:  stats.Descent,
		},
		Coordinates: systemWGS84,
		Stops:       make([]stopJSON, len(a.Stops)),
		StopParams:  stopParamsJSON{Distance: a.Params.Distance, Duration: a.Params.Duration.Seconds()},
		Removed:     a.Result.Removed,
		Clean:       cleanJSON{Params: a.Cleaning.Clean, Counts: a.Result.Counts()},
	}
	response.Draft = isDraft(a.path)
	response.Ours = a.File.IsOurs()
	response.Plan = a.Cleaning.Plan
	// What is on disk, and what is only in this process. Edits are held until
	// they are saved, so a file can have unsaved edits and no sidecar yet, or
	// a sidecar from an earlier save and unsaved edits over it.
	response.Unsaved = state.pending.has(a.path) && !response.Draft
	_, response.Renamed = a.Cleaning.Names[gpxedit.FileNameKey]
	response.Translations = translatedAs(a, gpxedit.FileNameKey, a.File.Translations)
	response.Lang = langAs(a, gpxedit.FileNameKey, a.File.Lang)
	response.Undo, response.Redo = state.history.counts(a.path)
	if !response.Draft {
		if _, err := os.Stat(sidecar.PathFor(a.path)); err == nil || a.sidecarErr != nil {
			response.Clean.Sidecar = sidecar.PathFor(a.path)
		} else if response.Ours {
			if _, found, err := gpxfile.ReadState(a.path); err == nil && found {
				response.Clean.Embedded = true
			}
		}
	}
	if a.sidecarErr != nil {
		response.Clean.Error = a.sidecarErr.Error()
	}
	if response.Clean.Params.Edits == nil {
		response.Clean.Params.Edits = []clean.Edit{}
	}
	fillTrackGeometry(&response, a, distances, speeds)
	response.Pieces, response.Cuts, response.CutCandidates = segments(a)
	response.Fills, response.Added = fills(a, distances), len(a.Cleaning.Added)
	if !stats.Start.IsZero() {
		response.Stats.Start, response.Stats.End = &stats.Start, &stats.End
	}
	bounds, view := stats.Bounds, geo.Empty()
	if len(line) > 0 {
		view = track.CoreBounds(line, track.DefaultCoreTrim)
	}
	response.Parts, bounds, view = parts(a, response.Distance, bounds, view)
	for _, part := range response.Parts {
		for _, point := range part.Points {
			response.Stats.InChina = response.Stats.InChina || gcj02.InChina(geo.LatLon{Lat: point[1], Lon: point[0]})
		}
	}
	if !bounds.IsEmpty() {
		response.Stats.Bounds = lonLatBox(bounds)
		response.Stats.View = lonLatBox(view)
	}
	return response
}

func fillTrackGeometry(response *trackJSON, a analysis, distances, speeds []float64) {
	source, line := a.Source, a.Line
	for i, stop := range a.Stops {
		response.Stops[i] = stopJSON{
			First:     a.Index[stop.First],
			Anchor:    a.Index[stop.Anchor(line)],
			Last:      a.Index[stop.Last],
			Center:    [2]float64{stop.Center.Lon, stop.Center.Lat},
			Arrival:   stop.Arrival.UnixMilli(),
			Departure: stop.Departure.UnixMilli(),
			Duration:  stop.Duration().Seconds(),
		}
	}
	// Every source point, removed ones included, so indices stay those of the file.
	for i, sample := range source {
		response.Stats.InChina = response.Stats.InChina || gcj02.InChina(sample.LatLon)
		response.Points[i] = [2]float64{sample.Lon, sample.Lat}
		response.Segments[i] = sample.Segment
		if !sample.Time.IsZero() {
			millis := sample.Time.UnixMilli()
			response.Time[i] = &millis
		}
	}
	if response.Clean.Counts.Moved > 0 {
		response.Original = make([][2]float64, len(source))
		copy(response.Original, response.Points)
	}
	next := 0 // the next kept point
	for i := range source {
		if next < len(a.Index) && a.Index[next] == i {
			k := next
			next++
			sample := line[k]
			response.Points[i] = [2]float64{sample.Lon, sample.Lat}
			// The kept line's segments: a broken range starts a new one.
			response.Segments[i] = sample.Segment
			response.Distance[i] = distances[k]
			if sample.HasElevation {
				response.Elevation[i] = &line[k].Elevation
			}
			if !math.IsNaN(speeds[k]) {
				response.Speed[i] = &speeds[k]
			}
			continue
		}
		if next > 0 {
			response.Distance[i] = distances[next-1]
			response.Segments[i] = line[next-1].Segment
		} else {
			response.Segments[i] = 0
		}
	}
}

// parts lists a file's tracks, routes and waypoints, growing the file's boxes
// to hold the routes and waypoints too.
func parts(a analysis, distance []float64, bounds, view geo.Bounds) ([]partJSON, geo.Bounds, geo.Bounds) {
	list := []partJSON{}
	for i, trk := range a.File.Tracks {
		key := a.Keys.Tracks[i]
		part := partJSON{Key: key, Kind: "track", Name: named(a, key, trk.Name, "Track", nameIndex(key)), Translations: translatedAs(a, key, trk.Translations), Lang: langAs(a, key, trk.Lang), Type: typeAs(a, key, trk.Type)}
		if at, err := gpxedit.Locate(a.Keys, a.Layout, key); err == nil && at.Held >= 0 {
			part.Added = &addedJSON{Index: at.Held, From: a.Cleaning.Added[at.Held].From}
		}
		for _, seg := range trk.Segments {
			if len(seg.Points) > 0 {
				part.Segments++
			}
		}
		// The track's points in the composed line, fills included.
		first, last, box := -1, -1, geo.Empty()
		for k, sample := range a.Source {
			if sample.Track == i {
				if first < 0 {
					first = k
				}
				last = k
				box = box.Extend(sample.LatLon)
			}
		}
		if first < 0 {
			continue
		}
		part.First, part.Last = first, last
		filters := a.Cleaning.TrackFilters(first)
		part.Clean = &filters
		part.Distance = distance[part.Last] - distance[part.First]
		part.Bounds = lonLatBox(box)
		list = append(list, part)
	}
	for i, rte := range a.File.Routes {
		key := a.Keys.Routes[i]
		part := partJSON{Key: key, Kind: "route", Name: named(a, key, rte.Name, "Route", nameIndex(key)), Translations: translatedAs(a, key, rte.Translations), Lang: langAs(a, key, rte.Lang)}
		if copied := nameIndex(key) - a.Layout.Routes; copied >= 0 && copied < len(a.Cleaning.Routes) {
			part.Added = &addedJSON{Index: copied, From: a.Cleaning.Routes[copied].From}
		}
		path, box := make([]geo.LatLon, len(rte.Points)), geo.Empty()
		for j, pt := range rte.Points {
			path[j] = pt.LatLon
			box = box.Extend(pt.LatLon)
			part.Points = append(part.Points, [2]float64{pt.Lon, pt.Lat})
		}
		if len(path) == 0 {
			continue
		}
		part.Distance = geo.PathLength(path)
		part.Bounds = lonLatBox(box)
		bounds, view = extend(bounds, box), extend(view, box)
		list = append(list, part)
	}
	for i, wpt := range a.File.Waypoints {
		key := a.Keys.Waypoints[i]
		part := partJSON{
			Key:          key,
			Kind:         "waypoint",
			Name:         named(a, key, wpt.Name, "Waypoint", nameIndex(key)),
			Translations: translatedAs(a, key, wpt.Translations),
			Lang:         langAs(a, key, wpt.Lang),
			Points:       [][2]float64{{wpt.Lon, wpt.Lat}},
		}
		shown := waypointPhotos(a, key, wpt)
		part.Description, part.Photos = shown.Description, shown.Photos
		if copied := nameIndex(key) - a.Layout.Waypoints; copied >= 0 && copied < len(a.Cleaning.Waypoints) {
			if from := a.Cleaning.Waypoints[copied].From; from != "" {
				part.Added = &addedJSON{Index: copied, From: from}
			}
		}
		if wpt.HasElevation {
			elevation := wpt.Elevation
			part.Elevation = &elevation
		}
		if !wpt.Time.IsZero() {
			millis := wpt.Time.UnixMilli()
			part.Time = &millis
		}
		box := geo.Empty().Extend(wpt.LatLon)
		part.Bounds = lonLatBox(box)
		bounds, view = extend(bounds, box), extend(view, box)
		list = append(list, part)
	}
	return list, bounds, view
}

// named is a part's name as the page shows it: the name the sidecar gives it,
// else the file's own, else the kind and its number.
func named(a analysis, key, name, kind string, index int) string {
	if renamed, ok := a.Cleaning.Names[key]; ok {
		return orNumbered(renamed, kind, index)
	}
	return orNumbered(name, kind, index)
}

// translatedAs is a part's name in other languages as the page shows it: the
// translations held for it, else its own. Held ones replace all of its own.
func translatedAs(a analysis, key string, own map[string]string) map[string]string {
	if held, ok := a.Cleaning.Translations[key]; ok {
		return held
	}
	return own
}

// langAs is the language of a part's name as the page shows it: the one held
// for it, else its own.
func langAs(a analysis, key, own string) string {
	if held, ok := a.Cleaning.Langs[key]; ok {
		return held
	}
	return own
}

// typeAs is a track's <type> as the page shows it: the one held for it, else
// its own.
func typeAs(a analysis, key, own string) string {
	if held, ok := a.Cleaning.Types[key]; ok {
		return held
	}
	return own
}

// nameLangOf is the language a part's name is in: its own, else the file's.
// A part copied to another file takes it as its own, since that file's
// default may be another.
func nameLangOf(a analysis, key, own string) string {
	if lang := langAs(a, key, own); lang != "" {
		return lang
	}
	return langAs(a, gpxedit.FileNameKey, a.File.Lang)
}

func orNumbered(name, kind string, index int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("%s %d", kind, index+1)
}

func extend(b, by geo.Bounds) geo.Bounds {
	if by.IsEmpty() {
		return b
	}
	return b.Extend(by.Min).Extend(by.Max)
}

// saveClean records a file's cleaning in its sidecar: the edits, and the
// filters of the track whose first point is first — or of every track
// without its own, when first is left out. Settings the body leaves out keep
// their defaults; a cleaning that does nothing removes the sidecar.
func (a api) saveClean(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path  string          `json:"path"`
		First *int            `json:"first"`
		Clean json.RawMessage `json:"clean"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if err := a.checkGPX(body.Path); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	params := clean.Defaults()
	if len(body.Clean) > 0 {
		if err := json.Unmarshal(body.Clean, &params); err != nil {
			webui.WriteError(w, http.StatusBadRequest, fmt.Errorf("clean: %w", err))
			return
		}
	}
	params = params.Normalize()
	if err := validClean(params); err != nil {
		webui.WriteError(w, http.StatusBadRequest, err)
		return
	}
	// Keep what else the sidecar records, such as the cuts.
	file, _, err := a.loadSidecar(body.Path)
	if err != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, err)
		return
	}
	if body.First != nil {
		file.Clean.Edits = params.Edits
		file.SetTrack(*body.First, params.Filters)
	} else {
		file.Clean = params
	}
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// validClean refuses settings no filter can run with.
func validClean(p clean.Params) error {
	positive := map[string]float64{
		"spikes.maxSpeed": p.Spikes.MaxSpeed, "spikes.maxAcceleration": p.Spikes.MaxAcceleration,
		"spikes.minJump": p.Spikes.MinJump, "drift.threshold": p.Drift.Threshold,
		"drift.minDeviation": p.Drift.MinDeviation, "smooth.positionSigma": p.Smooth.PositionSigma,
		"smooth.acceleration": p.Smooth.Acceleration, "smooth.maxGap": p.Smooth.MaxGap,
		"stops.distance": p.Stops.Distance, "stops.duration": p.Stops.Duration,
	}
	for name, value := range positive {
		if !(value > 0) || math.IsInf(value, 0) {
			return fmt.Errorf("%s must be a positive number", name)
		}
	}
	if !(p.Spikes.TurnAngle > 0 && p.Spikes.TurnAngle <= 180) {
		return errors.New("spikes.turnAngle must be between 0 and 180 degrees")
	}
	if p.Drift.HalfWindow < 1 || p.Drift.HalfWindow > 1000 {
		return errors.New("drift.halfWindow must be between 1 and 1000")
	}
	for _, edit := range p.Edits {
		switch edit.Kind {
		case clean.EditLasso:
			for _, i := range edit.Points {
				if i < 0 {
					return errors.New("a lasso edit holds a negative index")
				}
			}
		case clean.EditRange, clean.EditStop:
			if edit.First < 0 || edit.Last < edit.First {
				return errors.New("a range edit needs 0 ≤ first ≤ last")
			}
		default:
			return fmt.Errorf("unknown edit kind %q", edit.Kind)
		}
	}
	return nil
}

// toGCJ02 moves a track's drawn positions onto GCJ-02 maps.
func toGCJ02(response *trackJSON) {
	convert := func(lonLat [2]float64) [2]float64 {
		p := gcj02.FromWGS84(geo.LatLon{Lat: lonLat[1], Lon: lonLat[0]})
		return [2]float64{p.Lon, p.Lat}
	}
	for i, point := range response.Points {
		response.Points[i] = convert(point)
	}
	for i, point := range response.Original {
		response.Original[i] = convert(point)
	}
	for i := range response.Stops {
		response.Stops[i].Center = convert(response.Stops[i].Center)
	}
	for i := range response.Parts {
		part := &response.Parts[i]
		for j, point := range part.Points {
			part.Points[j] = convert(point)
		}
		part.Bounds[0], part.Bounds[1] = convert(part.Bounds[0]), convert(part.Bounds[1])
	}
	for _, box := range []*[2][2]float64{&response.Stats.Bounds, &response.Stats.View} {
		box[0], box[1] = convert(box[0]), convert(box[1])
	}
	response.Coordinates = systemGCJ02
}

// reveal shows a file or folder in this machine's file manager. Only a browser
// on this machine may ask: from anywhere else it would open windows on a
// screen the asker cannot see.
func (a api) reveal(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		webui.WriteError(w, http.StatusForbidden, errors.New("only a browser on this machine can open its file manager"))
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		webui.WriteError(w, http.StatusBadRequest, errors.New("path is required"))
		return
	}
	if _, err := os.Stat(body.Path); err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	reveal := a.settings.Reveal
	if reveal == nil {
		reveal = desktop.Reveal
	}
	if err := reveal(body.Path); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// isLocal reports whether a request comes from this machine: from loopback, or
// from one of this machine's own addresses, as when the page is opened at the
// LAN URL on the machine serving it.
func isLocal(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		if network, ok := addr.(*net.IPNet); ok && network.IP.Equal(ip) {
			return true
		}
	}
	return false
}

func lonLatBox(b geo.Bounds) [2][2]float64 {
	return [2][2]float64{{b.Min.Lon, b.Min.Lat}, {b.Max.Lon, b.Max.Lat}}
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, errNotGPX):
		return http.StatusBadRequest
	case errors.Is(err, gpxedit.ErrNoSuchPart):
		return http.StatusNotFound
	case errors.Is(err, os.ErrNotExist):
		return http.StatusNotFound
	case errors.Is(err, os.ErrPermission):
		return http.StatusForbidden
	}
	return http.StatusUnprocessableEntity
}
