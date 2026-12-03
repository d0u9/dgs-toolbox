//go:build !darwin && !linux

package atomicfile

// RenameExclusive moves a file without replacing an existing destination.
func RenameExclusive(from, to string) error { return ErrNoExclusiveRename }
