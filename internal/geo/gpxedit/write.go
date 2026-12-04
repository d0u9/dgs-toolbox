package gpxedit

import (
	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"fmt"
	"sort"
)

// WriteParts takes what was done to the parts of a GPX dgs wrote into the file
// itself: the names given here, the waypoints put somewhere else, the parts
// deleted, and the tracks, routes and waypoints copied into it. It answers
// what is left to keep beside the file — the cleaning, the cuts and the fills,
// whose point indices the file's own order keeps.
//
// The order matters. Names and moves are written while the file still holds
// every part a key counts; the deletions follow, from the last part to the
// first, so an earlier index still names what it named; the parts copied in
// are appended after the file's own; and last every kind is put in the order
// the page gave. The point indices kept beside the file already count the
// tracks in that order, so once the file holds them so, no index moves.
func WriteParts(path, dir string, onDisk *gpxfile.File, held sidecar.File) (sidecar.File, error) {
	if len(held.Names) == 0 && len(held.Translations) == 0 && len(held.Langs) == 0 && len(held.Types) == 0 && len(held.Moved) == 0 && len(held.Deleted) == 0 && len(held.Order) == 0 &&
		len(held.Added) == 0 && len(held.Routes) == 0 && len(held.Waypoints) == 0 && len(held.Photos) == 0 {
		return held, nil
	}
	layout := PartCounts{Tracks: len(onDisk.Tracks), Routes: len(onDisk.Routes), Waypoints: len(onDisk.Waypoints)}
	counts := map[byte]int{'t': layout.Tracks, 'r': layout.Routes, 'w': layout.Waypoints}
	parts := map[byte]gpxfile.Part{'t': gpxfile.PartTrack, 'r': gpxfile.PartRoute, 'w': gpxfile.PartWaypoint}
	deleted := map[string]bool{}
	for _, key := range held.Deleted {
		deleted[key] = true
	}
	if err := writeNames(path, onDisk, held, counts, parts, deleted); err != nil {
		return held, err
	}
	if err := writeDetails(path, dir, onDisk, held, counts, deleted); err != nil {
		return held, err
	}
	if err := writeDeletions(path, counts, parts, deleted); err != nil {
		return held, err
	}
	if err := writeCopies(path, dir, held, counts); err != nil {
		return held, err
	}
	if err := writeOrder(path, held, layout, deleted); err != nil {
		return held, err
	}
	// Everything above is in the file now, under the names the page gave it,
	// so nothing of it is kept beside the file.
	held.Names, held.Translations, held.Langs, held.Types, held.Moved, held.Deleted, held.Order, held.Photos = nil, nil, nil, nil, nil, nil, nil, nil
	held.Added, held.Routes, held.Waypoints = nil, nil, nil
	return held, nil
}

func writeNames(path string, onDisk *gpxfile.File, held sidecar.File, counts map[byte]int, parts map[byte]gpxfile.Part, deleted map[string]bool) error {
	if name, ok := held.Names[FileNameKey]; ok {
		if err := gpxfile.SetName(path, name); err != nil {
			return err
		}
	}
	// The names of the parts the file already holds.
	for key, name := range held.Names {
		kind, index, err := PartKey(key)
		if err != nil || index >= counts[kind] || deleted[key] {
			continue
		}
		if err := gpxfile.RenamePart(path, parts[kind], index, name); err != nil {
			return err
		}
	}
	// The languages and translations of names, each part's both together,
	// what is not held kept as the file has it.
	renamed := map[string]bool{}
	for key := range held.Translations {
		renamed[key] = true
	}
	for key := range held.Langs {
		renamed[key] = true
	}
	for key := range renamed {
		part, index := gpxfile.PartFile, 0
		lang, names := onDisk.Lang, onDisk.Translations
		if key != FileNameKey {
			kind, at, err := PartKey(key)
			if err != nil || at >= counts[kind] || deleted[key] {
				continue
			}
			part, index = parts[kind], at
			switch kind {
			case 't':
				lang, names = onDisk.Tracks[at].Lang, onDisk.Tracks[at].Translations
			case 'r':
				lang, names = onDisk.Routes[at].Lang, onDisk.Routes[at].Translations
			default:
				lang, names = onDisk.Waypoints[at].Lang, onDisk.Waypoints[at].Translations
			}
		}
		if given, ok := held.Langs[key]; ok {
			lang = given
		}
		if given, ok := held.Translations[key]; ok {
			names = given
		}
		if err := gpxfile.SetTranslations(path, part, index, lang, names); err != nil {
			return err
		}
	}
	return nil
}

func writeDetails(path, dir string, onDisk *gpxfile.File, held sidecar.File, counts map[byte]int, deleted map[string]bool) error {
	for key, kind := range held.Types {
		letter, index, err := PartKey(key)
		if err != nil || letter != 't' || index >= counts['t'] || deleted[key] {
			continue
		}
		if err := gpxfile.SetTrackType(path, index, kind); err != nil {
			return err
		}
	}
	for key, at := range held.Moved {
		kind, index, err := PartKey(key)
		if err != nil || kind != 'w' || index >= counts['w'] || deleted[key] {
			continue
		}
		if err := gpxfile.MoveWaypoint(path, index, geo.LatLon{Lat: at[1], Lon: at[0]}); err != nil {
			return err
		}
	}
	for key, photos := range held.Photos {
		kind, index, err := PartKey(key)
		if err != nil || kind != 'w' || index >= counts['w'] || deleted[key] {
			continue
		}
		others, _ := SplitLinks(onDisk.Waypoints[index].Links, dir)
		if err := gpxfile.SetWaypointLinks(path, index, photos.Description, PhotoLinks(others, photos.Photos, dir)); err != nil {
			return err
		}
	}
	return nil
}

func writeDeletions(path string, counts map[byte]int, parts map[byte]gpxfile.Part, deleted map[string]bool) error {
	// The deletions, last part first.
	for _, kind := range []byte{'t', 'r', 'w'} {
		var indices []int
		for key := range deleted {
			if at, index, err := PartKey(key); err == nil && at == kind && index < counts[kind] {
				indices = append(indices, index)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(indices)))
		for _, index := range indices {
			if err := gpxfile.RemovePart(path, parts[kind], index); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeCopies(path, dir string, held sidecar.File, counts map[byte]int) error {
	// The parts copied in, in the order they were Lay over the file, each
	// under the name the page gave it.
	named := func(kind byte, index int, name string) string {
		if given, ok := held.Names[fmt.Sprintf("%c%d", kind, counts[kind]+index)]; ok {
			return given
		}
		return name
	}
	langOf := func(kind byte, index int, lang string) string {
		if given, ok := held.Langs[fmt.Sprintf("%c%d", kind, counts[kind]+index)]; ok {
			return given
		}
		return lang
	}
	translated := func(kind byte, index int, names map[string]string) map[string]string {
		if given, ok := held.Translations[fmt.Sprintf("%c%d", kind, counts[kind]+index)]; ok {
			return given
		}
		return names
	}
	for i, route := range held.Routes {
		written := route.GPX()
		written.Name = named('r', i, written.Name)
		written.Translations = translated('r', i, written.Translations)
		written.Lang = langOf('r', i, written.Lang)
		if err := gpxfile.AddRoute(path, written); err != nil {
			return err
		}
	}
	for i, waypoint := range held.Waypoints {
		written := waypoint.Point()
		written.Name = named('w', i, written.Name)
		written.Translations = translated('w', i, written.Translations)
		written.Lang = langOf('w', i, written.Lang)
		if photos, ok := held.Photos[fmt.Sprintf("w%d", counts['w']+i)]; ok {
			written.Description, written.Links = photos.Description, PhotoLinks(nil, photos.Photos, dir)
		}
		if err := gpxfile.AddWaypoint(path, written); err != nil {
			return err
		}
	}
	tracks := AddedTracks(held.Added)
	for i := range tracks {
		tracks[i].Name = named('t', i, tracks[i].Name)
		tracks[i].Translations = translated('t', i, tracks[i].Translations)
		tracks[i].Lang = langOf('t', i, tracks[i].Lang)
		if given, ok := held.Types[fmt.Sprintf("t%d", counts['t']+i)]; ok {
			tracks[i].Type = given
		}
	}
	if len(tracks) > 0 {
		if err := gpxfile.Append(path, tracks); err != nil {
			return err
		}
	}
	return nil
}

func writeOrder(path string, held sidecar.File, layout PartCounts, deleted map[string]bool) error {
	// The file now holds every part, in its own order: the parts it had, then
	// the ones copied in. What the page put in another order is put there in
	// the file itself, so the order is in the GPX and nothing keeps it beside.
	for _, kind := range []struct {
		letter byte
		part   gpxfile.Part
		onDisk int
		copied int
	}{
		{'t', gpxfile.PartTrack, layout.Tracks, len(held.Added)},
		{'r', gpxfile.PartRoute, layout.Routes, len(held.Routes)},
		{'w', gpxfile.PartWaypoint, layout.Waypoints, len(held.Waypoints)},
	} {
		wanted := held.Order[string(kind.letter)]
		if len(wanted) == 0 {
			continue
		}
		// The keys of the parts the file holds now, in the file's own order.
		var inFile []string
		for i := 0; i < kind.onDisk+kind.copied; i++ {
			key := fmt.Sprintf("%c%d", kind.letter, i)
			if i < kind.onDisk && deleted[key] {
				continue
			}
			inFile = append(inFile, key)
		}
		at := map[string]int{}
		for i, key := range inFile {
			at[key] = i
		}
		order, taken := make([]int, 0, len(inFile)), make([]bool, len(inFile))
		for _, key := range wanted {
			if i, ok := at[key]; ok && !taken[i] {
				taken[i] = true
				order = append(order, i)
			}
		}
		for i := range inFile {
			if !taken[i] {
				order = append(order, i)
			}
		}
		if err := gpxfile.ReorderParts(path, kind.part, order); err != nil {
			return err
		}
	}
	return nil
}
func AddedTracks(added []compose.Added) []gpxfile.Track {
	tracks := make([]gpxfile.Track, len(added))
	for i, track := range added {
		tracks[i] = track.Track()
	}
	return tracks
}
