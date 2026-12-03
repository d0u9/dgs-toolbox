// Package homepath resolves current-user home notation in paths.
package homepath

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandWith replaces a bare tilde or a leading ~/ using join. The suffix is
// the text after the tilde, including its slash when present.
func ExpandWith(path, home string, join func(home, suffix string) string) (string, bool) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, false
	}
	return join(home, path[1:]), true
}

// Expand replaces home notation and cleans any path joined under home.
func Expand(path, home string) string {
	expanded, _ := ExpandWith(path, home, func(home, suffix string) string {
		if suffix == "" {
			return home
		}
		return filepath.Join(home, suffix[1:])
	})
	return expanded
}

// User expands home notation when the current user's home is available.
func User(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return Expand(path, home)
}

// KeepSuffix joins the path without cleaning any user-supplied text.
func KeepSuffix(home, suffix string) string { return home + suffix }
