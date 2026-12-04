package gpxedit

import (
	"fmt"

	"dgs-toolbox/internal/geo/clean"
	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"dgs-toolbox/internal/geo/stops"
	"dgs-toolbox/internal/geo/track"
)

// Analysis holds the composed GPX and the cleaned line derived from it.
type Analysis struct {
	File      *gpxfile.File
	Keys      PartKeys
	Layout    PartCounts
	Source    track.Line
	Cleaning  sidecar.File
	Result    clean.Result
	Line      track.Line
	Index     []int
	Distances []float64
	Stats     track.Stats
	Stops     []stops.Stop
	Params    stops.Params
}

// Analyse composes the file and its edits. If a fill is invalid it returns
// the usable uncleaned analysis with the error describing the rejected fill.
func Analyse(onDisk *gpxfile.File, cleaning sidecar.File, params stops.Params) (Analysis, error) {
	file, keys, layout := Lay(onDisk, cleaning)
	// The tracks added here follow the file's own, and then every track is
	// put in the order the page gave: the points are laid in that order, so
	// the point indices the sidecar keeps count them so.
	withAdded := *file
	withAdded.Tracks = append(append([]gpxfile.Track{}, file.Tracks...), AddedTracks(cleaning.Added)...)
	for i := range cleaning.Added {
		keys.Tracks = append(keys.Tracks, fmt.Sprintf("t%d", layout.Tracks+i))
	}
	withAdded.Tracks, keys.Tracks = Ordered(cleaning.Order["t"], withAdded.Tracks, keys.Tracks)
	composed, err := compose.Build(&withAdded, nil, cleaning.Fills)
	if err != nil {
		cleaning = sidecar.File{Version: sidecar.Version, Clean: clean.Defaults()}
		composed, _ = compose.Build(&withAdded, nil, nil)
	}
	source := composed.Line
	spans := make([][2]int, len(cleaning.Fills))
	for i, fill := range cleaning.Fills {
		spans[i] = [2]int{fill.First, fill.Last}
	}
	result := clean.RunTracks(source, cleaning.Clean, cleaning.Tracks, clean.Composed{Filled: composed.Filled, Replaced: composed.Replaced, Spans: spans})
	line, index := result.Kept(source)
	distances := track.Distances(line)
	return Analysis{
		File:      &withAdded,
		Keys:      keys,
		Layout:    layout,
		Source:    source,
		Cleaning:  cleaning,
		Result:    result,
		Line:      line,
		Index:     index,
		Distances: distances,
		Stats:     track.Summarise(line, distances),
		Stops:     stops.Detect(line, params),
		Params:    params,
	}, err
}
