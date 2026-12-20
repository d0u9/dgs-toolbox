package app

import (
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/logging"
)

// Shell configures what every command shares: the top bar.
type Shell struct {
	TopBar TopBar           `json:"top_bar"`
	Log    logging.Settings `json:"log"`
}

type TopBar struct {
	Disk    *bool `json:"disk"`
	Network *bool `json:"network"`
	CPU     *bool `json:"cpu"`
	Time    *bool `json:"time"`
}

type TopBarVisibility struct {
	Disk, Network, CPU, Time bool
}

func boolPointer(value bool) *bool { return &value }

func DefaultTopBarVisibility() TopBarVisibility {
	return TopBarVisibility{Disk: true, Network: true, CPU: true, Time: true}
}

func (c Shell) Visibility() TopBarVisibility {
	visibility := DefaultTopBarVisibility()
	apply := func(value *bool, target *bool) {
		if value != nil {
			*target = *value
		}
	}
	apply(c.TopBar.Disk, &visibility.Disk)
	apply(c.TopBar.Network, &visibility.Network)
	apply(c.TopBar.CPU, &visibility.CPU)
	apply(c.TopBar.Time, &visibility.Time)
	return visibility
}

// ShellPart belongs to the shell and is required for every launch.
var ShellPart = config.NewPart("shell", func() Shell {
	visibility := DefaultTopBarVisibility()
	return Shell{Log: logging.Defaults(), TopBar: TopBar{
		Disk:    boolPointer(visibility.Disk),
		Network: boolPointer(visibility.Network),
		CPU:     boolPointer(visibility.CPU),
		Time:    boolPointer(visibility.Time),
	}}
}, func(s *Shell) error {
	if err := config.ExpandAll(map[string]*string{"log.file": &s.Log.File}); err != nil {
		return err
	}
	return s.Log.Validate()
})

// ConfigRegistry assembles the shell's part and the registered apps' parts.
func ConfigRegistry(apps []App) config.Registry {
	registry := config.Registry{ShellPart.Required()}
	for _, app := range apps {
		if app.ConfigPart.Name() != "" {
			registry = append(registry, app.ConfigPart)
		}
	}
	return registry
}
