package gpxedit

import (
	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"errors"
	"fmt"
	"strconv"
)

// PartKeys names each part of a file, in file order.
type PartKeys struct {
	Tracks    []string
	Routes    []string
	Waypoints []string
}

// PartCounts is how many parts of each kind a file holds.
type PartCounts struct {
	Tracks    int
	Routes    int
	Waypoints int
}

// Lay lays what is held beside a GPX over the file on Disk: the parts deleted
// but not saved yet are taken out, a waypoint that was moved is at its new
// position, and the routes and waypoints copied into the file follow its own.
// It answers the file as the page sees it, the key of each of its parts, and
// what the file on disk holds.
func Lay(onDisk *gpxfile.File, held sidecar.File) (*gpxfile.File, PartKeys, PartCounts) {
	file := *onDisk
	layout := PartCounts{Tracks: len(onDisk.Tracks), Routes: len(onDisk.Routes), Waypoints: len(onDisk.Waypoints)}
	deleted := map[string]bool{}
	for _, key := range held.Deleted {
		deleted[key] = true
	}
	var keys PartKeys
	file.Tracks = nil
	for i, trk := range onDisk.Tracks {
		key := fmt.Sprintf("t%d", i)
		if deleted[key] {
			continue
		}
		file.Tracks = append(file.Tracks, trk)
		keys.Tracks = append(keys.Tracks, key)
	}
	file.Routes = nil
	for i, rte := range onDisk.Routes {
		key := fmt.Sprintf("r%d", i)
		if deleted[key] {
			continue
		}
		file.Routes = append(file.Routes, rte)
		keys.Routes = append(keys.Routes, key)
	}
	for i, route := range held.Routes {
		file.Routes = append(file.Routes, route.GPX())
		keys.Routes = append(keys.Routes, fmt.Sprintf("r%d", layout.Routes+i))
	}
	file.Waypoints = nil
	for i, wpt := range onDisk.Waypoints {
		key := fmt.Sprintf("w%d", i)
		if deleted[key] {
			continue
		}
		if at, ok := held.Moved[key]; ok {
			wpt.LatLon = geo.LatLon{Lat: at[1], Lon: at[0]}
		}
		file.Waypoints = append(file.Waypoints, wpt)
		keys.Waypoints = append(keys.Waypoints, key)
	}
	for i, waypoint := range held.Waypoints {
		key := fmt.Sprintf("w%d", layout.Waypoints+i)
		point := waypoint.Point()
		if at, ok := held.Moved[key]; ok {
			point.LatLon = geo.LatLon{Lat: at[1], Lon: at[0]}
		}
		file.Waypoints = append(file.Waypoints, point)
		keys.Waypoints = append(keys.Waypoints, key)
	}
	// Last, the routes and waypoints the page put in another order are put
	// there. Tracks are put in order with the tracks added here, by analyse.
	file.Routes, keys.Routes = Ordered(held.Order["r"], file.Routes, keys.Routes)
	file.Waypoints, keys.Waypoints = Ordered(held.Order["w"], file.Waypoints, keys.Waypoints)
	return &file, keys, layout
}

// Ordered puts parts and their keys in the order wanted. A key the file no
// longer holds is passed over, and a part the order does not name keeps its
// Place after the ones it does, so an order made before a part was added or
// deleted still reads.
func Ordered[T any](wanted []string, parts []T, keys []string) ([]T, []string) {
	if len(wanted) == 0 || len(parts) != len(keys) {
		return parts, keys
	}
	at := make(map[string]int, len(keys))
	for i, key := range keys {
		at[key] = i
	}
	taken := make([]bool, len(parts))
	outParts, outKeys := make([]T, 0, len(parts)), make([]string, 0, len(keys))
	for _, key := range wanted {
		i, ok := at[key]
		if !ok || taken[i] {
			continue
		}
		taken[i] = true
		outParts = append(outParts, parts[i])
		outKeys = append(outKeys, keys[i])
	}
	for i := range parts {
		if taken[i] {
			continue
		}
		outParts = append(outParts, parts[i])
		outKeys = append(outKeys, keys[i])
	}
	return outParts, outKeys
}

// Place is where a part of a file is Held: in the GPX on disk, or beside it
// until the file is saved.
type Place struct {
	Kind byte // 't', 'r' or 'w'
	// shown is the part's Place in the file as the page sees it.
	Shown int
	// disk is its Place in the GPX on disk, or -1 when it is not there yet;
	// held is its Place among the tracks, routes or waypoints carried beside
	// the file, or -1 when the file itself holds it.
	Disk int
	Held int
}

var ErrNoSuchPart = errors.New("no such part; reload the page")

// Locate finds the part a key names.
func Locate(keysByKind PartKeys, counts PartCounts, key string) (Place, error) {
	kind, _, err := PartKey(key)
	if err != nil {
		return Place{}, err
	}
	keys, onDisk := keysByKind.Waypoints, counts.Waypoints
	switch kind {
	case 't':
		keys, onDisk = keysByKind.Tracks, counts.Tracks
	case 'r':
		keys, onDisk = keysByKind.Routes, counts.Routes
	}
	for i, name := range keys {
		if name != key {
			continue
		}
		found := Place{Kind: kind, Shown: i, Disk: -1, Held: -1}
		if index, err := IndexOf(key); err == nil && index < onDisk {
			found.Disk = index
		} else if err == nil {
			found.Held = index - onDisk
		}
		return found, nil
	}
	return Place{}, ErrNoSuchPart
}

func IndexOf(key string) (int, error) {
	_, index, err := PartKey(key)
	return index, err
}

// DropPartValue keeps metadata on its part when deleting an added part shifts later keys.
func DropPartValue[T any](values map[string]T, gone string) map[string]T {
	if len(values) == 0 {
		return nil
	}
	kind, index, _ := PartKey(gone)
	kept := make(map[string]T, len(values))
	for key, value := range values {
		if key == gone {
			continue
		}
		if other, at, err := PartKey(key); err == nil && other == kind && at > index {
			key = fmt.Sprintf("%c%d", kind, at-1)
		}
		kept[key] = value
	}
	return kept
}

// DropKey takes a part carried beside a file out of the orders kept for it.
// The parts carried after it are keyed one lower from now on, so their keys in
// the order are too.
func DropKey(order map[string][]string, key string, at Place, layout PartCounts) map[string][]string {
	letter := string(at.Kind)
	keys, ok := order[letter]
	if !ok {
		return order
	}
	onDisk := map[byte]int{'t': layout.Tracks, 'r': layout.Routes, 'w': layout.Waypoints}[at.Kind]
	gone := onDisk + at.Held
	var kept []string
	for _, one := range keys {
		index, err := IndexOf(one)
		switch {
		case one == key || err != nil:
			continue
		case index > gone:
			one = fmt.Sprintf("%s%d", letter, index-1)
		}
		kept = append(kept, one)
	}
	order[letter] = kept
	return order
}

const FileNameKey = "f"

// PartKey reads a part key: its kind ('t', 'r' or 'w') and its index.
func PartKey(key string) (byte, int, error) {
	invalid := errors.New(`the part is keyed "t0", "r0" or "w0"`)
	if len(key) < 2 || (key[0] != 't' && key[0] != 'r' && key[0] != 'w') {
		return 0, 0, invalid
	}
	index, err := strconv.Atoi(key[1:])
	if err != nil || index < 0 {
		return 0, 0, invalid
	}
	return key[0], index, nil
}
