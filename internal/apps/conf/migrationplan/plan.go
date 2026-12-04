package migrationplan

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"dgs-toolbox/internal/atomicfile"
	"gopkg.in/yaml.v3"
)

const Version = 1

var migrationNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

type Plan struct {
	Version    int    `yaml:"version"`
	SourceNode string `yaml:"source_node"`
	SourceHost string `yaml:"source_host,omitempty"`
	// Scenario is required: relocate or replace.
	Scenario string `yaml:"scenario"`
	Rows     []Row  `yaml:"rows"`
}

type Row struct {
	Kind string `yaml:"kind"`
	Key  string `yaml:"key"`
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

func Path(dir, name string) (string, error) {
	base := name
	ext := filepath.Ext(name)
	if ext == ".yaml" || ext == ".yml" {
		base = strings.TrimSuffix(name, ext)
	}
	if !migrationNamePattern.MatchString(base) || (ext != "" && ext != ".yaml" && ext != ".yml") {
		return "", fmt.Errorf("plan name must use letters, digits, hyphens or underscores")
	}
	if ext == "" {
		name += ".yaml"
	}
	return filepath.Join(dir, name), nil
}

func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}
		name := entry.Name()[:len(entry.Name())-len(".yaml")]
		if migrationNamePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func Read(path string) (Plan, [32]byte, error) {
	var p Plan
	var digest [32]byte
	info, err := os.Lstat(path)
	if err != nil {
		return p, digest, err
	}
	if !info.Mode().IsRegular() {
		return p, digest, fmt.Errorf("migration plan is not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p, digest, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&p); err != nil {
		return p, digest, err
	}
	return p, sha256.Sum256(data), nil
}

func Write(path string, p Plan, known *[32]byte) ([32]byte, error) {
	var digest [32]byte
	data, err := yaml.Marshal(p)
	if err != nil {
		return digest, err
	}
	if known == nil {
		err = atomicfile.Create(path, data, 0o700, atomicfile.Options{Mode: 0o600, Durability: atomicfile.Truth})
	} else {
		_, current, readErr := Read(path)
		if readErr != nil {
			return digest, readErr
		}
		if current != *known {
			return digest, fmt.Errorf("migration plan changed on disk; reopen it before saving")
		}
		err = atomicfile.Write(path, data, atomicfile.Options{Mode: atomicfile.ModeOf(path, 0o600), Durability: atomicfile.Truth})
	}
	if err != nil {
		return digest, err
	}
	return sha256.Sum256(data), nil
}
