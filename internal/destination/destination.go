// Package destination resolves explicit CLI output locations.
package destination

import (
	"errors"
	"path/filepath"
	"strings"

	rcli "github.com/d0u9/rhumb/cli"
)

type backend func(string) (rcli.Destination, bool, error)

func Resolve(raw string) (rcli.Destination, error) {
	if raw == "" {
		return nil, errors.New("missing destination")
	}
	for _, open := range []backend{openSSH, openLocal} {
		if d, matched, err := open(raw); matched {
			return d, err
		}
	}
	return nil, errors.New("unsupported destination")
}

func qualified(raw string) bool {
	prefix, _, found := strings.Cut(raw, ":")
	return found && filepath.VolumeName(raw) == "" && !strings.ContainsAny(prefix, `/\`)
}
