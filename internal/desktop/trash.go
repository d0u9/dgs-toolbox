package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"dgs-toolbox/internal/atomicfile"
)

// Trash moves path to a recoverable wastebasket and returns its new path.
func Trash(path string) (string, error) {
	if runtime.GOOS == "darwin" {
		return trashMac(path)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return trash(home, os.Getenv("XDG_DATA_HOME"), path, time.Now())
}

func trash(home, dataHome, path string, now time.Time) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	if !filepath.IsAbs(dataHome) {
		dataHome = filepath.Join(home, ".local", "share")
	}
	trashRoot, recordPath, err := freedesktopTrash(path, dataHome)
	if err != nil {
		return "", err
	}
	return trashInto(path, recordPath, filepath.Join(trashRoot, "files"), filepath.Join(trashRoot, "info"), now)
}

func trashInto(path, recordPath, files, info string, now time.Time) (string, error) {
	for _, dir := range []string{files, info} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for attempt := 0; ; attempt++ {
		candidate := name
		if attempt > 0 {
			candidate = fmt.Sprintf("%s %s-%d%s", stem, now.Format("20060102-150405"), attempt, ext)
		}
		destination := filepath.Join(files, candidate)
		// Claiming the info file first is what reserves the name.
		record := filepath.Join(info, candidate+".trashinfo")
		handle, err := os.OpenFile(record, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = fmt.Fprintf(handle, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: filepath.ToSlash(recordPath)}).EscapedPath(), now.Format("2006-01-02T15:04:05"))
		if closeErr := handle.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			// Without its record the item could not be put back.
			os.Remove(record)
			return "", err
		}
		if err := move(path, destination); err != nil {
			os.Remove(record)
			return "", err
		}
		return destination, nil
	}
}

func move(from, to string) error {
	err := atomicfile.Move(from, to)
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) && errors.Is(linkErr.Err, syscall.EXDEV) {
		return fmt.Errorf("%s is on another volume than the trash; it was not moved", from)
	}
	return err
}
