package sidecar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCarriedGPXPreservesFlatWireFormatAndUnknownFields(t *testing.T) {
	source := filepath.Join(t.TempDir(), "walk.gpx")
	contents := []byte(`{"version":2,"waypoints":[{"lon":2,"lat":3,"name":"Stop","ele":0,"time":1234,"future":true}],"routes":[{"name":"Path","from":"other.gpx","points":[[2,3]]}]}`)
	if err := os.WriteFile(PathFor(source), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	file, _, err := Load(source)
	if err != nil {
		t.Fatal(err)
	}
	if point := file.Waypoints[0].Point(); !point.HasElevation || point.Time.UnixMilli() != 1234 {
		t.Fatalf("point = %+v", point)
	}
	file.Waypoints[0].Name = "Rest"
	if err := Save(source, file); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(PathFor(source))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Waypoints []map[string]any
		Routes    []map[string]any
	}
	if err := json.Unmarshal(after, &raw); err != nil {
		t.Fatal(err)
	}
	waypoint, route := raw.Waypoints[0], raw.Routes[0]
	if waypoint["name"] != "Rest" || waypoint["future"] != true || waypoint["ele"] != float64(0) || route["from"] != "other.gpx" {
		t.Fatalf("incompatible sidecar: %s", after)
	}
}
