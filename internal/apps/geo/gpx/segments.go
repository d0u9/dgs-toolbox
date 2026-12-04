package gpx

import (
	"dgs-toolbox/internal/webui"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/segment"
	"dgs-toolbox/internal/geo/stops"
)

type segmentJSON = segment.Description

func segments(a analysis) ([]segmentJSON, []int, []int) {
	return segment.Describe(a.Line, a.Index, a.Distances, a.segmentParams(), a.Stops)
}

func (a analysis) segmentParams() segment.Params { return a.Cleaning.Segments }

func (a analysis) keptAt(source int) int { return segment.KeptAt(a.Index, source) }

// saveSegments records a track's cuts and segment names in its sidecar.
func (a api) saveSegments(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path  string         `json:"path"`
		Cuts  []int          `json:"cuts"`
		Names []segment.Name `json:"names"`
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
	names := []segment.Name{}
	for _, name := range body.Names {
		if name.Name = strings.TrimSpace(name.Name); name.Name != "" {
			names = append(names, name)
		}
	}
	file.Segments = segment.Params{Cuts: segment.Clean(body.Cuts, 1<<31-1), Names: names}
	if len(file.Segments.Cuts) == 0 {
		file.Segments.Cuts = nil
	}
	if len(file.Segments.Names) == 0 {
		file.Segments.Names = nil
	}
	if err := a.saveSidecar(body.Path, file); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// writeSegments writes chosen segments of a track, as they are after
// cleaning, one <trk> each: added to another GPX file — recorded in its
// sidecar until that file is saved as a new one — or into a new file. No
// existing GPX is written.
func (a api) writeSegments(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path     string `json:"path"`
		Segments []struct {
			First int    `json:"first"`
			Last  int    `json:"last"`
			Name  string `json:"name"`
		} `json:"segments"`
		Target struct {
			Mode  string `json:"mode"` // "add" or "create"
			Path  string `json:"path"`
			Merge bool   `json:"merge"`
			Name  string `json:"name"`
		} `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		webui.WriteError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if len(body.Segments) == 0 {
		webui.WriteError(w, http.StatusBadRequest, errors.New("choose at least one segment"))
		return
	}
	if body.Target.Merge && strings.TrimSpace(body.Target.Name) == "" {
		webui.WriteError(w, http.StatusBadRequest, errors.New("name the merged track"))
		return
	}
	target, err := filepath.Abs(body.Target.Path)
	if isDraft(body.Target.Path) && body.Target.Mode == "add" {
		target = body.Target.Path
	}
	if err != nil || !namedGPX(target) {
		webui.WriteError(w, http.StatusBadRequest, errors.New("the target must be a named .gpx file"))
		return
	}
	source := body.Path
	if !isDraft(source) {
		source, _ = filepath.Abs(body.Path)
	}
	if sameFile(source, target) && body.Target.Mode != "add" {
		webui.WriteError(w, http.StatusBadRequest, errors.New("the source GPX is never written; choose another file"))
		return
	}
	result, err := a.analyse(body.Path, stops.Defaults()) // stops do not change the segments written
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	if sameFile(source, target) {
		if !isDraft(source) && !result.File.IsOurs() {
			webui.WriteError(w, http.StatusBadRequest, errors.New("only a GPX dgs created can add a segment to itself"))
			return
		}
		// Use the source spelling for pending edits even if the target was
		// reached through another path to the same file.
		target = source
	}
	if result.sidecarErr != nil {
		webui.WriteError(w, http.StatusUnprocessableEntity, result.sidecarErr)
		return
	}
	list, _, _ := segments(result)
	var tracks []gpxfile.Track
	var ranges []segment.Range
	for _, wanted := range body.Segments {
		found := false
		for _, s := range list {
			if s.First == wanted.First && s.Last == wanted.Last {
				found = true
			}
		}
		if !found {
			webui.WriteError(w, http.StatusConflict, fmt.Errorf("segment %d–%d is not one of the track's segments; reload the page", wanted.First, wanted.Last))
			return
		}
		if body.Target.Merge {
			ranges = append(ranges, segment.Range{First: wanted.First, Last: wanted.Last})
		} else {
			tracks = append(tracks, result.trackOf(wanted.First, wanted.Last, strings.TrimSpace(wanted.Name)))
		}
	}
	if body.Target.Merge {
		merged := gpxfile.Track{Name: strings.TrimSpace(body.Target.Name)}
		for i, span := range segment.Merge(ranges) {
			part := result.trackOf(span.First, span.Last, "")
			merged.Segments = append(merged.Segments, part.Segments...)
			// The merged track has the parts' type when they all have one.
			if i == 0 {
				merged.Type = part.Type
			} else if part.Type != merged.Type {
				merged.Type = ""
			}
		}
		tracks = []gpxfile.Track{merged}
	}
	switch body.Target.Mode {
	case "add":
		err = a.addTracks(target, source, tracks)
	case "create":
		if _, statErr := os.Stat(filepath.Dir(target)); statErr != nil {
			webui.WriteError(w, statusFor(statErr), fmt.Errorf("folder %s: %w", filepath.Dir(target), statErr))
			return
		}
		err = gpxfile.Create(target, strings.TrimSuffix(filepath.Base(target), filepath.Ext(target)), tracks)
	default:
		webui.WriteError(w, http.StatusBadRequest, errors.New(`target mode must be "add" or "create"`))
		return
	}
	switch {
	case errors.Is(err, gpxfile.ErrExists):
		webui.WriteError(w, http.StatusConflict, err)
	case err != nil:
		webui.WriteError(w, statusFor(err), err)
	default:
		webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target, "tracks": len(tracks)})
	}
}

// trackOf is the kept points of source points first to last as a GPX track,
// at their cleaned positions, a <trkseg> per recorded segment. Filled points
// keep their <src>.
func (a analysis) trackOf(first, last int, name string) gpxfile.Track {
	trk := gpxfile.Track{Name: name}
	// The points are of one track, whose type they keep.
	if first >= 0 && first < len(a.Source) {
		if i := a.Source[first].Track; i >= 0 && i < len(a.File.Tracks) {
			trk.Type = typeAs(a, a.Keys.Tracks[i], a.File.Tracks[i].Type)
		}
	}
	if len(a.Line) == 0 {
		return trk
	}
	current := -1
	for k := a.keptAt(first); k < len(a.Line) && a.Index[k] <= last; k++ {
		sample := a.Line[k]
		if sample.Segment != current {
			trk.Segments = append(trk.Segments, gpxfile.Segment{})
			current = sample.Segment
		}
		seg := &trk.Segments[len(trk.Segments)-1]
		seg.Points = append(seg.Points, gpxfile.Point{
			LatLon:        sample.LatLon,
			Elevation:     sample.Elevation,
			HasElevation:  sample.HasElevation,
			Time:          sample.Time,
			HDOP:          sample.HDOP,
			HasHDOP:       sample.HasHDOP,
			Satellites:    sample.Satellites,
			HasSatellites: sample.HasSatellites,
			Source:        sample.Source,
		})
	}
	return trk
}

func sameFile(a, b string) bool {
	if a == b {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}
