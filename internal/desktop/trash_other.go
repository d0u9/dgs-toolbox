//go:build !linux

package desktop

import "path/filepath"

func freedesktopTrash(path, dataHome string) (string, string, error) {
	return filepath.Join(dataHome, "Trash"), path, nil
}
