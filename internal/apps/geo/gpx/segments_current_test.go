package gpx

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/gpxfile"
)

func TestAddSegmentToCurrentGPXAndSaveAsTrack(t *testing.T) {
	for _, draft := range []bool{false, true} {
		t.Run(map[bool]string{false: "saved", true: "draft"}[draft], func(t *testing.T) {
			server := httptest.NewServer(testHandler(t, Settings{}))
			defer server.Close()
			tracks := []gpxfile.Track{{Name: "Original", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{{LatLon: geo.LatLon{}}, {LatLon: geo.LatLon{Lat: 0.0001}}, {LatLon: geo.LatLon{Lat: 0.0002}}}}}}}
			var path string
			var before []byte
			if draft {
				path = testSession(t).drafts.create("Current")
				defer testSession(t).drafts.remove(path)
				if err := testSession(t).addTracks(path, "synthetic.gpx", tracks); err != nil {
					t.Fatal(err)
				}
			} else {
				path = filepath.Join(t.TempDir(), "current.gpx")
				if err := gpxfile.Create(path, "Current", tracks); err != nil {
					t.Fatal(err)
				}
				var err error
				before, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}
			defer testSession(t).pending.drop(path)
			if code, result := send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": path, "cuts": []int{1}}); code != http.StatusOK {
				t.Fatalf("cut = %d %v", code, result)
			}
			var shown trackJSON
			get(t, server, "/api/track?path="+url.QueryEscape(path), &shown)
			piece := shown.Pieces[0]
			request := map[string]any{"path": path, "segments": []map[string]any{{"first": piece.First, "last": piece.Last, "name": "Selected segment"}}, "target": map[string]any{"mode": "add", "path": path}}
			if code, result := send(t, server, http.MethodPost, "/api/segments/write", request); code != http.StatusOK {
				t.Fatalf("add to current = %d %v", code, result)
			}
			get(t, server, "/api/track?path="+url.QueryEscape(path), &shown)
			if len(shown.Parts) != 2 || shown.Parts[1].Name != "Selected segment" {
				t.Fatalf("parts = %+v", shown.Parts)
			}
			target := path
			if draft {
				target = filepath.Join(t.TempDir(), "saved.gpx")
				if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": path, "target": target}); code != http.StatusOK {
					t.Fatalf("save draft = %d %v", code, result)
				}
			} else {
				data, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(data, before) {
					t.Fatal("adding wrote the GPX before Save")
				}
				if !shown.Unsaved {
					t.Fatal("addition did not remain unsaved")
				}
				if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path}); code != http.StatusOK {
					t.Fatalf("save = %d %v", code, result)
				}
			}
			parsed, err := gpxfile.Open(target)
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Tracks) != 2 || parsed.Tracks[0].Name != "Original" || parsed.Tracks[1].Name != "Selected segment" {
				t.Fatalf("saved tracks = %+v", parsed.Tracks)
			}
			if len(parsed.Tracks[0].Segments[0].Points) != 3 || len(parsed.Tracks[1].Segments[0].Points) != piece.Last-piece.First+1 {
				t.Fatal("original or selected point count changed")
			}
		})
	}
}

func TestRecordingCannotAddASegmentToItself(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "recorded.gpx")
	data := []byte(`<gpx version="1.1" creator="recorder"><trk><trkseg><trkpt lat="0" lon="0"/><trkpt lat="0.0001" lon="0"/></trkseg></trk></gpx>`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if code, result := send(t, server, http.MethodPost, "/api/segments/write", map[string]any{"path": path, "segments": []map[string]any{{"first": 0, "last": 1, "name": "Copy"}}, "target": map[string]any{"mode": "add", "path": path}}); code != http.StatusBadRequest {
		t.Fatalf("self-add recording = %d %v", code, result)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, data) || testSession(t).pending.has(path) {
		t.Fatal("recording or its edits changed")
	}
}

func TestSegmentsRespectTrackBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "two-tracks.gpx")
	point := func(lat float64) gpxfile.Point { return gpxfile.Point{LatLon: geo.LatLon{Lat: lat}} }
	tracks := []gpxfile.Track{
		{Name: "Ride", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{point(0), point(.01), point(.02)}}}},
		{Name: "Walk", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{point(1), point(1.0001), point(1.0002)}}}},
	}
	if err := gpxfile.Create(path, "Trip", tracks); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	defer testSession(t).pending.drop(path)
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &shown)
	if len(shown.Pieces) != 2 || shown.Pieces[0].First != 0 || shown.Pieces[0].Last != 2 || shown.Pieces[1].First != 3 || shown.Pieces[1].Last != 5 || len(shown.Cuts) != 0 {
		t.Fatalf("track pieces: %+v cuts: %v", shown.Pieces, shown.Cuts)
	}
	for i, piece := range shown.Pieces {
		if piece.Distance != shown.Parts[i].Distance {
			t.Fatalf("piece distance %v differs from track %v", piece.Distance, shown.Parts[i].Distance)
		}
	}
	if code, result := send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": path, "cuts": []int{1, 4}}); code != http.StatusOK {
		t.Fatalf("cuts: %d %v", code, result)
	}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &shown)
	if len(shown.Pieces) != 4 || len(shown.Cuts) != 2 || shown.Pieces[1].Last != 2 || shown.Pieces[2].First != 3 {
		t.Fatalf("split track pieces: %+v cuts: %v", shown.Pieces, shown.Cuts)
	}
}

func TestCleanedSegmentsKeepTrackBoundariesAndSourceIndices(t *testing.T) {
	for _, tc := range []struct {
		name    string
		removed []int
		want    [][2]int
	}{
		{"trim both tracks", []int{0, 5}, [][2]int{{1, 2}, {3, 4}}},
		{"first track fully removed", []int{0, 1, 2}, [][2]int{{3, 5}}},
		{"second track fully removed", []int{3, 4, 5}, [][2]int{{0, 2}}},
		{"all points removed", []int{0, 1, 2, 3, 4, 5}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cleaned.gpx")
			point := func(lat float64) gpxfile.Point { return gpxfile.Point{LatLon: geo.LatLon{Lat: lat}} }
			tracks := []gpxfile.Track{
				{Name: "Ride", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{point(0), point(.01), point(.02)}}}},
				{Name: "Walk", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{point(1), point(1.0001), point(1.0002)}}}},
			}
			if err := gpxfile.Create(path, "Trip", tracks); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(testHandler(t, Settings{}))
			defer server.Close()
			defer testSession(t).pending.drop(path)
			body := map[string]any{"path": path, "clean": map[string]any{"edits": []map[string]any{{"kind": "lasso", "points": tc.removed, "join": true}}}}
			if code, result := send(t, server, http.MethodPut, "/api/clean", body); code != http.StatusOK {
				t.Fatalf("clean: %d %v", code, result)
			}
			var shown trackJSON
			get(t, server, "/api/track?path="+url.QueryEscape(path), &shown)
			if len(shown.Pieces) != len(tc.want) {
				t.Fatalf("pieces: %+v want %v", shown.Pieces, tc.want)
			}
			for i, piece := range shown.Pieces {
				if piece.First != tc.want[i][0] || piece.Last != tc.want[i][1] || piece.Points != piece.Last-piece.First+1 {
					t.Fatalf("piece: %+v want %v", piece, tc.want[i])
				}
				if shown.Segments[piece.First] != shown.Segments[piece.Last] {
					t.Fatalf("piece crosses recording boundary: %+v", piece)
				}
			}
			if len(shown.Cuts) != 0 {
				t.Fatalf("track boundary became a saved cut: %v", shown.Cuts)
			}
		})
	}
}
