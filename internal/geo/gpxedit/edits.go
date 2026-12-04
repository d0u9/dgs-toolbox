package gpxedit

import (
	"errors"

	"dgs-toolbox/internal/geo/sidecar"
)

// DeletePart records the removal without changing the supplied analysis.
func (a Analysis) DeletePart(key string, at Place) (sidecar.File, error) {
	file := a.Cleaning.Clone()
	switch {
	// A track added from another file, or a route or waypoint copied in, is
	// not in the GPX yet: it goes from what is held beside it.
	case at.Held >= 0:
		switch at.Kind {
		case 't':
			if first, last, ok := a.TrackRange(at.Shown); ok {
				file.Delete(first, last)
			}
			file.Added = append(file.Added[:at.Held:at.Held], file.Added[at.Held+1:]...)
		case 'r':
			file.Routes = append(file.Routes[:at.Held:at.Held], file.Routes[at.Held+1:]...)
		default:
			file.Waypoints = append(file.Waypoints[:at.Held:at.Held], file.Waypoints[at.Held+1:]...)
		}
		file.Order = DropKey(file.Order, key, at, a.Layout)
	// The GPX itself holds it. Only a GPX dgs wrote is written to.
	case a.File.IsOurs():
		if at.Kind == 't' {
			if first, last, ok := a.TrackRange(at.Shown); ok {
				file.Delete(first, last)
			}
		}
		file.Deleted = append(file.Deleted, key)
	default:
		return sidecar.File{}, errors.New("this GPX was not written by dgs, so nothing is taken out of it; only a track added here can be taken out again")
	}
	if at.Held >= 0 {
		file.Names = DropPartValue(file.Names, key)
		file.Translations = DropPartValue(file.Translations, key)
		file.Langs = DropPartValue(file.Langs, key)
		file.Types = DropPartValue(file.Types, key)
		file.Moved = DropPartValue(file.Moved, key)
		file.Photos = DropPartValue(file.Photos, key)
	} else {
		delete(file.Names, key)
		delete(file.Translations, key)
		delete(file.Langs, key)
		delete(file.Types, key)
		delete(file.Moved, key)
		delete(file.Photos, key)
	}
	if len(file.Names) == 0 {
		file.Names = nil
	}
	if len(file.Moved) == 0 {
		file.Moved = nil
	}
	if len(file.Translations) == 0 {
		file.Translations = nil
	}
	if len(file.Langs) == 0 {
		file.Langs = nil
	}
	if len(file.Types) == 0 {
		file.Types = nil
	}
	return file, nil
}

// MoveWaypoint records an already validated position for the located waypoint.
func (a Analysis) MoveWaypoint(key string, at Place, lon, lat float64) sidecar.File {
	file := a.Cleaning.Clone()
	// A waypoint held beside the file is moved where it is held; one the GPX
	// holds is moved when the edit is saved.
	if at.Held >= 0 {
		file.Waypoints[at.Held].Lon, file.Waypoints[at.Held].Lat = lon, lat
	} else {
		if file.Moved == nil {
			file.Moved = map[string][2]float64{}
		}
		file.Moved[key] = [2]float64{lon, lat}
	}
	return file
}

// OrderParts validates a permutation and remaps any associated track edits.
func (a Analysis) OrderParts(letter string, keys []string) (sidecar.File, error) {
	shown := a.Keys.Waypoints
	switch letter {
	case "t":
		shown = a.Keys.Tracks
	case "r":
		shown = a.Keys.Routes
	}
	if len(keys) != len(shown) {
		return sidecar.File{}, ErrNoSuchPart
	}
	held := map[string]bool{}
	for _, key := range shown {
		held[key] = true
	}
	for _, key := range keys {
		if !held[key] {
			return sidecar.File{}, ErrNoSuchPart
		}
		delete(held, key)
	}
	file := a.Cleaning.Clone()
	if file.Order == nil {
		file.Order = map[string][]string{}
	}
	file.Order[letter] = keys
	// A track's points go with it, and so the edits on them: every point
	// index the sidecar keeps is moved to where its point now lies.
	if letter == "t" {
		shownAt := map[string]int{}
		for i, key := range shown {
			shownAt[key] = i
		}
		var runs [][2]int
		for _, key := range keys {
			if first, last, ok := a.TrackRange(shownAt[key]); ok {
				runs = append(runs, [2]int{first, last})
			}
		}
		file.Reorder(runs)
	}
	return file, nil
}

// TrackRange is the composed indices of one track's points.
func (a Analysis) TrackRange(index int) (first, last int, ok bool) {
	first, last = -1, -1
	for k, sample := range a.Source {
		if sample.Track == index {
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	return first, last, first >= 0
}
