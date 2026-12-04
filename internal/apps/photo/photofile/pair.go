package photofile

import (
	"path/filepath"
	"strings"
)

// PairKey identifies companions of a shot in the same folder.
func PairKey(path string) string {
	directory := filepath.ToSlash(filepath.Dir(filepath.FromSlash(path)))
	name := filepath.Base(filepath.FromSlash(path))
	extension := filepath.Ext(name)
	return strings.ToLower(filepath.ToSlash(filepath.Join(directory, name[:len(name)-len(extension)])))
}
