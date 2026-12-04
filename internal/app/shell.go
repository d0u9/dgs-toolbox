package app

import "dgs-toolbox/internal/config"

// Shell configures what every command shares: the top bar.
type Shell struct {
	TopBar TopBar `json:"top_bar"`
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
	return Shell{TopBar: TopBar{
		Disk:    boolPointer(visibility.Disk),
		Network: boolPointer(visibility.Network),
		CPU:     boolPointer(visibility.CPU),
		Time:    boolPointer(visibility.Time),
	}}
}, nil)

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
