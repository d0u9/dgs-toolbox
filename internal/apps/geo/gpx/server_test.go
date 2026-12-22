package gpx

import (
	"bytes"
	"context"
	geosettings "dgs-toolbox/internal/apps/geo/settings"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"dgs-toolbox/internal/filebrowse"
	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/clean"
	"dgs-toolbox/internal/geo/compose"
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/osrm"
	"dgs-toolbox/internal/geo/sidecar"
)

func TestServeKeepsInitialTilesError(t *testing.T) {
	badTiles := errors.New("invalid test tiles")
	first, err := Serve(Settings{Addr: "invalid address", tilesErr: badTiles})
	if first != "" || err == nil || err.Error() != badTiles.Error() {
		t.Fatalf("first Serve = %q, %v; want the tiles error", first, err)
	}
	second, secondErr := Serve(Settings{Addr: "127.0.0.1:0"})
	if second != "" || !errors.Is(secondErr, err) {
		t.Fatalf("second Serve = %q, %v; want the initial tiles error", second, secondErr)
	}
}

func TestPageURL(t *testing.T) {
	explicit := &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 1234}
	if actual := pageURL(explicit); actual != "http://192.0.2.10:1234/" {
		t.Fatalf("explicit address URL = %q", actual)
	}
	wildcard := &net.TCPAddr{IP: net.IPv4zero, Port: 1234}
	if actual, want := pageURL(wildcard), "http://"+net.JoinHostPort(lanIP().String(), "1234")+"/"; actual != want {
		t.Fatalf("wildcard address URL = %q, want %q", actual, want)
	}
}

func testdataDir(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "testdata", "geo", "gpx")
}

func get(t *testing.T, server *httptest.Server, path string, into any) int {
	t.Helper()
	response, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if into != nil {
		if err := json.Unmarshal(body, into); err != nil {
			t.Fatalf("GET %s: %v\n%s", path, err, body)
		}
	}
	return response.StatusCode
}

func TestHandlerServesPage(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "<title>") {
		t.Fatalf("GET / = %d", response.StatusCode)
	}
}

func TestConfigPutsOpenStreetMapFirst(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{Root: "/data", Tiles: []geosettings.GeoGPXTile{{Name: "Mine", URL: "https://t/{z}/{x}/{y}.png"}}}))
	defer server.Close()
	var got struct {
		Root  string    `json:"root"`
		Tiles []baseMap `json:"tiles"`
	}
	get(t, server, "/api/config", &got)
	n := len(builtInMaps)
	if got.Root != "/data" || len(got.Tiles) != n+1 || got.Tiles[0].Name != "OpenStreetMap" {
		t.Fatalf("config = %+v", got)
	}
	mine := got.Tiles[n]
	if mine.Name != "Mine" || mine.MaxZoom != 19 || mine.Coordinates != "wgs84" || len(mine.URLs) != 1 {
		t.Fatalf("configured map = %+v", mine)
	}
	for _, tile := range got.Tiles[:n] {
		if tile.Name == "Gaode" && (tile.Coordinates != "gcj02" || len(tile.URLs) != 4 || strings.Contains(tile.URLs[0], "{s}")) {
			t.Fatalf("Gaode = %+v", tile)
		}
	}
}

func TestConfigOffersTheDEM(t *testing.T) {
	for _, c := range []struct {
		dem  geosettings.GeoGPXDEM
		want string
	}{
		{geosettings.GeoGPXDEM{}, geosettings.DefaultGeoGPXDEMURL},
		{geosettings.GeoGPXDEM{URL: "https://dem/{z}/{x}/{y}.png", Encoding: "mapbox", MaxZoom: 12}, "https://dem/{z}/{x}/{y}.png"},
	} {
		server := httptest.NewServer(testHandler(t, Settings{DEM: c.dem}))
		var got struct {
			DEM struct {
				URL      string `json:"url"`
				Encoding string `json:"encoding"`
				MaxZoom  int    `json:"maxZoom"`
			} `json:"dem"`
		}
		get(t, server, "/api/config", &got)
		server.Close()
		if got.DEM.URL != c.want || got.DEM.Encoding == "" || got.DEM.MaxZoom == 0 {
			t.Fatalf("dem = %+v, want url %s", got.DEM, c.want)
		}
	}
}

func TestChangesOnlyFromThePage(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	for _, c := range []struct {
		contentType, origin string
		want                int
	}{
		// A browser sends Origin with a cross-site post of any body, so the
		// body's type no longer decides; a client that is not a browser may post.
		{"text/plain", "https://elsewhere.example", http.StatusForbidden},
		{"application/json", "https://elsewhere.example", http.StatusForbidden},
		{"application/json", server.URL, http.StatusOK},
		{"application/json; charset=utf-8", "", http.StatusOK},
	} {
		request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/draft", strings.NewReader(`{"name":"walk"}`))
		request.Header.Set("Content-Type", c.contentType)
		if c.origin != "" {
			request.Header.Set("Origin", c.origin)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != c.want {
			t.Errorf("%s from %q = %d, want %d", c.contentType, c.origin, response.StatusCode, c.want)
		}
	}
}

func TestTrackCarriesSeries(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := filepath.Join(testdataDir(t), "2026-09-hangzhou", "hangzhou-jiande-drive.gpx")
	var got trackJSON
	if status := get(t, server, "/api/track?path="+url.QueryEscape(path), &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	n := len(got.Points)
	if n == 0 || len(got.Distance) != n || len(got.Elevation) != n || len(got.Speed) != n || len(got.Time) != n {
		t.Fatalf("series lengths differ: %d points", n)
	}
	if got.Name != "Hangzhou to Jiande" || got.Segments[n-1] != 1 || got.Stats.Distance < 90000 || got.Stats.Start == nil {
		t.Fatalf("track = %s, %d segments, %.0f m", got.Name, got.Segments[n-1]+1, got.Stats.Distance)
	}

	var planned trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(filepath.Join(testdataDir(t), "planned-no-time.gpx")), &planned)
	for i, speed := range planned.Speed {
		if speed != nil || planned.Time[i] != nil {
			t.Fatalf("untimed point %d has speed or time", i)
		}
	}
}

func TestTrackRefusesOtherFiles(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	if status := get(t, server, "/api/track?path=/etc/passwd", nil); status != http.StatusBadRequest {
		t.Fatalf("status %d", status)
	}
}

func TestRevealOnlyForThisMachine(t *testing.T) {
	var revealed string
	handler := testHandler(t, Settings{Reveal: func(path string) error {
		revealed = path
		return nil
	}})
	path := filepath.Join(testdataDir(t), "planned-no-time.gpx")
	post := func(remote, body string) int {
		request := localRequest(http.MethodPost, "/api/reveal", strings.NewReader(body))
		request.RemoteAddr = remote
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	body, _ := json.Marshal(map[string]string{"path": path})
	if code := post("203.0.113.9:5000", string(body)); code != http.StatusForbidden || revealed != "" {
		t.Fatalf("remote reveal = %d, revealed %q", code, revealed)
	}
	if code := post("127.0.0.1:5000", `{"path":"/does/not/exist"}`); code != http.StatusNotFound {
		t.Fatalf("missing path = %d", code)
	}
	if code := post("127.0.0.1:5000", string(body)); code != http.StatusOK || revealed != path {
		t.Fatalf("local reveal = %d, revealed %q", code, revealed)
	}
}

// writeStayGPX writes a track that walks, stays ten minutes, and walks on.
func writeStayGPX(t *testing.T) string {
	t.Helper()
	var points strings.Builder
	start := time.Date(2026, 9, 1, 1, 0, 0, 0, time.UTC)
	lat := 30.0
	add := func(second int) {
		fmt.Fprintf(&points, `<trkpt lat="%.7f" lon="120"><time>%s</time></trkpt>`, lat, start.Add(time.Duration(second)*time.Second).Format(time.RFC3339))
	}
	second := 0
	for ; second < 120; second += 5 {
		lat += 7.5 / 111195
		add(second)
	}
	for ; second < 720; second += 5 {
		add(second)
	}
	for ; second < 840; second += 5 {
		lat += 7.5 / 111195
		add(second)
	}
	path := filepath.Join(t.TempDir(), "stay.gpx")
	body := `<gpx version="1.1" xmlns="http://www.topografix.com/GPX/1/1"><trk><trkseg>` + points.String() + `</trkseg></trk></gpx>`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTrackCarriesStops(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := writeStayGPX(t)
	var got trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &got)
	if len(got.Stops) != 1 || got.Stops[0].Duration < 600 || got.StopParams.Distance != 50 || got.StopParams.Duration != 300 {
		t.Fatalf("stops = %+v with %+v", got.Stops, got.StopParams)
	}
	var strict trackJSON
	get(t, server, "/api/track?stopDuration=1800&path="+url.QueryEscape(path), &strict)
	if len(strict.Stops) != 0 || strict.StopParams.Duration != 1800 {
		t.Fatalf("30 min stops = %+v", strict.Stops)
	}
	var shifted trackJSON
	get(t, server, "/api/track?coordinates=gcj02&path="+url.QueryEscape(path), &shifted)
	if shifted.Stops[0].Anchor != got.Stops[0].Anchor || shifted.Points[shifted.Stops[0].Anchor] == got.Points[got.Stops[0].Anchor] {
		t.Fatal("coordinate conversion changed the stop anchor index or failed to move its point")
	}
	if shifted.Coordinates != "gcj02" || shifted.Points[0] == got.Points[0] || shifted.Stops[0].Center == got.Stops[0].Center || shifted.Distance[10] != got.Distance[10] {
		t.Fatalf("gcj02 track did not move its positions only")
	}
	if status := get(t, server, "/api/track?coordinates=bd09&path="+url.QueryEscape(path), nil); status != http.StatusBadRequest {
		t.Fatalf("bd09 status %d", status)
	}
	if status := get(t, server, "/api/track?stopDistance=-1&path="+url.QueryEscape(path), nil); status != http.StatusBadRequest {
		t.Fatalf("negative distance status %d", status)
	}
}

func TestFocusReachesTheBoard(t *testing.T) {
	board := newFocusBoard()
	server := httptest.NewServer(handler(Settings{}, newSession(board)))
	defer server.Close()
	_, changed := board.current()
	path := writeStayGPX(t)
	body, _ := json.Marshal(map[string]any{"path": path, "stopDuration": 300})
	response, err := http.Post(server.URL+"/api/focus", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	select {
	case <-changed:
	default:
		t.Fatal("focus did not signal a change")
	}
	summary, _ := board.current()
	if response.StatusCode != http.StatusOK || summary == nil || summary.Name != "stay" || summary.Stops != 1 || summary.Duration != 835*time.Second {
		t.Fatalf("status %d, summary %+v", response.StatusCode, summary)
	}
	response, _ = http.Post(server.URL+"/api/focus", "application/json", strings.NewReader(`{"path":""}`))
	response.Body.Close()
	if summary, _ := board.current(); summary != nil {
		t.Fatalf("cleared focus is %+v", summary)
	}
}

func TestTrackListsParts(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := filepath.Join(testdataDir(t), "2026-09-hangzhou", "day-out-tracks-route-waypoints.gpx")
	var got trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &got)
	kinds := []string{}
	for _, part := range got.Parts {
		kinds = append(kinds, part.Kind+":"+part.Name)
	}
	want := "track:Morning walk,track:Afternoon ride,route:Planned loop,waypoint:Hotel,waypoint:Leifeng Pagoda"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("parts = %v", kinds)
	}
	ride := got.Parts[1]
	if ride.First != 60 || ride.Last != 139 || ride.Segments != 2 || ride.Distance <= 0 || got.Parts[2].Distance <= 0 {
		t.Fatalf("ride = %+v", ride)
	}
	if got.Parts[3].Description != "Night one" || got.Parts[3].Elevation == nil || !got.Stats.InChina {
		t.Fatalf("hotel = %+v", got.Parts[3])
	}
}

func TestCleanIsSavedAndApplied(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := writeStayGPX(t)
	put := func(body string) int {
		request, _ := http.NewRequest(http.MethodPut, server.URL+"/api/clean", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	var before trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &before)
	if before.Clean.Sidecar != "" || before.Clean.Params.Spikes.MaxSpeed != 100 || len(before.Removed) != len(before.Points) {
		t.Fatalf("uncleaned = %+v", before.Clean)
	}

	quoted, _ := json.Marshal(path)
	body := `{"path":` + string(quoted) + `,"clean":{"stops":{"enabled":true},"smooth":{"enabled":true},"edits":[{"kind":"lasso","points":[0,1],"join":true}]}}`
	if code := put(body); code != http.StatusOK {
		t.Fatalf("PUT = %d", code)
	}
	var after trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &after)
	if !after.Unsaved || after.Clean.Sidecar != "" {
		t.Fatalf("an edit reached disk before it was saved: unsaved %v sidecar %q", after.Unsaved, after.Clean.Sidecar)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path}); code != http.StatusOK {
		t.Fatalf("save = %d", code)
	}
	after = trackJSON{}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &after)
	c := after.Clean
	if after.Unsaved {
		t.Fatal("still unsaved after save")
	}
	if c.Sidecar == "" || c.Counts.Manual != 2 || c.Counts.Stop == 0 || c.Counts.Moved == 0 || after.Removed[0] != "manual" || len(after.Original) != len(after.Points) {
		t.Fatalf("cleaned = %+v", c)
	}
	for _, stop := range after.Stops {
		if stop.Anchor < stop.First || stop.Anchor > stop.Last || after.Removed[stop.Anchor] != "" {
			t.Fatalf("stop anchor is not a retained source point: %+v", stop)
		}
		midpoint := stop.Arrival + (stop.Departure-stop.Arrival)/2
		anchorDelta := time.Duration(*after.Time[stop.Anchor] - midpoint).Abs()
		for i := stop.First; i <= stop.Last; i++ {
			if after.Removed[i] != "" || after.Time[i] == nil {
				continue
			}
			if time.Duration(*after.Time[i]-midpoint).Abs() < anchorDelta {
				t.Fatalf("point %d is nearer the stop time midpoint than anchor %d", i, stop.Anchor)
			}
		}
	}
	if after.Speed[0] != nil || after.Distance[1] != 0 || len(after.Stops) != 1 || after.Removed[after.Stops[0].First] != "" {
		t.Fatalf("removed points or stops wrong: speed %v distance %v stops %+v", after.Speed[0], after.Distance[1], after.Stops)
	}

	rangeBody := `{"path":` + string(quoted) + `,"clean":{"edits":[{"kind":"range","first":20,"last":29},{"kind":"range","first":40,"last":49,"join":true}]}}`
	if code := put(rangeBody); code != http.StatusOK {
		t.Fatalf("PUT ranges = %d", code)
	}
	var ranged trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &ranged)
	if ranged.Clean.Counts.Manual != 20 || ranged.Segments[19] == ranged.Segments[30] || ranged.Segments[39] != ranged.Segments[50] {
		t.Fatalf("ranges: manual %d, segments %d/%d %d/%d", ranged.Clean.Counts.Manual, ranged.Segments[19], ranged.Segments[30], ranged.Segments[39], ranged.Segments[50])
	}
	if ranged.Distance[30] != ranged.Distance[19] {
		t.Fatalf("a broken range added distance: %v → %v", ranged.Distance[19], ranged.Distance[30])
	}
	if code := put(`{"path":` + string(quoted) + `,"clean":{"edits":[{"kind":"range","first":5,"last":2}]}}`); code != http.StatusBadRequest {
		t.Fatalf("backwards range = %d", code)
	}
	if code := put(`{"path":` + string(quoted) + `,"clean":{"spikes":{"maxSpeed":-1}}}`); code != http.StatusBadRequest {
		t.Fatalf("negative speed = %d", code)
	}
	if code := put(`{"path":` + string(quoted) + `,"clean":{}}`); code != http.StatusOK {
		t.Fatalf("clearing = %d", code)
	}
	// Clearing the cleaning is an edit like any other: the sidecar goes when
	// it is saved, not before.
	if code, _ := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path}); code != http.StatusOK {
		t.Fatalf("save after clearing = %d", code)
	}
	if _, err := os.Stat(path + ".dgs.json"); !os.IsNotExist(err) {
		t.Fatalf("sidecar left after clearing: %v", err)
	}
}

func send(t *testing.T, server *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	data, _ := json.Marshal(body)
	request, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result map[string]any
	_ = json.NewDecoder(response.Body).Decode(&result)
	return response.StatusCode, result
}

func TestSegmentsAreCutNamedAndWritten(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := writeStayGPX(t)
	var track trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if len(track.Pieces) != 1 || len(track.CutCandidates) != 1 || len(track.Cuts) != 0 {
		t.Fatalf("uncut: pieces %v candidates %v", track.Pieces, track.CutCandidates)
	}
	cut := track.CutCandidates[0]
	if code, _ := send(t, server, http.MethodPut, "/api/segments", map[string]any{
		"path": path, "cuts": []int{cut}, "names": []map[string]any{{"start": cut, "name": " After "}, {"start": 0, "name": " "}},
	}); code != http.StatusOK {
		t.Fatalf("PUT segments = %d", code)
	}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	pieces := track.Pieces
	if len(pieces) != 2 || pieces[0].Last != cut || pieces[1].First != cut || pieces[1].Name != "After" || pieces[0].Name != "" || track.Cuts[0] != cut {
		t.Fatalf("cut: %+v", pieces)
	}

	dir := t.TempDir()
	created := filepath.Join(dir, "days.gpx")
	write := func(mode, target string, which ...segmentJSON) (int, map[string]any) {
		list := []map[string]any{}
		for _, s := range which {
			list = append(list, map[string]any{"first": s.First, "last": s.Last, "name": "Day " + fmt.Sprint(s.First)})
		}
		return send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
			"path": path, "segments": list, "target": map[string]any{"mode": mode, "path": target},
		})
	}
	if code, result := write("create", created, pieces...); code != http.StatusOK || result["tracks"] != 2.0 {
		t.Fatalf("create = %d %v", code, result)
	}
	if code, _ := write("create", created, pieces[0]); code != http.StatusConflict {
		t.Fatalf("create over existing = %d", code)
	}
	if code, _ := write("add", created, pieces[1]); code != http.StatusOK {
		t.Fatalf("add = %d", code)
	}
	// Adding leaves the file as it was, and shows the track added to it.
	file, err := gpxfile.Open(created)
	if err != nil || len(file.Tracks) != 2 {
		t.Fatalf("written file = %+v, %v", file, err)
	}
	if n := len(file.Tracks[0].Segments[0].Points); n != cut+1 {
		t.Fatalf("first track has %d points, want %d", n, cut+1)
	}
	var target trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(created), &target)
	if len(target.Parts) != 3 || target.Parts[2].Added == nil || target.Parts[2].Added.From != path || target.Added != 1 || target.Parts[2].Name != "Day "+fmt.Sprint(cut) {
		t.Fatalf("target parts = %+v", target.Parts)
	}
	if code, _ := write("add", path, pieces[0]); code != http.StatusBadRequest {
		t.Fatalf("add to source = %d", code)
	}
	if code, _ := write("create", created+"x", segmentJSON{First: 1, Last: 2}); code != http.StatusBadRequest && code != http.StatusConflict {
		t.Fatalf("unknown segment = %d", code)
	}
}

func TestAddedTracksAreSavedAsANewFile(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	phone, watch := writeStayGPX(t), writeStayGPX(t)
	var track trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(phone), &track)
	n := len(track.Points)
	if code, _ := send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
		"path": phone, "segments": []map[string]any{{"first": 0, "last": n - 1, "name": "Phone"}},
		"target": map[string]any{"mode": "add", "path": watch},
	}); code != http.StatusOK {
		t.Fatalf("add = %d", code)
	}
	// An edit on the added track, and a cut on the file's own.
	if code, _ := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": watch, "clean": map[string]any{"edits": []map[string]any{{"kind": "range", "first": n + 2, "last": n + 4}}},
	}); code != http.StatusOK {
		t.Fatalf("clean = %d", code)
	}
	send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": watch, "cuts": []int{10}})
	before, _ := os.ReadFile(watch)

	merged := filepath.Join(filepath.Dir(watch), "merged.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": watch, "target": watch}); code != http.StatusBadRequest {
		t.Fatalf("save over itself = %d %v", code, result)
	}
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": watch, "target": merged}); code != http.StatusOK {
		t.Fatalf("save as = %d %v", code, result)
	}
	if after, _ := os.ReadFile(watch); !bytes.Equal(before, after) {
		t.Fatal("save as wrote the original")
	}
	file, err := gpxfile.Open(merged)
	if err != nil || len(file.Tracks) != 2 || file.Tracks[1].Name != "Phone" {
		t.Fatalf("merged = %+v, %v", file, err)
	}
	var saved, original trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(merged), &saved)
	get(t, server, "/api/track?path="+url.QueryEscape(watch), &original)
	// The new file holds the edited track: the three removed points are not in
	// it, nothing is left to clean, and the cut is where that point now is.
	if saved.Added != 0 || saved.Clean.Counts.Manual != 0 || len(saved.Points) != 2*n-3 {
		t.Fatalf("merged: added %d manual %d points %d", saved.Added, saved.Clean.Counts.Manual, len(saved.Points))
	}
	if len(saved.Cuts) != 1 || saved.Cuts[0] != 10 {
		t.Fatalf("merged cuts = %v", saved.Cuts)
	}
	if original.Added != 0 || len(original.Points) != n || original.Clean.Counts.Manual != 0 || len(original.Cuts) != 0 {
		t.Fatalf("original: added %d points %d manual %d", original.Added, len(original.Points), original.Clean.Counts.Manual)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": watch, "target": merged}); code != http.StatusConflict {
		t.Fatalf("save over an existing file = %d", code)
	}
}

func TestFillAlongTheRoad(t *testing.T) {
	var asked []geo.LatLon
	router := func(_ context.Context, profile string, from, to geo.LatLon) (osrm.Route, error) {
		asked = []geo.LatLon{from, to}
		mid := geo.LatLon{Lat: (from.Lat + to.Lat) / 2, Lon: 120.001}
		return osrm.Route{Points: []geo.LatLon{from, mid, to}, Distance: 300}, nil
	}
	server := httptest.NewServer(testHandler(t, Settings{Router: router}))
	defer server.Close()
	path := writeStayGPX(t)
	// A cut after the stretch, which must move along with the points.
	send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": path, "cuts": []int{100}})

	code, preview := send(t, server, http.MethodPost, "/api/fill/route", map[string]any{"path": path, "first": 10, "last": 20, "profile": "foot"})
	if code != http.StatusOK || len(asked) != 2 || len(preview["route"].([]any)) != 3 {
		t.Fatalf("route = %d %v", code, preview)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/fill/route", map[string]any{"path": path, "first": 10, "last": 20, "profile": "boat"}); code != http.StatusBadRequest {
		t.Fatalf("unknown profile = %d", code)
	}
	if code, result := send(t, server, http.MethodPost, "/api/fill", map[string]any{"path": path, "first": 10, "last": 20, "profile": "foot", "route": preview["route"]}); code != http.StatusOK {
		t.Fatalf("fill = %d %v", code, result)
	}
	var track trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if len(track.Fills) != 1 || track.Fills[0].First != 10 || track.Fills[0].Last != 23 || track.Fills[0].Points != 3 {
		t.Fatalf("fills = %+v", track.Fills)
	}
	if len(track.Points) != 171 || track.Cuts[0] != 103 || track.Clean.Counts.Fill != 9 || track.Clean.Counts.Filled != 3 {
		t.Fatalf("points %d cuts %v counts %+v", len(track.Points), track.Cuts, track.Clean.Counts)
	}
	if track.Removed[11] != "" || track.Removed[14] != "fill" || track.Removed[23] != "" || track.Time[12] == nil || *track.Time[12] <= *track.Time[10] {
		t.Fatalf("removed %v", track.Removed[9:25])
	}
	if code, _ := send(t, server, http.MethodPost, "/api/fill/route", map[string]any{"path": path, "first": 5, "last": 15, "profile": "car"}); code != http.StatusBadRequest {
		t.Fatalf("across a fill = %d", code)
	}

	// Written out, filled points say where they came from.
	out := filepath.Join(t.TempDir(), "out.gpx")
	send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
		"path": path, "segments": []map[string]any{{"first": track.Pieces[0].First, "last": track.Pieces[0].Last}},
		"target": map[string]any{"mode": "create", "path": out},
	})
	if data, _ := os.ReadFile(out); !strings.Contains(string(data), "<src>"+compose.FilledSource+"</src>") {
		t.Fatalf("written without <src>:\n%s", data)
	}

	if code, _ := send(t, server, http.MethodDelete, "/api/fill", map[string]any{"path": path, "index": 0}); code != http.StatusOK {
		t.Fatalf("remove fill = %d", code)
	}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if len(track.Fills) != 0 || len(track.Points) != 168 || track.Cuts[0] != 100 {
		t.Fatalf("after removing: fills %v points %d cuts %v", track.Fills, len(track.Points), track.Cuts)
	}
}

func TestDraftCollectsTracksUntilSaved(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := writeStayGPX(t)
	code, created := send(t, server, http.MethodPost, "/api/draft", map[string]any{"name": "Trip"})
	draft, _ := created["path"].(string)
	if code != http.StatusOK || !strings.HasPrefix(draft, "draft:") || !strings.HasSuffix(draft, "/Trip.gpx") {
		t.Fatalf("draft = %d %v", code, created)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/draft", map[string]any{"name": " "}); code != http.StatusBadRequest {
		t.Fatalf("unnamed draft = %d", code)
	}
	var empty trackJSON
	if status := get(t, server, "/api/track?path="+url.QueryEscape(draft), &empty); status != http.StatusOK || !empty.Draft || len(empty.Points) != 0 || empty.Name != "Trip" {
		t.Fatalf("empty draft = %d %+v", status, empty)
	}
	send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": source, "cuts": []int{40}})
	for _, piece := range [][2]any{{0, "Morning"}, {40, "Afternoon"}} {
		last := 40
		if piece[0] == 40 {
			last = 167
		}
		if code, result := send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
			"path": source, "segments": []map[string]any{{"first": piece[0], "last": last, "name": piece[1]}},
			"target": map[string]any{"mode": "add", "path": draft},
		}); code != http.StatusOK {
			t.Fatalf("add to draft = %d %v", code, result)
		}
	}
	if code, _ := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": draft, "clean": map[string]any{"edits": []map[string]any{{"kind": "range", "first": 45, "last": 47}}},
	}); code != http.StatusOK {
		t.Fatalf("clean draft = %d", code)
	}
	var filled trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(draft), &filled)
	if len(filled.Parts) != 2 || filled.Added != 2 || filled.Clean.Counts.Manual != 3 || filled.Clean.Sidecar != "" {
		t.Fatalf("draft parts %d added %d manual %d", len(filled.Parts), filled.Added, filled.Clean.Counts.Manual)
	}

	target := filepath.Join(t.TempDir(), "trip.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": draft, "target": target}); code != http.StatusOK {
		t.Fatalf("save draft = %d %v", code, result)
	}
	file, err := gpxfile.Open(target)
	if err != nil || len(file.Tracks) != 2 || file.Tracks[1].Name != "Afternoon" {
		t.Fatalf("saved = %+v, %v", file, err)
	}
	// What was saved is what was on screen: the three points removed by hand
	// are gone from the file, and nothing is left for a sidecar to hold.
	var saved trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(target), &saved)
	if saved.Added != 0 || saved.Clean.Counts.Manual != 0 || len(saved.Points) != len(filled.Points)-3 {
		t.Fatalf("saved: added %d manual %d points %d of %d", saved.Added, saved.Clean.Counts.Manual, len(saved.Points), len(filled.Points))
	}
	if _, err := os.Stat(sidecar.PathFor(target)); err == nil {
		t.Fatal("a sidecar was written beside the saved file")
	}
	if status := get(t, server, "/api/track?path="+url.QueryEscape(draft), nil); status != http.StatusNotFound {
		t.Fatalf("saved draft still there: %d", status)
	}
}

func TestDiscardSidecar(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	path := writeStayGPX(t)
	send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": path, "cuts": []int{40}})
	send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path})
	var track trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if track.Clean.Sidecar == "" || len(track.Cuts) != 1 {
		t.Fatalf("before: sidecar %q cuts %v", track.Clean.Sidecar, track.Cuts)
	}
	if code, _ := send(t, server, http.MethodDelete, "/api/sidecar", map[string]any{"path": path}); code != http.StatusOK {
		t.Fatalf("discard = %d", code)
	}
	track = trackJSON{}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if track.Clean.Sidecar != "" || len(track.Cuts) != 0 {
		t.Fatalf("after: sidecar %q cuts %v", track.Clean.Sidecar, track.Cuts)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("GPX gone: %v", err)
	}
	// A broken sidecar is still shown, so it can be discarded.
	os.WriteFile(path+".dgs.json", []byte("{"), 0o644)
	track = trackJSON{}
	get(t, server, "/api/track?path="+url.QueryEscape(path), &track)
	if track.Clean.Sidecar == "" || track.Clean.Error == "" {
		t.Fatalf("broken: %+v", track.Clean)
	}
}

func TestPlanARoute(t *testing.T) {
	router := func(_ context.Context, profile string, from, to geo.LatLon) (osrm.Route, error) {
		return osrm.Route{Points: []geo.LatLon{from, {Lat: from.Lat, Lon: to.Lon}, to}, Distance: 800}, nil
	}
	server := httptest.NewServer(testHandler(t, Settings{Router: router}))
	defer server.Close()

	code, leg := send(t, server, http.MethodPost, "/api/route/leg", map[string]any{"profile": "foot", "from": []float64{120.1, 30.2}, "to": []float64{120.2, 30.3}})
	if code != http.StatusOK || len(leg["route"].([]any)) != 3 {
		t.Fatalf("leg = %d %v", code, leg)
	}
	plan := map[string]any{
		"waypoints": [][]float64{{120.1, 30.2}, {120.2, 30.3}, {120.25, 30.3}},
		"legs": []map[string]any{
			{"way": "foot", "route": leg["route"]},
			{"way": "line", "route": [][]float64{{120.2, 30.3}, {120.25, 30.3}}},
		},
	}
	target := filepath.Join(t.TempDir(), "hike.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/route/save", map[string]any{"target": target, "name": "Hike", "plan": plan, "writeRte": true}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(target)
	if err != nil || len(file.Tracks) != 1 || len(file.Routes) != 1 || len(file.Routes[0].Points) != 3 {
		t.Fatalf("saved = %+v, %v", file, err)
	}
	if n := len(file.Tracks[0].Segments[0].Points); n != 4 { // joints written once
		t.Fatalf("track points = %d", n)
	}
	var track trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(target), &track)
	if track.Plan == nil || len(track.Plan.Waypoints) != 3 || track.Plan.Legs[1].Way != "line" {
		t.Fatalf("plan = %+v", track.Plan)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/route/save", map[string]any{"target": target, "plan": plan}); code != http.StatusConflict {
		t.Fatalf("save over = %d", code)
	}
	bad := map[string]any{"waypoints": [][]float64{{120.1, 30.2}}, "legs": []any{}}
	if code, _ := send(t, server, http.MethodPost, "/api/route/save", map[string]any{"target": filepath.Join(t.TempDir(), "x.gpx"), "plan": bad}); code != http.StatusBadRequest {
		t.Fatalf("one waypoint = %d", code)
	}
}

func TestAmapWaysOnlyWithAKey(t *testing.T) {
	plain := httptest.NewServer(testHandler(t, Settings{Router: func(context.Context, string, geo.LatLon, geo.LatLon) (osrm.Route, error) {
		return osrm.Route{}, fmt.Errorf("not asked")
	}}))
	defer plain.Close()
	var config struct {
		Ways []wayJSON `json:"ways"`
	}
	get(t, plain, "/api/config", &config)
	if len(config.Ways) != 3 {
		t.Fatalf("ways without a key = %v", config.Ways)
	}
	leg := map[string]any{"profile": "amap-foot", "from": []float64{120.1, 30.2}, "to": []float64{120.2, 30.3}}
	if code, _ := send(t, plain, http.MethodPost, "/api/route/leg", leg); code != http.StatusBadRequest {
		t.Fatalf("amap without a key = %d", code)
	}

	var mode string
	withKey := httptest.NewServer(testHandler(t, Settings{Amap: func(_ context.Context, m string, from, to geo.LatLon) (osrm.Route, error) {
		mode = m
		return osrm.Route{Points: []geo.LatLon{from, to}, Distance: 99}, nil
	}}))
	defer withKey.Close()
	get(t, withKey, "/api/config", &config)
	if len(config.Ways) != 7 {
		t.Fatalf("ways with a key = %v", config.Ways)
	}
	if code, result := send(t, withKey, http.MethodPost, "/api/route/leg", leg); code != http.StatusOK || mode != "foot" || result["distance"].(float64) != 99 {
		t.Fatalf("amap leg = %d %v mode %q", code, result, mode)
	}
}

func TestRenamePartWritesOurFileAndOthersSidecar(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()

	// A recording from somewhere else: the name goes into the sidecar and the
	// GPX itself is not written.
	recorded := filepath.Join(testdataDir(t), "2026-09-hangzhou", "day-out-tracks-route-waypoints.gpx")
	before, err := os.ReadFile(recorded)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "day-out.gpx")
	if err := os.WriteFile(copied, before, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := send(t, server, http.MethodPut, "/api/part-name", map[string]any{
		"path": copied, "key": "t1", "name": " Evening ride ",
	}); code != http.StatusOK {
		t.Fatalf("PUT part-name = %d", code)
	}
	var got trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(copied), &got)
	if got.Parts[1].Name != "Evening ride" || got.Ours {
		t.Fatalf("renamed part = %+v, ours %v", got.Parts[1], got.Ours)
	}
	if after, _ := os.ReadFile(copied); !bytes.Equal(after, before) {
		t.Fatal("the recording was written")
	}

	// A GPX dgs wrote: the name goes into the file, not the sidecar.
	ours := filepath.Join(t.TempDir(), "ours.gpx")
	if err := gpxfile.Create(ours, "Trip", []gpxfile.Track{{Name: "One", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{
		{LatLon: geo.LatLon{Lat: 30.1, Lon: 120.1}},
		{LatLon: geo.LatLon{Lat: 30.2, Lon: 120.2}},
	}}}}}); err != nil {
		t.Fatal(err)
	}
	if code, _ := send(t, server, http.MethodPut, "/api/part-name", map[string]any{
		"path": ours, "key": "t0", "name": "Two",
	}); code != http.StatusOK {
		t.Fatalf("PUT part-name on our file = %d", code)
	}
	// The name is held until it is saved, as every edit is, and saving writes
	// it into the GPX dgs wrote.
	if before, err := gpxfile.Open(ours); err != nil || before.Tracks[0].Name != "One" {
		t.Fatalf("our file before saving = %+v, %v", before, err)
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": ours}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(ours)
	if err != nil || file.Tracks[0].Name != "Two" {
		t.Fatalf("our file = %+v, %v", file, err)
	}
	if _, err := os.Stat(sidecar.PathFor(ours)); err == nil {
		t.Fatal("a sidecar was written beside our own file")
	}
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &got)
	if !got.Ours || got.Parts[0].Name != "Two" {
		t.Fatalf("our track = %+v, ours %v", got.Parts[0], got.Ours)
	}

	if code, _ := send(t, server, http.MethodPut, "/api/part-name", map[string]any{
		"path": ours, "key": "t7", "name": "No such track",
	}); code != http.StatusNotFound {
		t.Fatalf("PUT part-name for a missing part = %d", code)
	}
}

func TestConfigListsPlacesToSaveIn(t *testing.T) {
	root := t.TempDir()
	server := httptest.NewServer(testHandler(t, Settings{Root: root}))
	defer server.Close()
	var got struct {
		Places []filebrowse.Place `json:"places"`
	}
	get(t, server, "/api/config", &got)
	if len(got.Places) < 2 || got.Places[0].Path != root || got.Places[0].Name != filepath.Base(root) {
		t.Fatalf("places = %+v", got.Places)
	}
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	for _, spot := range got.Places {
		if seen[spot.Path] {
			t.Fatalf("%s listed twice", spot.Path)
		}
		seen[spot.Path] = true
		if info, err := os.Stat(spot.Path); err != nil || !info.IsDir() {
			t.Fatalf("%s is not a folder", spot.Path)
		}
	}
	if !seen[home] {
		t.Fatalf("the home directory is not offered: %+v", got.Places)
	}
	// The browser's root is the home directory: it is offered once, as Home.
	var atHome struct {
		Places []filebrowse.Place `json:"places"`
	}
	homeServer := httptest.NewServer(testHandler(t, Settings{Root: home}))
	defer homeServer.Close()
	get(t, homeServer, "/api/config", &atHome)
	if atHome.Places[0].Name != "Home" || atHome.Places[0].Path != home {
		t.Fatalf("places at home = %+v", atHome.Places)
	}
}

func TestSaveAsWritesTheEditedTrack(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := os.WriteFile(source, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}
	// Remove the second of the first track's three points by hand.
	if code, _ := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": source, "clean": map[string]any{"edits": []map[string]any{{"kind": "range", "first": 1, "last": 1}}},
	}); code != http.StatusOK {
		t.Fatalf("clean = %d", code)
	}
	if code, _ := send(t, server, http.MethodPut, "/api/part-name", map[string]any{
		"path": source, "key": "t0", "name": "Walk home",
	}); code != http.StatusOK {
		t.Fatalf("rename = %d", code)
	}
	target := filepath.Join(t.TempDir(), "edited.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": source, "target": target}); code != http.StatusOK {
		t.Fatalf("save as = %d %v", code, result)
	}
	written, err := gpxfile.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	// The point taken out is not in the file; the route, the waypoint and the
	// new name are.
	points := 0
	for _, seg := range written.Tracks[0].Segments {
		points += len(seg.Points)
	}
	if len(written.Tracks) != 1 || points != 2 || written.Tracks[0].Name != "Walk home" {
		t.Fatalf("written tracks = %+v (%d points)", written.Tracks, points)
	}
	if len(written.Routes) != 1 || len(written.Waypoints) != 1 || written.Waypoints[0].Name != "Hotel" {
		t.Fatalf("routes %+v waypoints %+v", written.Routes, written.Waypoints)
	}
	if !written.IsOurs() {
		t.Fatalf("creator = %q", written.Creator)
	}
	// The recording itself is untouched, and still reads as it was recorded.
	recorded, err := gpxfile.Open(source)
	if err != nil || len(recorded.Tracks[0].Segments[0].Points) != 3 || recorded.Tracks[0].Name != "Morning" {
		t.Fatalf("recorded = %+v, %v", recorded, err)
	}
}

func TestCutExportUsesCurrentCleaningSnapshot(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	points := []gpxfile.Point{
		{LatLon: geo.LatLon{Lat: 30, Lon: 120}},
		{LatLon: geo.LatLon{Lat: 30, Lon: 120.0001}},
		{LatLon: geo.LatLon{Lat: 31, Lon: 121}}, // out-and-back spike
		{LatLon: geo.LatLon{Lat: 30, Lon: 120.0002}},
		{LatLon: geo.LatLon{Lat: 30, Lon: 120.0003}},
		{LatLon: geo.LatLon{Lat: 30, Lon: 120.0004}},
	}
	if err := gpxfile.Create(source, "Recorded", []gpxfile.Track{{Name: "Walk", Segments: []gpxfile.Segment{{Points: points}}}}); err != nil {
		t.Fatal(err)
	}
	if code, result := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": source, "clean": map[string]any{
			"spikes": map[string]any{"enabled": true},
			"edits":  []map[string]any{{"kind": "range", "first": 4, "last": 4}},
		},
	}); code != http.StatusOK {
		t.Fatalf("clean = %d %v", code, result)
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(source), &shown)
	if shown.Clean.Counts.Spike != 1 || shown.Clean.Counts.Manual != 1 || len(shown.Pieces) != 1 {
		t.Fatalf("cleaned counts = %+v, pieces = %+v", shown.Clean.Counts, shown.Pieces)
	}
	target := filepath.Join(t.TempDir(), "cut.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
		"path":     source,
		"segments": []map[string]any{{"first": shown.Pieces[0].First, "last": shown.Pieces[0].Last, "name": "Cut"}},
		"target":   map[string]any{"mode": "create", "path": target},
	}); code != http.StatusOK {
		t.Fatalf("export = %d %v", code, result)
	}
	written, err := gpxfile.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	var got []gpxfile.Point
	for _, seg := range written.Tracks[0].Segments {
		got = append(got, seg.Points...)
	}
	if len(got) != 4 || got[0].Lon != points[0].Lon || got[1].Lon != points[1].Lon || got[2].Lon != points[3].Lon || got[3].Lon != points[5].Lon {
		t.Fatalf("exported points = %+v", got)
	}
}

func TestSaveAsWhenEveryPointIsRemoved(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := gpxfile.Create(source, "Recorded", []gpxfile.Track{{Name: "Walk", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{
		{LatLon: geo.LatLon{Lat: 30, Lon: 120}},
		{LatLon: geo.LatLon{Lat: 30.1, Lon: 120.1}},
	}}}}}); err != nil {
		t.Fatal(err)
	}
	if code, result := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": source, "clean": map[string]any{"edits": []map[string]any{{"kind": "range", "first": 0, "last": 1}}},
	}); code != http.StatusOK {
		t.Fatalf("clean = %d %v", code, result)
	}
	target := filepath.Join(t.TempDir(), "empty.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": source, "target": target}); code != http.StatusOK {
		t.Fatalf("save as = %d %v", code, result)
	}
	written, err := gpxfile.Open(target)
	if err != nil || len(written.Tracks) != 0 {
		t.Fatalf("saved tracks = %+v, %v", written, err)
	}
}

func TestWaypointAndStandaloneExport(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := os.WriteFile(source, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{"path": source, "name": "No", "lat": 30.4, "lon": 120.4}); code == http.StatusOK {
		t.Fatal("foreign GPX was changed")
	}
	if code, result := send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": source, "cuts": []int{1}}); code != http.StatusOK {
		t.Fatalf("cuts = %d %v", code, result)
	}
	target := filepath.Join(t.TempDir(), "standalone.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": source, "target": target}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	if _, err := os.Stat(sidecar.PathFor(target)); !os.IsNotExist(err) {
		t.Fatalf("standalone sidecar: %v", err)
	}
	state, found, err := gpxfile.ReadState(target)
	if err != nil || !found || !bytes.Contains(state, []byte(`"cuts":[1]`)) {
		t.Fatalf("embedded state = %s, %v, %v", state, found, err)
	}
	if code, result := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{"path": target, "name": "View & rest", "description": "At the top", "lat": 30.4, "lon": 120.4}); code != http.StatusOK {
		t.Fatalf("waypoint = %d %v", code, result)
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": target}); code != http.StatusOK {
		t.Fatalf("save the waypoint = %d %v", code, result)
	}
	written, err := gpxfile.Open(target)
	if err != nil || len(written.Waypoints) != 2 || written.Waypoints[1].Name != "View & rest" {
		t.Fatalf("waypoints = %+v, %v", written, err)
	}
	send(t, server, http.MethodPost, "/api/save", map[string]any{"path": target})
	state, found, err = gpxfile.ReadState(target)
	if err != nil || !found || !bytes.Contains(state, []byte(`"cuts":[1]`)) {
		t.Fatalf("state after waypoint = %s, %v, %v", state, found, err)
	}
	if code, result := send(t, server, http.MethodPut, "/api/segments", map[string]any{"path": target, "cuts": []int{2}}); code != http.StatusOK {
		t.Fatalf("embedded cut = %d %v", code, result)
	}
	send(t, server, http.MethodPost, "/api/save", map[string]any{"path": target})
	state, found, err = gpxfile.ReadState(target)
	if err != nil || !found || !bytes.Contains(state, []byte(`"cuts":[2]`)) {
		t.Fatalf("edited embedded state = %s, %v, %v", state, found, err)
	}
	if _, err := os.Stat(sidecar.PathFor(target)); !os.IsNotExist(err) {
		t.Fatalf("edit created a sidecar: %v", err)
	}
}

const sampleWithParts = `<?xml version="1.0"?>
<gpx version="1.1" creator="test" xmlns="http://www.topografix.com/GPX/1/1">
  <trk><name>Morning</name>
    <trkseg>
      <trkpt lat="30.25" lon="120.15"><ele>12.5</ele><time>2026-09-01T01:00:00Z</time></trkpt>
      <trkpt lat="30.26" lon="120.16"><ele>13</ele><time>2026-09-01T01:05:00Z</time></trkpt>
      <trkpt lat="30.27" lon="120.17"><ele>14</ele><time>2026-09-01T01:10:00Z</time></trkpt>
    </trkseg>
  </trk>
  <rte><name>Plan</name><rtept lat="30.1" lon="120.1"/><rtept lat="30.2" lon="120.2"/></rte>
  <wpt lat="30.3" lon="120.3"><ele>5</ele><name>Hotel</name><desc>Night one</desc></wpt>
</gpx>`

// A new GPX takes waypoints before it is on disk: they stay with the draft
// and are written into the file it is saved as.
func TestDraftKeepsWaypointsUntilSaved(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	code, created := send(t, server, http.MethodPost, "/api/draft", map[string]any{"name": "Trip"})
	draft, _ := created["path"].(string)
	if code != http.StatusOK || draft == "" {
		t.Fatalf("draft = %d %v", code, created)
	}
	if code, result := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{"path": draft, "name": "Hotel", "description": "Night one", "lat": 30.4, "lon": 120.4}); code != http.StatusOK {
		t.Fatalf("waypoint = %d %v", code, result)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{"path": draft, "name": "Off the globe", "lat": 130.0, "lon": 120.4}); code != http.StatusBadRequest {
		t.Fatalf("waypoint off the globe = %d", code)
	}
	var shown trackJSON
	if status := get(t, server, "/api/track?path="+url.QueryEscape(draft), &shown); status != http.StatusOK {
		t.Fatalf("draft = %d", status)
	}
	if len(shown.Parts) != 1 || shown.Parts[0].Kind != "waypoint" || shown.Parts[0].Name != "Hotel" {
		t.Fatalf("draft parts = %+v", shown.Parts)
	}
	target := filepath.Join(t.TempDir(), "trip.gpx")
	if code, result := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": draft, "target": target}); code != http.StatusOK {
		t.Fatalf("save draft = %d %v", code, result)
	}
	file, err := gpxfile.Open(target)
	if err != nil || len(file.Waypoints) != 1 || file.Waypoints[0].Name != "Hotel" || file.Waypoints[0].Description != "Night one" {
		t.Fatalf("saved = %+v, %v", file, err)
	}
	// The draft is gone with the save, so the point is not offered twice.
	if code, _ := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{"path": draft, "name": "Later", "lat": 30.5, "lon": 120.5}); code == http.StatusOK {
		t.Fatal("saved draft still takes waypoints")
	}
}

// The iron rule of docs/apps/geo/gpx.md: a GPX dgs did not write is never
// written to. Every endpoint that changes anything is called against one
// recording, in turn, and the recording's bytes have to come out the same —
// whatever each call answers. A new endpoint that writes into a recording
// fails here.
func TestARecordingIsNeverWritten(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	folder := t.TempDir()
	source := filepath.Join(folder, "recorded.gpx")
	if err := os.WriteFile(source, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(folder, "written.gpx")

	calls := []struct {
		name   string
		method string
		path   string
		body   map[string]any
	}{
		{"clean", http.MethodPut, "/api/clean", map[string]any{
			"path": source, "clean": map[string]any{"edits": []map[string]any{{"kind": "range", "first": 1, "last": 1}}},
		}},
		{"segments", http.MethodPut, "/api/segments", map[string]any{"path": source, "cuts": []int{1}}},
		{"part-name", http.MethodPut, "/api/part-name", map[string]any{"path": source, "key": "t0", "name": "Walk home"}},
		{"undo", http.MethodPost, "/api/undo", map[string]any{"path": source}},
		{"redo", http.MethodPost, "/api/redo", map[string]any{"path": source}},
		{"waypoint", http.MethodPost, "/api/waypoint", map[string]any{"path": source, "name": "Here", "lat": 30.4, "lon": 120.4}},
		{"fill", http.MethodPost, "/api/fill", map[string]any{
			"path": source, "first": 0, "last": 2, "profile": "foot", "route": [][]float64{{120.0, 30.0}, {120.1, 30.1}},
		}},
		{"remove fill", http.MethodDelete, "/api/fill", map[string]any{"path": source, "index": 0}},
		{"delete part", http.MethodDelete, "/api/part", map[string]any{"path": source, "key": "t0"}},
		{"move waypoint", http.MethodPut, "/api/waypoint", map[string]any{"path": source, "key": "w0", "lat": 30.4, "lon": 120.4}},
		{"photo", http.MethodPost, "/api/photo" + "?path=" + url.QueryEscape(source), map[string]any{}},
		{"waypoint-photos", http.MethodPut, "/api/waypoint-photos", map[string]any{"path": source, "key": "w0", "description": "Windy"}},
		{"part-order", http.MethodPut, "/api/part-order", map[string]any{"path": source, "kind": "waypoint", "keys": []string{"w0"}}},
		{"copy part", http.MethodPost, "/api/part/copy", map[string]any{"path": source, "key": "t0", "target": target}},
		{"move part out", http.MethodPost, "/api/part/copy", map[string]any{"path": source, "key": "t0", "target": target, "move": true}},
		{"close", http.MethodPost, "/api/close", map[string]any{"paths": []string{source}}},
		{"join into it", http.MethodPost, "/api/part/join", map[string]any{"parts": []map[string]any{{"path": source, "key": "t0"}, {"path": source, "key": "t0"}}, "target": source, "name": "Joined"}},
		{"segments/write", http.MethodPost, "/api/segments/write", map[string]any{
			"path": source, "target": target, "pieces": []int{0}, "mode": "single",
		}},
		{"save-as", http.MethodPost, "/api/save-as", map[string]any{"path": source, "target": filepath.Join(folder, "copy.gpx")}},
		{"sidecar", http.MethodDelete, "/api/sidecar", map[string]any{"path": source}},
		{"save", http.MethodPost, "/api/save", map[string]any{"path": source}},
		{"pending", http.MethodDelete, "/api/pending", map[string]any{"path": source}},
	}
	for _, call := range calls {
		if code, body := send(t, server, call.method, call.path, call.body); code >= 500 {
			t.Fatalf("%s = %d %s", call.name, code, body)
		}
		after, err := os.ReadFile(source)
		if err != nil {
			t.Fatalf("%s: the recording is gone: %v", call.name, err)
		}
		if !bytes.Equal(after, before) {
			t.Fatalf("%s wrote the recording", call.name)
		}
	}

	// Renaming is the one change that reaches a recording: its name, never its
	// bytes. It is made last, since the file is then under another path.
	renamed := filepath.Join(folder, "Renamed recording.gpx")
	if code, body := send(t, server, http.MethodPut, "/api/file-name", map[string]any{"path": source, "name": "Renamed recording"}); code != http.StatusOK {
		t.Fatalf("file-name = %d %v", code, body)
	}
	if after, err := os.ReadFile(renamed); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("renaming changed the recording: %v", err)
	}
	source = renamed

	// Writing a new file never writes over one that is there, either: the
	// rule protects any file the user already has, not only a recording.
	if code, _ := send(t, server, http.MethodPost, "/api/save-as", map[string]any{"path": source, "target": source}); code == http.StatusOK {
		t.Fatal("save-as wrote over its own source")
	}
	if _, err := os.Stat(target); err == nil {
		if code, _ := send(t, server, http.MethodPost, "/api/segments/write", map[string]any{
			"path": source, "target": target, "pieces": []int{0}, "mode": "single",
		}); code == http.StatusOK {
			t.Fatal("segments/write replaced a file that was already there")
		}
	}
}

// Every endpoint that changes anything has to be in TestARecordingIsNeverWritten:
// the rule is only pinned for the calls the test makes, so a new writing
// endpoint is listed here, or it is not written at all.
func TestEveryWritingEndpointIsPinned(t *testing.T) {
	routes, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	tests, err := os.ReadFile("server_test.go")
	if err != nil {
		t.Fatal(err)
	}
	// Reading is GET; anything else can write.
	for _, m := range regexp.MustCompile(`HandleFunc\("(POST|PUT|DELETE|PATCH) (/api/[a-z/-]+)"`).FindAllStringSubmatch(string(routes), -1) {
		path := m[2]
		switch path {
		case "/api/reveal", "/api/focus", "/api/draft", "/api/route/leg", "/api/fill/route", "/api/route/save":
			continue // these write nothing to a file the user already has
		}
		if !strings.Contains(string(tests), `"`+path+`"`) {
			t.Fatalf("%s writes but TestARecordingIsNeverWritten does not call it", path)
		}
	}
}

// ourGPX writes a GPX dgs wrote, holding two tracks, a route and a waypoint.
func ourGPX(t *testing.T, path string) {
	t.Helper()
	tracks := []gpxfile.Track{
		{Name: "One", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{
			{LatLon: geo.LatLon{Lat: 30.1, Lon: 120.1}},
			{LatLon: geo.LatLon{Lat: 30.2, Lon: 120.2}},
		}}}},
		{Name: "Two", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{
			{LatLon: geo.LatLon{Lat: 31.1, Lon: 121.1}},
			{LatLon: geo.LatLon{Lat: 31.2, Lon: 121.2}},
		}}}},
	}
	routes := []gpxfile.Route{{Name: "Plan", Points: []gpxfile.Point{
		{LatLon: geo.LatLon{Lat: 30.1, Lon: 120.1}},
		{LatLon: geo.LatLon{Lat: 30.3, Lon: 120.3}},
	}}}
	waypoints := []gpxfile.Waypoint{{Point: gpxfile.Point{LatLon: geo.LatLon{Lat: 30.5, Lon: 120.5}}, Name: "Hotel"}}
	if err := gpxfile.CreateAll(path, "Trip", waypoints, routes, tracks); err != nil {
		t.Fatal(err)
	}
}

func partNames(track trackJSON, kind string) []string {
	names := []string{}
	for _, part := range track.Parts {
		if part.Kind == kind {
			names = append(names, part.Name)
		}
	}
	return names
}

// A part of a GPX dgs wrote is taken out of the file itself — but only when
// the edit is saved, like every other edit, so it can be taken back.
func TestDeletingAPartOfOurGPXWaitsForTheSave(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	ours := filepath.Join(t.TempDir(), "ours.gpx")
	ourGPX(t, ours)
	before, err := os.ReadFile(ours)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"t0", "r0", "w0"} {
		if code, result := send(t, server, http.MethodDelete, "/api/part", map[string]any{"path": ours, "key": key}); code != http.StatusOK {
			t.Fatalf("delete %s = %d %v", key, code, result)
		}
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if got := partNames(shown, "track"); len(got) != 1 || got[0] != "Two" {
		t.Fatalf("tracks left = %v", got)
	}
	if len(partNames(shown, "route")) != 0 || len(partNames(shown, "waypoint")) != 0 {
		t.Fatalf("parts left = %+v", shown.Parts)
	}
	// The track left keeps the key it had, so a name given to it still names it.
	if shown.Parts[0].Key != "t1" {
		t.Fatalf("key of the track left = %q", shown.Parts[0].Key)
	}
	if !shown.Unsaved {
		t.Fatal("the deletion is not held as an unsaved edit")
	}
	if after, _ := os.ReadFile(ours); !bytes.Equal(after, before) {
		t.Fatal("the GPX was written before the edit was saved")
	}

	// Reverting puts every part back.
	if code, _ := send(t, server, http.MethodDelete, "/api/pending", map[string]any{"path": ours}); code != http.StatusOK {
		t.Fatal("revert")
	}
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if len(partNames(shown, "track")) != 2 || len(partNames(shown, "waypoint")) != 1 {
		t.Fatalf("parts after reverting = %+v", shown.Parts)
	}

	// Deleting again and saving takes them out of the file.
	for _, key := range []string{"t0", "r0", "w0"} {
		send(t, server, http.MethodDelete, "/api/part", map[string]any{"path": ours, "key": key})
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": ours}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(ours)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Tracks) != 1 || file.Tracks[0].Name != "Two" || len(file.Routes) != 0 || len(file.Waypoints) != 0 {
		t.Fatalf("saved file = %+v", file)
	}
	// The track left is the file's first now, and is keyed as such again.
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if shown.Parts[0].Key != "t0" || shown.Parts[0].Name != "Two" {
		t.Fatalf("part after saving = %+v", shown.Parts[0])
	}
}

// A recording is never written, so nothing is taken out of it.
func TestARecordingKeepsItsParts(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := os.WriteFile(source, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"t0", "r0", "w0"} {
		if code, _ := send(t, server, http.MethodDelete, "/api/part", map[string]any{"path": source, "key": key}); code != http.StatusUnprocessableEntity {
			t.Fatalf("delete %s from a recording = %d", key, code)
		}
	}
	if code, _ := send(t, server, http.MethodPut, "/api/waypoint", map[string]any{"path": source, "key": "w0", "lat": 30.9, "lon": 120.9}); code != http.StatusUnprocessableEntity {
		t.Fatal("a recorded waypoint was moved")
	}
}

// A waypoint pinned in the wrong place is moved, and the move reaches the GPX
// when the edit is saved.
func TestAWaypointOfOurGPXIsMoved(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	ours := filepath.Join(t.TempDir(), "ours.gpx")
	ourGPX(t, ours)
	if code, result := send(t, server, http.MethodPut, "/api/waypoint", map[string]any{"path": ours, "key": "w0", "lat": 30.6, "lon": 120.7}); code != http.StatusOK {
		t.Fatalf("move = %d %v", code, result)
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if at := shown.Parts[len(shown.Parts)-1].Points[0]; at != [2]float64{120.7, 30.6} {
		t.Fatalf("waypoint drawn at %v", at)
	}
	if file, _ := gpxfile.Open(ours); file.Waypoints[0].Lat != 30.5 {
		t.Fatal("the GPX was written before the edit was saved")
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": ours}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(ours)
	if err != nil || len(file.Waypoints) != 1 || file.Waypoints[0].Lat != 30.6 || file.Waypoints[0].Lon != 120.7 || file.Waypoints[0].Name != "Hotel" {
		t.Fatalf("saved waypoint = %+v, %v", file.Waypoints, err)
	}
	if code, _ := send(t, server, http.MethodPut, "/api/waypoint", map[string]any{"path": ours, "key": "w0", "lon": -999.0, "lat": 0}); code != http.StatusBadRequest {
		t.Fatalf("a position off the globe = %d", code)
	}
	if code, _ := send(t, server, http.MethodPut, "/api/waypoint", map[string]any{"path": ours, "key": "t0", "lat": 30.1, "lon": 120.1}); code != http.StatusBadRequest {
		t.Fatal("a track was moved as a waypoint")
	}
}

// A part is copied into another GPX dgs wrote, and moved out of one it wrote.
// Only a GPX dgs wrote is copied into: a recording is never written.
func TestCopyingAndMovingAPartBetweenFiles(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	folder := t.TempDir()
	ours, target := filepath.Join(folder, "ours.gpx"), filepath.Join(folder, "target.gpx")
	ourGPX(t, ours)
	if err := gpxfile.Create(target, "Target", []gpxfile.Track{{Name: "Kept", Segments: []gpxfile.Segment{{Points: []gpxfile.Point{
		{LatLon: geo.LatLon{Lat: 32.1, Lon: 122.1}},
		{LatLon: geo.LatLon{Lat: 32.2, Lon: 122.2}},
	}}}}}); err != nil {
		t.Fatal(err)
	}
	recording := filepath.Join(folder, "recorded.gpx")
	if err := os.WriteFile(recording, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}

	// A recording is not written into.
	if code, _ := send(t, server, http.MethodPost, "/api/part/copy", map[string]any{"path": ours, "key": "t0", "target": recording}); code != http.StatusUnprocessableEntity {
		t.Fatal("a recording was copied into")
	}
	// A recording's parts are copied out of it, but never moved out.
	if code, result := send(t, server, http.MethodPost, "/api/part/copy", map[string]any{"path": recording, "key": "t0", "target": target}); code != http.StatusOK {
		t.Fatalf("copy from a recording = %d %v", code, result)
	}
	if code, _ := send(t, server, http.MethodPost, "/api/part/copy", map[string]any{"path": recording, "key": "w0", "target": target, "move": true}); code != http.StatusUnprocessableEntity {
		t.Fatal("a part was moved out of a recording")
	}

	// Each kind is moved out of the GPX dgs wrote into the other.
	for _, key := range []string{"t0", "r0", "w0"} {
		if code, result := send(t, server, http.MethodPost, "/api/part/copy", map[string]any{"path": ours, "key": key, "target": target, "move": true}); code != http.StatusOK {
			t.Fatalf("move %s = %d %v", key, code, result)
		}
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if len(shown.Parts) != 1 || shown.Parts[0].Name != "Two" {
		t.Fatalf("what is left of the source = %+v", shown.Parts)
	}
	get(t, server, "/api/track?path="+url.QueryEscape(target), &shown)
	if got := partNames(shown, "track"); len(got) != 3 || got[0] != "Kept" || got[2] != "One" {
		t.Fatalf("tracks of the target = %v", got)
	}
	if got := partNames(shown, "waypoint"); len(got) != 1 || got[0] != "Hotel" {
		t.Fatalf("waypoints of the target = %v", got)
	}

	// Saving both files writes the parts into the target and out of the source.
	for _, path := range []string{ours, target} {
		if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"path": path}); code != http.StatusOK {
			t.Fatalf("save %s = %d %v", path, code, result)
		}
	}
	source, err := gpxfile.Open(ours)
	if err != nil || len(source.Tracks) != 1 || len(source.Routes) != 0 || len(source.Waypoints) != 0 {
		t.Fatalf("source after saving = %+v, %v", source, err)
	}
	written, err := gpxfile.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(written.Tracks) != 3 || written.Tracks[2].Name != "One" || len(written.Routes) != 1 || written.Routes[0].Name != "Plan" {
		t.Fatalf("target after saving = %+v", written)
	}
	if len(written.Waypoints) != 1 || written.Waypoints[0].Name != "Hotel" || written.Waypoints[0].Lat != 30.5 {
		t.Fatalf("waypoints after saving = %+v", written.Waypoints)
	}
	// A part is not copied onto itself.
	if code, _ := send(t, server, http.MethodPost, "/api/part/copy", map[string]any{"path": target, "key": "t0", "target": target}); code != http.StatusBadRequest {
		t.Fatal("a part was copied into its own file")
	}
}

// Reordering is an edit like any other: the page sees the new order at once,
// and it goes into the GPX itself when the file is saved.
func TestReorderingWaypointsWaitsForTheSave(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	ours := filepath.Join(t.TempDir(), "ours.gpx")
	ourGPX(t, ours)
	for _, name := range []string{"Station", "Summit"} {
		if code, result := send(t, server, http.MethodPost, "/api/waypoint", map[string]any{
			"path": ours, "name": name, "lat": 30.6, "lon": 120.6,
		}); code != http.StatusOK {
			t.Fatalf("add %s = %d %v", name, code, result)
		}
	}
	// Written into the file, the added waypoints follow the one it holds.
	if code, result := send(t, server, http.MethodPut, "/api/part-order", map[string]any{
		"path": ours, "kind": "waypoint", "keys": []string{"w2", "w0", "w1"},
	}); code != http.StatusOK {
		t.Fatalf("order = %d %v", code, result)
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if got := partNames(shown, "waypoint"); strings.Join(got, ",") != "Summit,Hotel,Station" {
		t.Fatalf("shown order = %v", got)
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"paths": []string{ours}}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(ours)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, wpt := range file.Waypoints {
		names = append(names, wpt.Name)
	}
	if strings.Join(names, ",") != "Summit,Hotel,Station" {
		t.Fatalf("order in the GPX = %v", names)
	}
	// The order is in the file now, so nothing of it is kept beside it.
	held, _, err := sidecar.Load(ours)
	if err != nil {
		t.Fatal(err)
	}
	if len(held.Order) != 0 {
		t.Fatalf("order still held beside the file: %v", held.Order)
	}
}

// A recording is never written, so its parts keep the order they were
// recorded in.
func TestARecordingKeepsItsPartOrder(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	source := filepath.Join(t.TempDir(), "recorded.gpx")
	if err := os.WriteFile(source, []byte(sampleWithParts), 0o644); err != nil {
		t.Fatal(err)
	}
	code, result := send(t, server, http.MethodPut, "/api/part-order", map[string]any{
		"path": source, "kind": "waypoint", "keys": []string{"w0"},
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("order on a recording = %d %v", code, result)
	}
}

// Tracks are put in order as routes and waypoints are, and the edits on a
// track's points go with it before the save, where the page lays the points.
// Saving writes the points as shown: the removed one is out of the file, and
// no edit is left over.
func TestReorderingTracksMovesTheirEdits(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	ours := filepath.Join(t.TempDir(), "ours.gpx")
	ourGPX(t, ours) // One: points 0–1, Two: points 2–3
	if code, result := send(t, server, http.MethodPut, "/api/clean", map[string]any{
		"path": ours, "clean": map[string]any{"edits": []map[string]any{{"kind": "lasso", "points": []int{3}}}},
	}); code != http.StatusOK {
		t.Fatalf("clean = %d %v", code, result)
	}
	if code, result := send(t, server, http.MethodPut, "/api/part-order", map[string]any{
		"path": ours, "kind": "track", "keys": []string{"t1", "t0"},
	}); code != http.StatusOK {
		t.Fatalf("order = %d %v", code, result)
	}
	var shown trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(ours), &shown)
	if got := partNames(shown, "track"); strings.Join(got, ",") != "Two,One" {
		t.Fatalf("shown order = %v", got)
	}
	// Two's last point, removed, is now the second point laid.
	if shown.Points[0][1] != 31.1 || shown.Points[2][1] != 30.1 {
		t.Fatalf("points = %v", shown.Points)
	}
	edits := func() []clean.Edit {
		held, _, err := testSession(t).loadSidecar(ours)
		if err != nil {
			t.Fatal(err)
		}
		return held.Clean.Edits
	}
	if got := edits(); len(got) != 1 || len(got[0].Points) != 1 || got[0].Points[0] != 1 {
		t.Fatalf("edits after the order = %+v", got)
	}
	if code, result := send(t, server, http.MethodPost, "/api/save", map[string]any{"paths": []string{ours}}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, result)
	}
	file, err := gpxfile.Open(ours)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Tracks) != 2 || file.Tracks[0].Name != "Two" || file.Tracks[1].Name != "One" {
		t.Fatalf("tracks in the GPX = %+v", file.Tracks)
	}
	if n := len(file.Tracks[0].Segments[0].Points); n != 1 {
		t.Fatalf("Two holds %d points after the save; the removed one stayed", n)
	}
	if got := edits(); len(got) != 0 {
		t.Fatalf("edits after the save = %+v", got)
	}
}

// Each track keeps its own automatic cleaning: turning stop collapse on for
// the second of two stays leaves the first as recorded, and the edits made by
// hand stay the file's.
func TestCleanFiltersBelongToOneTrack(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Settings{}))
	defer server.Close()
	stay, err := os.ReadFile(writeStayGPX(t))
	if err != nil {
		t.Fatal(err)
	}
	one := string(stay)
	trk := one[strings.Index(one, "<trk>"):strings.Index(one, "</gpx>")]
	path := filepath.Join(t.TempDir(), "two.gpx")
	if err := os.WriteFile(path, []byte(strings.Replace(one, "</gpx>", trk+"</gpx>", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	var before trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &before)
	if len(before.Parts) != 2 || before.Parts[1].Clean == nil {
		t.Fatalf("parts = %+v", before.Parts)
	}
	second := before.Parts[1]
	filters := clean.Defaults()
	filters.Stops.Enabled = true
	filters.Edits = []clean.Edit{{Kind: clean.EditLasso, Points: []int{0}, Join: true}}
	if code, _ := send(t, server, http.MethodPut, "/api/clean", map[string]any{"path": path, "first": second.First, "clean": filters}); code != http.StatusOK {
		t.Fatalf("PUT = %d", code)
	}
	var after trackJSON
	get(t, server, "/api/track?path="+url.QueryEscape(path), &after)
	if after.Parts[0].Clean.Stops.Enabled || !after.Parts[1].Clean.Stops.Enabled || after.Clean.Params.Stops.Enabled {
		t.Fatalf("filters: first %+v second %+v file %+v", after.Parts[0].Clean.Stops, after.Parts[1].Clean.Stops, after.Clean.Params.Stops)
	}
	stopsIn := func(first, last int) int {
		count := 0
		for _, rule := range after.Removed[first : last+1] {
			if rule == clean.Stop {
				count++
			}
		}
		return count
	}
	if stopsIn(after.Parts[0].First, after.Parts[0].Last) != 0 || stopsIn(second.First, second.Last) == 0 {
		t.Fatal("stop collapse did not keep to the second track")
	}
	if after.Removed[0] != clean.Manual || len(after.Clean.Params.Edits) != 1 {
		t.Fatalf("edits: %+v", after.Clean.Params.Edits)
	}
}
