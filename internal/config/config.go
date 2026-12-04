// Package config loads process-wide dgs configuration.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// EnvPath names the configuration directory, as --config does.
const EnvPath = "DGS_TOOLBOX_CONFIG"

// PartFile is the name of each part's file: <config dir>/<part>/config.json.
// Every command has a folder of its own holding its file and whatever else it
// reads from disk, so a command could leave the toolbox taking its folder
// with it, and a mistake in one file refuses only the command it belongs to.
const PartFile = "config.json"

type Config struct {
	dir    string
	values map[string]any
	errs   map[string]error
}

// Default is configuration with no loaded values. Each part supplies its default.
func Default() Config { return Config{} }

// At is the default configuration read from dir: a Config for a directory
// whose files are not to be loaded, as a test building one by hand wants.
func At(dir string) Config {
	config := Default()
	config.dir = dir
	return config
}

// Dir is the configuration directory: the one loaded, or the one this run
// resolves to for a Config built without loading.
func (c Config) Dir() string {
	if c.dir != "" {
		return c.dir
	}
	dir, err := Dir()
	if err != nil {
		return ""
	}
	return dir
}

// AppDir is one command's folder in it, holding its config.json and
// everything else it reads from disk. Commands are given a folder each
// because they are independent: two of them both wanting "templates" is the
// normal case, not a collision to be worked around.
func (c Config) AppDir(app string) string {
	dir := c.Dir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, app)
}

// EnvXDGConfigHome is the XDG base directory the configuration is looked for
// in.
const EnvXDGConfigHome = "XDG_CONFIG_HOME"

// XDGDirName is the toolbox's own folder inside the XDG configuration
// directory: the whole configuration, one folder a reader can move, copy or
// keep under version control as a unit.
const XDGDirName = "dgs-toolbox"

// Dir is the configuration directory this run reads: the environment variable
// when it is set, and otherwise the one default location. One rather than a
// list tried in turn, because "which file am I editing?" should not be a
// question with an answer that depends on which files exist.
func Dir() (string, error) {
	if dir := os.Getenv(EnvPath); dir != "" {
		return dir, nil
	}
	return DefaultDir()
}

// DefaultDir is <XDG config home>/dgs-toolbox, falling back to ~/.config when
// the variable is unset. The XDG directory rather than the operating system's
// own: it is the folder the reader already keeps their other tools' files in,
// and on macOS the operating system's answer is a Library path nobody edits by
// choice.
func DefaultDir() (string, error) {
	directory := os.Getenv(EnvXDGConfigHome)
	if directory == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		directory = filepath.Join(home, ".config")
	}
	return filepath.Join(directory, XDGDirName), nil
}

// Load reads the configuration directory this run resolves to.
func (registry Registry) Load() (Config, error) {
	dir, err := Dir()
	if err != nil {
		return Config{}, fmt.Errorf("resolve config directory: %w", err)
	}
	return registry.LoadDir(dir)
}

// LoadDir reads every part's file under dir. A missing directory or file is
// not an error: every setting has a default. It bypasses DGS_TOOLBOX_CONFIG so
// --config can override the environment.
//
// The error it returns is for what spoils every command: dir being a file, a
// file of the layout this one replaced, or a broken shell part, which the
// shell itself reads. A broken file of one command is kept for PartErr and
// refuses only that command, because the commands are independent and one
// mistake should not take the others down with it.
func (registry Registry) LoadDir(dir string) (Config, error) {
	config := Default()
	config.dir = dir
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return Config{}, fmt.Errorf("config %s is a file: --config and %s name the configuration directory, one folder per command", dir, EnvPath)
	}
	for _, legacy := range []string{"dgs-config.json", "credentials.json"} {
		path := filepath.Join(dir, legacy)
		if _, err := os.Stat(path); err == nil {
			return Config{}, fmt.Errorf("%s is the old single-file configuration and is no longer read: move each part into %s, as docs/configuration/index.md lays out, and remove it", path, filepath.Join(dir, "<command>", PartFile))
		}
	}
	for _, p := range registry {
		if p.load == nil {
			continue
		}
		if err := p.load(registry.path(p, dir), &config); err != nil {
			if p.required {
				return Config{}, err
			}
			if config.errs == nil {
				config.errs = map[string]error{}
			}
			config.errs[p.name] = err
		}
	}
	return config, nil
}

// PartErr is why the part command's file was refused, or nil. A command whose
// file was refused does not start.
func (c Config) PartErr(part string) error { return c.errs[part] }

// PartPath is <config dir>/<part>/config.json.
func (c Config) PartPath(part string) string {
	app := c.AppDir(part)
	if app == "" {
		return ""
	}
	return filepath.Join(app, PartFile)
}

func ReadPart[T any](path string, target *T, check func(*T) error) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open config %s: %w", path, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode config %s: %w", path, err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("decode config %s: content after the object", path)
	}
	if check != nil {
		if err := check(target); err != nil {
			return fmt.Errorf("decode config %s: %w", path, err)
		}
	}
	return nil
}

// ExpandAll expands each non-empty path in place, naming the key that fails.
func ExpandAll(fields map[string]*string) error {
	home, _ := os.UserHomeDir()
	for key, value := range fields {
		if *value == "" {
			continue
		}
		expanded, err := ExpandPath(*value, os.LookupEnv, home)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		*value = expanded
	}
	return nil
}

// ExportDefault writes every part's complete default file under dir, the
// working directory when it is empty. A file that already exists is left as it
// is and reported as skipped, so exporting into a configuration in use only
// adds what it lacks.
func (registry Registry) ExportDefault(dir string) (written, skipped []string, err error) {
	if dir == "" {
		if dir, err = os.Getwd(); err != nil {
			return nil, nil, err
		}
	}
	for _, p := range registry {
		path := registry.path(p, dir)
		ok, err := writeNew(path, p.defaults())
		if err != nil {
			return written, skipped, err
		}
		if ok {
			written = append(written, path)
		} else {
			skipped = append(skipped, path)
		}
	}
	return written, skipped, nil
}

// writeNew writes value as indented JSON to path unless a file is there
// already, which it reports as false rather than as an error.
func writeNew(path string, value any) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return false, fmt.Errorf("encode default config: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create config %s: %w", path, err)
	}
	removeIncomplete := true
	defer func() {
		if removeIncomplete {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return false, fmt.Errorf("write config %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return false, fmt.Errorf("sync config %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return false, fmt.Errorf("close config %s: %w", path, err)
	}
	removeIncomplete = false
	return true, nil
}
