package compose

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/geo/gpxfile"
)

// Waypoint carries a GPX waypoint that has not yet been saved to the GPX.
type Waypoint struct {
	gpxfile.Waypoint
	At   int64
	From string
}

// Point returns a copy of the waypoint's GPX value.
func (w Waypoint) Point() gpxfile.Waypoint {
	point := w.Waypoint
	point.Translations = maps.Clone(point.Translations)
	point.Links = slices.Clone(point.Links)
	return point
}

func WaypointFrom(wpt gpxfile.Waypoint, from string, at int64) Waypoint {
	w := Waypoint{Waypoint: wpt, From: from, At: at}
	// The sidecar records the copied position, optional elevation and time.
	w.Waypoint.Point = gpxfile.Point{
		LatLon: wpt.LatLon, Elevation: wpt.Elevation, HasElevation: wpt.HasElevation,
	}
	if !wpt.Time.IsZero() {
		w.Waypoint.Point.Time = time.UnixMilli(wpt.Time.UnixMilli()).UTC()
	}
	w.Waypoint.Links = slices.Clone(wpt.Links)
	w.Waypoint.Translations = maps.Clone(wpt.Translations)
	w.Waypoint.CaptureID = ""
	return w
}

// Route carries an authored GPX route and provenance.
type Route struct {
	gpxfile.Route
	At   int64
	From string
}

func (r Route) GPX() gpxfile.Route {
	route := r.Route
	route.Translations = maps.Clone(route.Translations)
	route.Points = slices.Clone(route.Points)
	return route
}

func RouteFrom(route gpxfile.Route, from string, at int64) Route {
	points := make([]gpxfile.Point, 0, len(route.Points))
	for _, point := range route.Points {
		points = append(points, gpxfile.Point{LatLon: point.LatLon})
	}
	if len(points) == 0 {
		points = nil
	}
	route.Points = points
	route.Translations = maps.Clone(route.Translations)
	return Route{Route: route, From: from, At: at}
}

// waypointJSON and routeJSON are the existing sidecar wire format. No editor
// uses these representations directly.
type waypointJSON struct {
	Lon          float64           `json:"lon"`
	Lat          float64           `json:"lat"`
	Name         string            `json:"name"`
	Lang         string            `json:"lang,omitempty"`
	Translations map[string]string `json:"translations,omitempty"`
	Description  string            `json:"desc,omitempty"`
	Links        []gpxfile.Link    `json:"links,omitempty"`
	At           int64             `json:"at,omitempty"` // Unix milliseconds it was added
	// Elevation and Time are what the waypoint was copied with; a point
	// placed by hand has neither.
	Elevation *float64 `json:"ele,omitempty"`
	Time      *int64   `json:"time,omitempty"` // Unix milliseconds
	// From is the file the waypoint was copied from; empty when it was placed
	// by hand.
	From string `json:"from,omitempty"`
}

type routeJSON struct {
	Name         string            `json:"name"`
	Lang         string            `json:"lang,omitempty"`
	Translations map[string]string `json:"translations,omitempty"`
	From         string            `json:"from"` // the file it was taken from
	At           int64             `json:"at,omitempty"`
	Points       [][2]float64      `json:"points"` // [lon, lat]
}

func (Waypoint) JSONShape() any { return waypointJSON{} }
func (Route) JSONShape() any    { return routeJSON{} }

func (w Waypoint) MarshalJSON() ([]byte, error) {
	raw := waypointJSON{Lon: w.Lon, Lat: w.Lat, Name: w.Name, Lang: w.Lang,
		Translations: w.Translations, Description: w.Description, Links: w.Links, At: w.At, From: w.From}
	if w.HasElevation {
		raw.Elevation = ptr(w.Elevation)
	}
	if !w.Time.IsZero() {
		raw.Time = ptr(w.Time.UnixMilli())
	}
	return json.Marshal(raw)
}

func (w *Waypoint) UnmarshalJSON(data []byte) error {
	var raw waypointJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	point := gpxfile.Point{LatLon: geo.LatLon{Lat: raw.Lat, Lon: raw.Lon}}
	if raw.Elevation != nil {
		point.Elevation, point.HasElevation = *raw.Elevation, true
	}
	if raw.Time != nil {
		point.Time = time.UnixMilli(*raw.Time).UTC()
	}
	*w = Waypoint{Waypoint: gpxfile.Waypoint{Point: point, Name: raw.Name, Lang: raw.Lang,
		Translations: raw.Translations, Description: raw.Description, Links: raw.Links}, At: raw.At, From: raw.From}
	return nil
}

func (r Route) MarshalJSON() ([]byte, error) {
	raw := routeJSON{Name: r.Name, Lang: r.Lang, Translations: r.Translations, From: r.From, At: r.At}
	if r.Points != nil {
		raw.Points = make([][2]float64, 0, len(r.Points))
		for _, point := range r.Points {
			raw.Points = append(raw.Points, [2]float64{point.Lon, point.Lat})
		}
	}
	return json.Marshal(raw)
}

func (r *Route) UnmarshalJSON(data []byte) error {
	var raw routeJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	route := gpxfile.Route{Name: raw.Name, Lang: raw.Lang, Translations: raw.Translations}
	if raw.Points != nil {
		route.Points = make([]gpxfile.Point, 0, len(raw.Points))
		for _, pair := range raw.Points {
			route.Points = append(route.Points, gpxfile.Point{LatLon: geo.LatLon{Lon: pair[0], Lat: pair[1]}})
		}
	}
	*r = Route{Route: route, At: raw.At, From: raw.From}
	return nil
}
