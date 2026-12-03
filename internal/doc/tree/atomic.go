package tree

import (
	"os"
	"path/filepath"

	"dgs-toolbox/internal/atomicfile"
)

// WriteFileAtomic writes data beside path and renames it into place, so a
// reader sees the old file or the new one, never half of one.
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicfile.Write(path, data, atomicfile.Options{
		Pattern: ".dgs-part-*", Mode: 0o644, ModeAt: atomicfile.AfterClose, SyncFile: true,
	})
}
