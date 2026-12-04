package config

import (
	"dgs-toolbox/internal/homepath"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ExpandPath expands a leading ~ to home and $NAME or ${NAME} to the
// environment variable, and requires the result to be absolute. A variable
// that is unset or empty is an error naming it: expanding it to nothing would
// turn $DOT_CONF_DIR/recipients into /recipients without a word.
func ExpandPath(path string, lookup func(string) (string, bool), home string) (string, error) {
	if path == "" {
		return "", errors.New("path is empty")
	}
	path, expandedHome := homepath.ExpandWith(path, home, homepath.KeepSuffix)
	if expandedHome && home == "" {
		return "", errors.New("no home directory to expand ~")
	}
	var out strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] != '$' {
			out.WriteByte(path[i])
			continue
		}
		var name string
		if i+1 < len(path) && path[i+1] == '{' {
			end := strings.IndexByte(path[i+2:], '}')
			if end < 0 {
				return "", fmt.Errorf("%q: unclosed ${", path)
			}
			name = path[i+2 : i+2+end]
			i += end + 2
		} else {
			j := i + 1
			for j < len(path) && isNameByte(path[j], j == i+1) {
				j++
			}
			name = path[i+1 : j]
			i = j - 1
		}
		if name == "" || !validName(name) {
			return "", fmt.Errorf("%q: $ must be followed by a variable name", path)
		}
		value, ok := lookup(name)
		if !ok || value == "" {
			return "", fmt.Errorf("%q: environment variable %s is not set", path, name)
		}
		out.WriteString(value)
	}
	expanded := filepath.Clean(out.String())
	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("%q is not an absolute path; start it with /, ~ or a variable", path)
	}
	return expanded, nil
}

func isNameByte(c byte, first bool) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || !first && c >= '0' && c <= '9'
}

func validName(name string) bool {
	for i := 0; i < len(name); i++ {
		if !isNameByte(name[i], i == 0) {
			return false
		}
	}
	return true
}
