package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// ErrSourceLeft says MoveExclusive gave a file its new name with a hard link
// but could not remove the old name, so the file now has both.
var ErrSourceLeft = errors.New("moved by a hard link but the old name is left")

// Unsupported reports whether err means the filesystem lacks an operation,
// rather than that the operation failed.
func Unsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EXDEV) ||
		errors.Is(err, ErrNoExclusiveRename)
}

// MoveExclusive moves from to to within one filesystem and never replaces
// an existing to: an exclusive rename, and where the filesystem has none, a
// hard link and then removal of from. An existing to is os.ErrExist. A
// filesystem with neither operation is ErrNoExclusiveRename.
func MoveExclusive(from, to string) error {
	return moveExclusive(from, to, RenameExclusive, LinkExclusive)
}

// moveExclusive is MoveExclusive with its two operations given, for tests.
func moveExclusive(from, to string, rename, link func(from, to string) error) error {
	err := rename(from, to)
	if err == nil || errors.Is(err, os.ErrExist) || !Unsupported(err) {
		return err
	}
	if err := link(from, to); err != nil {
		if !errors.Is(err, os.ErrExist) && Unsupported(err) {
			return fmt.Errorf("%s: %w", to, ErrNoExclusiveRename)
		}
		return err
	}
	if err := os.Remove(from); err != nil {
		return fmt.Errorf("%s: %w: %w", from, ErrSourceLeft, err)
	}
	return nil
}
