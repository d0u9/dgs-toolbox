package settings

import (
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/homepath"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Geo configures the Geo app. Web lists its servers by use; the only one is
// "gpx", the GPX page.
type Geo struct {
	Web []config.Web `json:"web"`
	GPX GeoGPX       `json:"gpx"`
}

// GeoGPX configures the GPX command: the folder the browser opens at, and the
// base maps the page offers. Empty values use the defaults.
type GeoGPX struct {
	Root  string       `json:"root"`
	Tiles []GeoGPXTile `json:"tiles"`
	// AmapKey is an Amap (高德) Web Service key: with it the page routes
	// along Amap's roads as well as OpenStreetMap's.
	AmapKey string `json:"amap_key"`
	// DEM is the elevation tiles the page draws contour lines from.
	DEM GeoGPXDEM `json:"dem"`
}

// GeoGPXDEM is a raster elevation tile source: URL is a template holding {z},
// {x} and {y}, Encoding is "terrarium" or "mapbox" (terrain-RGB). Empty values
// use AWS's public Terrarium tiles, which need no key.
type GeoGPXDEM struct {
	URL      string `json:"url"`
	Encoding string `json:"encoding"`
	MaxZoom  int    `json:"max_zoom"`
}

// Default DEM tiles: Mapzen's Terrarium tiles on AWS Open Data.
const (
	DefaultGeoGPXDEMURL      = "https://s3.amazonaws.com/elevation-tiles-prod/terrarium/{z}/{x}/{y}.png"
	DefaultGeoGPXDEMEncoding = "terrarium"
	DefaultGeoGPXDEMMaxZoom  = 15
)

// GeoGPXDEMSource is geo.gpx.dem with its defaults filled in. A custom URL
// without an encoding is taken as Terrarium, as the default is.
func (c View) GeoGPXDEMSource() GeoGPXDEM {
	dem := c.Geo.GPX.DEM
	if dem.URL == "" {
		dem.URL = DefaultGeoGPXDEMURL
	}
	if dem.Encoding == "" {
		dem.Encoding = DefaultGeoGPXDEMEncoding
	}
	if dem.MaxZoom == 0 {
		dem.MaxZoom = DefaultGeoGPXDEMMaxZoom
	}
	return dem
}

// GeoGPXTile is a base map the GPX page offers beside the built-in
// built-in maps. URL is a raster tile template holding {z}, {x} and {y}.
// Coordinates names the system the tiles are drawn in: "wgs84" (or empty) or
// "gcj02", as maps published in China are.
type GeoGPXTile struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Attribution string `json:"attribution"`
	MaxZoom     int    `json:"max_zoom"`
	Coordinates string `json:"coordinates"`
}

// GeoGPXTilesFile is the file, in the geo folder of the config directory,
// that lists base maps beside those in gpx.tiles, so a long list does not
// crowd the configuration file:
//
//	{"tiles": [{"name": "…", "url": "https://…/{z}/{x}/{y}.png", "coordinates": "gcj02"}]}
const GeoGPXTilesFile = "tiles.json"

// GeoGPXServer is the web entry of the GPX page. Host 0.0.0.0 lets other
// machines reach it; the default keeps the page local and at a stable URL.
const GeoGPXServer = "gpx"

const (
	DefaultGeoGPXHost = "127.0.0.1"
	DefaultGeoGPXPort = 8765
)

var geoServers = []config.WebServer{{Name: GeoGPXServer, Host: DefaultGeoGPXHost, Port: DefaultGeoGPXPort, HostSettable: true}}

// GeoGPXAddr is the host:port the GPX web server listens on.
func (c View) GeoGPXAddr() string { return config.WebAddr(c.Geo.Web, geoServers, GeoGPXServer) }

// GeoGPXRoot is the folder the GPX browser opens at: geo.gpx.root, or the home
// directory when it is empty. A leading ~ is the home directory.
// GeoGPXTilesPath is <config dir>/geo/gpx/tiles.json.
func (c View) GeoGPXTilesPath() string {
	app := c.AppDir("geo")
	if app == "" {
		return ""
	}
	return filepath.Join(app, "gpx", GeoGPXTilesFile)
}

// GeoGPXTiles is every configured base map: geo.gpx.tiles, then the tiles
// file's. A missing tiles file adds none.
func (c View) GeoGPXTiles() ([]GeoGPXTile, error) {
	tiles := append([]GeoGPXTile(nil), c.Geo.GPX.Tiles...)
	path := c.GeoGPXTilesPath()
	if path == "" {
		return tiles, nil
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return tiles, nil
	}
	if err != nil {
		return tiles, fmt.Errorf("open tiles %s: %w", path, err)
	}
	defer file.Close()
	var listed struct {
		Tiles []GeoGPXTile `json:"tiles"`
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&listed); err != nil {
		return tiles, fmt.Errorf("decode tiles %s: %w", path, err)
	}
	if err := validateTiles(listed.Tiles); err != nil {
		return tiles, fmt.Errorf("decode tiles %s: %w", path, err)
	}
	return append(tiles, listed.Tiles...), nil
}

// validateTiles checks each tile has a name, a URL template holding {z}, {x}
// and {y}, and a known coordinate system.
func validateTiles(tiles []GeoGPXTile) error {
	for index, tile := range tiles {
		if tile.Name == "" {
			return fmt.Errorf("tiles[%d] has no name", index)
		}
		for _, placeholder := range []string{"{z}", "{x}", "{y}"} {
			if !strings.Contains(tile.URL, placeholder) {
				return fmt.Errorf("tiles[%d] (%s) url must contain %s", index, tile.Name, placeholder)
			}
		}
		if tile.Coordinates != "" && tile.Coordinates != "wgs84" && tile.Coordinates != "gcj02" {
			return fmt.Errorf("tiles[%d] (%s) coordinates must be wgs84 or gcj02, got %q", index, tile.Name, tile.Coordinates)
		}
	}
	return nil
}

func (c View) GeoGPXRoot() string {
	home, _ := os.UserHomeDir()
	root := c.Geo.GPX.Root
	if root == "" {
		return home
	}
	return homepath.Expand(root, home)
}

func checkGeo(c *Geo) error {
	if err := validateTiles(c.GPX.Tiles); err != nil {
		return fmt.Errorf("gpx.%w", err)
	}
	return config.CheckWeb(c.Web, geoServers)
}

// Part is the configuration descriptor declared by this app.
var Part = config.NewPart("geo", func() Geo {
	return Geo{Web: config.DefaultWeb(geoServers), GPX: GeoGPX{Tiles: []GeoGPXTile{}}}
}, checkGeo)

type View struct {
	config.Config
	Geo
}

func Of(global config.Config) View { return View{Config: global, Geo: Part.Get(global)} }
