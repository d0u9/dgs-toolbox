package gpxfile

import (
	"bytes"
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
	// The staged copy is scratch for edit; replaceFile publishes the result.
	options := atomicfile.Options{Pattern: "." + filepath.Base(path) + ".*.tmp", Durability: atomicfile.Cache}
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
		return replaceFile(path, updated)
	})
}
