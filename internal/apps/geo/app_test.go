package geo

import (
	geosettings "dgs-toolbox/internal/apps/geo/settings"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
)

func TestGPXFlagsRejectBadValues(t *testing.T) {
	var flags []dgsapp.Flag
	for _, flag := range New().Commands[0].Flags {
		if flag.Name != "dir" {
			flags = append(flags, flag)
		}
	}
	global := config.Default()
	for _, flag := range flags {
		if err := flag.Apply(&global, "nope"); err == nil {
			t.Errorf("--%s accepted %q", flag.Name, "nope")
		}
	}
	for name, value := range map[string]string{"host": "0.0.0.0", "port": "9000"} {
		for _, flag := range flags {
			if flag.Name == name {
				if err := flag.Apply(&global, value); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if got := geosettings.Of(global).GeoGPXAddr(); got != "0.0.0.0:9000" {
		t.Fatalf("addr = %q", got)
	}
	if got := geosettings.Of(config.Default()).GeoGPXAddr(); got != "127.0.0.1:8765" {
		t.Fatalf("default addr = %q", got)
	}
}

// The unfinished location implementation must not expose a command entry point.
func TestLocationIsNotRegistered(t *testing.T) {
	app := New()
	for _, action := range app.Actions {
		if action.ID == "location" {
			t.Fatal("unfinished location Action is registered")
		}
	}
	for _, command := range app.Commands {
		if command.ID == "location" {
			t.Fatal("unfinished location command is registered")
		}
	}
}
