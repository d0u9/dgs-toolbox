package segment

import (
	"dgs-toolbox/internal/geo/stops"
	"dgs-toolbox/internal/geo/track"
	"sort"
)

// Description is one segment of a track as the page lists it.
type Description struct {
	First    int     `json:"first"` // source point indices
	Last     int     `json:"last"`
	Name     string  `json:"name"` // as given; empty for the page to name
	Points   int     `json:"points"`
	Distance float64 `json:"distance"` // metres
	Start    *int64  `json:"start"`    // Unix milliseconds of the first timed point
	End      *int64  `json:"end"`
}

// segments divides what cleaning kept at the saved cuts. Cuts are kept as
// source indices; a cut on a point cleaning removed moves to the next kept one.
func Describe(line track.Line, indexes []int, distances []float64, params Params, stops []stops.Stop) ([]Description, []int, []int) {
	n := len(line)
	kept := make([]int, 0, len(params.Cuts))
	for _, cut := range params.Cuts {
		kept = append(kept, KeptAt(indexes, cut))
	}
	// Track boundaries are independent pieces, never a segment spanning tracks.
	var ranges []Range
	for first := 0; first < n; {
		last := first + 1
		for last < n && line[last].Track == line[first].Track {
			last++
		}
		var local []int
		for _, cut := range kept {
			if cut > first && cut < last-1 {
				local = append(local, cut-first)
			}
		}
		for _, r := range Split(last-first, local) {
			ranges = append(ranges, Range{First: first + r.First, Last: first + r.Last})
		}
		first = last
	}
	list := make([]Description, len(ranges))
	cuts := []int{}
	for i, r := range ranges {
		first, last := indexes[r.First], indexes[r.Last]
		s := Description{
			First:    first,
			Last:     last,
			Name:     NameOf(params.Names, first),
			Points:   r.Last - r.First + 1,
			Distance: distances[r.Last] - distances[r.First],
		}
		for k := r.First; k <= r.Last; k++ {
			if t := line[k].Time; !t.IsZero() {
				millis := t.UnixMilli()
				if s.Start == nil {
					s.Start = &millis
				}
				end := millis
				s.End = &end
			}
		}
		if i > 0 && ranges[i-1].Last == r.First {
			cuts = append(cuts, first)
		}
		list[i] = s
	}
	candidates := []int{}
	for _, cut := range Candidates(line, stops) {
		candidates = append(candidates, indexes[cut])
	}
	return list, cuts, candidates
}

// keptAt is the index in the kept line of the first kept point at or after a
// source index, or the last kept point.
func KeptAt(indexes []int, source int) int {
	k := sort.SearchInts(indexes, source)
	if k >= len(indexes) {
		k = len(indexes) - 1
	}
	return k
}
