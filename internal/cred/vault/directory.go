package vault

import (
	"fmt"
	"os"
	"path/filepath"
)

// ResolveDirectory identifies a real directory in the vault. The configured
// root may itself be a symlink; directories below it must be real, as in List.
func ResolveDirectory(root, relative string) (string, os.FileInfo, error) {
	if relative == "" {
		relative = "."
	}
	if !filepath.IsLocal(relative) {
		return "", nil, fmt.Errorf("directory leaves the vault: %s", relative)
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", nil, err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", nil, err
	}
	target := filepath.Join(absolute, filepath.FromSlash(relative))
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", nil, err
	}
	if real != target {
		return "", nil, fmt.Errorf("directory is a symbolic link: %s", relative)
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("not a directory: %s", relative)
	}
	return target, info, nil
}

// OpenDirectory pins a directory inside the vault for an operation that must
// not follow a replacement path outside the selected root.
func OpenDirectory(root, relative string) (*os.Root, error) {
	_, expected, err := ResolveDirectory(root, relative)
	if err != nil {
		return nil, err
	}
	vaultRoot, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer vaultRoot.Close()
	directory, err := vaultRoot.OpenRoot(filepath.Clean(filepath.FromSlash(relative)))
	if err != nil {
		return nil, err
	}
	actual, err := directory.Stat(".")
	if err != nil {
		directory.Close()
		return nil, err
	}
	if !os.SameFile(expected, actual) {
		directory.Close()
		return nil, fmt.Errorf("directory changed: %s", relative)
	}
	return directory, nil
}
