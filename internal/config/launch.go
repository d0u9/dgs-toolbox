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

// ConfigFlag supplies a workspace flag's name and configuration setter.
type ConfigFlag interface {
	ConfigOverride() (name string, apply func(*Config, string) error)
}

// ApplyFlags applies the overrides that were supplied, in declaration order.
func ApplyFlags[F ConfigFlag](global *Config, flags []F, given func(string) (string, bool)) error {
	for _, flag := range flags {
		name, apply := flag.ConfigOverride()
		value, supplied := given(name)
		if supplied {
			if err := apply(global, value); err != nil {
				return fmt.Errorf("--%s: %w", name, err)
			}
		}
	}
	return nil
}
