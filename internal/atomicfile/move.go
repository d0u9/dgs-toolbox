package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"syscall"
)

// ErrSourceLeft says MoveExclusive gave a file its new name with a hard link
// but could not remove the old name, so the file now has both.
var ErrSourceLeft = errors.New("moved by a hard link but the old name is left")

// Unsupported reports whether err from an exclusive rename means the
// filesystem lacks the operation, rather than that the rename failed.
func Unsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.EXDEV) || errors.Is(err, ErrNoExclusiveRename)
}

// LinkUnsupported is Unsupported for a hard link. A filesystem without hard
// links, such as FAT or some SMB mounts, answers EPERM.
func LinkUnsupported(err error) bool {
	return Unsupported(err) || errors.Is(err, syscall.EPERM)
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
	// On a filesystem that ignores case, a new name differing only in case
	// is the file itself; renaming it to that name is the whole move.
	if fromInfo, err := os.Lstat(from); err == nil {
		if toInfo, err := os.Lstat(to); err == nil && os.SameFile(fromInfo, toInfo) {
			return os.Rename(from, to)
		}
	}
	err := rename(from, to)
	if err == nil || errors.Is(err, os.ErrExist) || !Unsupported(err) {
		return err
	}
	if err := link(from, to); err != nil {
		if !errors.Is(err, os.ErrExist) && LinkUnsupported(err) {
			// The link's own error stays in the chain: EXDEV says the two
			// names are on different filesystems.
			return fmt.Errorf("%s: %w: %w", to, ErrNoExclusiveRename, err)
		}
		return err
	}
	if err := os.Remove(from); err != nil {
		return fmt.Errorf("%s: %w: %w", from, ErrSourceLeft, err)
	}
	return nil
}

var moveMu sync.Mutex

// Move moves from to to within one filesystem without replacing an existing
// to, which is fs.ErrExist. Where the filesystem can refuse an existing name
// itself, MoveExclusive does. Where it can do neither an exclusive rename nor
// a hard link, as SMB mounts often cannot, Move checks before it renames:
// moves in this process never race, but another program writing the same
// name in between could still be replaced.
func Move(from, to string) error { return move(from, to, MoveExclusive) }

// move is Move with its exclusive move given, for tests.
func move(from, to string, exclusive func(from, to string) error) error {
	err := exclusive(from, to)
	if !errors.Is(err, ErrNoExclusiveRename) || errors.Is(err, syscall.EXDEV) {
		return err
	}
	moveMu.Lock()
	defer moveMu.Unlock()
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s: %w", to, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(from, to)
}
