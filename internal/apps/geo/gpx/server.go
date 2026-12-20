package gpx

import (
	geosettings "dgs-toolbox/internal/apps/geo/settings"
	"embed"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/webfile"
	"dgs-toolbox/internal/webui"
)

//go:embed web
var webFiles embed.FS

// Settings is what the server needs from the configuration.
type Settings struct {
	Logger *slog.Logger
	Addr   string
	Root   string
	Tiles  []geosettings.GeoGPXTile
	// Reveal shows a path in the file manager; nil uses desktop.Reveal.
	Reveal func(path string) error
	// Router fills a stretch along the road; nil uses the public OSRM services.
	Router Router
	// AmapKey, when set, offers Amap's routing beside OSRM's. Amap, when set,
	// routes Amap's ways instead of the service, as tests do.
	AmapKey string
	Amap    Router
	// DEM is the elevation tiles contour lines are drawn from.
	DEM geosettings.GeoGPXDEM
	// tilesErr is why the configured base maps could not be read.
	tilesErr error
}

// SettingsFrom reads the server settings out of the configuration. A tiles
// file that cannot be read keeps the server from starting, saying why.
func SettingsFrom(global config.Config) Settings {
	tiles, err := geosettings.Of(global).GeoGPXTiles()
	return Settings{Addr: geosettings.Of(global).GeoGPXAddr(), Root: geosettings.Of(global).GeoGPXRoot(), Tiles: tiles, AmapKey: geosettings.Part.Get(global).GPX.AmapKey, DEM: geosettings.Of(global).GeoGPXDEMSource(), tilesErr: err}
}

// Handler serves the GPX web page and its API.
func Handler(settings Settings) http.Handler {
	return handler(settings, newSession(nil))
}

func handler(settings Settings, state *session) http.Handler {
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	api := api{settings: settings, session: state}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/config", api.config)
	mux.HandleFunc("GET /api/track", api.track)
	mux.HandleFunc("POST /api/reveal", api.reveal)
	mux.HandleFunc("POST /api/focus", api.focus)
	mux.HandleFunc("PUT /api/clean", api.saveClean)
	mux.HandleFunc("PUT /api/segments", api.saveSegments)
	mux.HandleFunc("PUT /api/part-name", api.renamePart)
	mux.HandleFunc("POST /api/undo", func(w http.ResponseWriter, r *http.Request) { api.stepEdit(w, r, true) })
	mux.HandleFunc("POST /api/redo", func(w http.ResponseWriter, r *http.Request) { api.stepEdit(w, r, false) })
	mux.HandleFunc("PUT /api/file-name", api.renameFile)
	mux.HandleFunc("POST /api/waypoint", api.addWaypoint)
	mux.HandleFunc("PUT /api/waypoint", api.moveWaypoint)
	mux.HandleFunc("PUT /api/part-order", api.orderParts)
	mux.HandleFunc("POST /api/photo", api.addPhoto)
	mux.HandleFunc("GET /api/photo", api.servePhoto)
	mux.HandleFunc("PUT /api/waypoint-photos", api.setPhotos)
	mux.HandleFunc("DELETE /api/part", api.deletePart)
	mux.HandleFunc("POST /api/part/copy", api.copyPart)
	mux.HandleFunc("POST /api/part/join", api.joinParts)
	mux.HandleFunc("POST /api/segments/write", api.writeSegments)
	mux.HandleFunc("POST /api/fill/route", api.routeFill)
	mux.HandleFunc("POST /api/fill", api.saveFill)
	mux.HandleFunc("DELETE /api/fill", api.removeFill)
	mux.HandleFunc("POST /api/save-as", api.saveAs)
	mux.HandleFunc("GET /api/unsaved", api.unsaved)
	mux.HandleFunc("POST /api/save", api.saveFiles)
	mux.HandleFunc("DELETE /api/pending", api.revertFiles)
	mux.HandleFunc("POST /api/close", api.closeFiles)
	mux.HandleFunc("DELETE /api/sidecar", api.discardSidecar)
	mux.HandleFunc("POST /api/draft", api.newDraft)
	mux.HandleFunc("DELETE /api/draft", api.discardDraft)
	mux.HandleFunc("POST /api/route/leg", api.routeLeg)
	mux.HandleFunc("POST /api/route/save", api.saveRoute)
	webui.Mount(mux)
	webfile.Mount(mux, webfile.Options{Root: settings.Root, Writable: true, RemotePreviewWithinRoot: true})
	mux.Handle("GET /", http.FileServerFS(static))
	// A page served to the network shows tracks there; only this machine
	// edits them.
	return webui.Guard(state.consistentEdits(compactStyles(mux, static)), true)
}

// API reads and writes share one session lock. Route computation does not
// touch the stores and can proceed independently.
func (state *session) consistentEdits(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/route/leg" || r.URL.Path == "/api/fill/route" || r.URL.Path == "/api/reveal" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.URL.Path == "/api/focus" {
			state.editMu.RLock()
			defer state.editMu.RUnlock()
		} else {
			state.editMu.Lock()
			defer state.editMu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

var pageServer = struct {
	webui.Server
	session *session
}{session: newSession(nil)}

// Serve starts the web server once per process and returns its URL. Reopening
// the command reuses the running server; it stops when the toolbox exits.
func Serve(settings Settings) (string, error) {
	return pageServer.Start(settings.Addr, pageURL, func() http.Handler { return handler(settings, pageServer.session) }, settings.tilesErr, settings.Logger)
}

// pageURL is the address to open the page at. A server listening on every
// interface is shown at this machine's LAN address, which other hosts can use.
func pageURL(addr *net.TCPAddr) string {
	ip := addr.IP
	if ip.IsUnspecified() {
		ip = lanIP()
	}
	return "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(addr.Port)) + "/"
}

func lanIP() net.IP {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if network, ok := addr.(*net.IPNet); ok && !network.IP.IsLoopback() && network.IP.To4() != nil && !network.IP.IsLinkLocalUnicast() {
				return network.IP
			}
		}
	}
	return net.IPv4(127, 0, 0, 1)
}
