package gpxfile

import (
	"bytes"
	"os"
	"path/filepath"

	"dgs-toolbox/internal/atomicfile"
)

// Update applies a group of edits to a private, same-folder copy of a GPX
// created by dgs, then publishes that copy with one rename. A failed edit
// leaves the original unchanged, so retrying cannot repeat a partial append
// or deletion. Existing edit functions can be used on the staged path.
// Publication has the same filesystem durability boundary as replaceFile.
func Update(path string, edit func(staged string) error) error {
	data, _, err := readOurs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	options := atomicfile.Options{Pattern: "." + filepath.Base(path) + ".*.tmp", Mode: info.Mode().Perm(), Durability: atomicfile.Truth}
	return atomicfile.WithStaged(filepath.Dir(path), data, options, func(stagePath string) error {
		if err := edit(stagePath); err != nil {
			return err
		}
		updated, _, err := readOurs(stagePath)
		if err != nil {
			return err
		}
		if bytes.Equal(data, updated) {
			return nil
		}
		if err := options.Sync(stagePath); err != nil {
			return err
		}
		if err := atomicfile.Replace(stagePath, path); err != nil {
			return err
		}
		return options.Published(filepath.Dir(path))
	})
}
