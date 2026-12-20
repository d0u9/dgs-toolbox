package geo

import (
	geosettings "dgs-toolbox/internal/apps/geo/settings"
	"fmt"
	"log/slog"
	"net"
	"strconv"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps/geo/gpx"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the Geo app definition. Map work that a terminal cannot do is
// served by each command's local web page; the TUI stays the entry point.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  geosettings.Part.Registration(),
		ID:          "geo",
		Help:        appHelp,
		Name:        "Geo",
		Description: "Geographic tools",
		Commands: []dgsapp.Command{
			{
				ID:          "gpx",
				Help:        gpxHelp,
				Name:        "GPX",
				Description: "GPX tracks in the terminal and a local map page.",
				New: func() tea.Model {
					return gpx.New(gpx.SettingsFrom(config.Default()))
				},
				NewWithConfig: func(global config.Config, logger *slog.Logger) tea.Model {
					settings := gpx.SettingsFrom(global)
					settings.Logger = logger
					return gpx.New(settings)
				},
				Flags: []dgsapp.Flag{
					{
						Name:  "dir",
						Usage: "folder the GPX browser opens at (default: home directory)",
						Apply: func(global *config.Config, value string) error {
							geosettings.Part.Update(global, func(part *geosettings.Geo) { part.GPX.Root = value })
							return nil
						},
					},
					{
						Name:  "host",
						Usage: "web server IP to listen on (0.0.0.0 allows other hosts)",
						Apply: func(global *config.Config, value string) error {
							if value != "" && value != "localhost" && net.ParseIP(value) == nil {
								return fmt.Errorf("%q is not an IP address", value)
							}
							geosettings.Part.Update(global, func(part *geosettings.Geo) {
								part.Web = config.SetWeb(part.Web, geosettings.GeoGPXServer, func(w *config.Web) { w.Host = value })
							})
							return nil
						},
					},
					{
						Name:  "port",
						Usage: fmt.Sprintf("web server port (default %d)", geosettings.DefaultGeoGPXPort),
						Apply: func(global *config.Config, value string) error {
							port, err := strconv.Atoi(value)
							if err != nil || port < 1 || port > 65535 {
								return fmt.Errorf("%q is not a port between 1 and 65535", value)
							}
							geosettings.Part.Update(global, func(part *geosettings.Geo) {
								part.Web = config.SetWeb(part.Web, geosettings.GeoGPXServer, func(w *config.Web) { w.Port = port })
							})
							return nil
						},
					},
				},
			},
		},
	}
}
