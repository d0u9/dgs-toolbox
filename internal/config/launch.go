package config

import "fmt"

// LoadFor loads the explicit configuration directory or the normal default,
// then refuses a configuration error for the selected app.
func (registry Registry) LoadFor(path, part string) (Config, error) {
	load := registry.Load
	if path != "" {
		load = func() (Config, error) { return registry.LoadDir(path) }
	}
	global, err := load()
	if err != nil {
		return global, fmt.Errorf("cannot load global config: %w", err)
	}
	return global, global.PartErr(part)
}
