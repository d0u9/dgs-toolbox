package config

import "fmt"

// LoadFor loads the explicit configuration directory or the normal default,
// then refuses a configuration error for the selected app.
func LoadFor(path, part string) (Config, error) {
	load := Load
	if path != "" {
		load = func() (Config, error) { return LoadDir(path) }
	}
	global, err := load()
	if err != nil {
		return global, fmt.Errorf("cannot load global config: %w", err)
	}
	return global, global.PartErr(part)
}
