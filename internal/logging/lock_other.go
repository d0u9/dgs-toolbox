//go:build !darwin && !linux && !windows

package logging

import (
	"errors"
	"os"
)

func lockFile(*os.File) error {
	return errors.New("diagnostic file locking is unsupported on this platform")
}
func unlockFile(*os.File) error {
	return errors.New("diagnostic file locking is unsupported on this platform")
}
